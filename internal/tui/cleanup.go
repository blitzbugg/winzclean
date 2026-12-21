package tui

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/blitzbugg/winzclean/internal/analyzer"
	"github.com/blitzbugg/winzclean/internal/cleaner"
)

type cleanupPhase uint8

const (
	cleanupSelecting cleanupPhase = iota
	cleanupPlanning
	cleanupPlanReview
	cleanupVerifying
	cleanupDryRunReview
	cleanupConfirming
	cleanupConfirmed
	cleanupExecuteConfirm
	cleanupExecuting
	cleanupExecutionResult
)

const cleanupConfirmationPhrase = "CLEAN"
const cleanupExecutionPhrase = "DELETE"

// cleanupState owns the temporary state of a single
// cleanup workflow.
//
// Execution authorization is passed only to its one-shot command.
type cleanupState struct {
	active bool
	phase  cleanupPhase

	opportunities []analyzer.Opportunity
	selected      map[int]bool

	cursor       int
	offset       int
	detailsOpen  bool
	reviewOffset int

	plan     *cleaner.Plan
	manifest *cleaner.Manifest
	dryRun   *cleaner.DryRunReport

	confirmation string

	// Only the mailbox is shared with the asynchronous worker.
	executionMailbox    *cleanupExecutionMailbox
	executionProgress   cleaner.ExecutionProgress
	executionReport     *cleaner.ExecutionReport
	executionCancelling bool

	requestID uint64
	cancel    context.CancelFunc

	err error
}

type cleanupPlanMsg struct {
	id   uint64
	plan *cleaner.Plan
	err  error
}

type cleanupDryRunMsg struct {
	id       uint64
	manifest *cleaner.Manifest
	report   *cleaner.DryRunReport
	err      error
}

func (s *cleanupState) busy() bool {
	return s.phase == cleanupPlanning ||
		s.phase == cleanupVerifying ||
		s.phase == cleanupExecuting
}

func (s *cleanupState) selectedCount() int {
	count := 0

	for i := range s.opportunities {
		if s.selected[i] {
			count++
		}
	}

	return count
}

// selectedOpportunities returns an independent slice
// in the original discovery order.
func (s *cleanupState) selectedOpportunities() []analyzer.Opportunity {
	result := make(
		[]analyzer.Opportunity,
		0,
		s.selectedCount(),
	)

	for i, opportunity := range s.opportunities {
		if s.selected[i] {
			result = append(result, opportunity)
		}
	}

	return result
}

func (s *cleanupState) selectedBytes() uint64 {
	var total uint64

	for i, opportunity := range s.opportunities {
		if s.selected[i] {
			total += opportunity.LogicalBytes
		}
	}

	return total
}

func (s *cleanupState) cancelPending() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}

	// Invalidate results from cancelled requests.
	s.requestID++
}

func (s *cleanupState) invalidateVerification() {
	s.manifest = nil
	s.dryRun = nil
	s.confirmation = ""
}

func (s *cleanupState) invalidatePlan() {
	s.cancelPending()
	s.plan = nil
	s.invalidateVerification()
	s.err = nil
}

func (s *cleanupState) toggleSelection(index int) {
	if s.phase != cleanupSelecting {
		return
	}

	if index < 0 || index >= len(s.opportunities) {
		return
	}

	if s.selected == nil {
		s.selected = make(map[int]bool)
	} else {
		s.selected = maps.Clone(s.selected)
	}

	if s.selected[index] {
		delete(s.selected, index)
	} else {
		s.selected[index] = true
	}

	s.invalidatePlan()
}

func (s *cleanupState) selectAll() {
	if s.phase != cleanupSelecting {
		return
	}

	s.selected = make(map[int]bool)

	for i := range s.opportunities {
		s.selected[i] = true
	}

	s.invalidatePlan()
}

