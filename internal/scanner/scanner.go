package scanner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/blitzbugg/winzclean/internal/windows"
)

const maxRecordedErrors = 100

type scanJob struct {
	path string
	root int
}

type directoryResult struct {
	root    int
	path    string
	bytes   uint64
	files   uint64
	skipped uint64
	dirs    []scanJob
	err     error
}

func Scan(ctx context.Context, path string) (*Result, error) {
	return ScanWithWorkers(
		ctx,
		path,
		min(runtime.NumCPU(), 8),
	)
}

func ScanWithWorkers(
	ctx context.Context,
	path string,
	workers int,
) (*Result, error) {
	start := time.Now()

	if workers < 1 || workers > 128 {
		return nil, fmt.Errorf(
			"workers must be between 1 and 128",
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}

	info, err := os.Lstat(absolutePath)
	if err != nil {
		return nil, fmt.Errorf("access path: %w", err)
	}

	if !info.IsDir() {
		return nil, fmt.Errorf(
			"not a directory: %s",
			absolutePath,
		)
	}

	reparse, err := windows.IsReparsePoint(absolutePath)
	if err != nil {
		return nil, err
	}

	if reparse {
		return nil, fmt.Errorf(
			"cannot scan a reparse point as root",
		)
	}

	result := &Result{
		Path:     absolutePath,
		Complete: true,
		Entries:  make([]Entry, 0),
		Errors:   make([]ScanError, 0),
	}

	children, err := windows.ReadDirectory(absolutePath)
	if err != nil {
		return nil, fmt.Errorf("read root: %w", err)
	}

	pending := make([]scanJob, 0, len(children))

	for _, child := range children {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		if child.ReparsePoint {
			result.Skipped++
			result.Complete = false
			continue
		}

		entry := Entry{
			Name:  child.Name,
			Path:  filepath.Join(absolutePath, child.Name),
			IsDir: child.IsDir,
		}

		index := len(result.Entries)

		if child.IsDir {
			entry.Dirs = 1

			pending = append(pending, scanJob{
				path: entry.Path,
				root: index,
			})
		} else {
			entry.Size = child.Size
			entry.Files = 1
		}

		result.Entries = append(result.Entries, entry)
	}

	workerCtx, cancel := context.WithCancel(ctx)

	jobs := make(chan scanJob)
	results := make(chan directoryResult, workers)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			scanWorker(workerCtx, jobs, results)
		}()
	}

	defer func() {
		cancel()
		close(jobs)
		wg.Wait()
	}()

	active := 0

	for len(pending) > 0 || active > 0 {
		if err := ctx.Err(); err != nil {
			result.Complete = false
			finalizeResult(result, start)
			return result, err
		}

		var send chan<- scanJob
		var next scanJob

		if len(pending) > 0 {
			send = jobs
			next = pending[0]
		}

		select {
		case <-ctx.Done():
			result.Complete = false
			finalizeResult(result, start)
			return result, ctx.Err()

		case send <- next:
			pending[0] = scanJob{}
			pending = pending[1:]
			active++

		case scanned := <-results:
			active--

			entry := &result.Entries[scanned.root]

			entry.Size += scanned.bytes
			entry.Files += scanned.files
			entry.Dirs += uint64(len(scanned.dirs))

			result.Skipped += scanned.skipped

			if scanned.skipped > 0 {
				result.Complete = false
			}

			if scanned.err != nil {
				recordError(
					result,
					scanned.path,
					scanned.err,
				)
			}

			pending = append(
				pending,
				scanned.dirs...,
			)
		}
	}

	finalizeResult(result, start)

	if err := ctx.Err(); err != nil {
		result.Complete = false
		return result, err
	}

	return result, nil
}

func scanWorker(
	ctx context.Context,
	jobs <-chan scanJob,
	results chan<- directoryResult,
) {
	for {
		select {
		case <-ctx.Done():
			return

		case job, ok := <-jobs:
			if !ok {
				return
			}

			result := scanDirectory(ctx, job)

			select {
			case results <- result:
			case <-ctx.Done():
				return
			}
		}
	}
}

func scanDirectory(
	ctx context.Context,
	job scanJob,
) directoryResult {
	result := directoryResult{
		root: job.root,
		path: job.path,
	}

	if err := ctx.Err(); err != nil {
		result.err = err
		return result
	}

	children, err := windows.ReadDirectory(job.path)

	result.err = err

	for _, child := range children {
		if err := ctx.Err(); err != nil {
			result.err = err
			break
		}

		if child.ReparsePoint {
			result.skipped++
			continue
		}

		if child.IsDir {
			result.dirs = append(
				result.dirs,
				scanJob{
					path: filepath.Join(
						job.path,
						child.Name,
					),
					root: job.root,
				},
			)

			continue
		}

		result.bytes += child.Size
		result.files++
	}

	return result
}

func finalizeResult(
	result *Result,
	start time.Time,
) {
	result.TotalBytes = 0
	result.TotalFiles = 0
	result.TotalDirs = 0

	for _, entry := range result.Entries {
		result.TotalBytes += entry.Size
		result.TotalFiles += entry.Files
		result.TotalDirs += entry.Dirs
	}

	sort.Slice(result.Entries, func(i, j int) bool {
		if result.Entries[i].Size ==
			result.Entries[j].Size {
			return result.Entries[i].Name <
				result.Entries[j].Name
		}

		return result.Entries[i].Size >
			result.Entries[j].Size
	})

	result.Duration = time.Since(start)
}

func recordError(
	result *Result,
	path string,
	err error,
) {
	result.Skipped++
	result.Complete = false

	if len(result.Errors) < maxRecordedErrors {
		result.Errors = append(
			result.Errors,
			ScanError{
				Path:    path,
				Message: err.Error(),
			},
		)
	}
}
