package tui

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/blitzbugg/winzclean/internal/analyzer"
	"github.com/blitzbugg/winzclean/internal/cleaner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Dispatch a message through the actual Bubble Tea
// model instead of calling a cleanup handler directly.
func dispatchCleanupMessage(
	t *testing.T,
	m model,
	msg tea.Msg,
) (model, tea.Cmd) {
	t.Helper()

	next, cmd := m.Update(msg)

	result, ok := next.(model)

	if !ok {
		t.Fatal("unexpected TUI model type")
	}

	return result, cmd
}

func cleanupRuneKey(value string) tea.KeyMsg {
	return tea.KeyMsg{
		Type:  tea.KeyRunes,
		Runes: []rune(value),
	}
}

// Cleanup commands are batched with a spinner tick.
// Execute only the actual filesystem command in tests.
func executeCleanupCommand(
	t *testing.T,
	cmd tea.Cmd,
) tea.Msg {
	t.Helper()

	if cmd == nil {
		t.Fatal("expected cleanup command")
	}

	msg := cmd()

	if batch, ok := msg.(tea.BatchMsg); ok {
		if len(batch) != 2 || batch[0] == nil {
			t.Fatal("unexpected cleanup command batch")
		}

		return batch[0]()
	}

	return msg
}

func integrationCleanupModel() model {
	m := *testCleanupModel()

	m.screen = screenExplorer
	m.loading = false
	m.showOpportunities = true

	return m
}

func assertCleanupLayout(
	t *testing.T,
	m model,
) {
	t.Helper()

	view := m.View()

	if view == "" {
		t.Fatal("empty cleanup view")
	}

	if lipgloss.Width(view) > m.width {
		t.Fatalf(
			"view width %d exceeds terminal width %d",
			lipgloss.Width(view),
			m.width,
		)
	}

	if lipgloss.Height(view) > m.height {
		t.Fatalf(
			"view height %d exceeds terminal height %d",
			lipgloss.Height(view),
			m.height,
		)
	}
}

func TestCleanupIntegrationOpenWorkflow(t *testing.T) {
	m := intelligenceTestModel()

	m, _ = dispatchCleanupMessage(
		t,
		m,
		cleanupRuneKey("c"),
	)

	if !m.showOpportunities {
		t.Fatal("opportunity overlay did not open")
	}

	m, _ = dispatchCleanupMessage(
		t,
		m,
		cleanupRuneKey("b"),
	)

	if !m.cleanup.active ||
		m.cleanup.phase != cleanupSelecting {

		t.Fatal("cleanup workflow did not open")
	}

	if !strings.Contains(m.View(), "Select targets") {
		t.Fatal("cleanup workflow was not rendered")
	}

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEsc},
	)

	if m.cleanup.active ||
		!m.showOpportunities {

		t.Fatal("incorrect return to opportunities")
	}
}

func TestCleanupIntegrationSelectionIsolation(
	t *testing.T,
) {
	before := integrationCleanupModel()

	after, _ := dispatchCleanupMessage(
		t,
		before,
		tea.KeyMsg{Type: tea.KeySpace},
	)

	if before.cleanup.selectedCount() != 0 {
		t.Fatal("previous model selection was modified")
	}

	if after.cleanup.selectedCount() != 1 {
		t.Fatal("new model did not select target")
	}

	cleared, _ := dispatchCleanupMessage(
		t,
		after,
		cleanupRuneKey("x"),
	)

	if cleared.cleanup.selectedCount() != 0 {
		t.Fatal("clear selection failed")
	}

	if after.cleanup.selectedCount() != 1 {
		t.Fatal("clear modified previous model")
	}
}

func TestCleanupIntegrationMultipleSelection(
	t *testing.T,
) {
	m := integrationCleanupModel()

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeySpace},
	)

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyDown},
	)

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeySpace},
	)

	if m.cleanup.selectedCount() != 2 {
		t.Fatal("multiple keyboard selection failed")
	}

	m, _ = dispatchCleanupMessage(
		t,
		m,
		cleanupRuneKey("a"),
	)

	if m.cleanup.selectedCount() !=
		len(m.cleanup.opportunities) {

		t.Fatal("select-all routing failed")
	}
}