func (s *cleanupState) clearSelection() {
	if s.phase != cleanupSelecting {
		return
	}

	s.selected = nil
	s.invalidatePlan()
}

// canVerify requires at least one validated target.
func (s *cleanupState) canVerify() bool {
	return s.plan != nil &&
		s.plan.HasValidatedTargets() &&
		s.plan.RejectedCount == 0
}

// canConfirm requires a successfully verified manifest.
//
// Recommendation-only and rejected targets are not
// included in the operation manifest.
func (s *cleanupState) canConfirm() bool {
	if !s.canVerify() ||
		s.err != nil ||
		s.manifest == nil ||
		s.dryRun == nil {

		return false
	}

	p := s.plan
	r := s.dryRun

	if !r.AllVerified() ||
		r.TotalTargets != p.ValidatedCount ||
		r.TotalTargets != s.manifest.TargetCount() ||
		r.TotalTargets != len(r.Targets) ||
		p.TotalTargets != len(p.Targets) {

		return false
	}

	if r.PlannedOperations <= 0 ||
		r.PlannedOperations != s.manifest.OperationCount() ||
		r.PlannedBytes != p.ValidatedBytes {

		return false
	}

	// A dry-run report must never contain destructive results.
	if r.DeletedFiles != 0 ||
		r.DeletedDirs != 0 ||
		r.ReclaimedBytes != 0 {

		return false
	}

	var files uint64
	var dirs uint64
	var bytes uint64

	operations := 0
	verified := 0
	advisory := 0

	for _, target := range p.Targets {
		switch target.Status {
		case cleaner.StatusRecommendation:
			advisory++
			continue

		case cleaner.StatusValidated:
			// Continue with verification.

		default:
			return false
		}

		if verified >= len(r.Targets) {
			return false
		}

		got := r.Targets[verified]

		if got.Status != cleaner.DryRunVerified ||
			got.Path != filepath.Clean(target.Path) ||
			got.LogicalBytes != target.LogicalBytes ||
			got.Files != target.Files ||
			got.Dirs != target.Dirs {

			return false
		}

		if got.Operations <= 0 ||
			got.Operations > r.PlannedOperations-operations ||
			got.Files > r.PlannedFiles-files ||
			got.Dirs > r.PlannedDirs-dirs ||
			got.LogicalBytes > r.PlannedBytes-bytes {

			return false
		}

		files += got.Files
		dirs += got.Dirs
		bytes += got.LogicalBytes
		operations += got.Operations
		verified++
	}

	return verified == r.TotalTargets &&
		advisory == p.RecommendationCount &&
		files == r.PlannedFiles &&
		dirs == r.PlannedDirs &&
		bytes == r.PlannedBytes &&
		operations == r.PlannedOperations
}
func (s *cleanupState) confirmationValid() bool {
	return s.phase == cleanupConfirming &&
		s.canConfirm() &&
		cleanupConfirmationMatches(s.confirmation)
}

// runCleanupPlan performs read-only native validation
// outside the Bubble Tea update loop.
func runCleanupPlan(
	ctx context.Context,
	id uint64,
	opportunities []analyzer.Opportunity,
) tea.Cmd {
	return func() tea.Msg {
		plan, err := cleaner.NewPlanner().Build(
			ctx,
			opportunities,
		)

		return cleanupPlanMsg{
			id:   id,
			plan: plan,
			err:  err,
		}
	}
}

// runCleanupDryRun captures an operation manifest and
// independently verifies it.
//
// Neither operation modifies the filesystem.
func runCleanupDryRun(
	ctx context.Context,
	id uint64,
	plan *cleaner.Plan,
) tea.Cmd {
	return func() tea.Msg {
		manifest, err := cleaner.NewManifestBuilder().Build(
			ctx,
			plan,
		)

		if err != nil {
			return cleanupDryRunMsg{
				id:  id,
				err: err,
			}
		}

		report, err := cleaner.NewDryRunner().Run(
			ctx,
			manifest,
		)

		return cleanupDryRunMsg{
			id:       id,
			manifest: manifest,
			report:   report,
			err:      err,
		}
	}
}

