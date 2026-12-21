package tui

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/blitzbugg/winzclean/internal/analyzer"
	"github.com/blitzbugg/winzclean/internal/cleaner"
	"github.com/blitzbugg/winzclean/internal/scanner"
	tea "github.com/charmbracelet/bubbletea"
)

func acknowledgeExecutionPreview(t *testing.T, m model) model {
	t.Helper()

	m, _ = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnd})
	m, _ = dispatchCleanupMessage(t, m, cleanupRuneKey("CLEAN"))
	m, cmd := dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if cmd != nil || m.cleanup.phase != cleanupConfirmed {
		t.Fatal("read-only preview was not acknowledged")
	}
	return m
}

func openExecutionConfirmation(t *testing.T) (model, []analyzer.Opportunity) {
	t.Helper()

	m, targets := verifiedIntegrationCleanup(t)
	m, _ = dispatchCleanupMessage(t, m, tea.WindowSizeMsg{Width: 40, Height: 18})
	m = acknowledgeExecutionPreview(t, m)
	m, cmd := dispatchCleanupMessage(t, m, cleanupRuneKey("d"))

	if cmd != nil || m.cleanup.phase != cleanupExecuteConfirm {
		t.Fatal("permanent deletion confirmation did not open")
	}
	assertCleanupLayout(t, m)
	return m, targets
}

func confirmPermanentExecution(t *testing.T, m model) (model, tea.Cmd) {
	t.Helper()

	m, _ = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnd})
	m, _ = dispatchCleanupMessage(t, m, cleanupRuneKey("DELETE"))
	m, cmd := dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if cmd == nil || m.cleanup.phase != cleanupExecuting {
		t.Fatalf("authorized execution did not start: %v", m.cleanup.err)
	}
	assertCleanupLayout(t, m)
	return m, cmd
}

func requireExecutionFixturesPreserved(t *testing.T, targets []analyzer.Opportunity) {
	t.Helper()

	for _, target := range targets {
		path := filepath.Join(target.Path, "index.js")
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, make([]byte, 1024)) {
			t.Fatalf("fixture not preserved: %q: %v", path, err)
		}
	}
}

func finishExecutionCommand(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()

	msg, ok := executeCleanupCommand(t, cmd).(cleanupExecutionFinishedMsg)
	if !ok {
		t.Fatal("expected execution completion message")
	}
	m, next := dispatchCleanupMessage(t, m, msg)
	if next != nil || m.cleanup.phase != cleanupExecutionResult {
		t.Fatal("execution completion was not accepted")
	}
	assertCleanupLayout(t, m)

	return m
}

func TestCleanupExecutionRequiresExplicitConfirmation(t *testing.T) {
	m, targets := openExecutionConfirmation(t)

	// Confirming CLEAN never executes. DELETE is distinct, case-sensitive,
	// and deliberately requires an additional Enter at the review end.
	m, _ = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnd})
	m, _ = dispatchCleanupMessage(t, m, cleanupRuneKey("delete"))
	m, cmd := dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.cleanup.phase != cleanupExecuteConfirm {
		t.Fatal("lowercase destructive confirmation accepted")
	}

	m, _ = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m, _ = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyHome})
	m, _ = dispatchCleanupMessage(t, m, cleanupRuneKey("DELETE"))
	if m.cleanupReviewAtEnd() {
		t.Fatal("compact confirmation unexpectedly fits without scrolling")
	}
	m, cmd = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.cleanup.phase != cleanupExecuteConfirm {
		t.Fatal("deletion allowed before review end")
	}

	m, _ = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnd})
	m, _ = dispatchCleanupMessage(t, m, tea.WindowSizeMsg{Width: 39, Height: 17})
	m, cmd = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.cleanup.phase != cleanupExecuteConfirm {
		t.Fatal("deletion authorized while terminal was too small")
	}

	m, _ = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.cleanup.phase != cleanupConfirmed || m.cleanup.confirmation != "" {
		t.Fatal("escaping final confirmation retained destructive input")
	}

	requireExecutionFixturesPreserved(t, targets)
}

