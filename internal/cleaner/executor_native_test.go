package cleaner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/blitzbugg/winzclean/internal/windows"
)

// Open a fixture's directory using the actual
// executor ancestor-traversal implementation.
func lockTestRelativeParent(
	t *testing.T,
	root string,
) []*windows.ObjectHandle {
	t.Helper()

	metadata, err := windows.InspectPath(root)
	if err != nil {
		t.Fatal(err)
	}

	handles, err := lockAncestors(
		context.Background(),
		filepath.Join(root, "index.js"),
		nil,
		metadata.Identity.VolumeSerial,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(handles) == 0 {
		t.Fatal("missing relative ancestor handles")
	}

	return handles
}

func TestExecutorNativeRelativeOpen(t *testing.T) {
	root, _ := createTestManifest(t)

	handles := lockTestRelativeParent(t, root)

	defer closeHandles(handles)

	parent := handles[len(handles)-1]

	child, err := parent.OpenChild(
		"index.js",
		false,
		false,
	)

	if err != nil {
		t.Fatal(err)
	}

	defer child.Close()

	metadata, err := child.Metadata()
	if err != nil {
		t.Fatal(err)
	}

	expected, err := windows.InspectPath(
		filepath.Join(root, "index.js"),
	)

	if err != nil {
		t.Fatal(err)
	}

	if metadata.Identity != expected.Identity ||
		metadata.CanonicalPath != expected.CanonicalPath {

		t.Fatal("relative open returned a different object")
	}

	if metadata.IsDirectory() ||
		metadata.IsReparsePoint() {

		t.Fatal("unexpected relative object type")
	}
}

func TestExecutorNativeRelativeInvalidComponents(
	t *testing.T,
) {
	root, _ := createTestManifest(t)

	handles := lockTestRelativeParent(t, root)

	defer closeHandles(handles)

	parent := handles[len(handles)-1]

	names := []string{
		"",
		".",
		"..",
		`..\outside.txt`,
		`nested\index.js`,
		`nested/index.js`,
		`\Windows`,
		`C:\Windows`,
		`C:relative`,
		`index.js:stream`,
		"index.js.",
		"index.js ",
		"NUL",
		"CON",
		"bad\x00name",
		"bad\nname",
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			child, err := parent.OpenChild(
				name,
				false,
				false,
			)

			if err == nil {
				_ = child.Close()

				t.Fatalf(
					"unsafe relative component accepted: %q",
					name,
				)
			}
		})
	}
}

func TestExecutorNativeRelativeWrongObjectType(
	t *testing.T,
) {
	root, _ := createTestManifest(t)

	if err := os.Mkdir(
		filepath.Join(root, "directory"),
		0755,
	); err != nil {
		t.Fatal(err)
	}

	handles := lockTestRelativeParent(t, root)

	defer closeHandles(handles)

	parent := handles[len(handles)-1]

	tests := []struct {
		name      string
		directory bool
	}{
		{"index.js", true},
		{"directory", false},
	}

	for _, tt := range tests {
		child, err := parent.OpenChild(
			tt.name,
			tt.directory,
			false,
		)

		if err == nil {
			_ = child.Close()

			t.Fatalf(
				"incorrect object type accepted: %q",
				tt.name,
			)
		}
	}
}

func TestExecutorNativeRelativeMissingObject(
	t *testing.T,
) {
	root, _ := createTestManifest(t)

	handles := lockTestRelativeParent(t, root)

	defer closeHandles(handles)

	parent := handles[len(handles)-1]

	child, err := parent.OpenChild(
		"missing.js",
		false,
		true,
	)

	if err == nil {
		_ = child.Close()
		t.Fatal("missing relative object was opened")
	}

	if _, err := os.Stat(
		filepath.Join(root, "missing.js"),
	); !os.IsNotExist(err) {

		t.Fatal("relative open created an object")
	}
}