// openCleanup starts a fresh selection workflow using
// the current discovery report.
func (m *model) openCleanup() {
	if m.cleanup.phase == cleanupExecuting {
		return
	}

	if m.opportunityReport == nil ||
		len(m.opportunityReport.Opportunities) == 0 {

		return
	}

	m.cleanup.cancelPending()

	id := m.cleanup.requestID

	m.cleanup = cleanupState{
		active: true,
		phase:  cleanupSelecting,

		opportunities: slices.Clone(
			m.opportunityReport.Opportunities,
		),

		selected:  make(map[int]bool),
		requestID: id,
	}
}

func (m *model) closeCleanup() {
	if m.cleanup.phase == cleanupExecuting {
		m.requestCleanupExecutionCancel()
		return
	}

	m.cleanup.cancelPending()

	id := m.cleanup.requestID

	// Preserve the request generation across sessions.
	// Otherwise an old asynchronous result could match
	// a newly opened workflow.
	m.cleanup = cleanupState{
		requestID: id,
	}
}

func (m *model) startCleanupPlan() tea.Cmd {
	s := &m.cleanup

	if !s.active ||
		s.phase != cleanupSelecting ||
		s.selectedCount() == 0 {

		return nil
	}

	opportunities := s.selectedOpportunities()

	s.invalidatePlan()

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	s.cancel = cancel
	s.phase = cleanupPlanning
	s.cursor = 0
	s.offset = 0

	return tea.Batch(
		runCleanupPlan(
			ctx,
			s.requestID,
			opportunities,
		),
		m.spinner.Tick,
	)
}

func (m *model) startCleanupDryRun() tea.Cmd {
	s := &m.cleanup

	if !s.active ||
		s.phase != cleanupPlanReview ||
		!s.canVerify() {

		return nil
	}

	s.cancelPending()
	s.invalidateVerification()
	s.err = nil

	// Give the asynchronous command its own plan
	// snapshot rather than mutable TUI state.
	plan := *s.plan
	plan.Targets = slices.Clone(s.plan.Targets)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	s.cancel = cancel
	s.phase = cleanupVerifying
	s.cursor = 0
	s.offset = 0

	return tea.Batch(
		runCleanupDryRun(
			ctx,
			s.requestID,
			&plan,
		),
		m.spinner.Tick,
	)
}

func (m *model) handleCleanupPlan(
	msg cleanupPlanMsg,
) {
	s := &m.cleanup

	if !s.active ||
		s.phase != cleanupPlanning ||
		msg.id != s.requestID {

		return
	}

	s.detailsOpen = false
	s.reviewOffset = 0

	s.cancelPending()
	s.cursor = 0
	s.offset = 0

	if msg.err != nil {
		s.err = msg.err
		s.phase = cleanupSelecting
		return
	}

	if msg.plan == nil {
		s.err = fmt.Errorf("cleanup planner returned no plan")
		s.phase = cleanupSelecting
		return
	}

	s.plan = msg.plan
	s.phase = cleanupPlanReview
	s.err = nil
}

func (m *model) handleCleanupDryRun(
	msg cleanupDryRunMsg,
) {
	s := &m.cleanup

	if !s.active ||
		s.phase != cleanupVerifying ||
		msg.id != s.requestID {

		return
	}

	s.detailsOpen = false
	s.reviewOffset = 0

	s.cancelPending()
	s.cursor = 0
	s.offset = 0

	if msg.err != nil {
		s.invalidateVerification()
		s.err = msg.err
		s.phase = cleanupPlanReview
		return
	}

	if msg.manifest == nil || msg.report == nil {
		s.invalidateVerification()
		s.err = fmt.Errorf("incomplete dry-run result")
		s.phase = cleanupPlanReview
		return
	}

	s.manifest = msg.manifest
	s.dryRun = msg.report
	s.phase = cleanupDryRunReview
	s.err = nil
}

