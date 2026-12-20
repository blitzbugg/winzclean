package analyzer

import (
	"path/filepath"
	"strings"
)

func normalizePath(path string) string {
	if path == "" {
		return ""
	}

	path = strings.ReplaceAll(path, "/", "\\")

	return strings.ToLower(
		filepath.Clean(path),
	)
}

func pathEquals(a, b string) bool {
	if a == "" || b == "" {
		return false
	}

	return normalizePath(a) == normalizePath(b)
}

func pathWithin(path, parent string) bool {
	if path == "" || parent == "" {
		return false
	}

	path = normalizePath(path)
	parent = normalizePath(parent)

	if path == parent {
		return true
	}

	parent = strings.TrimRight(parent, "\\")

	return strings.HasPrefix(
		path,
		parent+"\\",
	)
}

func pathBase(path string) string {
	return filepath.Base(
		normalizePath(path),
	)
}

func isDriveRootEntry(
	path string,
	name string,
) bool {

	path = normalizePath(path)

	volume := filepath.VolumeName(path)

	if len(volume) != 2 || volume[1] != ':' {
		return false
	}

	expected := filepath.Join(
		volume+"\\",
		name,
	)

	return pathEquals(path, expected)
}
