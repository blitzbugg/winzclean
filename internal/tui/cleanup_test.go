package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/blitzbugg/winzclean/internal/analyzer"
	"github.com/blitzbugg/winzclean/internal/cleaner"
	"github.com/blitzbugg/winzclean/internal/windows"
)

func testCleanupOpportunities() []analyzer.Opportunity {
	return []analyzer.Opportunity{
		{
			Name:         "node_modules",
			Path:         `D:\projects\app\node_modules`,
			RuleID:       "developer.node-modules",
			LogicalBytes: 1024,
			Category:     analyzer.CategoryDependency,
			Risk:         analyzer.RiskModerate,
			Method:       analyzer.MethodManualReview,
		},
		{
			Name:         "__pycache__",
			Path:         `D:\projects\api\__pycache__`,
			RuleID:       "cache.python-bytecode",
			LogicalBytes: 2048,
			Category:     analyzer.CategoryCache,
			Risk:         analyzer.RiskModerate,
			Method:       analyzer.MethodManualReview,
		},
		{
			Name:         ".pnpm-store",
			Path:         `D:\.pnpm-store`,
			RuleID:       "cache.pnpm",
			LogicalBytes: 4096,
			Category:     analyzer.CategoryCache,
			Risk:         analyzer.RiskModerate,
			Method:       analyzer.MethodToolManaged,
		},
	}
}

func testCleanupModel() *model {
	m := newModel()

	m.width = 120
	m.height = 40

	m.opportunityReport = &analyzer.DiscoveryReport{
		Opportunities: testCleanupOpportunities(),
	}

	m.openCleanup()

	return &m
}

func TestCleanupInitialState(t *testing.T) {
	m := testCleanupModel()

	if !m.cleanup.active {
		t.Fatal("cleanup workflow is inactive")
	}

	if m.cleanup.phase != cleanupSelecting {
		t.Fatal("unexpected initial cleanup phase")
	}

	if m.cleanup.selectedCount() != 0 {
		t.Fatal("targets must not be preselected")
	}

	if len(m.cleanup.opportunities) != 3 {
		t.Fatal("unexpected opportunity count")
	}
}

func TestCleanupToggleSelection(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.toggleSelection(0)

	if m.cleanup.selectedCount() != 1 {
		t.Fatal("target was not selected")
	}

	m.cleanup.toggleSelection(0)

	if m.cleanup.selectedCount() != 0 {
		t.Fatal("target was not deselected")
	}
}

func TestCleanupMultipleSelection(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.toggleSelection(0)
	m.cleanup.toggleSelection(1)

	if m.cleanup.selectedCount() != 2 {
		t.Fatal("multiple selection failed")
	}

	if m.cleanup.selectedBytes() != 3072 {
		t.Fatal("incorrect selected logical bytes")
	}
}

func TestCleanupSelectAll(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.selectAll()

	if m.cleanup.selectedCount() != 3 {
		t.Fatal("select all failed")
	}

	if m.cleanup.selectedBytes() != 7168 {
		t.Fatal("incorrect selected logical size")
	}
}

func TestCleanupClearSelection(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.selectAll()
	m.cleanup.clearSelection()

	if m.cleanup.selectedCount() != 0 ||
		m.cleanup.selectedBytes() != 0 {

		t.Fatal("selection was not cleared")
	}
}

func TestCleanupInvalidSelectionIndex(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.toggleSelection(-1)
	m.cleanup.toggleSelection(999)

	if m.cleanup.selectedCount() != 0 {
		t.Fatal("invalid selection index accepted")
	}
}

func TestCleanupSelectionOrder(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.toggleSelection(2)
	m.cleanup.toggleSelection(0)

	selected := m.cleanup.selectedOpportunities()

	if len(selected) != 2 ||
		selected[0].Name != "node_modules" ||
		selected[1].Name != ".pnpm-store" {

		t.Fatal("selection order is unstable")
	}
}

