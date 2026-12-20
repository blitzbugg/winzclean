package cleaner

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/blitzbugg/winzclean/internal/windows"
)

type ExecutionStatus string

const (
	ExecutionCompleted ExecutionStatus = "completed"
	ExecutionStopped   ExecutionStatus = "stopped"
	ExecutionCancelled ExecutionStatus = "cancelled"
)

type Authorization struct {
	manifest *Manifest
	used     atomic.Bool
}

func AuthorizeCleanup(
	manifest *Manifest,
	confirmed bool,
) (*Authorization, error) {

	if !confirmed {
		return nil, fmt.Errorf(
			"explicit cleanup confirmation required",
		)
	}

	if manifest == nil ||
		manifest.TargetCount() == 0 {

		return nil, fmt.Errorf(
			"valid cleanup manifest required",
		)
	}

	return &Authorization{
		manifest: manifest,
	}, nil
}

type ExecutionFailure struct {
	Path   string
	Reason string
}

type ExecutionReport struct {
	StartedAt time.Time
	Duration  time.Duration
	Status    ExecutionStatus

	PlannedOperations   int
	CompletedOperations int

	FilesMarked        uint64
	DirectoriesMarked  uint64
	LogicalBytesMarked uint64

	Failure *ExecutionFailure
}

func (r ExecutionReport) AllCompleted() bool {
	return r.Status == ExecutionCompleted &&
		r.PlannedOperations > 0 &&
		r.CompletedOperations == r.PlannedOperations &&
		r.Failure == nil
}

type Executor struct {
	validator *Validator
	dryRunner *DryRunner

	// Internal execution boundary.
	// Nil during normal production execution.
	beforeOperation func(Operation)
}

func NewExecutor() *Executor {
	return &Executor{
		validator: NewValidator(),
		dryRunner: NewDryRunner(),
	}
}

func (e *Executor) Execute(
	ctx context.Context,
	manifest *Manifest,
	authorization *Authorization,
) (*ExecutionReport, error) {

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if manifest == nil ||
		manifest.TargetCount() == 0 {

		return nil, fmt.Errorf(
			"valid cleanup manifest required",
		)
	}

	if authorization == nil ||
		authorization.manifest != manifest {

		return nil, fmt.Errorf(
			"manifest authorization required",
		)
	}

	if !authorization.used.CompareAndSwap(
		false,
		true,
	) {
		return nil, fmt.Errorf(
			"cleanup authorization already used",
		)
	}

	// Independently verify the complete manifest
	// before performing any destructive operation.
	preview, err := e.dryRunner.Run(ctx, manifest)

	if err != nil {
		return nil, err
	}

	if !preview.AllVerified() {
		return nil, fmt.Errorf(
			"execution blocked: manifest verification failed",
		)
	}

	started := time.Now()

	report := &ExecutionReport{
		StartedAt:         started,
		Status:            ExecutionStopped,
		PlannedOperations: manifest.OperationCount(),
	}

	finish := func() *ExecutionReport {
		report.Duration = time.Since(started)
		return report
	}

	for _, target := range manifest.targets {
		// Record the expected directory identities
		// for ancestor verification.
		directories := make(
			map[string]Operation,
		)

		for _, operation := range target.operations {
			if operation.Kind ==
				OperationRemoveDirectory {

				directories[filepath.Clean(operation.Path)] = operation
			}
		}

		for _, operation := range target.operations {
			if err := ctx.Err(); err != nil {
				report.Status = ExecutionCancelled

				report.Failure = &ExecutionFailure{
					Path:   operation.Path,
					Reason: err.Error(),
				}

				return finish(), nil
			}

			if e.beforeOperation != nil {
				e.beforeOperation(operation)
			}

			if err := ctx.Err(); err != nil {
				report.Status = ExecutionCancelled

				report.Failure = &ExecutionFailure{
					Path:   operation.Path,
					Reason: err.Error(),
				}

				return finish(), nil
			}

			marked, err := e.removeOperation(
				ctx,
				operation,
				directories,
			)

			if marked {
				report.CompletedOperations++

				switch operation.Kind {
				case OperationRemoveFile:
					report.FilesMarked++
					report.LogicalBytesMarked +=
						operation.LogicalBytes

				case OperationRemoveDirectory:
					report.DirectoriesMarked++
				}
			}

			if err != nil {
				if ctx.Err() != nil {
					report.Status =
						ExecutionCancelled
				}

				report.Failure = &ExecutionFailure{
					Path:   operation.Path,
					Reason: err.Error(),
				}

				return finish(), nil
			}
		}
	}

	report.Status = ExecutionCompleted

	return finish(), nil
}

