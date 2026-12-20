package tui

import (
	"strings"
	"testing"

	"github.com/blitzbugg/winzclean/internal/analyzer"
	"github.com/blitzbugg/winzclean/internal/scanner"
	tea "github.com/charmbracelet/bubbletea"
)

func intelligenceTestModel() model {
	return model{
		screen:             screenExplorer,
		width:              120,
		height:             40,
		intelligenceEngine: analyzer.NewAnalyzer(),
		discoveryEngine:    analyzer.NewDiscoveryEngine(),

		scanResult: &scanner.Result{
			Path:       `D:\projects`,
			TotalBytes: 6000,
			Complete:   true,

			Entries: []scanner.Entry{
				{
					Name:  "node_modules",
					Path:  `D:\projects\node_modules`,
					Size:  3000,
					IsDir: true,
				},
				{
					Name:  ".pnpm-store",
					Path:  `D:\projects\.pnpm-store`,
					Size:  2000,
					IsDir: true,
				},
				{
					Name:  "custom",
					Path:  `D:\projects\custom`,
					Size:  1000,
					IsDir: true,
				},
			},
		},
	}
}

func TestSelectedAssessment(t *testing.T) {
	m := intelligenceTestModel()

	got, ok := m.selectedAssessment()

	if !ok {
		t.Fatal("expected selected assessment")
	}

	if got.Classification.RuleID !=
		"developer.node-modules" {

		t.Fatal("incorrect classification")
	}

	if got.EffectiveRisk != analyzer.RiskModerate {
		t.Fatal("incorrect risk")
	}
}

func TestSelectedAssessmentRespectsSearch(t *testing.T) {
	m := intelligenceTestModel()

	m.searchQuery = "pnpm"

	got, ok := m.selectedAssessment()

	if !ok {
		t.Fatal("expected selected assessment")
	}

	if got.Classification.RuleID != "cache.pnpm" {
		t.Fatal("assessment ignored active search")
	}
}

func TestSelectedAssessmentEmpty(t *testing.T) {
	m := intelligenceTestModel()

	m.searchQuery = "no-matching-entry"

	if _, ok := m.selectedAssessment(); ok {
		t.Fatal("unexpected assessment")
	}
}

func TestOpenIntelligence(t *testing.T) {
	m := intelligenceTestModel()

	next, _ := m.openIntelligence()
	got := next.(model)

	if !got.showIntelligence {
		t.Fatal("intelligence overlay did not open")
	}

	view := got.viewIntelligence()

	if !strings.Contains(view, "Storage Intelligence") {
		t.Fatal("missing intelligence heading")
	}

	if !strings.Contains(view, "Node.js dependencies") {
		t.Fatal("missing classification")
	}
}

func TestOpenOpportunities(t *testing.T) {
	m := intelligenceTestModel()

	next, _ := m.openOpportunities()
	got := next.(model)

	if !got.showOpportunities {
		t.Fatal("opportunity overlay did not open")
	}

	if got.opportunityError != nil {
		t.Fatal(got.opportunityError)
	}

	if got.opportunityCount() != 2 {
		t.Fatal("expected two opportunities")
	}

	if got.opportunityReport.OpportunityBytes != 5000 {
		t.Fatal("incorrect opportunity bytes")
	}

	if got.opportunityReport.UnknownBytes != 1000 {
		t.Fatal("incorrect unknown bytes")
	}
}

func TestOpportunityDiscoveryIgnoresExplorerFilter(t *testing.T) {
	m := intelligenceTestModel()

	m.searchQuery = "custom"

	next, _ := m.openOpportunities()
	got := next.(model)

	if got.opportunityCount() != 2 {
		t.Fatal("discovery used filtered entries")
	}
}

func TestOpportunityNavigation(t *testing.T) {
	m := intelligenceTestModel()

	next, _ := m.openOpportunities()
	m = next.(model)

	next, _ = m.updateOpportunities(
		tea.KeyMsg{Type: tea.KeyDown},
	)

	m = next.(model)

	if m.opportunityCursor != 1 {
		t.Fatal("down navigation failed")
	}

	next, _ = m.updateOpportunities(
		tea.KeyMsg{Type: tea.KeyDown},
	)

	m = next.(model)

	if m.opportunityCursor != 1 {
		t.Fatal("cursor exceeded list bounds")
	}

	next, _ = m.updateOpportunities(
		tea.KeyMsg{Type: tea.KeyHome},
	)

	m = next.(model)

	if m.opportunityCursor != 0 {
		t.Fatal("home navigation failed")
	}
}

