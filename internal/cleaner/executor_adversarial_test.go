package cleaner

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/blitzbugg/winzclean/internal/analyzer"
	"github.com/blitzbugg/winzclean/internal/windows"

	win "golang.org/x/sys/windows"
)

// All destructive fixtures are created under testing.T.TempDir via the
// existing fixture helpers. No real cleanup candidates are used.
func requireAdversarialContents(t *testing.T, path string, size int) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("fixture %q not preserved: %v", path, err)
	}

	if !bytes.Equal(data, make([]byte, size)) {
		t.Fatalf("fixture content changed: %q", path)
	}
}

func requireAdversarialZeroMarks(t *testing.T, report *ExecutionReport, reason string) {
	t.Helper()

	requireStoppedExecution(t, report, reason)

	if report.CompletedOperations != 0 ||
		report.FilesMarked != 0 ||
		report.DirectoriesMarked != 0 ||
		report.LogicalBytesMarked != 0 {
		t.Fatalf("unexpected deletion marks: %+v", report)
	}
}

func TestExecutorAdversarialHardLinkAfterVerification(t *testing.T) {
	root, manifest := createTestManifest(t)
	file := filepath.Join(root, "index.js")
	alias := filepath.Join(filepath.Dir(root), "keep.js")

	executor := NewExecutor()
	injected := false

	executor.beforeOperation = func(operation Operation) {
		if injected || operation.Path != file {
			return
		}

		if err := os.Link(file, alias); err != nil {
			t.Fatalf("create hard-link fixture: %v", err)
		}
		injected = true
	}

	report, err := executor.Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)
	if err != nil {
		t.Fatal(err)
	}

	if !injected {
		t.Fatal("execution-time mutation was not reached")
	}

	requireAdversarialZeroMarks(t, report, "filesystem link count changed")
	requireAdversarialContents(t, file, 1024)
	requireAdversarialContents(t, alias, 1024)
}

func TestExecutorAdversarialSystemAttributeAfterVerification(t *testing.T) {
	root, manifest := createTestManifest(t)
	file := filepath.Join(root, "index.js")

	name, err := win.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}

	original, err := win.GetFileAttributes(name)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if _, err := os.Stat(file); os.IsNotExist(err) {
			return
		}
		if err := win.SetFileAttributes(name, original); err != nil {
			t.Errorf("restore fixture attributes: %v", err)
		}
	})

	executor := NewExecutor()
	injected := false

	executor.beforeOperation = func(operation Operation) {
		if injected || operation.Path != file {
			return
		}

		if err := win.SetFileAttributes(name, (original&^win.FILE_ATTRIBUTE_NORMAL)|win.FILE_ATTRIBUTE_SYSTEM); err != nil {
			t.Fatalf("set fixture system attribute: %v", err)
		}
		injected = true
	}

	report, err := executor.Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)
	if err != nil {
		t.Fatal(err)
	}

	if !injected {
		t.Fatal("execution-time mutation was not reached")
	}

	requireAdversarialZeroMarks(t, report, "system attribute detected")
	requireAdversarialContents(t, file, 1024)
}

func TestExecutorAdversarialParentReplacementWithOriginalFile(t *testing.T) {
	root, manifest := createTestManifest(t)
	file := filepath.Join(root, "index.js")
	originalDirectory := root + "-original"

	executor := NewExecutor()
	injected := false

	executor.beforeOperation = func(operation Operation) {
		if injected || operation.Path != file {
			return
		}

		before, err := windows.InspectPath(file)
		if err != nil {
			t.Fatal(err)
		}

		// Keep the original directory alive, then move the original
		// file into a different directory at the same lexical path.
		if err := os.Rename(root, originalDirectory); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(root, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(originalDirectory, "index.js"), file); err != nil {
			t.Fatal(err)
		}

		after, err := windows.InspectPath(file)
		if err != nil {
			t.Fatal(err)
		}
		if before.Identity != after.Identity {
			t.Fatal("fixture did not preserve the original file identity")
		}

		injected = true
	}

	report, err := executor.Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)
	if err != nil {
		t.Fatal(err)
	}

	if !injected {
		t.Fatal("execution-time mutation was not reached")
	}

	requireAdversarialZeroMarks(t, report, "filesystem identity changed")
	requireAdversarialContents(t, file, 1024)

	if _, err := os.Stat(originalDirectory); err != nil {
		t.Fatalf("original directory was not preserved: %v", err)
	}
}