func TestCleanupSelectionSnapshot(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.toggleSelection(0)

	selected := m.cleanup.selectedOpportunities()
	selected[0].Name = "modified"

	if m.cleanup.opportunities[0].Name == "modified" {
		t.Fatal("selection snapshot modified source")
	}
}

func TestCleanupDiscoverySnapshot(t *testing.T) {
	m := testCleanupModel()

	m.opportunityReport.Opportunities[0].Name =
		"modified"

	if m.cleanup.opportunities[0].Name == "modified" {
		t.Fatal("workflow shares discovery slice")
	}
}

func TestCleanupSelectionInvalidatesPlan(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.plan = &cleaner.Plan{}
	m.cleanup.manifest = &cleaner.Manifest{}
	m.cleanup.dryRun = &cleaner.DryRunReport{}
	m.cleanup.confirmation = "CLEAN"

	m.cleanup.toggleSelection(0)

	if m.cleanup.plan != nil ||
		m.cleanup.manifest != nil ||
		m.cleanup.dryRun != nil ||
		m.cleanup.confirmation != "" {

		t.Fatal("stale cleanup state was retained")
	}
}

func TestCleanupCannotPlanEmptySelection(t *testing.T) {
	m := testCleanupModel()

	cmd := m.startCleanupPlan()

	if cmd != nil {
		t.Fatal("empty selection started planning")
	}

	if m.cleanup.phase != cleanupSelecting {
		t.Fatal("unexpected phase change")
	}
}

func TestCleanupPlanningTransition(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.toggleSelection(0)

	cmd := m.startCleanupPlan()

	defer m.closeCleanup()

	if cmd == nil {
		t.Fatal("planning command was not created")
	}

	if m.cleanup.phase != cleanupPlanning ||
		m.cleanup.cancel == nil {

		t.Fatal("planning state not initialized")
	}
}

func TestCleanupPlanningCancellation(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.toggleSelection(0)
	m.startCleanupPlan()

	id := m.cleanup.requestID

	m.cleanupBack()

	if m.cleanup.phase != cleanupSelecting ||
		m.cleanup.cancel != nil ||
		m.cleanup.requestID == id {

		t.Fatal("planning cancellation failed")
	}
}

func TestCleanupIgnoresStalePlanResult(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.toggleSelection(0)
	m.startCleanupPlan()

	defer m.closeCleanup()

	m.handleCleanupPlan(cleanupPlanMsg{
		id:   m.cleanup.requestID - 1,
		plan: &cleaner.Plan{},
	})

	if m.cleanup.phase != cleanupPlanning ||
		m.cleanup.plan != nil {

		t.Fatal("stale planning result accepted")
	}
}

func TestCleanupAcceptsCurrentPlanResult(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.toggleSelection(0)
	m.startCleanupPlan()

	defer m.closeCleanup()

	plan := &cleaner.Plan{
		ValidatedCount: 1,
	}

	m.handleCleanupPlan(cleanupPlanMsg{
		id:   m.cleanup.requestID,
		plan: plan,
	})

	if m.cleanup.phase != cleanupPlanReview ||
		m.cleanup.plan != plan ||
		m.cleanup.cancel != nil {

		t.Fatal("current plan result not accepted")
	}
}

func TestCleanupPlanningError(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.toggleSelection(0)
	m.startCleanupPlan()

	expected := errors.New("planning failed")

	m.handleCleanupPlan(cleanupPlanMsg{
		id:  m.cleanup.requestID,
		err: expected,
	})

	if m.cleanup.phase != cleanupSelecting ||
		!errors.Is(m.cleanup.err, expected) ||
		m.cleanup.plan != nil {

		t.Fatal("planning error was not handled")
	}
}

func TestCleanupCannotVerifyWithoutValidatedTargets(
	t *testing.T,
) {
	m := testCleanupModel()

	m.cleanup.phase = cleanupPlanReview
	m.cleanup.plan = &cleaner.Plan{
		RejectedCount:       1,
		RecommendationCount: 1,
	}

	if m.cleanup.canVerify() {
		t.Fatal("unvalidated plan accepted")
	}

	if m.startCleanupDryRun() != nil {
		t.Fatal("unvalidated plan started verification")
	}
}

