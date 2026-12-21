package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/blitzbugg/winzclean/internal/cleaner"
	tea "github.com/charmbracelet/bubbletea"
)

// Progress snapshots cross the worker/UI boundary through a small,
// synchronized latest-value mailbox. The worker never mutates the model
// and never waits for the UI to consume a snapshot.
type cleanupExecutionMailbox struct {
	mu       sync.Mutex
	progress cleaner.ExecutionProgress
}

func (b *cleanupExecutionMailbox) publish(progress cleaner.ExecutionProgress) {
	b.mu.Lock()
	b.progress = progress
	b.mu.Unlock()
}

func (b *cleanupExecutionMailbox) latest() cleaner.ExecutionProgress {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.progress
}

type cleanupExecutionPollMsg struct {
	id uint64
}

type cleanupExecutionFinishedMsg struct {
	id     uint64
	report *cleaner.ExecutionReport
	err    error
}

func pollCleanupExecution(id uint64) tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg {
		return cleanupExecutionPollMsg{id: id}
	})
}

func runCleanupExecution(
	ctx context.Context,
	id uint64,
	manifest *cleaner.Manifest,
	authorization *cleaner.Authorization,
	mailbox *cleanupExecutionMailbox,
) tea.Cmd {
	return func() tea.Msg {
		report, err := cleaner.NewExecutor().ExecuteWithProgress(
			ctx,
			manifest,
			authorization,
			mailbox.publish,
		)

		return cleanupExecutionFinishedMsg{
			id:     id,
			report: report,
			err:    err,
		}
	}
}

// Bind the actual execution manifest to the reviewed plan and dry-run
// report, not merely their aggregate totals. Manifest.Targets returns
// independent snapshots. Do this expensive check only at authorization.
func (s *cleanupState) executionManifestMatches() bool {
	if !s.canConfirm() {
		return false
	}

	snapshots := s.manifest.Targets()
	index := 0

	for _, target := range s.plan.Targets {
		if target.Status != cleaner.StatusValidated {
			continue
		}

		if index >= len(snapshots) || index >= len(s.dryRun.Targets) {
			return false
		}

		snapshot := snapshots[index]
		review := s.dryRun.Targets[index]

		if snapshot.Path != filepath.Clean(target.Path) ||
			snapshot.Path != review.Path ||
			snapshot.RuleID != target.RuleID ||
			snapshot.Identity != target.Identity ||
			snapshot.Identity.FileIndex == 0 ||
			snapshot.LogicalBytes != target.LogicalBytes ||
			snapshot.Files != target.Files ||
			snapshot.Dirs != target.Dirs ||
			len(snapshot.Operations()) != review.Operations {
			return false
		}

		index++
	}

	return index > 0 && index == len(snapshots)
}

func (m *model) startCleanupExecution() tea.Cmd {
	s := &m.cleanup

	if !s.active ||
		s.phase != cleanupExecuteConfirm ||
		m.width < 40 || m.height < 18 ||
		s.confirmation != cleanupExecutionPhrase ||
		!m.cleanupReviewAtEnd() ||
		!s.canConfirm() {
		return nil
	}

	if !s.executionManifestMatches() {
		s.confirmation = ""
		s.err = fmt.Errorf("execution blocked: reviewed manifest mismatch")
		return nil
	}

	manifest := s.manifest
	authorization, err := cleaner.AuthorizeCleanup(manifest, true)
	if err != nil {
		s.confirmation = ""
		s.err = err
		return nil
	}

	s.cancelPending()
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.phase = cleanupExecuting
	s.confirmation = ""
	s.detailsOpen = false
	s.reviewOffset = 0
	s.executionCancelling = false
	s.executionReport = nil
	s.err = nil

	s.executionProgress = cleaner.ExecutionProgress{
		Phase:           cleaner.ProgressVerifying,
		TotalOperations: manifest.OperationCount(),
		PlannedBytes:    s.dryRun.PlannedBytes,
	}

	mailbox := &cleanupExecutionMailbox{
		progress: s.executionProgress,
	}
	s.executionMailbox = mailbox

	// Once destructive execution is scheduled, no old scan should be
	// reused, even if verification subsequently fails or is cancelled.
	m.invalidateCleanupScanState()

	// The authorization is captured only by this command, not stored
	// in the model. The executor independently verifies the snapshot.
	return tea.Batch(
		runCleanupExecution(ctx, s.requestID, manifest, authorization, mailbox),
		pollCleanupExecution(s.requestID),
	)
}

func (m *model) invalidateCleanupScanState() {
	m.cancelScan()
	m.scanID++

	m.scanCache = nil
	m.history = nil
	m.scanResult = nil
	m.currentPath = ""
	m.scanPath = ""
	m.cacheHit = false
	m.explorerCursor = 0
	m.explorerOffset = 0
	m.searchQuery = ""
	m.searchActive = false

	m.showIntelligence = false
	m.showHelp = false
	m.showPath = false
	m.showOpportunities = false
	m.showOpportunityDetails = false
	m.opportunityReport = nil
	m.opportunityError = nil
	m.opportunityCursor = 0
	m.opportunityOffset = 0
}

func (m *model) requestCleanupExecutionCancel() {
	s := &m.cleanup
	if s.phase != cleanupExecuting {
		return
	}

	s.executionCancelling = true

	// Do not invalidate the request ID. We must accept the final
	// report after cancellation; a deletion may already have occurred.
	if s.cancel != nil {
		s.cancel()
	}
}

