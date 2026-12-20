package cleaner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blitzbugg/winzclean/internal/windows"

	win "golang.org/x/sys/windows"
)

func requireStoppedExecution(
	t *testing.T,
	report *ExecutionReport,
	reason string,
) {
	t.Helper()

	if report == nil {
		t.Fatal("missing execution report")
	}

	if report.Status != ExecutionStopped {
		t.Fatalf(
			"expected stopped execution: %+v",
			report,
		)
	}

	if report.Failure == nil {
		t.Fatal("missing execution failure")
	}

	if !strings.Contains(
		strings.ToLower(report.Failure.Reason),
		strings.ToLower(reason),
	) {
		t.Fatalf(
			"expected failure containing %q, got %q",
			reason,
			report.Failure.Reason,
		)
	}
}

func TestExecutorSafetyAncestorRenameBlocked(
	t *testing.T,
) {
	root := createTestDirectory(t)

	handle, err := windows.OpenObjectHandle(
		root,
		false,
	)
	if err != nil {
		t.Fatal(err)
	}

	defer handle.Close()

	destination := root + "-renamed"

	if err := os.Rename(
		root,
		destination,
	); err == nil {
		_ = handle.Close()
		_ = os.Rename(destination, root)

		t.Fatal(
			"ancestor rename succeeded while locked",
		)
	}

	if _, err := os.Stat(root); err != nil {
		t.Fatal("original directory is unavailable")
	}
}

func TestExecutorSafetyConflictingWriteBlocked(
	t *testing.T,
) {
	root, _ := createTestManifest(t)

	file := filepath.Join(root, "index.js")

	handle, err := windows.OpenObjectHandle(
		file,
		false,
	)
	if err != nil {
		t.Fatal(err)
	}

	defer handle.Close()

	name, err := win.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}

	writer, err := win.CreateFile(
		name,
		win.GENERIC_WRITE,
		win.FILE_SHARE_READ|
			win.FILE_SHARE_WRITE|
			win.FILE_SHARE_DELETE,
		nil,
		win.OPEN_EXISTING,
		win.FILE_ATTRIBUTE_NORMAL,
		0,
	)

	if err == nil {
		_ = win.CloseHandle(writer)

		t.Fatal(
			"conflicting writable handle was accepted",
		)
	}
}

func TestExecutorSafetyFileReplacement(
	t *testing.T,
) {
	root, manifest := createTestManifest(t)

	file := filepath.Join(root, "index.js")

	original := filepath.Join(
		filepath.Dir(root),
		"original.js",
	)

	executor := NewExecutor()

	executor.beforeOperation = func(
		operation Operation,
	) {
		if operation.Kind != OperationRemoveFile {
			return
		}

		// Preserve the original object to prevent
		// filesystem identity reuse.
		if err := os.Rename(
			file,
			original,
		); err != nil {
			t.Fatal(err)
		}

		writeTestFile(t, file, 1024)
	}

	report, err := executor.Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)

	if err != nil {
		t.Fatal(err)
	}

	requireStoppedExecution(
		t,
		report,
		"filesystem identity changed",
	)

	if report.CompletedOperations != 0 {
		t.Fatal("replacement object was accepted")
	}

	for _, path := range []string{
		file,
		original,
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal("filesystem object was removed")
		}
	}
}

func TestExecutorSafetyFileModification(
	t *testing.T,
) {
	root, manifest := createTestManifest(t)

	file := filepath.Join(root, "index.js")

	executor := NewExecutor()

	executor.beforeOperation = func(
		operation Operation,
	) {
		if operation.Kind != OperationRemoveFile {
			return
		}

		data := make([]byte, 1024)
		data[0] = 42

		if err := os.WriteFile(
			file,
			data,
			0600,
		); err != nil {
			t.Fatal(err)
		}

		modified := time.Now().Add(-time.Hour)

		if err := os.Chtimes(
			file,
			modified,
			modified,
		); err != nil {
			t.Fatal(err)
		}
	}

	report, err := executor.Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)

	if err != nil {
		t.Fatal(err)
	}

	requireStoppedExecution(
		t,
		report,
		"last-write timestamp changed",
	)

	if report.CompletedOperations != 0 {
		t.Fatal("modified file was accepted")
	}

	data, err := os.ReadFile(file)

	if err != nil ||
		len(data) != 1024 ||
		data[0] != 42 {

		t.Fatal("modified file was not preserved")
	}
}

func TestExecutorSafetyUnexpectedDirectoryContents(
	t *testing.T,
) {
	root, manifest := createTestManifest(t)

	unexpected := filepath.Join(
		root,
		"unexpected.txt",
	)

	executor := NewExecutor()

	executor.beforeOperation = func(
		operation Operation,
	) {
		if operation.Kind ==
			OperationRemoveDirectory {

			writeTestFile(t, unexpected, 512)
		}
	}

	report, err := executor.Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)

	if err != nil {
		t.Fatal(err)
	}

	if report.Status != ExecutionStopped ||
		report.Failure == nil {

		t.Fatalf(
			"unexpected report: %+v",
			report,
		)
	}

	if report.CompletedOperations != 1 ||
		report.FilesMarked != 1 ||
		report.DirectoriesMarked != 0 ||
		report.LogicalBytesMarked != 1024 {

		t.Fatalf(
			"incorrect partial report: %+v",
			report,
		)
	}

	if _, err := os.Stat(unexpected); err != nil {
		t.Fatal("unexpected file was removed")
	}

	if _, err := os.Stat(root); err != nil {
		t.Fatal("non-empty directory was removed")
	}

	if _, err := os.Stat(
		filepath.Join(root, "index.js"),
	); !os.IsNotExist(err) {

		t.Fatal("completed file removal not reflected")
	}
}

