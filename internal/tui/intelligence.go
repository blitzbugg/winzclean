package tui

import (
	"fmt"
	"strings"

	"github.com/blitzbugg/winzclean/internal/analyzer"
	"github.com/blitzbugg/winzclean/internal/scanner"
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m model) selectedEntry() (scanner.Entry, bool) {
	entries := m.visibleEntries()

	if m.explorerCursor < 0 ||
		m.explorerCursor >= len(entries) {

		return scanner.Entry{}, false
	}

	return entries[m.explorerCursor], true
}

func (m model) selectedAssessment() (analyzer.Assessment, bool) {
	entry, ok := m.selectedEntry()

	if !ok || m.intelligenceEngine == nil {
		return analyzer.Assessment{}, false
	}

	return m.intelligenceEngine.Assess(entry), true
}

func (m model) openIntelligence() (tea.Model, tea.Cmd) {
	if _, ok := m.selectedAssessment(); !ok {
		return m, nil
	}

	m.showIntelligence = true

	return m, nil
}

func (m model) openOpportunities() (tea.Model, tea.Cmd) {
	if m.scanResult == nil {
		return m, nil
	}

	if m.discoveryEngine == nil {
		m.discoveryEngine = analyzer.NewDiscoveryEngine()
	}

	m.opportunityReport, m.opportunityError =
		m.discoveryEngine.Discover(m.scanResult)

	m.opportunityCursor = 0
	m.opportunityOffset = 0
	m.showOpportunities = true
	m.showOpportunityDetails = false

	return m, nil
}

func (m *model) closeOpportunities() {
	m.showOpportunities = false
	m.showOpportunityDetails = false
	m.opportunityReport = nil
	m.opportunityError = nil
	m.opportunityCursor = 0
	m.opportunityOffset = 0
	if m.cleanup.active {
		m.closeCleanup()
	}
}

func (m model) opportunityCount() int {
	if m.opportunityReport == nil {
		return 0
	}

	return len(m.opportunityReport.Opportunities)
}

func (m model) selectedOpportunity() (analyzer.Opportunity, bool) {
	if m.opportunityReport == nil ||
		m.opportunityCursor < 0 ||
		m.opportunityCursor >= m.opportunityCount() {

		return analyzer.Opportunity{}, false
	}

	return m.opportunityReport.
		Opportunities[m.opportunityCursor], true
}

func (m model) opportunityVisibleRows() int {
	width := max(1, m.width-4)
	height := max(1, m.height-2)

	headerHeight := lipgloss.Height(
		m.renderOpportunityHeader(width),
	)

	footerHeight := lipgloss.Height(
		m.renderOpportunityFooter(width),
	)

	return max(
		1,
		height-headerHeight-footerHeight-2,
	)
}

func (m *model) adjustOpportunityOffset() {
	count := m.opportunityCount()

	if count == 0 {
		m.opportunityCursor = 0
		m.opportunityOffset = 0
		return
	}

	rows := m.opportunityVisibleRows()

	m.opportunityCursor = max(
		0,
		min(m.opportunityCursor, count-1),
	)

	if m.opportunityCursor < m.opportunityOffset {
		m.opportunityOffset = m.opportunityCursor
	}

	if m.opportunityCursor >= m.opportunityOffset+rows {
		m.opportunityOffset =
			m.opportunityCursor - rows + 1
	}

	m.opportunityOffset = max(
		0,
		min(m.opportunityOffset, max(0, count-rows)),
	)
}

func (m model) updateOpportunities(
	msg tea.KeyMsg,
) (tea.Model, tea.Cmd) {

	if key.Matches(msg, keys.Quit) {
		m.cancelScan()
		return m, tea.Quit
	}

	if m.showOpportunityDetails {
		if key.Matches(msg, keys.Back) {
			m.showOpportunityDetails = false
		}

		return m, nil
	}

	if key.Matches(msg, keys.Back) ||
		msg.String() == "c" {

		m.closeOpportunities()

		return m, nil
	}

	if msg.String() == "b" {
		m.openCleanup()

		return m, nil
	}

	switch {
	case key.Matches(msg, keys.Up):
		m.opportunityCursor--

	case key.Matches(msg, keys.Down):
		m.opportunityCursor++

	case key.Matches(msg, keys.Home):
		m.opportunityCursor = 0

	case key.Matches(msg, keys.End):
		m.opportunityCursor =
			m.opportunityCount() - 1

	case key.Matches(msg, keys.PageUp):
		m.opportunityCursor -=
			m.opportunityVisibleRows()

	case key.Matches(msg, keys.PageDown):
		m.opportunityCursor +=
			m.opportunityVisibleRows()

	case key.Matches(msg, keys.Enter):
		if _, ok := m.selectedOpportunity(); ok {
			m.showOpportunityDetails = true
		}
	}

	m.adjustOpportunityOffset()

	return m, nil
}