func (m *model) cleanupBack() {
	s := &m.cleanup

	switch s.phase {
	case cleanupSelecting:
		m.closeCleanup()

	case cleanupPlanning:
		s.invalidatePlan()
		s.phase = cleanupSelecting

	case cleanupPlanReview:
		s.invalidatePlan()
		s.phase = cleanupSelecting

	case cleanupVerifying:
		s.cancelPending()
		s.invalidateVerification()
		s.phase = cleanupPlanReview

	case cleanupDryRunReview:
		s.invalidateVerification()
		s.phase = cleanupPlanReview

	case cleanupConfirming:
		s.confirmation = ""
		s.phase = cleanupDryRunReview

	case cleanupConfirmed:
		s.confirmation = ""
		s.phase = cleanupDryRunReview

	case cleanupExecuteConfirm:
		s.confirmation = ""
		s.phase = cleanupConfirmed

	case cleanupExecuting:
		m.requestCleanupExecutionCancel()
		return

	case cleanupExecutionResult:
		return
	}

	s.err = nil
	s.cursor = 0
	s.offset = 0
}

func (m *model) cleanupItemCount() int {
	s := &m.cleanup

	switch s.phase {
	case cleanupSelecting:
		return len(s.opportunities)

	case cleanupPlanReview:
		if s.plan != nil {
			return len(s.plan.Targets)
		}

	case cleanupDryRunReview:
		if s.dryRun != nil {
			return len(s.dryRun.Targets)
		}
	}

	return 0
}