func TestCleanupExecutionSuccessAndCacheInvalidation(t *testing.T) {
	m, targets := openExecutionConfirmation(t)

	// Advisory opportunities are deliberately excluded from a manifest.
	// Create a sentinel in the advisory sibling after planning.
	advisory := filepath.Join(filepath.Dir(targets[0].Path), ".pnpm-store")
	if err := os.MkdirAll(advisory, 0755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(advisory, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}

	oldScan := &scanner.Result{Path: filepath.Dir(targets[0].Path)}
	m.scanResult = oldScan
	m.currentPath = oldScan.Path
	m.scanCache = map[string]*scanner.Result{oldScan.Path: oldScan}
	m.history = []navigationFrame{{path: oldScan.Path, result: oldScan}}
	m.cacheHit = true

	m, cmd := confirmPermanentExecution(t, m)

	if m.scanResult != nil ||
		len(m.scanCache) != 0 ||
		len(m.history) != 0 ||
		m.cacheHit ||
		m.opportunityReport != nil ||
		m.showOpportunities {
		t.Fatal("old scan or discovery data survived execution start")
	}
	// Merely creating the command must not modify the filesystem.
	requireExecutionFixturesPreserved(t, targets)

	m = finishExecutionCommand(t, m, cmd)
	report := m.cleanup.executionReport
	if report == nil ||
		!report.AllCompleted() ||
		report.CompletedOperations != 4 ||
		report.FilesMarked != 2 ||
		report.DirectoriesMarked != 2 ||
		report.LogicalBytesMarked != 2048 ||
		m.cleanup.err != nil {
		t.Fatalf("incorrect cleanup result: %+v, err=%v", report, m.cleanup.err)
	}
	if m.cleanup.plan != nil || m.cleanup.manifest != nil || m.cleanup.dryRun != nil {
		t.Fatal("completed authorization workflow was retained")
	}

	for _, target := range targets {
		if _, err := os.Stat(target.Path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("validated fixture still exists: %q: %v", target.Path, err)
		}
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "keep" {
		t.Fatal("advisory sentinel was modified")
	}

	m, reload := dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if reload == nil || m.cleanup.active ||
		m.screen != screenDrives || !m.loading ||
		m.scanResult != nil || len(m.history) != 0 {
		t.Fatal("execution result did not require a fresh drive scan")
	}
}

func TestCleanupExecutionCancellationWaitsForResult(t *testing.T) {
	m, targets := openExecutionConfirmation(t)
	m, worker := confirmPermanentExecution(t, m)
	id := m.cleanup.requestID

	m, cmd := dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd != nil ||
		m.cleanup.phase != cleanupExecuting ||
		!m.cleanup.executionCancelling ||
		m.cleanup.requestID != id {
		t.Fatal("cancellation abandoned the execution session")
	}

	m, cmd = dispatchCleanupMessage(t, m, cleanupRuneKey("q"))
	if cmd != nil || m.cleanup.phase != cleanupExecuting {
		t.Fatal("quit abandoned executing cleanup")
	}

	// The command starts with an already-cancelled context.
	m = finishExecutionCommand(t, m, worker)
	if m.cleanupExecutionStatus() != "cancelled" ||
		!errors.Is(m.cleanup.err, context.Canceled) ||
		m.cleanup.executionReport != nil {
		t.Fatalf("unexpected cancelled result: %v", m.cleanup.err)
	}

	requireExecutionFixturesPreserved(t, targets)
}

func TestCleanupExecutionRevalidatesAfterConfirmation(t *testing.T) {
	m, targets := openExecutionConfirmation(t)
	m, worker := confirmPermanentExecution(t, m)
	extra := filepath.Join(targets[1].Path, "new-file.js")

	if err := os.WriteFile(extra, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}

	m = finishExecutionCommand(t, m, worker)
	if m.cleanupExecutionStatus() != "stopped" ||
		m.cleanup.err == nil ||
		!strings.Contains(m.cleanup.err.Error(), "manifest verification failed") {
		t.Fatalf("changed target did not block execution: %v", m.cleanup.err)
	}

	requireExecutionFixturesPreserved(t, targets)
	if data, err := os.ReadFile(extra); err != nil || string(data) != "keep" {
		t.Fatal("newly introduced file was modified")
	}
}

func TestCleanupExecutionRejectsDifferentManifest(t *testing.T) {
	m, targets := openExecutionConfirmation(t)
	other, otherTargets := verifiedIntegrationCleanup(t)

	// Both manifests have identical aggregate totals, but correspond
	// to different temporary directories.
	m.cleanup.manifest = other.cleanup.manifest
	if !m.cleanup.canConfirm() {
		t.Fatal("fixture should satisfy aggregate preview checks")
	}

	m, _ = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnd})
	m, _ = dispatchCleanupMessage(t, m, cleanupRuneKey("DELETE"))
	m, cmd := dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if cmd != nil ||
		m.cleanup.phase != cleanupExecuteConfirm ||
		m.cleanup.err == nil ||
		!strings.Contains(m.cleanup.err.Error(), "reviewed manifest mismatch") {
		t.Fatal("unreviewed manifest was authorized")
	}

	requireExecutionFixturesPreserved(t, targets)
	requireExecutionFixturesPreserved(t, otherTargets)
}