func renderRisk(risk analyzer.Risk) string {
	switch risk {
	case analyzer.RiskProtected:
		return errorStyle.Render("Protected")

	case analyzer.RiskHigh:
		return warningStyle.Render("High")

	case analyzer.RiskModerate:
		return warningStyle.Render("Moderate")

	case analyzer.RiskLow:
		return textStyle.Render("Low")

	default:
		return mutedStyle.Render("Unknown")
	}
}

func cleanupMethodLabel(method analyzer.CleanupMethod) string {
	switch method {
	case analyzer.MethodToolManaged:
		return "Tool managed"

	case analyzer.MethodAppManaged:
		return "Application managed"

	case analyzer.MethodWindows:
		return "Windows managed"

	default:
		return "Manual review"
	}
}

func (m model) renderOpportunityHeader(width int) string {
	lines := []string{
		titleStyle.Render("WINZCLEAN"),
		accentStyle.Render("Cleanup Opportunities"),
	}

	if m.opportunityReport == nil {
		return strings.Join(lines, "\n")
	}

	report := m.opportunityReport

	lines = append(
		lines,
		mutedStyle.Render(
			truncateText(report.Path, width),
		),
		"",
		textStyle.Render(
			truncateText(
				"Scanned: "+formatBytes(report.TotalBytes),
				width,
			),
		),
		accentStyle.Render(
			truncateText(
				fmt.Sprintf(
					"Review candidates: %s (%.1f%%)",
					formatBytes(report.OpportunityBytes),
					report.OpportunityPercentage(),
				),
				width,
			),
		),
	)

	if width >= 65 {
		lines = append(
			lines,
			mutedStyle.Render(
				truncateText(
					fmt.Sprintf(
						"Protected: %s | Other recognized: %s",
						formatBytes(report.ProtectedBytes),
						formatBytes(report.RecognizedBytes),
					),
					width,
				),
			),
			mutedStyle.Render(
				"Unclassified: "+
					formatBytes(report.UnknownBytes),
			),
		)
	} else {
		lines = append(
			lines,
			mutedStyle.Render(
				"Protected: "+
					formatBytes(report.ProtectedBytes),
			),
			mutedStyle.Render(
				"Other recognized: "+
					formatBytes(report.RecognizedBytes),
			),
			mutedStyle.Render(
				"Unclassified: "+
					formatBytes(report.UnknownBytes),
			),
		)
	}

	if !report.ScanComplete {
		lines = append(
			lines,
			warningStyle.Render(
				truncateText(
					fmt.Sprintf(
						"Partial scan - %d skipped",
						report.Skipped,
					),
					width,
				),
			),
		)
	}

	return strings.Join(lines, "\n")
}

func (m model) renderOpportunityFooter(width int) string {
	count := m.opportunityCount()

	position := fmt.Sprintf(
		"%d opportunities",
		count,
	)

	if count > 0 {
		position = fmt.Sprintf(
			"%d/%d opportunities",
			m.opportunityCursor+1,
			count,
		)
	}

	return strings.Join([]string{
		mutedStyle.Render(position),
		warningStyle.Render(
			truncateText(
				"Logical sizes only. Review before cleanup.",
				width,
			),
		),
		mutedStyle.Render(
			truncateText(
				"Enter Details | b Plan | Esc Back | q Quit",
				width,
			),
		),
	}, "\n")
}