func TestCleanupIntegrationCancelledPlanning(
	t *testing.T,
) {
	m := integrationCleanupModel()

	m.cleanup.toggleSelection(0)

	m, cmd := dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEnter},
	)

	if m.cleanup.phase != cleanupPlanning {
		t.Fatal("planning did not start")
	}

	oldID := m.cleanup.requestID

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEsc},
	)

	if m.cleanup.phase != cleanupSelecting ||
		m.cleanup.cancel != nil {

		t.Fatal("planning cancellation failed")
	}

	msg := executeCleanupCommand(t, cmd)

	result, ok := msg.(cleanupPlanMsg)

	if !ok ||
		result.id != oldID ||
		!errors.Is(result.err, context.Canceled) {

		t.Fatal("cancelled command was not rejected")
	}

	m, _ = dispatchCleanupMessage(t, m, result)

	if m.cleanup.phase != cleanupSelecting ||
		m.cleanup.plan != nil {

		t.Fatal("stale planning result changed workflow")
	}
}

func TestCleanupIntegrationStalePlanningResult(
	t *testing.T,
) {
	m := integrationCleanupModel()

	m.cleanup.toggleSelection(0)

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEnter},
	)

	defer m.closeCleanup()

	m, _ = dispatchCleanupMessage(
		t,
		m,
		cleanupPlanMsg{
			id:   m.cleanup.requestID - 1,
			plan: &cleaner.Plan{},
		},
	)

	if m.cleanup.phase != cleanupPlanning ||
		m.cleanup.plan != nil {

		t.Fatal("stale plan was accepted")
	}
}

func TestCleanupIntegrationRejectedPlanBlocked(
	t *testing.T,
) {
	m := integrationCleanupModel()

	m.cleanup.phase = cleanupPlanReview

	m.cleanup.plan = &cleaner.Plan{
		TotalTargets:   2,
		ValidatedCount: 1,
		RejectedCount:  1,
	}

	m, cmd := dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEnter},
	)

	if cmd != nil ||
		m.cleanup.phase != cleanupPlanReview {

		t.Fatal("partially rejected plan proceeded")
	}

	if !strings.Contains(
		m.View(),
		"Dry run blocked",
	) {
		t.Fatal("missing rejected-plan warning")
	}
}

func TestCleanupIntegrationCancelledVerification(
	t *testing.T,
) {
	m := integrationCleanupModel()

	m.cleanup.phase = cleanupPlanReview
	m.cleanup.plan = &cleaner.Plan{
		ValidatedCount: 1,
	}

	m, cmd := dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEnter},
	)

	if m.cleanup.phase != cleanupVerifying {
		t.Fatal("verification did not start")
	}

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyCtrlC},
	)

	if m.cleanup.phase != cleanupPlanReview ||
		m.cleanup.cancel != nil {

		t.Fatal("verification cancellation failed")
	}

	msg := executeCleanupCommand(t, cmd)

	result, ok := msg.(cleanupDryRunMsg)

	if !ok || !errors.Is(
		result.err,
		context.Canceled,
	) {
		t.Fatal("cancelled verification was accepted")
	}

	m, _ = dispatchCleanupMessage(t, m, result)

	if m.cleanup.manifest != nil ||
		m.cleanup.dryRun != nil ||
		m.cleanup.phase != cleanupPlanReview {

		t.Fatal("stale verification result accepted")
	}
}

