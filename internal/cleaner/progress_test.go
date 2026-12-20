package cleaner

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProgressPercentage(t *testing.T) {
	tests := []struct {
		name      string
		total     int
		completed int
		expected  float64
	}{
		{"empty", 0, 0, 0},
		{"initial", 10, 0, 0},
		{"quarter", 100, 25, 25},
		{"half", 10, 5, 50},
		{"complete", 10, 10, 100},
		{"overflow", 10, 15, 100},
		{"negative completed", 10, -1, 0},
		{"negative total", -1, 1, 0},
		{"fractional", 3, 1, 100.0 / 3.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			progress := ExecutionProgress{
				TotalOperations:     tt.total,
				CompletedOperations: tt.completed,
			}

			actual := progress.Percentage()

			if math.Abs(actual-tt.expected) > 0.000001 {
				t.Fatalf(
					"expected %f, got %f",
					tt.expected,
					actual,
				)
			}
		})
	}
}

func TestProgressBytePercentage(t *testing.T) {
	tests := []struct {
		name     string
		planned  uint64
		marked   uint64
		expected float64
	}{
		{"empty", 0, 0, 0},
		{"initial", 1024, 0, 0},
		{"half", 2048, 1024, 50},
		{"complete", 1024, 1024, 100},
		{"overflow", 1024, 2048, 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			progress := ExecutionProgress{
				PlannedBytes:       tt.planned,
				LogicalBytesMarked: tt.marked,
			}

			if actual := progress.BytePercentage(); actual != tt.expected {
				t.Fatalf(
					"expected %f, got %f",
					tt.expected,
					actual,
				)
			}
		})
	}
}

func TestProgressRemainingOperations(t *testing.T) {
	tests := []struct {
		total     int
		completed int
		expected  int
	}{
		{10, 0, 10},
		{10, 3, 7},
		{10, 10, 0},
		{10, 15, 0},
		{0, 0, 0},
		{10, -1, 10},
		{-1, 0, 0},
	}

	for _, tt := range tests {
		progress := ExecutionProgress{
			TotalOperations:     tt.total,
			CompletedOperations: tt.completed,
		}

		if actual := progress.RemainingOperations(); actual != tt.expected {
			t.Fatalf(
				"total=%d completed=%d expected=%d got=%d",
				tt.total,
				tt.completed,
				tt.expected,
				actual,
			)
		}
	}
}

func TestProgressTerminalPhases(t *testing.T) {
	tests := []struct {
		phase    ProgressPhase
		terminal bool
	}{
		{ProgressVerifying, false},
		{ProgressRunning, false},
		{ProgressCompleted, true},
		{ProgressStopped, true},
		{ProgressCancelled, true},
		{"unknown", false},
	}

	for _, tt := range tests {
		progress := ExecutionProgress{
			Phase: tt.phase,
		}

		if progress.IsTerminal() != tt.terminal {
			t.Fatalf(
				"unexpected terminal status for %q",
				tt.phase,
			)
		}
	}
}

// createProgressManifest creates a temporary manifest
// with two files and one directory.
//
// Total logical size: 3072 bytes.
// Total operations: 3.
func createProgressManifest(
	t *testing.T,
) (string, *Manifest) {

	t.Helper()

	root := createTestDirectory(t)

	writeTestFile(
		t,
		filepath.Join(root, "a.js"),
		1024,
	)

	writeTestFile(
		t,
		filepath.Join(root, "b.js"),
		2048,
	)

	manifest, err := NewManifestBuilder().Build(
		context.Background(),
		buildTestPlan(t, root),
	)

	if err != nil {
		t.Fatal(err)
	}

	if manifest.OperationCount() != 3 {
		t.Fatalf(
			"unexpected operation count: %d",
			manifest.OperationCount(),
		)
	}

	return root, manifest
}

func requireTerminalProgress(
	t *testing.T,
	events []ExecutionProgress,
	expected ProgressPhase,
) ExecutionProgress {

	t.Helper()

	if len(events) == 0 {
		t.Fatal("no progress events received")
	}

	terminalCount := 0

	for _, event := range events {
		if event.IsTerminal() {
			terminalCount++
		}
	}

	if terminalCount != 1 {
		t.Fatalf(
			"expected one terminal event, got %d",
			terminalCount,
		)
	}

	last := events[len(events)-1]

	if last.Phase != expected {
		t.Fatalf(
			"expected terminal phase %q, got %q",
			expected,
			last.Phase,
		)
	}

	return last
}