func TestExecutorNativeRelativeClosedParent(
	t *testing.T,
) {
	root, _ := createTestManifest(t)

	handles := lockTestRelativeParent(t, root)

	defer closeHandles(handles)

	parent := handles[len(handles)-1]

	if err := parent.Close(); err != nil {
		t.Fatal(err)
	}

	child, err := parent.OpenChild(
		"index.js",
		false,
		false,
	)

	if err == nil {
		_ = child.Close()
		t.Fatal("closed parent handle was accepted")
	}
}

func TestExecutorNativeRelativeJunctionRejected(
	t *testing.T,
) {
	root, _ := createTestManifest(t)

	external := canonicalTempDir(t)

	sentinel := filepath.Join(
		external,
		"keep.txt",
	)

	writeTestFile(t, sentinel, 512)

	createTestJunction(
		t,
		filepath.Join(root, "redirected"),
		external,
	)

	handles := lockTestRelativeParent(t, root)

	defer closeHandles(handles)

	parent := handles[len(handles)-1]

	child, err := parent.OpenChild(
		"redirected",
		true,
		false,
	)

	if err == nil {
		_ = child.Close()
		t.Fatal("relative junction was accepted")
	}

	data, err := os.ReadFile(sentinel)

	if err != nil || len(data) != 512 {
		t.Fatal("external sentinel was modified")
	}
}

func TestExecutorNativeRelativeAncestorHeld(
	t *testing.T,
) {
	root, _ := createTestManifest(t)

	handles := lockTestRelativeParent(t, root)

	defer closeHandles(handles)

	renamed := root + "-renamed"

	if err := os.Rename(root, renamed); err == nil {
		closeHandles(handles)

		_ = os.Rename(renamed, root)

		t.Fatal(
			"ancestor rename succeeded during traversal",
		)
	}

	parent := handles[len(handles)-1]

	child, err := parent.OpenChild(
		"index.js",
		false,
		false,
	)

	if err != nil {
		t.Fatal(err)
	}

	defer child.Close()

	metadata, err := child.Metadata()

	if err != nil {
		t.Fatal(err)
	}

	if metadata.CanonicalPath !=
		filepath.Join(root, "index.js") {

		t.Fatal("relative traversal resolved another path")
	}
}

func TestExecutorNativeRelativeVolumeMismatch(
	t *testing.T,
) {
	root, _ := createTestManifest(t)

	metadata, err := windows.InspectPath(root)
	if err != nil {
		t.Fatal(err)
	}

	handles, err := lockAncestors(
		context.Background(),
		filepath.Join(root, "index.js"),
		nil,
		metadata.Identity.VolumeSerial^1,
	)

	if err == nil {
		closeHandles(handles)
		t.Fatal("incorrect volume identity accepted")
	}

	if !strings.Contains(
		err.Error(),
		"ancestor volume changed",
	) {
		t.Fatal(err)
	}
}

func TestExecutorNativeRelativeCancelledTraversal(
	t *testing.T,
) {
	root, _ := createTestManifest(t)

	metadata, err := windows.InspectPath(root)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	handles, err := lockAncestors(
		ctx,
		filepath.Join(root, "index.js"),
		nil,
		metadata.Identity.VolumeSerial,
	)

	if err == nil {
		closeHandles(handles)
		t.Fatal("cancelled traversal succeeded")
	}

	requireValidationError(
		t,
		err,
		"context canceled",
	)
}

func TestExecutorNativeCopiedAuthorization(
	t *testing.T,
) {
	root, manifest := createTestManifest(t)

	authorization := authorizeTestManifest(
		t,
		manifest,
	)

	// Deliberately copy the authorization before
	// its atomic consumption flag is set.
	copied := *authorization

	if authorization.used != copied.used {
		t.Fatal("authorization copies do not share state")
	}

	report, err := NewExecutor().Execute(
		context.Background(),
		manifest,
		authorization,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !report.AllCompleted() {
		t.Fatalf(
			"unexpected execution report: %+v",
			report,
		)
	}

	_, err = NewExecutor().Execute(
		context.Background(),
		manifest,
		&copied,
	)

	requireValidationError(
		t,
		err,
		"authorization already used",
	)

	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("authorized test cleanup did not complete")
	}
}

