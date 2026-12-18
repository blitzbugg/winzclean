package scanner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestScan(t *testing.T) {
	root := t.TempDir()

	subdir := filepath.Join(root, "subdir")

	if err := os.Mkdir(subdir, 0755); err != nil {
		t.Fatal(err)
	}

	files := map[string]int{
		filepath.Join(root, "file1.txt"):   1024,
		filepath.Join(subdir, "file2.txt"): 2048,
		filepath.Join(subdir, "file3.txt"): 4096,
	}

	for path, size := range files {
		if err := os.WriteFile(
			path,
			make([]byte, size),
			0644,
		); err != nil {
			t.Fatal(err)
		}
	}

	result, err := Scan(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}

	if result.TotalBytes != 7168 {
		t.Errorf("expected 7168 bytes, got %d", result.TotalBytes)
	}

	if result.TotalFiles != 3 {
		t.Errorf("expected 3 files, got %d", result.TotalFiles)
	}

	if result.TotalDirs != 1 {
		t.Errorf("expected 1 directory, got %d", result.TotalDirs)
	}

	if len(result.Entries) != 2 {
		t.Errorf("expected 2 entries, got %d", len(result.Entries))
	}

	if !result.Complete {
		t.Error("expected a complete scan")
	}

	if len(result.Entries) == 2 &&
		result.Entries[0].Name != "subdir" {
		t.Error("entries are not sorted by size")
	}
}

func TestEmptyDirectory(t *testing.T) {
	result, err := Scan(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if result.TotalBytes != 0 {
		t.Errorf("expected 0 bytes, got %d", result.TotalBytes)
	}

	if len(result.Entries) != 0 {
		t.Error("expected no entries")
	}
}

func TestInvalidPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent")

	_, err := Scan(context.Background(), path)

	if err == nil {
		t.Error("expected an error for nonexistent path")
	}
}

func TestCancelledScan(t *testing.T) {
	root := t.TempDir()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Scan(ctx, root)

	if err == nil {
		t.Error("expected cancellation error")
	}
}

func TestConcurrentConsistency(t *testing.T) {
	root := t.TempDir()

	for i := 0; i < 20; i++ {
		dir := filepath.Join(
			root,
			fmt.Sprintf("dir-%d", i),
		)

		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}

		for j := 0; j < 10; j++ {
			path := filepath.Join(
				dir,
				fmt.Sprintf("file-%d.txt", j),
			)

			if err := os.WriteFile(
				path,
				make([]byte, 1024),
				0644,
			); err != nil {
				t.Fatal(err)
			}
		}
	}

	for _, workers := range []int{1, 2, 4, 8, 16, 32} {
		t.Run(fmt.Sprintf("workers-%d", workers),
			func(t *testing.T) {
				result, err := ScanWithWorkers(
					context.Background(),
					root,
					workers,
				)

				if err != nil {
					t.Fatal(err)
				}

				if result.TotalBytes != 204800 {
					t.Errorf(
						"incorrect size: %d",
						result.TotalBytes,
					)
				}

				if result.TotalFiles != 200 {
					t.Errorf(
						"incorrect file count: %d",
						result.TotalFiles,
					)
				}

				if result.TotalDirs != 20 {
					t.Errorf(
						"incorrect directory count: %d",
						result.TotalDirs,
					)
				}

				if !result.Complete {
					t.Error("incomplete scan")
				}
			},
		)
	}
}
