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
	snapshot *Manifest
	used     *atomic.Bool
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
		manifest.TargetCount() == 0 ||
		manifest.OperationCount() == 0 {

		return nil, fmt.Errorf(
			"valid cleanup manifest required",
		)
	}

	snapshot := &Manifest{
		createdAt: manifest.createdAt,
		targets:   manifest.Targets(),
	}

	return &Authorization{
		manifest: manifest,
		snapshot: snapshot,
		used:     new(atomic.Bool),
	}, nil
}

// consume validates and consumes an authorization.
//
// The original manifest must match the authorized
// snapshot. Successful execution uses the independent
// snapshot rather than caller-owned manifest state.
func (a *Authorization) consume(
	manifest *Manifest,
) (*Manifest, error) {

	if a == nil ||
		a.used == nil ||
		a.snapshot == nil ||
		manifest == nil ||
		a.manifest != manifest {

		return nil, fmt.Errorf(
			"manifest authorization required",
		)
	}

	if !a.used.CompareAndSwap(false, true) {
		return nil, fmt.Errorf(
			"authorization already used",
		)
	}

	// Once consumption succeeds, the authorization
	// remains used even if subsequent checks fail.
	snapshot := a.snapshot

	if !snapshot.createdAt.Equal(
		manifest.createdAt,
	) ||
		len(snapshot.targets) != len(manifest.targets) {

		return nil, fmt.Errorf(
			"authorized manifest changed",
		)
	}

	for i, expected := range snapshot.targets {
		if err := compareTargets(
			expected,
			manifest.targets[i],
		); err != nil {

			return nil, fmt.Errorf(
				"authorized manifest changed: %w",
				err,
			)
		}
	}

	return snapshot, nil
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

// Execute performs an authorized cleanup without
// publishing progress callbacks.
//
// This preserves the original executor API.
func (e *Executor) Execute(
	ctx context.Context,
	manifest *Manifest,
	authorization *Authorization,
) (*ExecutionReport, error) {

	return e.ExecuteWithProgress(
		ctx,
		manifest,
		authorization,
		nil,
	)
}

// ExecuteWithProgress performs an authorized cleanup
// and publishes synchronous progress snapshots.
//
// Filesystem operations remain sequential. Cancellation
// is cooperative and cannot undo completed operations.
func (e *Executor) ExecuteWithProgress(
	ctx context.Context,
	manifest *Manifest,
	authorization *Authorization,
	callback ProgressCallback,
) (*ExecutionReport, error) {

	// Preserve the original pre-execution checks.
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if manifest == nil || manifest.TargetCount() == 0 {
		return nil, fmt.Errorf(
			"valid cleanup manifest required",
		)
	}

	executionManifest, err := authorization.consume(manifest)
	if err != nil {
		return nil, err
	}

	// All subsequent verification and execution operate
	// on the independently authorized snapshot.
	manifest = executionManifest

	startedAt := time.Now()

	var plannedBytes uint64

	for _, target := range manifest.targets {
		plannedBytes += target.LogicalBytes
	}

	report := &ExecutionReport{
		StartedAt:         startedAt,
		PlannedOperations: manifest.OperationCount(),
	}

	// Publish snapshots using the current report.
	emit := func(
		phase ProgressPhase,
		path string,
		reason string,
	) {
		publishProgress(
			callback,
			phase,
			path,
			plannedBytes,
			report,
			startedAt,
			reason,
		)
	}

	// Finalize execution and publish exactly one
	// terminal progress snapshot.
	finish := func() *ExecutionReport {
		report.Duration = time.Since(startedAt)

		var phase ProgressPhase
		var path string
		var reason string

		switch report.Status {
		case ExecutionCompleted:
			phase = ProgressCompleted

		case ExecutionCancelled:
			phase = ProgressCancelled

		default:
			phase = ProgressStopped
		}

		if report.Failure != nil {
			path = report.Failure.Path
			reason = report.Failure.Reason
		}

		emit(phase, path, reason)

		return report
	}

	stop := func(
		status ExecutionStatus,
		path string,
		err error,
	) *ExecutionReport {

		report.Status = status

		report.Failure = &ExecutionFailure{
			Path:   path,
			Reason: err.Error(),
		}

		return finish()
	}

	// Verification must finish before any destructive
	// filesystem operation can begin.
	emit(ProgressVerifying, "", "")

	if err := ctx.Err(); err != nil {
		stop(ExecutionCancelled, "", err)
		return nil, err
	}

	verification, err := e.dryRunner.Run(
		ctx,
		manifest,
	)

	if err != nil {
		status := ExecutionStopped

		if ctx.Err() != nil {
			status = ExecutionCancelled
		}

		stop(status, "", err)

		return nil, err
	}

	if err := ctx.Err(); err != nil {
		stop(ExecutionCancelled, "", err)
		return nil, err
	}

	if !verification.AllVerified() {
		err := fmt.Errorf(
			"execution blocked: manifest verification failed",
		)

		stop(ExecutionStopped, "", err)

		return nil, err
	}

	// Initial running snapshot.
	emit(ProgressRunning, "", "")

	for _, target := range manifest.targets {

		// Directory identities used during ancestor
		// verification.
		directories := make(map[string]Operation)

		for _, operation := range target.operations {
			if operation.Kind ==
				OperationRemoveDirectory {

				directories[filepath.Clean(operation.Path)] = operation
			}
		}

		for _, operation := range target.operations {

			// Never start another operation after
			// cancellation has been observed.
			if err := ctx.Err(); err != nil {
				return stop(
					ExecutionCancelled,
					operation.Path,
					err,
				), nil
			}

			// Existing deterministic test boundary.
			if e.beforeOperation != nil {
				e.beforeOperation(operation)
			}

			if err := ctx.Err(); err != nil {
				return stop(
					ExecutionCancelled,
					operation.Path,
					err,
				), nil
			}

			// Publish the operation about to begin.
			emit(
				ProgressRunning,
				operation.Path,
				"",
			)

			// A progress callback may have requested
			// cancellation.
			if err := ctx.Err(); err != nil {
				return stop(
					ExecutionCancelled,
					operation.Path,
					err,
				), nil
			}

			// Existing native deletion implementation.
			marked, err := e.removeOperation(
				ctx,
				operation,
				directories,
			)

			// A deletion request may have been accepted
			// even if a subsequent handle close fails.
			// Preserve that fact in the report.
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
				status := ExecutionStopped

				if ctx.Err() != nil {
					status = ExecutionCancelled
				}

				return stop(
					status,
					operation.Path,
					err,
				), nil
			}

			// Defensive check: a successful operation
			// must report an accepted deletion request.
			if !marked {
				return stop(
					ExecutionStopped,
					operation.Path,
					fmt.Errorf(
						"deletion operation was not marked",
					),
				), nil
			}

			// Publish updated counters after the
			// operation has returned.
			emit(
				ProgressRunning,
				operation.Path,
				"",
			)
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
		operation.Identity.VolumeSerial,
	)

	if err != nil {
		return false, err
	}

	defer closeHandles(ancestors)

	if err := ctx.Err(); err != nil {
		return false, err
	}

	if len(ancestors) == 0 {
		return false, fmt.Errorf(
			"missing parent directory handle",
		)
	}

	parent := ancestors[len(ancestors)-1]

	// Open the actual deletion target relative to its
	// immediate parent directory, never by absolute path.
	handle, err := parent.OpenChild(
		filepath.Base(operation.Path),
		isDir,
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
	expectedVolumeSerial uint32,
) ([]*windows.ObjectHandle, error) {

	// Reject non-canonical and non-local operation paths rather
	// than silently normalizing them before traversal.
	volume := filepath.VolumeName(path)
	if len(volume) != 2 ||
		volume[1] != ':' ||
		!filepath.IsAbs(path) ||
		filepath.Clean(path) != path ||
		len(path) <= 3 ||
		path[2] != '\\' {
		return nil, fmt.Errorf(
			"invalid cleanup operation path: %q",
			path,
		)
	}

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

	for i, current := range paths {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}

		var handle *windows.ObjectHandle

		if i == 0 {
			handle, err = windows.OpenCleanupRoot(current)
		} else {
			handle, err = handles[i-1].OpenChild(
				filepath.Base(current),
				true,
				false,
			)
		}

		if err != nil {
			return fail(fmt.Errorf(
				"unsafe ancestor %q: %w",
				current,
				err,
			))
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

		if expectedVolumeSerial != 0 &&
			metadata.Identity.VolumeSerial != expectedVolumeSerial {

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