func TestCleanupExecutionIgnoresStaleMessages(t *testing.T) {
	m, targets := openExecutionConfirmation(t)
	m, worker := confirmPermanentExecution(t, m)
	id := m.cleanup.requestID

	m, cmd := dispatchCleanupMessage(t, m, cleanupExecutionFinishedMsg{
		id:     id - 1,
		report: &cleaner.ExecutionReport{Status: cleaner.ExecutionCompleted},
	})
	if cmd != nil || m.cleanup.phase != cleanupExecuting {
		t.Fatal("stale completion interrupted current execution")
	}

	m, cmd = dispatchCleanupMessage(t, m, cleanupExecutionPollMsg{id: id - 1})
	if cmd != nil || m.cleanup.phase != cleanupExecuting {
		t.Fatal("stale progress poll was accepted")
	}

	m, _ = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	m = finishExecutionCommand(t, m, worker)

	m, cmd = dispatchCleanupMessage(t, m, cleanupExecutionPollMsg{id: id})
	if cmd != nil || m.cleanup.phase != cleanupExecutionResult {
		t.Fatal("old polling continued after execution finished")
	}

	requireExecutionFixturesPreserved(t, targets)
}

func TestCleanupExecutionProgressMailboxRace(t *testing.T) {
	m, targets := openExecutionConfirmation(t)
	m, worker := confirmPermanentExecution(t, m)
	mailbox := m.cleanup.executionMailbox
	id := m.cleanup.requestID

	// Synthetic progress only; the filesystem worker is not started.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			mailbox.publish(cleaner.ExecutionProgress{
				Phase:               cleaner.ProgressRunning,
				TotalOperations:     4,
				CompletedOperations: i % 4,
			})
		}
	}()

	for i := 0; i < 100; i++ {
		var cmd tea.Cmd
		m, cmd = dispatchCleanupMessage(t, m, cleanupExecutionPollMsg{id: id})
		if cmd == nil || m.cleanup.executionProgress.TotalOperations != 4 {
			t.Fatal("progress poll did not read the mailbox")
		}
		assertCleanupLayout(t, m)
	}
	wg.Wait()

	m, _ = dispatchCleanupMessage(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	m = finishExecutionCommand(t, m, worker)
	requireExecutionFixturesPreserved(t, targets)
}