func TestCleanupVerificationTransition(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.phase = cleanupPlanReview
	m.cleanup.plan = &cleaner.Plan{
		ValidatedCount: 1,
	}

	cmd := m.startCleanupDryRun()

	defer m.closeCleanup()

	if cmd == nil ||
		m.cleanup.phase != cleanupVerifying ||
		m.cleanup.cancel == nil {

		t.Fatal("verification did not start")
	}
}

func TestCleanupVerificationCancellation(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.phase = cleanupPlanReview
	m.cleanup.plan = &cleaner.Plan{
		ValidatedCount: 1,
	}

	m.startCleanupDryRun()

	id := m.cleanup.requestID

	m.cleanupBack()

	if m.cleanup.phase != cleanupPlanReview ||
		m.cleanup.cancel != nil ||
		m.cleanup.requestID == id ||
		m.cleanup.manifest != nil ||
		m.cleanup.dryRun != nil {

		t.Fatal("verification cancellation failed")
	}

	if m.cleanup.plan == nil {
		t.Fatal("cancellation discarded valid plan")
	}
}

func TestCleanupIgnoresStaleDryRunResult(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.phase = cleanupPlanReview
	m.cleanup.plan = &cleaner.Plan{
		ValidatedCount: 1,
	}

	m.startCleanupDryRun()

	defer m.closeCleanup()

	m.handleCleanupDryRun(cleanupDryRunMsg{
		id:       m.cleanup.requestID - 1,
		manifest: &cleaner.Manifest{},
		report:   &cleaner.DryRunReport{},
	})

	if m.cleanup.phase != cleanupVerifying ||
		m.cleanup.manifest != nil ||
		m.cleanup.dryRun != nil {

		t.Fatal("stale verification result accepted")
	}
}

func TestCleanupVerificationError(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.phase = cleanupPlanReview
	m.cleanup.plan = &cleaner.Plan{
		ValidatedCount: 1,
	}

	m.startCleanupDryRun()

	expected := errors.New("verification failed")

	m.handleCleanupDryRun(cleanupDryRunMsg{
		id:  m.cleanup.requestID,
		err: expected,
	})

	if m.cleanup.phase != cleanupPlanReview ||
		!errors.Is(m.cleanup.err, expected) ||
		m.cleanup.manifest != nil ||
		m.cleanup.dryRun != nil {

		t.Fatal("verification error was not handled")
	}
}

func TestCleanupConfirmationRequiresVerification(
	t *testing.T,
) {
	m := testCleanupModel()

	m.cleanup.phase = cleanupConfirming
	m.cleanup.confirmation = "CLEAN"

	if m.cleanup.confirmationValid() {
		t.Fatal("confirmation accepted without verification")
	}

	m.updateCleanup(tea.KeyMsg{
		Type: tea.KeyEnter,
	})

	if m.cleanup.phase == cleanupConfirmed {
		t.Fatal("unverified cleanup was confirmed")
	}
}

func TestCleanupConfirmationPhrase(t *testing.T) {
	tests := []struct {
		value string
		valid bool
	}{
		{"CLEAN", true},
		{"clean", false},
		{"Clean", false},
		{"CLEAN ", false},
		{" CLEAN", false},
		{"", false},
		{"DELETE", false},
	}

	for _, tt := range tests {
		if cleanupConfirmationMatches(tt.value) != tt.valid {
			t.Fatalf(
				"unexpected confirmation result for %q",
				tt.value,
			)
		}
	}
}

func TestCleanupConfirmationInput(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.phase = cleanupConfirming

	m.updateCleanup(tea.KeyMsg{
		Type:  tea.KeyRunes,
		Runes: []rune("CLEAN"),
	})

	if m.cleanup.confirmation != "CLEAN" {
		t.Fatal("confirmation input failed")
	}

	m.updateCleanup(tea.KeyMsg{
		Type: tea.KeyBackspace,
	})

	if m.cleanup.confirmation != "CLEA" {
		t.Fatal("backspace failed")
	}

	m.updateCleanup(tea.KeyMsg{
		Type: tea.KeyCtrlU,
	})

	if m.cleanup.confirmation != "" {
		t.Fatal("confirmation clear failed")
	}
}