func (m *model) adjustCleanupOffset() {
	s := &m.cleanup

	if m.cleanupDetailsMode() {
		s.reviewOffset = max(
			0,
			min(
				s.reviewOffset,
				m.cleanupReviewMaxOffset(),
			),
		)

		return
	}

	count := m.cleanupItemCount()

	if count == 0 {
		s.cursor = 0
		s.offset = 0
		return
	}

	rows := m.cleanupVisibleRows()

	s.cursor = max(0, min(s.cursor, count-1))
	s.offset = max(0, min(s.offset, max(0, count-rows)))

	if s.cursor < s.offset {
		s.offset = s.cursor
	}

	if s.cursor >= s.offset+rows {
		s.offset = s.cursor - rows + 1
	}
}
func (m *model) updateCleanupConfirmation(
	msg tea.KeyMsg,
) tea.Cmd {
	s := &m.cleanup

	switch msg.Type {
	case tea.KeyEsc:
		m.cleanupBack()

	case tea.KeyEnter:
		if s.phase == cleanupExecuteConfirm {
			if msg.Alt {
				return nil
			}
			return m.startCleanupExecution()
		}

		if s.confirmationValid() &&
			m.cleanupReviewAtEnd() {

			s.phase = cleanupConfirmed
			s.confirmation = ""
		}

	case tea.KeyBackspace:
		runes := []rune(s.confirmation)

		if len(runes) > 0 {
			s.confirmation = string(
				runes[:len(runes)-1],
			)
		}

	case tea.KeyCtrlU:
		s.confirmation = ""

	case tea.KeySpace, tea.KeyTab:
		s.confirmation = ""

	case tea.KeyRunes:
		value := s.confirmation + string(msg.Runes)
		limit := len(cleanupConfirmationPhrase)
		if s.phase == cleanupExecuteConfirm {
			limit = len(cleanupExecutionPhrase)
		}

		if msg.Alt ||
			len(value) > limit {

			s.confirmation = ""
			return nil
		}

		for _, r := range value {
			if !((r >= 'A' && r <= 'Z') ||
				(r >= 'a' && r <= 'z')) {

				s.confirmation = ""
				return nil
			}
		}

		s.confirmation = value
	}

	return nil
}
func (m *model) updateCleanup(
	msg tea.KeyMsg,
) tea.Cmd {
	s := &m.cleanup
	previousPhase := s.phase

	defer func() {
		if m.cleanup.phase != previousPhase {
			m.cleanup.detailsOpen = false
			m.cleanup.reviewOffset = 0
		}

		m.adjustCleanupOffset()
	}()

	// Execution may not be abandoned: cancellation waits for the
	// authoritative final report, including any completed operations.
	if s.phase == cleanupExecuting {
		switch msg.String() {
		case "esc", "ctrl+c", "q":
			m.requestCleanupExecutionCancel()
		}
		return nil
	}

	if s.phase == cleanupExecutionResult {
		return m.updateCleanupExecutionResult(msg)
	}

	if msg.Type == tea.KeyCtrlC {
		if s.busy() {
			m.cleanupBack()
		} else {
			m.closeCleanup()
		}

		return nil
	}

	if s.phase == cleanupConfirming ||
		s.phase == cleanupExecuteConfirm {
		if m.scrollCleanupReview(msg) {
			return nil
		}

		return m.updateCleanupConfirmation(msg)
	}

	if msg.String() == "q" {
		m.closeCleanup()
		m.cancelScan()
		return tea.Quit
	}

	if s.detailsOpen {
		if msg.Type == tea.KeyEsc ||
			msg.String() == "p" {

			s.detailsOpen = false
			s.reviewOffset = 0
			return nil
		}

		m.scrollCleanupReview(msg)
		return nil
	}

	switch msg.String() {
	case "esc", "backspace":
		m.cleanupBack()
		return nil
	}

	if s.busy() {
		return nil
	}

	switch msg.String() {
	case "up", "k":
		s.cursor--

	case "down", "j":
		s.cursor++

	case "home", "g":
		s.cursor = 0

	case "end", "G":
		s.cursor = m.cleanupItemCount() - 1

	case "pgup", "ctrl+u":
		s.cursor -= m.cleanupVisibleRows()

	case "pgdown", "ctrl+d":
		s.cursor += m.cleanupVisibleRows()

	case "d":
		if s.phase == cleanupConfirmed && s.canConfirm() {
			s.confirmation = ""
			s.phase = cleanupExecuteConfirm
		}

	case "p":
		if m.cleanupItemCount() > 0 ||
			s.err != nil {

			s.detailsOpen = true
			s.reviewOffset = 0
		}

	case " ":
		s.toggleSelection(s.cursor)

	case "a":
		s.selectAll()

	case "x":
		s.clearSelection()

	case "enter":
		switch s.phase {
		case cleanupSelecting:
			return m.startCleanupPlan()

		case cleanupPlanReview:
			return m.startCleanupDryRun()

		case cleanupDryRunReview:
			if s.canConfirm() {
				s.confirmation = ""
				s.phase = cleanupConfirming
			}

		case cleanupConfirmed:
			m.closeCleanup()
		}
	}

	return nil
}

func cleanupPhaseLabel(phase cleanupPhase) string {
	switch phase {
	case cleanupSelecting:
		return "Select targets"

	case cleanupPlanning:
		return "Validating targets"

	case cleanupPlanReview:
		return "Review plan"

	case cleanupVerifying:
		return "Building manifest and verifying"

	case cleanupDryRunReview:
		return "Review dry run"

	case cleanupConfirming:
		return "Confirm cleanup preview"

	case cleanupConfirmed:
		return "Confirmation acknowledged"

	case cleanupExecuteConfirm:
		return "Confirm permanent deletion"

	case cleanupExecuting:
		return "Cleanup in progress"

	case cleanupExecutionResult:
		return "Cleanup outcome"

	default:
		return "Cleanup"
	}
}

func cleanupConfirmationMatches(value string) bool {
	return strings.Compare(
		value,
		cleanupConfirmationPhrase,
	) == 0
}
