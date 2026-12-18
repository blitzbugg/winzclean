package scanner

import "time"

type Entry struct {
	Name  string
	Path  string
	Size  uint64
	IsDir bool
	Files uint64
	Dirs  uint64
}

type ScanError struct {
	Path    string
	Message string
}

type Result struct {
	Path       string
	TotalBytes uint64
	TotalFiles uint64
	TotalDirs  uint64
	Skipped    uint64
	Entries    []Entry
	Errors     []ScanError
	Duration   time.Duration
	Complete   bool
}