func TestCleanupConfirmationInputLimit(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.phase = cleanupConfirming

	m.updateCleanup(tea.KeyMsg{
		Type:  tea.KeyRunes,
		Runes: []rune("CLEANMORE"),
	})

	if m.cleanup.confirmation != "" {
		t.Fatal("oversized confirmation input accepted")
	}
}

func TestCleanupBackClearsConfirmation(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.phase = cleanupConfirming
	m.cleanup.confirmation = "CLEAN"

	m.cleanupBack()

	if m.cleanup.phase != cleanupDryRunReview ||
		m.cleanup.confirmation != "" {

		t.Fatal("confirmation was not cleared")
	}
}

func TestCleanupCloseInvalidatesRequests(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.toggleSelection(0)
	m.startCleanupPlan()

	oldID := m.cleanup.requestID

	m.closeCleanup()

	if m.cleanup.active ||
		m.cleanup.cancel != nil ||
		m.cleanup.requestID == oldID {

		t.Fatal("cleanup session was not reset")
	}

	m.openCleanup()

	if m.cleanup.requestID == oldID {
		t.Fatal("request generation was reused")
	}

	m.handleCleanupPlan(cleanupPlanMsg{
		id:   oldID,
		plan: &cleaner.Plan{},
	})

	if m.cleanup.plan != nil {
		t.Fatal("old session result accepted")
	}
}

func TestCleanupSelectionNavigation(t *testing.T) {
	m := testCleanupModel()

	m.updateCleanup(tea.KeyMsg{
		Type: tea.KeyDown,
	})

	if m.cleanup.cursor != 1 {
		t.Fatal("down navigation failed")
	}

	m.updateCleanup(tea.KeyMsg{
		Type: tea.KeyUp,
	})

	if m.cleanup.cursor != 0 {
		t.Fatal("up navigation failed")
	}
}

func TestCleanupCursorBounds(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.cursor = -100
	m.adjustCleanupOffset()

	if m.cleanup.cursor != 0 {
		t.Fatal("negative cursor was not clamped")
	}

	m.cleanup.cursor = 100
	m.adjustCleanupOffset()

	if m.cleanup.cursor != 2 {
		t.Fatal("cursor exceeded opportunity count")
	}
}

// createCleanupTestOpportunity creates a real,
// isolated cleanup candidate.
//
// Canonical paths avoid Windows short-name aliases
// in the temporary directory.
func createCleanupTestOpportunity(
	t *testing.T,
) analyzer.Opportunity {
	t.Helper()

	temp := t.TempDir()

	metadata, err := windows.InspectPath(temp)

	if err != nil {
		t.Fatal(err)
	}

	if metadata.CanonicalPath == "" ||
		metadata.IsReparsePoint() {

		t.Fatal("unsafe temporary directory")
	}

	root := filepath.Join(
		metadata.CanonicalPath,
		"node_modules",
	)

	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(root, "index.js")

	if err := os.WriteFile(
		file,
		make([]byte, 1024),
		0644,
	); err != nil {

		t.Fatal(err)
	}

	return analyzer.Opportunity{
		Name:         "node_modules",
		Path:         root,
		RuleID:       "developer.node-modules",
		Category:     analyzer.CategoryDependency,
		Risk:         analyzer.RiskModerate,
		LogicalBytes: 1024,
		Method:       analyzer.MethodManualReview,
	}
}