func TestProgressSuccessfulExecution(t *testing.T) {
	root, manifest := createProgressManifest(t)

	var events []ExecutionProgress

	report, err := NewExecutor().ExecuteWithProgress(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			events = append(events, progress)
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if !report.AllCompleted() {
		t.Fatalf(
			"execution incomplete: %+v",
			report,
		)
	}

	if events[0].Phase != ProgressVerifying {
		t.Fatal("first event must be verifying")
	}

	if events[0].CompletedOperations != 0 {
		t.Fatal("verification reported completed operations")
	}

	last := requireTerminalProgress(
		t,
		events,
		ProgressCompleted,
	)

	if last.TotalOperations != 3 ||
		last.CompletedOperations != 3 ||
		last.FilesMarked != 2 ||
		last.DirectoriesMarked != 1 ||
		last.PlannedBytes != 3072 ||
		last.LogicalBytesMarked != 3072 ||
		last.Percentage() != 100 ||
		last.BytePercentage() != 100 ||
		last.RemainingOperations() != 0 ||
		last.FailureReason != "" {

		t.Fatalf(
			"unexpected final progress: %+v",
			last,
		)
	}

	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("cleanup target still exists")
	}
}

func TestProgressMonotonicCounters(t *testing.T) {
	_, manifest := createProgressManifest(t)

	var events []ExecutionProgress

	_, err := NewExecutor().ExecuteWithProgress(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			events = append(events, progress)
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	requireTerminalProgress(
		t,
		events,
		ProgressCompleted,
	)

	var previous ExecutionProgress

	for _, event := range events {
		if event.CompletedOperations <
			previous.CompletedOperations {

			t.Fatal("operation count decreased")
		}

		if event.LogicalBytesMarked <
			previous.LogicalBytesMarked {

			t.Fatal("logical byte count decreased")
		}

		if event.FilesMarked < previous.FilesMarked ||
			event.DirectoriesMarked < previous.DirectoriesMarked {

			t.Fatal("object counters decreased")
		}

		if event.Elapsed < previous.Elapsed {
			t.Fatal("elapsed time decreased")
		}

		if event.CompletedOperations >
			event.TotalOperations {

			t.Fatal("operation count exceeded total")
		}

		if event.LogicalBytesMarked >
			event.PlannedBytes {

			t.Fatal("byte count exceeded planned bytes")
		}

		if event.TotalOperations != 3 ||
			event.PlannedBytes != 3072 {

			t.Fatal("execution totals changed")
		}

		if uint64(event.CompletedOperations) !=
			event.FilesMarked+event.DirectoriesMarked {

			t.Fatal("inconsistent object counters")
		}

		previous = event
	}
}

func TestProgressSnapshotIsolation(t *testing.T) {
	_, manifest := createProgressManifest(t)

	var first ExecutionProgress

	captured := false

	report, err := NewExecutor().ExecuteWithProgress(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			if !captured {
				first = progress
				captured = true
			}

			// Mutating the local copy must not
			// affect executor state.
			progress.CompletedOperations = 999999
			progress.LogicalBytesMarked = 999999
			progress.Phase = ProgressStopped
			progress.CurrentPath = "modified"
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if !report.AllCompleted() ||
		report.CompletedOperations != 3 ||
		report.LogicalBytesMarked != 3072 {

		t.Fatalf(
			"callback modified executor state: %+v",
			report,
		)
	}

	if first.CompletedOperations != 0 ||
		first.LogicalBytesMarked != 0 ||
		first.Phase != ProgressVerifying {

		t.Fatal("previous snapshot was modified")
	}
}

func TestProgressCurrentOperationPath(t *testing.T) {
	root, manifest := createProgressManifest(t)

	seen := make(map[string]bool)

	_, err := NewExecutor().ExecuteWithProgress(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			if progress.Phase == ProgressRunning &&
				progress.CurrentPath != "" {

				seen[progress.CurrentPath] = true
			}
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	expected := []string{
		filepath.Join(root, "a.js"),
		filepath.Join(root, "b.js"),
		root,
	}

	for _, path := range expected {
		if !seen[path] {
			t.Fatalf(
				"missing operation progress for %q",
				path,
			)
		}
	}

	if len(seen) != len(expected) {
		t.Fatal("unexpected operation paths reported")
	}
}

func TestProgressCancellationDuringVerification(
	t *testing.T,
) {
	root, manifest := createProgressManifest(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	var events []ExecutionProgress

	report, err := NewExecutor().ExecuteWithProgress(
		ctx,
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			events = append(events, progress)

			if progress.Phase == ProgressVerifying {
				cancel()
			}
		},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf(
			"expected cancellation error, got %v",
			err,
		)
	}

	if report != nil {
		t.Fatal("unexpected execution report")
	}

	last := requireTerminalProgress(
		t,
		events,
		ProgressCancelled,
	)

	if last.CompletedOperations != 0 ||
		last.LogicalBytesMarked != 0 {

		t.Fatal("operations completed during verification")
	}

	for _, name := range []string{"a.js", "b.js"} {
		if _, err := os.Stat(
			filepath.Join(root, name),
		); err != nil {

			t.Fatal("file was not preserved")
		}
	}
}

func TestProgressCancellationBeforeFirstOperation(
	t *testing.T,
) {
	root, manifest := createProgressManifest(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	var events []ExecutionProgress

	report, err := NewExecutor().ExecuteWithProgress(
		ctx,
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			events = append(events, progress)

			if progress.Phase == ProgressRunning &&
				progress.CurrentPath != "" &&
				progress.CompletedOperations == 0 {

				cancel()
			}
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if report.Status != ExecutionCancelled ||
		report.CompletedOperations != 0 {

		t.Fatalf(
			"unexpected report: %+v",
			report,
		)
	}

	last := requireTerminalProgress(
		t,
		events,
		ProgressCancelled,
	)

	if last.LogicalBytesMarked != 0 {
		t.Fatal("unexpected marked bytes")
	}

	for _, name := range []string{"a.js", "b.js"} {
		if _, err := os.Stat(
			filepath.Join(root, name),
		); err != nil {

			t.Fatal("file was not preserved")
		}
	}
}

func TestProgressCancellationAfterFirstOperation(
	t *testing.T,
) {
	root, manifest := createProgressManifest(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	var events []ExecutionProgress

	report, err := NewExecutor().ExecuteWithProgress(
		ctx,
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			events = append(events, progress)

			if progress.Phase == ProgressRunning &&
				progress.CompletedOperations == 1 {

				cancel()
			}
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if report.Status != ExecutionCancelled ||
		report.CompletedOperations != 1 ||
		report.FilesMarked != 1 ||
		report.DirectoriesMarked != 0 ||
		report.LogicalBytesMarked != 1024 {

		t.Fatalf(
			"unexpected cancellation report: %+v",
			report,
		)
	}

	last := requireTerminalProgress(
		t,
		events,
		ProgressCancelled,
	)

	if last.CompletedOperations != 1 ||
		last.RemainingOperations() != 2 ||
		last.LogicalBytesMarked != 1024 ||
		last.FailureReason == "" {

		t.Fatalf(
			"unexpected terminal progress: %+v",
			last,
		)
	}

	if _, err := os.Stat(
		filepath.Join(root, "a.js"),
	); !os.IsNotExist(err) {

		t.Fatal("first file removal not reflected")
	}

	if _, err := os.Stat(
		filepath.Join(root, "b.js"),
	); err != nil {

		t.Fatal("remaining file was removed")
	}
}

func TestProgressCancellationAfterFinalOperation(
	t *testing.T,
) {
	root, manifest := createProgressManifest(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	var events []ExecutionProgress

	report, err := NewExecutor().ExecuteWithProgress(
		ctx,
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			events = append(events, progress)

			if progress.Phase == ProgressRunning &&
				progress.CompletedOperations ==
					progress.TotalOperations {

				cancel()
			}
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if !report.AllCompleted() {
		t.Fatalf(
			"completed execution reported incorrectly: %+v",
			report,
		)
	}

	requireTerminalProgress(
		t,
		events,
		ProgressCompleted,
	)

	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("cleanup target still exists")
	}
}

func TestProgressPartialFailure(t *testing.T) {
	root, manifest := createProgressManifest(t)

	second := filepath.Join(root, "b.js")

	executor := NewExecutor()

	executor.beforeOperation = func(
		operation Operation,
	) {
		if operation.Path == second {
			writeTestFile(t, second, 4096)
		}
	}

	var events []ExecutionProgress

	report, err := executor.ExecuteWithProgress(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			events = append(events, progress)
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if report.Status != ExecutionStopped ||
		report.CompletedOperations != 1 ||
		report.LogicalBytesMarked != 1024 ||
		report.Failure == nil {

		t.Fatalf(
			"unexpected partial report: %+v",
			report,
		)
	}

	last := requireTerminalProgress(
		t,
		events,
		ProgressStopped,
	)

	if last.CompletedOperations != 1 ||
		last.FilesMarked != 1 ||
		last.DirectoriesMarked != 0 ||
		last.LogicalBytesMarked != 1024 ||
		last.CurrentPath != second ||
		last.FailureReason != report.Failure.Reason {

		t.Fatalf(
			"incorrect terminal progress: %+v",
			last,
		)
	}

	info, err := os.Stat(second)

	if err != nil || info.Size() != 4096 {
		t.Fatal("failed operation did not preserve file")
	}
}

func TestProgressVerificationFailure(t *testing.T) {
	root, manifest := createProgressManifest(t)

	writeTestFile(
		t,
		filepath.Join(root, "unexpected.js"),
		512,
	)

	var events []ExecutionProgress

	report, err := NewExecutor().ExecuteWithProgress(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			events = append(events, progress)
		},
	)

	if err == nil {
		t.Fatal("changed manifest was accepted")
	}

	if report != nil {
		t.Fatal("unexpected execution report")
	}

	last := requireTerminalProgress(
		t,
		events,
		ProgressStopped,
	)

	if last.CompletedOperations != 0 ||
		last.LogicalBytesMarked != 0 ||
		last.FailureReason == "" {

		t.Fatalf(
			"unexpected verification progress: %+v",
			last,
		)
	}

	for _, event := range events {
		if event.Phase == ProgressRunning {
			t.Fatal("execution started after failed verification")
		}
	}

	for _, name := range []string{
		"a.js",
		"b.js",
		"unexpected.js",
	} {
		if _, err := os.Stat(
			filepath.Join(root, name),
		); err != nil {

			t.Fatal("verification failure removed a file")
		}
	}
}

func TestProgressNilCallback(t *testing.T) {
	root, manifest := createProgressManifest(t)

	report, err := NewExecutor().ExecuteWithProgress(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !report.AllCompleted() {
		t.Fatal("nil callback prevented execution")
	}

	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("cleanup target still exists")
	}
}

func TestProgressInvalidAuthorization(t *testing.T) {
	root, manifest := createProgressManifest(t)

	calls := 0

	report, err := NewExecutor().ExecuteWithProgress(
		context.Background(),
		manifest,
		nil,
		func(progress ExecutionProgress) {
			calls++
		},
	)

	if err == nil || report != nil {
		t.Fatal("unauthorized execution was accepted")
	}

	if calls != 0 {
		t.Fatal("unauthorized execution published progress")
	}

	if _, err := os.Stat(root); err != nil {
		t.Fatal("unauthorized execution removed target")
	}
}

func TestProgressAlreadyCancelledContext(t *testing.T) {
	root, manifest := createProgressManifest(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	authorization := authorizeTestManifest(
		t,
		manifest,
	)

	calls := 0

	report, err := NewExecutor().ExecuteWithProgress(
		ctx,
		manifest,
		authorization,
		func(progress ExecutionProgress) {
			calls++
		},
	)

	if !errors.Is(err, context.Canceled) ||
		report != nil {

		t.Fatal("cancelled context was accepted")
	}

	if calls != 0 {
		t.Fatal("cancelled execution published progress")
	}

	if authorization.used.Load() {
		t.Fatal("pre-cancelled execution consumed authorization")
	}

	if _, err := os.Stat(root); err != nil {
		t.Fatal("cancelled execution removed target")
	}
}

func TestProgressElapsedTime(t *testing.T) {
	_, manifest := createProgressManifest(t)

	var events []ExecutionProgress

	report, err := NewExecutor().ExecuteWithProgress(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			events = append(events, progress)
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	last := requireTerminalProgress(
		t,
		events,
		ProgressCompleted,
	)

	if report.Duration <= 0 ||
		last.Elapsed <= 0 ||
		last.Elapsed < report.Duration {

		t.Fatal("invalid elapsed time")
	}

	if report.StartedAt.After(time.Now()) {
		t.Fatal("execution start time is in the future")
	}
}

func TestProgressByteCompletionBeforeDirectoryRemoval(
	t *testing.T,
) {
	_, manifest := createProgressManifest(t)

	found := false

	_, err := NewExecutor().ExecuteWithProgress(
		context.Background(),
		manifest,
		authorizeTestManifest(t, manifest),
		func(progress ExecutionProgress) {
			if progress.Phase == ProgressRunning &&
				progress.CompletedOperations == 2 &&
				progress.BytePercentage() == 100 &&
				progress.Percentage() < 100 &&
				progress.DirectoriesMarked == 0 {

				found = true
			}
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if !found {
		t.Fatal(
			"byte progress was not independent of operation progress",
		)
	}
}

func TestProgressAuthorizationConsumedOnCancellation(
	t *testing.T,
) {
	root, manifest := createProgressManifest(t)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	authorization := authorizeTestManifest(
		t,
		manifest,
	)

	executor := NewExecutor()

	_, err := executor.ExecuteWithProgress(
		ctx,
		manifest,
		authorization,
		func(progress ExecutionProgress) {
			if progress.Phase == ProgressVerifying {
				cancel()
			}
		},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatal("expected cancellation error")
	}

	if !authorization.used.Load() {
		t.Fatal("accepted authorization was not consumed")
	}

	// A consumed authorization cannot be reused.
	report, err := executor.Execute(
		context.Background(),
		manifest,
		authorization,
	)

	if err == nil || report != nil {
		t.Fatal("consumed authorization was reused")
	}

	if _, err := os.Stat(root); err != nil {
		t.Fatal("cancelled cleanup removed target")
	}
}