func TestExecutorAdversarialEmptyDirectoryReplacement(t *testing.T) {
	root, manifest := createTestManifest(t)
	originalDirectory := root + "-original"

	executor := NewExecutor()
	injected := false

	executor.beforeOperation = func(operation Operation) {
		if injected || operation.Kind != OperationRemoveDirectory {
			return
		}

		// The file operation has already completed. The replacement
		// directory is empty but is not the authorized directory.
		if err := os.Rename(root, originalDirectory); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(root, 0755); err != nil {
			t.Fatal(err)
		}

		injected = true
	}

	report, err := executor.Execute(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
	)
	if err != nil {
		t.Fatal(err)
	}

	if !injected {
		t.Fatal("directory mutation was not reached")
	}

	requireStoppedExecution(t, report, "filesystem identity changed")

	if report.CompletedOperations != 1 ||
		report.FilesMarked != 1 ||
		report.DirectoriesMarked != 0 ||
		report.LogicalBytesMarked != 1024 {
		t.Fatalf("incorrect partial execution report: %+v", report)
	}

	for _, path := range []string{root, originalDirectory} {
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			t.Fatalf("directory %q not preserved: %v", path, err)
		}
	}

	for _, directory := range []string{root, originalDirectory} {
		if _, err := os.Stat(filepath.Join(directory, "index.js")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("completed file deletion not reflected: %v", err)
		}
	}
}

func TestExecutorAdversarialFailedTraversalReleasesHandles(t *testing.T) {
	root, _ := createTestManifest(t)

	metadata, err := windows.InspectPath(root)
	if err != nil {
		t.Fatal(err)
	}

	// Fail only after opening several existing ancestors.
	handles, err := lockAncestors(
		context.Background(),
		filepath.Join(root, "missing-directory", "index.js"),
		nil,
		metadata.Identity.VolumeSerial,
	)

	if err == nil {
		closeHandles(handles)
		t.Fatal("missing ancestor was accepted")
	}
	requireValidationError(t, err, "unsafe ancestor")

	if len(handles) != 0 {
		closeHandles(handles)
		t.Fatal("failed traversal returned open handles")
	}

	// A leaked handle without FILE_SHARE_DELETE would prevent this.
	renamed := root + "-rename-check"
	if err := os.Rename(root, renamed); err != nil {
		t.Fatalf("failed traversal leaked an ancestor handle: %v", err)
	}
	if err := os.Rename(renamed, root); err != nil {
		t.Fatalf("restore fixture directory: %v", err)
	}

	requireAdversarialContents(t, filepath.Join(root, "index.js"), 1024)
}