func (e *Executor) removeOperation(
	ctx context.Context,
	operation Operation,
	directories map[string]Operation,
) (bool, error) {

	isDir := operation.Kind ==
		OperationRemoveDirectory

	if operation.Kind != OperationRemoveFile &&
		operation.Kind != OperationRemoveDirectory {

		return false, fmt.Errorf(
			"unsupported cleanup operation",
		)
	}

	if err := e.validator.checkProtection(
		operation.Path,
		isDir,
	); err != nil {
		return false, err
	}

	ancestors, err := lockAncestors(
		ctx,
		operation.Path,
		directories,
	)

	if err != nil {
		return false, err
	}

	defer closeHandles(ancestors)

	handle, err := windows.OpenObjectHandle(
		operation.Path,
		true,
	)

	if err != nil {
		return false, err
	}

	defer handle.Close()

	metadata, err := handle.Metadata()
	if err != nil {
		return false, err
	}

	if err := verifyOperation(
		operation,
		metadata,
	); err != nil {
		return false, err
	}

	// Recheck the canonical path against the
	// protection policy immediately before deletion.
	if err := e.validator.checkProtection(
		metadata.CanonicalPath,
		metadata.IsDirectory(),
	); err != nil {
		return false, err
	}

	if err := ctx.Err(); err != nil {
		return false, err
	}

	latest, err := handle.Metadata()
	if err != nil {
		return false, err
	}

	if err := verifyOperation(
		operation,
		latest,
	); err != nil {
		return false, fmt.Errorf(
			"final verification failed: %w",
			err,
		)
	}

	if err := ctx.Err(); err != nil {
		return false, err
	}

	if err := handle.MarkForDeletion(); err != nil {
		return false, err
	}

	// The disposition request has succeeded.
	// Even if closing fails, report that the
	// filesystem may already have been modified.
	if err := handle.Close(); err != nil {
		return true, fmt.Errorf(
			"close deletion handle: %w",
			err,
		)
	}

	return true, nil
}

func verifyOperation(
	expected Operation,
	actual windows.FileMetadata,
) error {

	if actual.IsReparsePoint() {
		return fmt.Errorf(
			"reparse point detected",
		)
	}

	if actual.IsSystem() {
		return fmt.Errorf(
			"system attribute detected",
		)
	}

	if filepath.Clean(expected.Path) !=
		filepath.Clean(actual.CanonicalPath) {

		return fmt.Errorf(
			"canonical path changed",
		)
	}

	if expected.Identity != actual.Identity ||
		actual.Identity.FileIndex == 0 {

		return fmt.Errorf(
			"filesystem identity changed",
		)
	}

	isDir := expected.Kind ==
		OperationRemoveDirectory

	if isDir != actual.IsDirectory() {
		return fmt.Errorf(
			"filesystem object type changed",
		)
	}

	if expected.Attributes != actual.Attributes {
		return fmt.Errorf(
			"filesystem attributes changed",
		)
	}

	if expected.CreationTime != actual.CreationTime {
		return fmt.Errorf(
			"creation timestamp changed",
		)
	}

	if !isDir {
		if actual.LinkCount != 1 ||
			expected.LinkCount != actual.LinkCount {

			return fmt.Errorf(
				"filesystem link count changed",
			)
		}

		if expected.LogicalBytes != actual.Size {
			return fmt.Errorf(
				"file size changed",
			)
		}

		if expected.LastWriteTime !=
			actual.LastWriteTime {

			return fmt.Errorf(
				"last-write timestamp changed",
			)
		}
	}

	return nil
}

func lockAncestors(
	ctx context.Context,
	path string,
	directories map[string]Operation,
) ([]*windows.ObjectHandle, error) {

	path = filepath.Clean(path)

	volume := filepath.VolumeName(path)
	root := volume + `\`

	parent := filepath.Dir(path)

	relative, err := filepath.Rel(root, parent)
	if err != nil {
		return nil, err
	}

	paths := []string{root}

	if relative != "." {
		current := root

		for _, part := range strings.Split(
			relative,
			`\`,
		) {
			if part == "" ||
				part == "." ||
				part == ".." {

				return nil, fmt.Errorf(
					"invalid ancestor component",
				)
			}

			current = filepath.Join(current, part)
			paths = append(paths, current)
		}
	}

	handles := make(
		[]*windows.ObjectHandle,
		0,
		len(paths),
	)

	fail := func(err error) (
		[]*windows.ObjectHandle,
		error,
	) {
		closeHandles(handles)
		return nil, err
	}

	var volumeSerial uint32

	for i, current := range paths {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}

		handle, err := windows.OpenObjectHandle(
			current,
			false,
		)

		if err != nil {
			return fail(err)
		}

		handles = append(handles, handle)

		metadata, err := handle.Metadata()
		if err != nil {
			return fail(err)
		}

		if metadata.IsReparsePoint() ||
			!metadata.IsDirectory() {

			return fail(fmt.Errorf(
				"unsafe ancestor: %q",
				current,
			))
		}

		if filepath.Clean(current) !=
			filepath.Clean(metadata.CanonicalPath) {

			return fail(fmt.Errorf(
				"ancestor canonical path mismatch: %q",
				current,
			))
		}

		if metadata.Identity.FileIndex == 0 {
			return fail(fmt.Errorf(
				"ancestor identity unavailable: %q",
				current,
			))
		}

		if i == 0 {
			volumeSerial =
				metadata.Identity.VolumeSerial
		} else if metadata.Identity.VolumeSerial !=
			volumeSerial {

			return fail(fmt.Errorf(
				"ancestor volume changed: %q",
				current,
			))
		}

		if expected, exists := directories[filepath.Clean(current)]; exists {

			if err := verifyOperation(
				expected,
				metadata,
			); err != nil {

				return fail(fmt.Errorf(
					"ancestor %q: %w",
					current,
					err,
				))
			}
		}
	}

	return handles, nil
}

func closeHandles(
	handles []*windows.ObjectHandle,
) {
	for i := len(handles) - 1; i >= 0; i-- {
		_ = handles[i].Close()
	}
}