func (m model) renderOpportunityList(width int) string {
	if m.opportunityCount() == 0 {
		return mutedStyle.Render(
			"No cleanup opportunities in this directory.",
		)
	}

	sizeWidth := 11
	nameWidth := max(1, width-sizeWidth-1)

	lines := []string{
		explorerHeadingStyle.Render(
			padRight("OPPORTUNITY", nameWidth) +
				" " +
				padLeft("SIZE", sizeWidth),
		),
	}

	end := min(
		m.opportunityCount(),
		m.opportunityOffset+
			m.opportunityVisibleRows(),
	)

	for i := m.opportunityOffset; i < end; i++ {
		opportunity :=
			m.opportunityReport.Opportunities[i]

		prefix := "  "

		if i == m.opportunityCursor {
			prefix = "❯ "
		}

		name := truncateText(
			prefix+opportunity.Name,
			nameWidth,
		)

		line := padRight(name, nameWidth) +
			" " +
			padLeft(
				formatBytes(opportunity.LogicalBytes),
				sizeWidth,
			)

		if i == m.opportunityCursor {
			line = explorerSelectedStyle.Render(line)
		} else {
			line = textStyle.Render(line)
		}

		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

func (m model) viewOpportunities() string {
	width := max(1, m.width-4)

	if m.opportunityError != nil {
		return strings.Join([]string{
			titleStyle.Render("WINZCLEAN"),
			errorStyle.Render("Opportunity discovery failed"),
			"",
			wrapIntelligenceText(
				m.opportunityError.Error(),
				width,
			),
			"",
			mutedStyle.Render("Esc Back"),
		}, "\n")
	}

	if m.showOpportunityDetails {
		return m.viewOpportunityDetails()
	}

	return strings.Join([]string{
		m.renderOpportunityHeader(width),
		"",
		m.renderOpportunityList(width),
		m.renderOpportunityFooter(width),
	}, "\n")
}

func (m model) viewOpportunityDetails() string {
	opportunity, ok := m.selectedOpportunity()

	if !ok {
		return mutedStyle.Render(
			"No opportunity selected. Esc Back",
		)
	}

	width := max(1, m.width-4)

	lines := []string{
		titleStyle.Render("WINZCLEAN"),
		accentStyle.Render("Opportunity Details"),
		"",
		textStyle.Render(
			wrapIntelligenceText(opportunity.Name, width),
		),
		mutedStyle.Render(
			wrapIntelligenceText(opportunity.Path, width),
		),
		"",
		"Category: " + string(opportunity.Category),
		"Risk: " + renderRisk(opportunity.Risk),
		"Logical size: " +
			formatBytes(opportunity.LogicalBytes),
		"Method: " +
			cleanupMethodLabel(opportunity.Method),
		"",
		explorerHeadingStyle.Render("DESCRIPTION"),
		wrapIntelligenceText(
			opportunity.Description,
			width,
		),
		"",
		explorerHeadingStyle.Render("RECOMMENDATION"),
		wrapIntelligenceText(
			opportunity.Recommendation,
			width,
		),
		"",
		warningStyle.Render(
			"Review only. Deletion is not authorized.",
		),
		mutedStyle.Render("Esc Back"),
	}

	return strings.Join(lines, "\n")
}

func (m model) viewIntelligence() string {
	assessment, ok := m.selectedAssessment()

	if !ok {
		return mutedStyle.Render(
			"No entry selected. Esc Back",
		)
	}

	width := max(1, m.width-4)
	classification := assessment.Classification
	protection := assessment.Protection

	protectionStatus := mutedStyle.Render(
		"No matching protection rule",
	)

	if protection.Blocked {
		protectionStatus = errorStyle.Render(
			"Blocked (" + string(protection.Level) + ")",
		)
	}

	lines := []string{
		titleStyle.Render("WINZCLEAN"),
		accentStyle.Render("Storage Intelligence"),
		"",
		textStyle.Render(
			wrapIntelligenceText(
				classification.Name,
				width,
			),
		),
		mutedStyle.Render(
			wrapIntelligenceText(
				assessment.Entry.Path,
				width,
			),
		),
		"",
		"Category: " + string(classification.Category),
		"Risk: " + renderRisk(assessment.EffectiveRisk),
		"Logical size: " +
			formatBytes(assessment.Entry.Size),
		"Protection: " + protectionStatus,
		"",
		explorerHeadingStyle.Render("DESCRIPTION"),
		wrapIntelligenceText(
			classification.Description,
			width,
		),
	}

	if protection.Blocked {
		lines = append(
			lines,
			"",
			explorerHeadingStyle.Render("PROTECTION REASON"),
			wrapIntelligenceText(
				protection.Reason,
				width,
			),
		)
	}

	advice := classification.Advice

	if protection.Blocked {
		advice = protection.Advice
	}

	lines = append(
		lines,
		"",
		explorerHeadingStyle.Render("RECOMMENDATION"),
		wrapIntelligenceText(advice, width),
		"",
		warningStyle.Render(
			"Read-only assessment. No deletion authorized.",
		),
		mutedStyle.Render("Esc Back"),
	)

	return strings.Join(lines, "\n")
}

// Wrap plain text while preserving Unicode display widths.
// Also removes terminal control characters from input.
func wrapIntelligenceText(value string, width int) string {
	value = safeTerminalText(value)
	width = max(1, width)

	var lines []string
	var line strings.Builder

	currentWidth := 0

	for _, r := range value {
		runeWidth := lipgloss.Width(string(r))

		if currentWidth+runeWidth > width &&
			line.Len() > 0 {

			lines = append(lines, line.String())
			line.Reset()
			currentWidth = 0
		}

		line.WriteRune(r)
		currentWidth += runeWidth
	}

	if line.Len() > 0 {
		lines = append(lines, line.String())
	}

	return strings.Join(lines, "\n")
}