func (m *model) handleCleanupExecutionPoll(msg cleanupExecutionPollMsg) tea.Cmd {
	s := &m.cleanup

	if !s.active ||
		s.phase != cleanupExecuting ||
		msg.id != s.requestID ||
		s.executionMailbox == nil {
		return nil
	}

	s.executionProgress = s.executionMailbox.latest()
	return pollCleanupExecution(msg.id)
}

func (m *model) handleCleanupExecutionFinished(msg cleanupExecutionFinishedMsg) {
	s := &m.cleanup

	if !s.active ||
		s.phase != cleanupExecuting ||
		msg.id != s.requestID {
		return
	}

	if s.executionMailbox != nil {
		s.executionProgress = s.executionMailbox.latest()
	}
	s.executionMailbox = nil
	s.cancelPending()
	s.executionCancelling = false

	s.executionReport = msg.report
	s.err = msg.err
	if msg.report == nil && msg.err == nil {
		s.err = fmt.Errorf("executor returned no final report")
	}

	// No retry using an old plan, manifest or authorization. Returning
	// to cleanup requires a new scan and an entirely new workflow.
	s.plan = nil
	s.invalidateVerification()
	s.opportunities = nil
	s.selected = nil
	s.cursor = 0
	s.offset = 0
	s.detailsOpen = false
	s.reviewOffset = 0
	s.phase = cleanupExecutionResult
}

func (m *model) updateCleanupExecutionResult(msg tea.KeyMsg) tea.Cmd {
	if m.scrollCleanupReview(msg) {
		return nil
	}

	switch msg.String() {
	case "q":
		m.closeCleanup()
		return tea.Quit

	case "enter", "esc", "ctrl+c":
		m.closeCleanup()
		m.screen = screenDrives
		m.selected = nil
		m.drives = nil
		m.cursor = 0
		m.offset = 0
		m.err = nil
		m.loading = true

		return tea.Batch(loadDrives, m.spinner.Tick)
	}

	return nil
}

func (m model) renderCleanupExecution(width int) []string {
	s := &m.cleanup
	p := s.executionProgress

	lines := []string{
		fmt.Sprintf("Operations: %d / %d", p.CompletedOperations, p.TotalOperations),
		explorerUsageBar(p.Percentage(), max(1, width-8)) + fmt.Sprintf(" %3.0f%%", p.Percentage()),
		fmt.Sprintf("Files marked: %d", p.FilesMarked),
		fmt.Sprintf("Directories marked: %d", p.DirectoriesMarked),
		"Logical bytes marked: " + formatBytes(p.LogicalBytesMarked),
		"Elapsed: " + formatElapsed(p.Elapsed),
	}

	if s.executionCancelling {
		lines = append(lines, "Cancellation requested...")
	} else if p.CurrentPath != "" {
		lines = append(lines, "Current object:", cleanupDisplayPath(p.CurrentPath))
	} else {
		lines = append(lines, "Waiting for verification...")
	}

	// No unbounded rows or wrapped footer in a compact terminal.
	for i, line := range lines {
		// Preserve the rendered progress bar (its ANSI escape
		// sequences are intentional and its width is bounded).
		if i != 1 {
			lines[i] = truncateText(line, width)
		}
	}
	return lines
}

func (m model) cleanupExecutionStatus() string {
	s := &m.cleanup
	if s.executionReport != nil {
		if s.executionReport.AllCompleted() && s.err == nil {
			return "completed"
		}

		switch s.executionReport.Status {
		case cleaner.ExecutionCancelled:
			return "cancelled"
		case cleaner.ExecutionStopped:
			return "stopped"
		default:
			return "incomplete"
		}
	}

	if errors.Is(s.err, context.Canceled) {
		return "cancelled"
	}
	return "stopped"
}

func (m model) cleanupExecutionResultLines() []string {
	s := &m.cleanup
	width := m.cleanupWidth()

	lines := make([]string, 0)
	add := func(value string) {
		lines = append(lines, strings.Split(wrapIntelligenceText(value, width), "\n")...)
	}

	add("Execution " + m.cleanupExecutionStatus())
	add("")

	if report := s.executionReport; report != nil {
		add(fmt.Sprintf("Operations marked: %d / %d", report.CompletedOperations, report.PlannedOperations))
		add(fmt.Sprintf("Files marked: %d", report.FilesMarked))
		add(fmt.Sprintf("Directories marked: %d", report.DirectoriesMarked))
		add("Logical bytes marked: " + formatBytes(report.LogicalBytesMarked))
		add("Elapsed: " + formatElapsed(report.Duration))
		add("")
		if report.Failure != nil {
			add("Stopped at:")
			add(cleanupDisplayPath(report.Failure.Path))
			add("Reason:")
			add(cleanupDisplayPath(report.Failure.Reason))
			add("")
		}
	} else {
		add("No final operation report returned.")
		add("Last observed progress:")
		add(fmt.Sprintf("Operations marked: %d / %d", s.executionProgress.CompletedOperations, s.executionProgress.TotalOperations))
		add("")
	}

	if s.err != nil {
		add("Execution error:")
		add(cleanupDisplayPath(s.err.Error()))
		add("")
	}

	add("Marked logical size is not measured reclaimed space.")
	add("Deletion requests cannot be undone here.")
	add("Cached scan results were cleared.")
	add("Return to drives and scan again.")

	return lines
}