func TestOpportunityDetails(t *testing.T) {
	m := intelligenceTestModel()

	next, _ := m.openOpportunities()
	m = next.(model)

	next, _ = m.updateOpportunities(
		tea.KeyMsg{Type: tea.KeyEnter},
	)

	m = next.(model)

	if !m.showOpportunityDetails {
		t.Fatal("details did not open")
	}

	view := m.viewOpportunityDetails()

	if !strings.Contains(view, "RECOMMENDATION") {
		t.Fatal("missing recommendation")
	}

	next, _ = m.updateOpportunities(
		tea.KeyMsg{Type: tea.KeyEsc},
	)

	m = next.(model)

	if m.showOpportunityDetails {
		t.Fatal("details did not close")
	}

	if !m.showOpportunities {
		t.Fatal("opportunity list should remain open")
	}
}

func TestCloseOpportunitiesPreservesExplorer(t *testing.T) {
	m := intelligenceTestModel()

	m.searchQuery = "pnpm"
	m.sortMode = sortByName
	m.sortAscending = true
	m.entryFilter = filterDirectories

	originalResult := m.scanResult

	next, _ := m.openOpportunities()
	m = next.(model)

	next, _ = m.updateOpportunities(
		tea.KeyMsg{Type: tea.KeyEsc},
	)

	m = next.(model)

	if m.showOpportunities {
		t.Fatal("overlay did not close")
	}

	if m.searchQuery != "pnpm" ||
		m.sortMode != sortByName ||
		!m.sortAscending ||
		m.entryFilter != filterDirectories {

		t.Fatal("explorer state was modified")
	}

	if m.scanResult != originalResult {
		t.Fatal("scan result was replaced")
	}

	if m.opportunityReport != nil {
		t.Fatal("closed report was retained")
	}
}

func TestOpportunityEmptyResult(t *testing.T) {
	m := intelligenceTestModel()

	m.scanResult = &scanner.Result{
		Path:     `D:\empty`,
		Complete: true,
	}

	next, _ := m.openOpportunities()
	m = next.(model)

	if m.opportunityCount() != 0 {
		t.Fatal("expected empty opportunity list")
	}

	view := m.viewOpportunities()

	if !strings.Contains(view, "No cleanup opportunities") {
		t.Fatal("missing empty state")
	}

	next, _ = m.updateOpportunities(
		tea.KeyMsg{Type: tea.KeyEnter},
	)

	m = next.(model)

	if m.showOpportunityDetails {
		t.Fatal("opened details for empty list")
	}
}

func TestOpportunityPartialScan(t *testing.T) {
	m := intelligenceTestModel()

	m.scanResult.Complete = false
	m.scanResult.Skipped = 7

	next, _ := m.openOpportunities()
	m = next.(model)

	view := m.viewOpportunities()

	if !strings.Contains(view, "Partial scan") {
		t.Fatal("missing partial scan warning")
	}
}

func TestOpportunityDiscoveryError(t *testing.T) {
	m := intelligenceTestModel()

	m.scanResult.TotalBytes = 999999

	next, _ := m.openOpportunities()
	m = next.(model)

	if m.opportunityError == nil {
		t.Fatal("expected discovery error")
	}

	if !strings.Contains(
		m.viewOpportunities(),
		"Opportunity discovery failed",
	) {
		t.Fatal("missing error view")
	}
}

func TestIntelligenceProtection(t *testing.T) {
	m := intelligenceTestModel()

	m.scanResult = &scanner.Result{
		Path:       `D:\`,
		TotalBytes: 1000,
		Complete:   true,

		Entries: []scanner.Entry{
			{
				Name:  "Windows",
				Path:  `D:\Windows`,
				Size:  1000,
				IsDir: true,
			},
		},
	}

	got, ok := m.selectedAssessment()

	if !ok {
		t.Fatal("missing assessment")
	}

	if !got.Protection.Blocked {
		t.Fatal("Windows protection was lost")
	}

	if got.EffectiveRisk != analyzer.RiskProtected {
		t.Fatal("incorrect effective risk")
	}
}

func TestWrapIntelligenceText(t *testing.T) {
	got := wrapIntelligenceText("abcdefghij", 5)

	if got != "abcde\nfghij" {
		t.Fatalf("unexpected wrapping: %q", got)
	}
}

func TestCleanupMethodLabels(t *testing.T) {
	tests := map[analyzer.CleanupMethod]string{
		analyzer.MethodManualReview: "Manual review",
		analyzer.MethodToolManaged:  "Tool managed",
		analyzer.MethodAppManaged:   "Application managed",
		analyzer.MethodWindows:      "Windows managed",
	}

	for method, want := range tests {
		if got := cleanupMethodLabel(method); got != want {
			t.Errorf(
				"method %q: got %q, want %q",
				method,
				got,
				want,
			)
		}
	}
}