func TestCleanupIntegrationFullPath(t *testing.T) {
	m := integrationCleanupModel()

	longPath := `D:\projects\` +
		strings.Repeat(`long-directory\`, 20) +
		`unique-path-tail\node_modules`

	m.cleanup.opportunities[0].Path = longPath

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.WindowSizeMsg{
			Width:  40,
			Height: 18,
		},
	)

	m, _ = dispatchCleanupMessage(
		t,
		m,
		cleanupRuneKey("p"),
	)

	if !m.cleanup.detailsOpen {
		t.Fatal("full-path details did not open")
	}

	lines := m.cleanupReviewLines()

	if !strings.Contains(
		strings.Join(lines, ""),
		longPath,
	) {
		t.Fatal("full path was truncated")
	}

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEnd},
	)

	if !m.cleanupReviewAtEnd() {
		t.Fatal("full-path scrolling failed")
	}

	assertCleanupLayout(t, m)

	m, cmd := dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEnter},
	)

	if cmd != nil ||
		m.cleanup.phase != cleanupSelecting {

		t.Fatal("details view advanced cleanup workflow")
	}

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEsc},
	)

	if m.cleanup.detailsOpen {
		t.Fatal("details did not close")
	}
}

func TestCleanupIntegrationCompactLayout(
	t *testing.T,
) {
	m := integrationCleanupModel()

	dimensions := []struct {
		width  int
		height int
	}{
		{40, 18},
		{60, 20},
		{80, 24},
		{120, 40},
	}

	for _, size := range dimensions {
		m, _ = dispatchCleanupMessage(
			t,
			m,
			tea.WindowSizeMsg{
				Width:  size.width,
				Height: size.height,
			},
		)

		for _, phase := range []cleanupPhase{
			cleanupSelecting,
			cleanupPlanning,
			cleanupPlanReview,
			cleanupVerifying,
			cleanupDryRunReview,
			cleanupConfirming,
			cleanupConfirmed,
		} {
			m.cleanup.phase = phase

			assertCleanupLayout(t, m)
		}
	}
}

func TestCleanupIntegrationExactConfirmationInput(
	t *testing.T,
) {
	tests := []struct {
		name string
		key  tea.KeyMsg
	}{
		{
			name: "extra letter",
			key:  cleanupRuneKey("X"),
		},
		{
			name: "punctuation",
			key:  cleanupRuneKey("!"),
		},
		{
			name: "trailing space",
			key:  tea.KeyMsg{Type: tea.KeySpace},
		},
		{
			name: "tab",
			key:  tea.KeyMsg{Type: tea.KeyTab},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := integrationCleanupModel()

			m.cleanup.phase = cleanupConfirming
			m.cleanup.confirmation = "CLEAN"

			m, _ = dispatchCleanupMessage(
				t,
				m,
				tt.key,
			)

			if m.cleanup.confirmation != "" {
				t.Fatal("invalid input preserved CLEAN")
			}
		})
	}
}

// Build and verify a real cleanup plan through the
// primary Update() integration points.
func verifiedIntegrationCleanup(
	t *testing.T,
) (model, []analyzer.Opportunity) {
	t.Helper()

	first := createCleanupTestOpportunity(t)
	second := createCleanupTestOpportunity(t)

	advisory := testCleanupOpportunities()[2]

	advisory.Path = filepath.Join(
		filepath.Dir(first.Path),
		".pnpm-store",
	)

	opportunities := []analyzer.Opportunity{
		first,
		second,
		advisory,
	}

	m := integrationCleanupModel()

	m.opportunityReport = &analyzer.DiscoveryReport{
		Opportunities: opportunities,
	}

	m.openCleanup()

	m, _ = dispatchCleanupMessage(
		t,
		m,
		cleanupRuneKey("a"),
	)

	m, cmd := dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEnter},
	)

	msg := executeCleanupCommand(t, cmd)

	planResult, ok := msg.(cleanupPlanMsg)

	if !ok {
		t.Fatal("expected cleanup planning result")
	}

	if planResult.err != nil {
		t.Fatal(planResult.err)
	}

	m, _ = dispatchCleanupMessage(t, m, planResult)

	if m.cleanup.plan == nil ||
		m.cleanup.plan.ValidatedCount != 2 ||
		m.cleanup.plan.RecommendationCount != 1 ||
		m.cleanup.plan.RejectedCount != 0 {

		t.Fatalf(
			"unexpected cleanup plan: %+v",
			m.cleanup.plan,
		)
	}

	if !strings.Contains(m.View(), "VALIDATED") ||
		!strings.Contains(m.View(), "ADVISORY") {

		t.Fatal("plan statuses not rendered")
	}

	m, cmd = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEnter},
	)

	msg = executeCleanupCommand(t, cmd)

	dryResult, ok := msg.(cleanupDryRunMsg)

	if !ok {
		t.Fatal("expected dry-run result")
	}

	if dryResult.err != nil {
		t.Fatal(dryResult.err)
	}

	m, _ = dispatchCleanupMessage(t, m, dryResult)

	if !m.cleanup.canConfirm() {
		t.Fatal("valid dry-run report was rejected")
	}

	if m.cleanup.manifest.TargetCount() != 2 {
		t.Fatal("advisory target entered manifest")
	}

	if !strings.Contains(m.View(), "VERIFIED") {
		t.Fatal("verified targets were not rendered")
	}

	return m, []analyzer.Opportunity{
		first,
		second,
	}
}

func TestCleanupIntegrationReadOnlyConfirmation(
	t *testing.T,
) {
	m, opportunities := verifiedIntegrationCleanup(t)

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.WindowSizeMsg{
			Width:  40,
			Height: 18,
		},
	)

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEnter},
	)

	if m.cleanup.phase != cleanupConfirming {
		t.Fatal("confirmation view did not open")
	}

	assertCleanupLayout(t, m)

	m, _ = dispatchCleanupMessage(
		t,
		m,
		cleanupRuneKey("CLEAN"),
	)

	if !m.cleanupReviewAtEnd() {
		m, _ = dispatchCleanupMessage(
			t,
			m,
			tea.KeyMsg{Type: tea.KeyEnter},
		)

		if m.cleanup.phase != cleanupConfirming {
			t.Fatal("confirmation allowed before review end")
		}
	}

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEnd},
	)

	if !m.cleanupReviewAtEnd() {
		t.Fatal("confirmation review could not scroll")
	}

	m, cmd := dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEnter},
	)

	if cmd != nil ||
		m.cleanup.phase != cleanupConfirmed {

		t.Fatal("read-only acknowledgment failed")
	}

	for _, opportunity := range opportunities {
		content, err := os.ReadFile(
			filepath.Join(
				opportunity.Path,
				"index.js",
			),
		)

		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(
			content,
			make([]byte, 1024),
		) {
			t.Fatal("cleanup modified file contents")
		}
	}

	if !strings.Contains(
		m.View(),
		"No authorization was created.",
	) {
		t.Fatal("missing read-only confirmation status")
	}

	assertCleanupLayout(t, m)
}

func TestCleanupIntegrationRejectsInconsistentReport(
	t *testing.T,
) {
	m, _ := verifiedIntegrationCleanup(t)

	tests := []struct {
		name   string
		mutate func(*cleaner.DryRunReport)
	}{
		{
			name: "incorrect target path",
			mutate: func(r *cleaner.DryRunReport) {
				r.Targets[0].Path = `D:\unexpected`
			},
		},
		{
			name: "incorrect target status",
			mutate: func(r *cleaner.DryRunReport) {
				r.Targets[0].Status = cleaner.DryRunRejected
			},
		},
		{
			name: "incorrect operation count",
			mutate: func(r *cleaner.DryRunReport) {
				r.PlannedOperations++
			},
		},
		{
			name: "incorrect byte count",
			mutate: func(r *cleaner.DryRunReport) {
				r.PlannedBytes++
			},
		},
		{
			name: "incorrect file count",
			mutate: func(r *cleaner.DryRunReport) {
				r.PlannedFiles++
			},
		},
		{
			name: "deleted files",
			mutate: func(r *cleaner.DryRunReport) {
				r.DeletedFiles = 1
			},
		},
		{
			name: "deleted directories",
			mutate: func(r *cleaner.DryRunReport) {
				r.DeletedDirs = 1
			},
		},
		{
			name: "reclaimed bytes",
			mutate: func(r *cleaner.DryRunReport) {
				r.ReclaimedBytes = 1024
			},
		},
		{
			name: "missing target",
			mutate: func(r *cleaner.DryRunReport) {
				r.Targets = r.Targets[:1]
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			candidate := m

			report := *m.cleanup.dryRun

			report.Targets = slices.Clone(
				m.cleanup.dryRun.Targets,
			)

			tt.mutate(&report)

			candidate.cleanup.dryRun = &report

			if candidate.cleanup.canConfirm() {
				t.Fatal("inconsistent report accepted")
			}

			candidate, _ = dispatchCleanupMessage(
				t,
				candidate,
				tea.KeyMsg{Type: tea.KeyEnter},
			)

			if candidate.cleanup.phase !=
				cleanupDryRunReview {

				t.Fatal("invalid report opened confirmation")
			}
		})
	}
}

func TestCleanupIntegrationConfirmationBack(
	t *testing.T,
) {
	m, _ := verifiedIntegrationCleanup(t)

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEnter},
	)

	m, _ = dispatchCleanupMessage(
		t,
		m,
		cleanupRuneKey("CLEAN"),
	)

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEsc},
	)

	if m.cleanup.confirmation != "" ||
		m.cleanup.phase != cleanupDryRunReview ||
		m.cleanup.reviewOffset != 0 {

		t.Fatal("confirmation state was retained")
	}

	m, _ = dispatchCleanupMessage(
		t,
		m,
		tea.KeyMsg{Type: tea.KeyEsc},
	)

	if m.cleanup.manifest != nil ||
		m.cleanup.dryRun != nil ||
		m.cleanup.phase != cleanupPlanReview {

		t.Fatal("stale verification state was retained")
	}
}

func TestCleanupDisplayPath(t *testing.T) {
	normal := `D:\projects\node_modules`

	if cleanupDisplayPath(normal) != normal {
		t.Fatal("normal path was altered")
	}

	unsafe := "D:\\projects\\hidden\u202ename"

	got := cleanupDisplayPath(unsafe)

	if strings.ContainsRune(got, '\u202e') {
		t.Fatal("unsafe directional character was retained")
	}

	if !strings.Contains(got, `\u202e`) {
		t.Fatal("unsafe character was silently hidden")
	}
}
