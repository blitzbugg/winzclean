package cleaner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blitzbugg/winzclean/internal/windows"
)

func createTestDirectory(t *testing.T) string {
	t.Helper()

	root := filepath.Join(
		canonicalTempDir(t),
		"node_modules",
	)

	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}

	return root
}

func writeTestFile(
	t *testing.T,
	path string,
	size int,
) {
	t.Helper()

	if err := os.WriteFile(
		path,
		make([]byte, size),
		0600,
	); err != nil {
		t.Fatal(err)
	}
}

func TestValidatorRegularDirectory(t *testing.T) {
	root := createTestDirectory(t)

	writeTestFile(
		t,
		filepath.Join(root, "index.js"),
		1024,
	)

	child := filepath.Join(root, "package")

	if err := os.Mkdir(child, 0755); err != nil {
		t.Fatal(err)
	}

	writeTestFile(
		t,
		filepath.Join(child, "index.js"),
		2048,
	)

	validator := NewValidator()

	got, err := validator.Validate(
		context.Background(),
		root,
	)

	if err != nil {
		t.Fatal(err)
	}

	if got.Bytes != 3072 {
		t.Fatalf("unexpected bytes: %d", got.Bytes)
	}

	if got.Files != 2 {
		t.Fatalf("unexpected files: %d", got.Files)
	}

	// Includes the target directory itself.
	if got.Dirs != 2 {
		t.Fatalf("unexpected dirs: %d", got.Dirs)
	}

	if got.Identity.FileIndex == 0 {
		t.Fatal("missing filesystem identity")
	}
}

func TestValidatorMissingDirectory(t *testing.T) {
	path := filepath.Join(
		canonicalTempDir(t),
		"missing",
	)

	_, err := NewValidator().Validate(
		context.Background(),
		path,
	)

	requireValidationError(t, err, "open filesystem object")
}

func TestValidatorRegularFile(t *testing.T) {
	path := filepath.Join(
		canonicalTempDir(t),
		"file.txt",
	)

	writeTestFile(t, path, 1024)

	_, err := NewValidator().Validate(
		context.Background(),
		path,
	)

	requireValidationError(t, err, "non-directory path component")
}