func TestExecutorNativeCopiedAuthorizationConcurrent(
	t *testing.T,
) {
	root, manifest := createTestManifest(t)

	authorization := authorizeTestManifest(
		t,
		manifest,
	)

	copied := *authorization

	start := make(chan struct{})
	results := make(chan error, 2)

	var wg sync.WaitGroup

	for _, candidate := range []*Authorization{
		authorization,
		&copied,
	} {
		wg.Add(1)

		go func(a *Authorization) {
			defer wg.Done()

			<-start

			_, err := a.consume(manifest)

			results <- err
		}(candidate)
	}

	close(start)

	wg.Wait()
	close(results)

	accepted := 0
	rejected := 0

	for err := range results {
		if err == nil {
			accepted++
			continue
		}

		if !strings.Contains(
			err.Error(),
			"authorization already used",
		) {
			t.Fatal(err)
		}

		rejected++
	}

	if accepted != 1 || rejected != 1 {
		t.Fatalf(
			"accepted=%d rejected=%d",
			accepted,
			rejected,
		)
	}

	// Consuming an authorization alone must not
	// perform any filesystem operation.
	if _, err := os.Stat(
		filepath.Join(root, "index.js"),
	); err != nil {

		t.Fatal("authorization consumption modified files")
	}
}

func TestExecutorNativeZeroAuthorization(
	t *testing.T,
) {
	root, manifest := createTestManifest(t)

	var authorization Authorization

	_, err := NewExecutor().Execute(
		context.Background(),
		manifest,
		&authorization,
	)

	requireValidationError(
		t,
		err,
		"manifest authorization required",
	)

	if _, err := os.Stat(root); err != nil {
		t.Fatal("zero authorization modified filesystem")
	}
}

func TestExecutorNativeModifiedAuthorizationManifest(
	t *testing.T,
) {
	root, manifest := createTestManifest(t)

	authorization := authorizeTestManifest(
		t,
		manifest,
	)

	// Simulate an accidental in-package mutation
	// after explicit authorization was issued.
	manifest.targets[0].
		operations[0].
		LogicalBytes++

	_, err := NewExecutor().Execute(
		context.Background(),
		manifest,
		authorization,
	)

	requireValidationError(
		t,
		err,
		"authorized manifest changed",
	)

	if !authorization.used.Load() {
		t.Fatal("failed accepted authorization was reusable")
	}

	data, err := os.ReadFile(
		filepath.Join(root, "index.js"),
	)

	if err != nil || len(data) != 1024 {
		t.Fatal("modified manifest affected filesystem")
	}
}

func TestExecutorNativeAuthorizationSnapshotIsolation(
	t *testing.T,
) {
	_, manifest := createTestManifest(t)

	authorization := authorizeTestManifest(
		t,
		manifest,
	)

	snapshot, err := authorization.consume(manifest)

	if err != nil {
		t.Fatal(err)
	}

	expected := snapshot.targets[0].
		operations[0].
		Identity

	// Mutating the original must not change the
	// authorized execution snapshot.
	manifest.targets[0].
		operations[0].
		Identity.FileIndex = 0

	if snapshot.targets[0].
		operations[0].
		Identity != expected {

		t.Fatal("authorization snapshot shares operations")
	}
}

func TestExecutorNativeAuthorizationCallbackIsolation(
	t *testing.T,
) {
	root, manifest := createTestManifest(t)

	authorization := authorizeTestManifest(
		t,
		manifest,
	)

	report, err := NewExecutor().ExecuteWithProgress(
		context.Background(),
		manifest,
		authorization,

		func(progress ExecutionProgress) {
			if progress.Phase == ProgressVerifying {
				// Simulate accidental modification of
				// the original manifest by internal code.
				manifest.targets[0].
					operations[0].
					Identity.FileIndex = 0
			}
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if !report.AllCompleted() {
		t.Fatalf(
			"execution snapshot was affected: %+v",
			report,
		)
	}

	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("authorized test operation did not complete")
	}
}
