package cleaner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	win "golang.org/x/sys/windows"
)

func authorizeTestManifest(
	t *testing.T,
	manifest *Manifest,
) *Authorization {

	t.Helper()

	authorization, err := AuthorizeCleanup(
		manifest,
		true,
	)

	if err != nil {
		t.Fatal(err)
	}

	return authorization
}

func TestExecutorRemovesValidatedTarget(t *testing.T) {
	root, manifest := createTestManifest(t)

	sentinel := filepath.Join(
		filepath.Dir(root),
		"keep.txt",
	)

	writeTestFile(t, sentinel, 512)

	report, err := NewExecutor().Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)

	if err != nil {
		t.Fatal(err)
	}

	if !report.AllCompleted() {
		t.Fatalf("unexpected report: %+v", report)
	}

	if report.FilesMarked != 1 ||
		report.DirectoriesMarked != 1 ||
		report.LogicalBytesMarked != 1024 ||
		report.CompletedOperations != 2 {

		t.Fatalf("incorrect report: %+v", report)
	}

	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("target still exists: %v", err)
	}

	data, err := os.ReadFile(sentinel)

	if err != nil || len(data) != 512 {
		t.Fatal("external sentinel was modified")
	}
}

func TestExecutorNestedDirectories(t *testing.T) {
	root := createTestDirectory(t)

	child := filepath.Join(root, "package", "lib")

	if err := os.MkdirAll(child, 0755); err != nil {
		t.Fatal(err)
	}

	writeTestFile(
		t,
		filepath.Join(root, "index.js"),
		1024,
	)

	writeTestFile(
		t,
		filepath.Join(child, "main.js"),
		2048,
	)

	manifest, err := NewManifestBuilder().Build(
		context.Background(),
		buildTestPlan(t, root),
	)

	if err != nil {
		t.Fatal(err)
	}

	report, err := NewExecutor().Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)

	if err != nil {
		t.Fatal(err)
	}

	if !report.AllCompleted() ||
		report.FilesMarked != 2 ||
		report.DirectoriesMarked != 3 ||
		report.LogicalBytesMarked != 3072 {

		t.Fatalf("unexpected report: %+v", report)
	}

	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("nested target was not removed")
	}
}

func TestExecutorRequiresAuthorization(t *testing.T) {
	root, manifest := createTestManifest(t)

	_, err := NewExecutor().Execute(
		context.Background(),
		manifest,
		nil,
	)

	requireValidationError(
		t,
		err,
		"manifest authorization required",
	)

	if _, err := os.Stat(root); err != nil {
		t.Fatal("unauthorized target was modified")
	}
}

func TestExecutorRejectsUnconfirmedAuthorization(
	t *testing.T,
) {
	_, manifest := createTestManifest(t)

	_, err := AuthorizeCleanup(manifest, false)

	requireValidationError(
		t,
		err,
		"explicit cleanup confirmation required",
	)
}

func TestExecutorRejectsDifferentManifest(t *testing.T) {
	_, first := createTestManifest(t)
	secondRoot, second := createTestManifest(t)

	_, err := NewExecutor().Execute(
		context.Background(),
		second,
		authorizeTestManifest(t, first),
	)

	requireValidationError(
		t,
		err,
		"manifest authorization required",
	)

	if _, err := os.Stat(secondRoot); err != nil {
		t.Fatal("different manifest was executed")
	}
}

func TestExecutorRejectsReusedAuthorization(t *testing.T) {
	_, manifest := createTestManifest(t)

	authorization := authorizeTestManifest(
		t,
		manifest,
	)

	executor := NewExecutor()

	report, err := executor.Execute(
		context.Background(),
		manifest,
		authorization,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !report.AllCompleted() {
		t.Fatalf("unexpected report: %+v", report)
	}

	_, err = executor.Execute(
		context.Background(),
		manifest,
		authorization,
	)

	requireValidationError(
		t,
		err,
		"authorization already used",
	)
}

func TestExecutorRejectsChangedManifest(t *testing.T) {
	root, manifest := createTestManifest(t)

	writeTestFile(
		t,
		filepath.Join(root, "new.js"),
		512,
	)

	_, err := NewExecutor().Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)

	requireValidationError(
		t,
		err,
		"manifest verification failed",
	)

	for _, name := range []string{
		"index.js",
		"new.js",
	} {
		if _, err := os.Stat(
			filepath.Join(root, name),
		); err != nil {

			t.Fatal("changed target was modified")
		}
	}
}