func TestValidatorProtectedPaths(t *testing.T) {
	paths := []string{
		`C:\`,
		`C:\Windows`,
		`D:\Windows\node_modules`,
		`D:\System Volume Information`,
		`D:\Recovery`,
		`D:\$RECYCLE.BIN`,
		`relative\node_modules`,
		`D:\projects\..\Windows`,
		`D:\NUL`,
	}

	validator := NewValidator()

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			_, err := validator.Validate(
				context.Background(),
				path,
			)

			if err == nil {
				t.Fatal("protected path accepted")
			}
		})
	}
}

func TestValidatorCancelledContext(t *testing.T) {
	root := createTestDirectory(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	_, err := NewValidator().Validate(ctx, root)

	if err == nil {
		t.Fatal("cancelled validation succeeded")
	}
}

func TestNativeIdentity(t *testing.T) {
	root := createTestDirectory(t)

	first, err := windows.InspectPath(root)
	if err != nil {
		t.Fatal(err)
	}

	second, err := windows.InspectPath(root)
	if err != nil {
		t.Fatal(err)
	}

	if first.Identity != second.Identity {
		t.Fatal("filesystem identity is unstable")
	}

	if !first.IsDirectory() {
		t.Fatal("incorrect directory attribute")
	}

	if first.IsReparsePoint() {
		t.Fatal("regular directory marked as reparse point")
	}
}

func TestValidatorHardLinks(t *testing.T) {
	root := createTestDirectory(t)

	original := filepath.Join(root, "original.js")
	linked := filepath.Join(root, "linked.js")

	writeTestFile(t, original, 1024)

	if err := os.Link(original, linked); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}

	_, err := NewValidator().Validate(
		context.Background(),
		root,
	)

	requireValidationError(
		t,
		err,
		"multiple hard links detected",
	)
}

func createTestJunction(
	t *testing.T,
	link string,
	target string,
) {
	t.Helper()

	output, err := exec.Command(
		"cmd.exe",
		"/c",
		"mklink",
		"/J",
		link,
		target,
	).CombinedOutput()

	if err != nil {
		t.Skipf(
			"junction creation unavailable: %v: %s",
			err,
			output,
		)
	}

	t.Cleanup(func() {
		// Remove only the junction, never its target.
		if err := os.Remove(link); err != nil {
			t.Errorf("remove test junction: %v", err)
		}
	})
}

func TestValidatorDescendantJunction(t *testing.T) {
	root := createTestDirectory(t)
	external := canonicalTempDir(t)

	sentinel := filepath.Join(external, "keep.txt")
	writeTestFile(t, sentinel, 1024)

	link := filepath.Join(root, "unexpected-link")

	createTestJunction(t, link, external)

	_, err := NewValidator().Validate(
		context.Background(),
		root,
	)

	requireValidationError(
		t,
		err,
		"reparse point detected",
	)

	if _, err := os.Stat(sentinel); err != nil {
		t.Fatal("external sentinel was modified")
	}
}

func TestValidatorTargetJunction(t *testing.T) {
	parent := canonicalTempDir(t)
	external := canonicalTempDir(t)

	link := filepath.Join(parent, "node_modules")

	createTestJunction(t, link, external)

	_, err := NewValidator().Validate(
		context.Background(),
		link,
	)

	requireValidationError(
		t,
		err,
		"reparse point detected",
	)
}

func TestValidatorAncestorJunction(t *testing.T) {
	parent := canonicalTempDir(t)
	external := canonicalTempDir(t)

	child := filepath.Join(external, "node_modules")

	if err := os.Mkdir(child, 0755); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(parent, "redirected")

	createTestJunction(t, link, external)

	_, err := NewValidator().Validate(
		context.Background(),
		filepath.Join(link, "node_modules"),
	)

	requireValidationError(
		t,
		err,
		"reparse point detected",
	)
}

func canonicalTempDir(t *testing.T) string {
	t.Helper()

	path := t.TempDir()

	metadata, err := windows.InspectPath(path)
	if err != nil {
		t.Fatalf(
			"resolve temporary directory: %v",
			err,
		)
	}

	if metadata.IsReparsePoint() {
		t.Fatal("temporary directory is a reparse point")
	}

	if !metadata.IsDirectory() {
		t.Fatal("temporary path is not a directory")
	}

	if metadata.CanonicalPath == "" {
		t.Fatal("missing canonical temporary path")
	}

	return metadata.CanonicalPath
}

func requireValidationError(
	t *testing.T,
	err error,
	expected string,
) {
	t.Helper()

	if err == nil {
		t.Fatalf(
			"expected validation error containing %q",
			expected,
		)
	}

	if !strings.Contains(
		strings.ToLower(err.Error()),
		strings.ToLower(expected),
	) {
		t.Fatalf(
			"unexpected validation error: %v; expected %q",
			err,
			expected,
		)
	}
}

func TestValidatorCanonicalAlias(t *testing.T) {
	raw := t.TempDir()

	metadata, err := windows.InspectPath(raw)
	if err != nil {
		t.Fatal(err)
	}

	if strings.EqualFold(
		filepath.Clean(raw),
		filepath.Clean(metadata.CanonicalPath),
	) {
		t.Skip("temporary path does not contain an alias")
	}

	rawTarget := filepath.Join(raw, "node_modules")

	if err := os.Mkdir(rawTarget, 0755); err != nil {
		t.Fatal(err)
	}

	canonicalTarget := filepath.Join(
		metadata.CanonicalPath,
		"node_modules",
	)

	writeTestFile(
		t,
		filepath.Join(canonicalTarget, "index.js"),
		1024,
	)

	validator := NewValidator()

	_, err = validator.Validate(
		context.Background(),
		rawTarget,
	)

	requireValidationError(
		t,
		err,
		"canonical path mismatch",
	)

	result, err := validator.Validate(
		context.Background(),
		canonicalTarget,
	)

	if err != nil {
		t.Fatalf(
			"canonical target rejected: %v",
			err,
		)
	}

	if result.Bytes != 1024 {
		t.Fatalf(
			"unexpected logical size: %d",
			result.Bytes,
		)
	}
}