func TestCleanupReadOnlyWorkflow(t *testing.T) {
	opportunity := createCleanupTestOpportunity(t)

	m := testCleanupModel()

	m.cleanup.opportunities = []analyzer.Opportunity{
		opportunity,
	}

	m.cleanup.toggleSelection(0)

	// Execute the command directly in the test.
	// Production Bubble Tea runs it asynchronously.
	m.startCleanupPlan()

	planMsg := runCleanupPlan(
		context.Background(),
		m.cleanup.requestID,
		m.cleanup.selectedOpportunities(),
	)().(cleanupPlanMsg)

	if planMsg.err != nil {
		t.Fatal(planMsg.err)
	}

	m.handleCleanupPlan(planMsg)

	if !m.cleanup.canVerify() {
		t.Fatal("valid test target was rejected")
	}

	m.startCleanupDryRun()

	dryRunMsg := runCleanupDryRun(
		context.Background(),
		m.cleanup.requestID,
		m.cleanup.plan,
	)().(cleanupDryRunMsg)

	if dryRunMsg.err != nil {
		t.Fatal(dryRunMsg.err)
	}

	m.handleCleanupDryRun(dryRunMsg)

	if !m.cleanup.canConfirm() {
		t.Fatal("verified manifest was rejected")
	}

	m.updateCleanup(tea.KeyMsg{
		Type: tea.KeyEnter,
	})

	if m.cleanup.phase != cleanupConfirming {
		t.Fatal("confirmation screen did not open")
	}

	m.updateCleanup(tea.KeyMsg{
		Type:  tea.KeyRunes,
		Runes: []rune("CLEAN"),
	})

	m.updateCleanup(tea.KeyMsg{
		Type: tea.KeyEnter,
	})

	if m.cleanup.phase != cleanupConfirmed {
		t.Fatal("confirmation was not acknowledged")
	}

	// Confirmation must not perform any deletion.
	content, err := os.ReadFile(
		filepath.Join(
			opportunity.Path,
			"index.js",
		),
	)

	if err != nil || len(content) != 1024 {
		t.Fatal("read-only workflow modified filesystem")
	}

	if m.cleanup.dryRun.DeletedFiles != 0 ||
		m.cleanup.dryRun.DeletedDirs != 0 ||
		m.cleanup.dryRun.ReclaimedBytes != 0 {

		t.Fatal("dry run reported destructive changes")
	}
}

func TestCleanupDryRunRejectsChangedTarget(t *testing.T) {
	opportunity := createCleanupTestOpportunity(t)

	ctx := context.Background()

	plan, err := cleaner.NewPlanner().Build(
		ctx,
		[]analyzer.Opportunity{opportunity},
	)

	if err != nil {
		t.Fatal(err)
	}

	if !plan.HasValidatedTargets() {
		t.Fatal("test target was not validated")
	}

	// Change the filesystem after planning.
	extra := filepath.Join(
		opportunity.Path,
		"unexpected.js",
	)

	if err := os.WriteFile(
		extra,
		make([]byte, 512),
		0644,
	); err != nil {

		t.Fatal(err)
	}

	msg := runCleanupDryRun(
		ctx,
		1,
		plan,
	)().(cleanupDryRunMsg)

	if msg.err == nil &&
		msg.report != nil &&
		msg.report.AllVerified() {

		t.Fatal("changed cleanup target was accepted")
	}

	if _, err := os.Stat(extra); err != nil {
		t.Fatal("unexpected file was removed")
	}

	if _, err := os.Stat(
		filepath.Join(opportunity.Path, "index.js"),
	); err != nil {

		t.Fatal("original file was removed")
	}
}

func TestCleanupCancelledPlanningCommand(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	msg := runCleanupPlan(
		ctx,
		1,
		testCleanupOpportunities(),
	)().(cleanupPlanMsg)

	if !errors.Is(msg.err, context.Canceled) {
		t.Fatal("cancelled planning command was accepted")
	}
}

func TestCleanupCancelledDryRunCommand(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	msg := runCleanupDryRun(
		ctx,
		1,
		&cleaner.Plan{},
	)().(cleanupDryRunMsg)

	if !errors.Is(msg.err, context.Canceled) {
		t.Fatal("cancelled dry run was accepted")
	}
}

func TestCleanupViewRendering(t *testing.T) {
	m := testCleanupModel()

	m.cleanup.toggleSelection(0)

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

		if view := m.viewCleanup(); view == "" {
			t.Fatalf(
				"empty cleanup view for phase %d",
				phase,
			)
		}
	}
}
