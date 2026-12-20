package cleaner

import "time"

// ProgressPhase represents the current execution phase.
type ProgressPhase string

const (
	ProgressVerifying ProgressPhase = "verifying"
	ProgressRunning   ProgressPhase = "running"
	ProgressCompleted ProgressPhase = "completed"
	ProgressStopped   ProgressPhase = "stopped"
	ProgressCancelled ProgressPhase = "cancelled"
)

// ExecutionProgress is an independent value snapshot
// of the current cleanup execution.
//
// LogicalBytesMarked represents logical file sizes
// associated with accepted deletion requests.
// It does not represent physically reclaimed disk space.
type ExecutionProgress struct {
	Phase ProgressPhase

	CurrentPath string

	TotalOperations     int
	CompletedOperations int

	FilesMarked       uint64
	DirectoriesMarked uint64

	PlannedBytes       uint64
	LogicalBytesMarked uint64

	Elapsed time.Duration

	FailureReason string
}

// ProgressCallback receives a synchronous execution
// progress snapshot.
//
// Callbacks should return promptly. They may request
// cancellation through the execution context.
//
// A callback must not panic or recursively execute
// the same cleanup operation.
type ProgressCallback func(ExecutionProgress)

// Percentage returns operation-based progress
// in the inclusive range 0 to 100.
func (p ExecutionProgress) Percentage() float64 {
	if p.TotalOperations <= 0 ||
		p.CompletedOperations <= 0 {
		return 0
	}

	if p.CompletedOperations >= p.TotalOperations {
		return 100
	}

	return float64(p.CompletedOperations) /
		float64(p.TotalOperations) * 100
}

// BytePercentage returns the percentage of planned
// logical bytes associated with accepted deletion
// requests.
func (p ExecutionProgress) BytePercentage() float64 {
	if p.PlannedBytes == 0 ||
		p.LogicalBytesMarked == 0 {
		return 0
	}

	if p.LogicalBytesMarked >= p.PlannedBytes {
		return 100
	}

	return float64(p.LogicalBytesMarked) /
		float64(p.PlannedBytes) * 100
}

// RemainingOperations returns the number of operations
// not yet marked for deletion.
func (p ExecutionProgress) RemainingOperations() int {
	if p.TotalOperations <= 0 {
		return 0
	}

	if p.CompletedOperations <= 0 {
		return p.TotalOperations
	}

	if p.CompletedOperations >= p.TotalOperations {
		return 0
	}

	return p.TotalOperations - p.CompletedOperations
}

// IsTerminal reports whether execution has reached
// a final progress phase.
func (p ExecutionProgress) IsTerminal() bool {
	switch p.Phase {
	case ProgressCompleted,
		ProgressStopped,
		ProgressCancelled:

		return true

	default:
		return false
	}
}

// publishProgress constructs and publishes an
// independent snapshot without exposing the mutable
// execution report.
func publishProgress(
	callback ProgressCallback,
	phase ProgressPhase,
	currentPath string,
	plannedBytes uint64,
	report *ExecutionReport,
	startedAt time.Time,
	failureReason string,
) {
	if callback == nil {
		return
	}

	callback(ExecutionProgress{
		Phase:       phase,
		CurrentPath: currentPath,

		TotalOperations:     report.PlannedOperations,
		CompletedOperations: report.CompletedOperations,

		FilesMarked:       report.FilesMarked,
		DirectoriesMarked: report.DirectoriesMarked,

		PlannedBytes:       plannedBytes,
		LogicalBytesMarked: report.LogicalBytesMarked,

		Elapsed:       time.Since(startedAt),
		FailureReason: failureReason,
	})
}