func TestExecutorAdversarialNonCanonicalOperationPaths(t *testing.T) {
	root, _ := createTestManifest(t)

	metadata, err := windows.InspectPath(root)
	if err != nil {
		t.Fatal(err)
	}

	paths := []string{
		"",
		"index.js",
		filepath.VolumeName(root) + `index.js`,
		filepath.VolumeName(root) + `\`,
		root + `\.\index.js`,
		root + `\missing\..\index.js`,
		root + `\\index.js`,
		root + "/index.js",
		root + `\index.js\`,
		`\\?\` + filepath.Join(root, "index.js"),
	}

	for i, path := range paths {
		handles, err := lockAncestors(
			context.Background(),
			path,
			nil,
			metadata.Identity.VolumeSerial,
		)

		if err == nil {
			closeHandles(handles)
			t.Fatalf("case %d: invalid operation path accepted: %q", i, path)
		}
		requireValidationError(t, err, "invalid cleanup operation path")

		if len(handles) != 0 {
			closeHandles(handles)
			t.Fatalf("case %d: rejected path returned handles", i)
		}
	}

	requireAdversarialContents(t, filepath.Join(root, "index.js"), 1024)
}

func TestExecutorAdversarialMissingAuthorizationState(t *testing.T) {
	root, manifest := createTestManifest(t)
	authorization := authorizeTestManifest(t, manifest)

	// Simulate an incomplete token with otherwise valid state.
	// This must fail closed, not dereference a nil atomic pointer.
	incomplete := *authorization
	incomplete.used = nil

	_, err := NewExecutor().Execute(
		context.Background(),
		manifest,
		&incomplete,
	)
	requireValidationError(t, err, "manifest authorization required")

	if authorization.used.Load() {
		t.Fatal("invalid copy consumed the valid authorization")
	}
	requireAdversarialContents(t, filepath.Join(root, "index.js"), 1024)
}

func createAdversarialMultiTargetManifest(t *testing.T) *Manifest {
	t.Helper()

	first := createTestDirectory(t)
	second := createTestDirectory(t)
	writeTestFile(t, filepath.Join(first, "index.js"), 1024)
	writeTestFile(t, filepath.Join(second, "index.js"), 2048)

	plan, err := NewPlanner().Build(
		context.Background(),
		[]analyzer.Opportunity{
			testOpportunity(first),
			testOpportunity(second),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if plan.ValidatedCount != 2 {
		t.Fatalf("unexpected multi-target plan: %+v", plan)
	}

	manifest, err := NewManifestBuilder().Build(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.TargetCount() != 2 || manifest.OperationCount() != 4 {
		t.Fatal("unexpected multi-target manifest")
	}

	return manifest
}

func TestExecutorAdversarialMultiTargetPreflightFailure(t *testing.T) {
	manifest := createAdversarialMultiTargetManifest(t)
	targets := manifest.Targets()
	unexpected := filepath.Join(targets[1].Path, "unexpected.js")
	authorization := authorizeTestManifest(t, manifest)

	writeTestFile(t, unexpected, 512)

	executor := NewExecutor()
	started := false
	executor.beforeOperation = func(Operation) {
		started = true
	}

	report, err := executor.Execute(
		context.Background(),
		manifest,
		authorization,
	)
	requireValidationError(t, err, "manifest verification failed")

	if started || report != nil {
		t.Fatal("execution began before all targets passed verification")
	}
	if !authorization.used.Load() {
		t.Fatal("failed verification left authorization reusable")
	}

	for _, target := range targets {
		requireAdversarialContents(t, filepath.Join(target.Path, "index.js"), int(target.LogicalBytes))
	}
	requireAdversarialContents(t, unexpected, 512)
}

func TestExecutorAdversarialCancelBetweenTargets(t *testing.T) {
	manifest := createAdversarialMultiTargetManifest(t)
	targets := manifest.Targets()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	report, err := NewExecutor().ExecuteWithProgress(
		ctx,
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			if progress.Phase == ProgressRunning && progress.CompletedOperations == 2 {
				cancel()
			}
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if report == nil ||
		report.Status != ExecutionCancelled ||
		report.CompletedOperations != 2 ||
		report.FilesMarked != 1 ||
		report.DirectoriesMarked != 1 ||
		report.LogicalBytesMarked != targets[0].LogicalBytes ||
		report.Failure == nil {
		t.Fatalf("incorrect cancellation report: %+v", report)
	}

	if _, err := os.Stat(targets[0].Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("completed first target still exists: %v", err)
	}

	requireAdversarialContents(
		t,
		filepath.Join(targets[1].Path, "index.js"),
		int(targets[1].LogicalBytes),
	)
}