func TestExecutorSafetyPartialFailure(
	t *testing.T,
) {
	root := createTestDirectory(t)

	first := filepath.Join(root, "a.js")
	second := filepath.Join(root, "b.js")

	writeTestFile(t, first, 1024)
	writeTestFile(t, second, 2048)

	manifest, err := NewManifestBuilder().Build(
		context.Background(),
		buildTestPlan(t, root),
	)

	if err != nil {
		t.Fatal(err)
	}

	executor := NewExecutor()

	executor.beforeOperation = func(
		operation Operation,
	) {
		if operation.Path == second {
			writeTestFile(t, second, 4096)
		}
	}

	report, err := executor.Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)

	if err != nil {
		t.Fatal(err)
	}

	requireStoppedExecution(
		t,
		report,
		"file size changed",
	)

	if report.CompletedOperations != 1 ||
		report.FilesMarked != 1 ||
		report.DirectoriesMarked != 0 ||
		report.LogicalBytesMarked != 1024 {

		t.Fatalf(
			"incorrect partial report: %+v",
			report,
		)
	}

	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatal("first file was not removed")
	}

	info, err := os.Stat(second)

	if err != nil || info.Size() != 4096 {
		t.Fatal("second file was not preserved")
	}
}

func TestExecutorSafetyMidExecutionCancellation(
	t *testing.T,
) {
	root := createTestDirectory(t)

	first := filepath.Join(root, "a.js")
	second := filepath.Join(root, "b.js")

	writeTestFile(t, first, 1024)
	writeTestFile(t, second, 2048)

	manifest, err := NewManifestBuilder().Build(
		context.Background(),
		buildTestPlan(t, root),
	)

	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	executor := NewExecutor()

	executor.beforeOperation = func(
		operation Operation,
	) {
		if operation.Path == second {
			cancel()
		}
	}

	report, err := executor.Execute(
		ctx,
		manifest,
		authorizeTestManifest(t, manifest),
	)

	if err != nil {
		t.Fatal(err)
	}

	if report.Status != ExecutionCancelled ||
		report.CompletedOperations != 1 ||
		report.FilesMarked != 1 ||
		report.DirectoriesMarked != 0 ||
		report.LogicalBytesMarked != 1024 ||
		report.Failure == nil {

		t.Fatalf(
			"incorrect cancellation report: %+v",
			report,
		)
	}

	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatal("completed operation not reflected")
	}

	if _, err := os.Stat(second); err != nil {
		t.Fatal("remaining file was removed")
	}

	if _, err := os.Stat(root); err != nil {
		t.Fatal("remaining directory was removed")
	}
}

func TestExecutorSafetyConcurrentAuthorization(
	t *testing.T,
) {
	root, manifest := createTestManifest(t)

	authorization := authorizeTestManifest(
		t,
		manifest,
	)

	type outcome struct {
		report *ExecutionReport
		err    error
	}

	results := make(chan outcome, 2)
	start := make(chan struct{})

	var wg sync.WaitGroup

	for i := 0; i < 2; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			report, err := NewExecutor().Execute(
				context.Background(),
				manifest,
				authorization,
			)

			results <- outcome{
				report: report,
				err:    err,
			}
		}()
	}

	close(start)

	wg.Wait()
	close(results)

	completed := 0
	rejected := 0

	for result := range results {
		if result.err != nil {
			if !strings.Contains(
				result.err.Error(),
				"authorization already used",
			) {
				t.Fatal(result.err)
			}

			rejected++
			continue
		}

		if result.report == nil ||
			!result.report.AllCompleted() {

			t.Fatalf(
				"unexpected report: %+v",
				result.report,
			)
		}

		completed++
	}

	if completed != 1 || rejected != 1 {
		t.Fatalf(
			"completed=%d rejected=%d",
			completed,
			rejected,
		)
	}

	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("authorized cleanup did not complete")
	}
}

func TestExecutorSafetyAncestorJunctionIntroduced(
	t *testing.T,
) {
	root, manifest := createTestManifest(t)

	external := canonicalTempDir(t)

	sentinel := filepath.Join(
		external,
		"index.js",
	)

	writeTestFile(t, sentinel, 1024)

	original := root + "-original"

	executor := NewExecutor()

	executor.beforeOperation = func(
		operation Operation,
	) {
		if operation.Kind != OperationRemoveFile {
			return
		}

		if err := os.Rename(
			root,
			original,
		); err != nil {
			t.Fatal(err)
		}

		createTestJunction(t, root, external)
	}

	report, err := executor.Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)

	if err != nil {
		t.Fatal(err)
	}

	requireStoppedExecution(
		t,
		report,
		"unsafe ancestor",
	)

	if report.CompletedOperations != 0 {
		t.Fatal("junction traversal was accepted")
	}

	for _, path := range []string{
		sentinel,
		filepath.Join(original, "index.js"),
	} {
		data, err := os.ReadFile(path)

		if err != nil || len(data) != 1024 {
			t.Fatal("protected file was modified")
		}

		for _, value := range data {
			if value != 0 {
				t.Fatal("protected content changed")
			}
		}
	}
}
