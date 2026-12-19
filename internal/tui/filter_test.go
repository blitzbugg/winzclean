package tui

import (
	"reflect"
	"testing"

	"github.com/blitzbugg/winzclean/internal/scanner"
)

func sampleEntries() []scanner.Entry {
	return []scanner.Entry{
		{
			Name:  "SteamLibrary",
			Size:  9000,
			IsDir: true,
			Files: 100,
			Dirs:  10,
		},
		{
			Name:  "Windows",
			Size:  5000,
			IsDir: true,
			Files: 200,
			Dirs:  20,
		},
		{
			Name:  "notes.txt",
			Size:  1000,
			Files: 1,
		},
		{
			Name:  "steam.log",
			Size:  500,
			Files: 1,
		},
	}
}

func entryNames(entries []scanner.Entry) []string {
	names := make([]string, 0, len(entries))

	for _, entry := range entries {
		names = append(names, entry.Name)
	}

	return names
}

func TestFilterEntries(t *testing.T) {
	tests := []struct {
		name      string
		query     string
		mode      sortMode
		ascending bool
		filter    entryFilter
		want      []string
	}{
		{
			name:   "default ordering",
			mode:   sortBySize,
			filter: filterAll,
			want: []string{
				"SteamLibrary",
				"Windows",
				"notes.txt",
				"steam.log",
			},
		},
		{
			name:   "case insensitive search",
			query:  "STEAM",
			mode:   sortBySize,
			filter: filterAll,
			want: []string{
				"SteamLibrary",
				"steam.log",
			},
		},
		{
			name:      "ascending size",
			mode:      sortBySize,
			ascending: true,
			filter:    filterAll,
			want: []string{
				"steam.log",
				"notes.txt",
				"Windows",
				"SteamLibrary",
			},
		},
		{
			name:      "ascending name",
			mode:      sortByName,
			ascending: true,
			filter:    filterAll,
			want: []string{
				"notes.txt",
				"steam.log",
				"SteamLibrary",
				"Windows",
			},
		},
		{
			name:   "directories only",
			mode:   sortBySize,
			filter: filterDirectories,
			want: []string{
				"SteamLibrary",
				"Windows",
			},
		},
		{
			name:   "files only",
			mode:   sortBySize,
			filter: filterFiles,
			want: []string{
				"notes.txt",
				"steam.log",
			},
		},
		{
			name:   "combined search and filter",
			query:  "steam",
			mode:   sortBySize,
			filter: filterFiles,
			want: []string{
				"steam.log",
			},
		},
		{
			name:   "file count descending",
			mode:   sortByFiles,
			filter: filterDirectories,
			want: []string{
				"Windows",
				"SteamLibrary",
			},
		},
		{
			name:   "directory count descending",
			mode:   sortByDirs,
			filter: filterDirectories,
			want: []string{
				"Windows",
				"SteamLibrary",
			},
		},
		{
			name:   "no matches",
			query:  "nonexistent",
			mode:   sortBySize,
			filter: filterAll,
			want:   []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := filterEntries(
				sampleEntries(),
				tt.query,
				tt.mode,
				tt.ascending,
				tt.filter,
			)

			if !reflect.DeepEqual(
				entryNames(got),
				tt.want,
			) {
				t.Errorf(
					"got %v, want %v",
					entryNames(got),
					tt.want,
				)
			}
		})
	}
}

func TestFilterPreservesOriginalEntries(t *testing.T) {
	entries := sampleEntries()

	original := append(
		[]scanner.Entry(nil),
		entries...,
	)

	filterEntries(
		entries,
		"",
		sortByName,
		true,
		filterAll,
	)

	if !reflect.DeepEqual(entries, original) {
		t.Fatal("filtering mutated original entries")
	}
}

func TestFilterEmptyEntries(t *testing.T) {
	result := filterEntries(
		nil,
		"test",
		sortBySize,
		false,
		filterAll,
	)

	if len(result) != 0 {
		t.Fatal("expected empty results")
	}
}