func TestExecutorCancelledBeforeExecution(t *testing.T) {
	root, manifest := createTestManifest(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	_, err := NewExecutor().Execute(
		ctx,
		manifest,
		authorizeTestManifest(t, manifest),
	)

	requireValidationError(
		t,
		err,
		"context canceled",
	)

	if _, err := os.Stat(root); err != nil {
		t.Fatal("cancelled execution modified target")
	}
}

func TestExecutorRejectsIntroducedJunction(t *testing.T) {
	root, manifest := createTestManifest(t)

	external := canonicalTempDir(t)

	sentinel := filepath.Join(external, "keep.txt")

	writeTestFile(t, sentinel, 1024)

	createTestJunction(
		t,
		filepath.Join(root, "redirected"),
		external,
	)

	_, err := NewExecutor().Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)

	requireValidationError(
		t,
		err,
		"manifest verification failed",
	)

	if _, err := os.Stat(sentinel); err != nil {
		t.Fatal("external sentinel was modified")
	}

	if _, err := os.Stat(
		filepath.Join(root, "index.js"),
	); err != nil {
		t.Fatal("rejected target was modified")
	}
}

func TestExecutorRejectsIntroducedHardLink(t *testing.T) {
	root, manifest := createTestManifest(t)

	file := filepath.Join(root, "index.js")

	link := filepath.Join(
		filepath.Dir(root),
		"external.js",
	)

	if err := os.Link(file, link); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}

	_, err := NewExecutor().Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)

	requireValidationError(
		t,
		err,
		"manifest verification failed",
	)

	for _, path := range []string{file, link} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal("hard-linked object was modified")
		}
	}
}

func TestExecutorLockedFile(t *testing.T) {
	root, manifest := createTestManifest(t)

	file := filepath.Join(root, "index.js")

	name, err := win.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}

	// Open with actual file data access.
	// Deliberately exclude FILE_SHARE_DELETE.
	handle, err := win.CreateFile(
		name,
		win.GENERIC_READ,
		win.FILE_SHARE_READ|win.FILE_SHARE_WRITE,
		nil,
		win.OPEN_EXISTING,
		win.FILE_ATTRIBUTE_NORMAL,
		0,
	)

	if err != nil {
		t.Fatal(err)
	}

	defer win.CloseHandle(handle)

	report, err := NewExecutor().Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)

	if err != nil {
		t.Fatal(err)
	}

	if report.Failure != nil {
		t.Logf(
			"Execution stopped at %q: %s",
			report.Failure.Path,
			report.Failure.Reason,
		)
	}

	if report.Status != ExecutionStopped ||
		report.CompletedOperations != 0 ||
		report.FilesMarked != 0 ||
		report.DirectoriesMarked != 0 ||
		report.LogicalBytesMarked != 0 ||
		report.Failure == nil {

		t.Fatalf("unexpected report: %+v", report)
	}

	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("locked file was modified:", err)
	}

	if len(data) != 1024 {
		t.Fatal("locked file size changed")
	}

	for _, value := range data {
		if value != 0 {
			t.Fatal("locked file content changed")
		}
	}
}

func TestExecutorRejectsNonEmptyDirectory(t *testing.T) {
	root, manifest := createTestManifest(t)

	target := manifest.Targets()[0]

	var directory Operation

	for _, operation := range target.Operations() {
		if operation.Kind ==
			OperationRemoveDirectory {

			directory = operation
		}
	}

	// Directly exercise the operation-level guard.
	// The directory still contains index.js.
	marked, err := NewExecutor().removeOperation(
		context.Background(),
		directory,
		map[string]Operation{},
	)

	if err == nil || marked {
		t.Fatal("non-empty directory was accepted")
	}

	if _, err := os.Stat(
		filepath.Join(root, "index.js"),
	); err != nil {
		t.Fatal("directory contents were modified")
	}
}

func TestExecutorOperationIdentityMismatch(t *testing.T) {
	root, manifest := createTestManifest(t)

	target := manifest.Targets()[0]

	var file Operation

	for _, operation := range target.Operations() {
		if operation.Kind == OperationRemoveFile {
			file = operation
		}
	}

	file.Identity.FileIndex = 0

	marked, err := NewExecutor().removeOperation(
		context.Background(),
		file,
		map[string]Operation{},
	)

	if marked {
		t.Fatal("incorrect identity was accepted")
	}

	requireValidationError(
		t,
		err,
		"filesystem identity changed",
	)

	if _, err := os.Stat(
		filepath.Join(root, "index.js"),
	); err != nil {
		t.Fatal("identity mismatch modified file")
	}
}

func TestExecutorNilManifest(t *testing.T) {
	_, err := NewExecutor().Execute(
		context.Background(),
		nil,
		nil,
	)

	requireValidationError(
		t,
		err,
		"valid cleanup manifest required",
	)
}
