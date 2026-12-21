package tui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/blitzbugg/winzclean/internal/cleaner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	cleanupHeaderRows = 4
	cleanupFooterRows = 3
)

func (m model) cleanupWidth() int {
	return max(1, m.width-4)
}

func (m model) cleanupVisibleRows() int {
	return max(
		1,
		m.height-2-cleanupHeaderRows-cleanupFooterRows,
	)
}

func (m model) cleanupDetailsMode() bool {
	return m.cleanup.detailsOpen ||
		m.cleanup.phase == cleanupConfirming ||
		m.cleanup.phase == cleanupExecuteConfirm ||
		m.cleanup.phase == cleanupExecutionResult
}

// Preserve normal Windows paths. Escape unusual,
// non-printable characters rather than hiding them.
func cleanupDisplayPath(path string) string {
	for _, r := range path {
		if !unicode.IsPrint(r) {
			return strconv.Quote(path)
		}
	}

	return path
}

func (m model) cleanupReviewLines() []string {
	s := &m.cleanup
	width := m.cleanupWidth()

	lines := make([]string, 0)

	add := func(value string) {
		lines = append(
			lines,
			strings.Split(
				wrapIntelligenceText(value, width),
				"\n",
			)...,
		)
	}

	addPath := func(path string) {
		add("Path:")
		add(cleanupDisplayPath(path))
	}

	if s.phase == cleanupExecutionResult {
		return m.cleanupExecutionResultLines()
	}

	if s.phase == cleanupConfirming ||
		s.phase == cleanupExecuteConfirm {
		if !s.canConfirm() {
			add("Confirmation blocked.")
			add("A fully verified manifest is required.")
			if s.err != nil {
				add(cleanupDisplayPath(s.err.Error()))
			}
			return lines
		}

		report := s.dryRun

		if s.phase == cleanupExecuteConfirm {
			add("PERMANENT CLEANUP")
			add("Files will not go to the Recycle Bin.")
			add("Completed operations cannot be undone.")
		} else {
			add("PROPOSED CLEANUP")
			add("")
			add("Future removal would be permanent.")
		}

		add(fmt.Sprintf(
			"Verified targets: %d",
			report.VerifiedTargets,
		))

		add(fmt.Sprintf(
			"Files: %d",
			report.PlannedFiles,
		))

		add(fmt.Sprintf(
			"Directories: %d",
			report.PlannedDirs,
		))

		add(fmt.Sprintf(
			"Operations: %d",
			report.PlannedOperations,
		))

		add(
			"Logical size: " +
				formatBytes(report.PlannedBytes),
		)

		add(fmt.Sprintf(
			"Advisory targets excluded: %d",
			s.plan.RecommendationCount,
		))

		add("")
		add("VERIFIED TARGETS")
		add("")

		for i, target := range report.Targets {
			add(fmt.Sprintf(
				"Target %d of %d",
				i+1,
				len(report.Targets),
			))

			addPath(target.Path)

			add(fmt.Sprintf(
				"%d files, %d directories",
				target.Files,
				target.Dirs,
			))

			add(
				"Logical size: " +
					formatBytes(target.LogicalBytes),
			)

			add("")
		}

		add("Logical size is not reclaimed space.")
		if s.phase == cleanupExecuteConfirm {
			add("All targets will be verified again.")
			add("Type DELETE and press Enter to execute.")
		} else {
			add("This is a read-only preview.")
			add("No files will be deleted.")
		}

		return lines
	}

	if s.err != nil {
		add("OPERATION ERROR")
		add(s.err.Error())
		add("")
	}

	switch s.phase {
	case cleanupSelecting:
		if s.cursor >= 0 &&
			s.cursor < len(s.opportunities) {

			opportunity := s.opportunities[s.cursor]

			add(opportunity.Name)
			add("")
			addPath(opportunity.Path)

			add("")
			add("Risk: " + string(opportunity.Risk))

			add(
				"Method: " +
					cleanupMethodLabel(opportunity.Method),
			)

			add(
				"Logical size: " +
					formatBytes(opportunity.LogicalBytes),
			)

			add("")
			add("RECOMMENDATION")
			add(opportunity.Recommendation)
		}

	case cleanupPlanReview:
		if s.plan != nil &&
			s.cursor >= 0 &&
			s.cursor < len(s.plan.Targets) {

			target := s.plan.Targets[s.cursor]

			add(target.Name)
			add("")
			addPath(target.Path)

			add("")
			add("Status: " + cleanupTargetStatusLabel(
				target.Status,
			))

			add("Rule: " + target.RuleID)

			add(
				"Logical size: " +
					formatBytes(target.LogicalBytes),
			)

			add("")
			add("VALIDATION RESULT")
			add(target.Reason)
		}

	case cleanupDryRunReview:
		if s.dryRun != nil &&
			s.cursor >= 0 &&
			s.cursor < len(s.dryRun.Targets) {

			target := s.dryRun.Targets[s.cursor]

			addPath(target.Path)
			add("")
			add("Status: " + string(target.Status))

			add(fmt.Sprintf(
				"Files: %d",
				target.Files,
			))

			add(fmt.Sprintf(
				"Directories: %d",
				target.Dirs,
			))

			add(fmt.Sprintf(
				"Operations: %d",
				target.Operations,
			))

			add(
				"Logical size: " +
					formatBytes(target.LogicalBytes),
			)

			add("")
			add("VERIFICATION RESULT")
			add(target.Reason)
		}
	}

	if len(lines) == 0 {
		add("No details available.")
	}

	return lines
}

func (m model) cleanupReviewMaxOffset() int {
	return max(
		0,
		len(m.cleanupReviewLines())-
			m.cleanupVisibleRows(),
	)
}

func (m model) cleanupReviewAtEnd() bool {
	return m.cleanup.reviewOffset >=
		m.cleanupReviewMaxOffset()
}

func (m *model) scrollCleanupReview(
	msg tea.KeyMsg,
) bool {
	s := &m.cleanup

	switch msg.String() {
	case "up":
		s.reviewOffset--

	case "down":
		s.reviewOffset++

	case "home":
		s.reviewOffset = 0

	case "end":
		s.reviewOffset = m.cleanupReviewMaxOffset()

	case "pgup":
		s.reviewOffset -= m.cleanupVisibleRows()

	case "pgdown":
		s.reviewOffset += m.cleanupVisibleRows()

	default:
		return false
	}

	m.adjustCleanupOffset()

	return true
}

func (m model) renderCleanupHeader(width int) string {
	s := &m.cleanup

	heading := cleanupPhaseLabel(s.phase)
	summary := ""
	details := ""

	if s.detailsOpen {
		heading = "Target details"
	}

	switch s.phase {
	case cleanupSelecting:
		summary = fmt.Sprintf(
			"Selected: %d / %d",
			s.selectedCount(),
			len(s.opportunities),
		)

		details = "Logical size: " +
			formatBytes(s.selectedBytes())

	case cleanupPlanReview:
		if s.plan != nil {
			summary = fmt.Sprintf(
				"Validated: %d | Rejected: %d",
				s.plan.ValidatedCount,
				s.plan.RejectedCount,
			)

			details = fmt.Sprintf(
				"Advisory: %d | %s",
				s.plan.RecommendationCount,
				formatBytes(s.plan.ValidatedBytes),
			)
		}

	case cleanupDryRunReview:
		if s.dryRun != nil {
			summary = fmt.Sprintf(
				"Verified: %d | Rejected: %d",
				s.dryRun.VerifiedTargets,
				s.dryRun.RejectedTargets,
			)

			details = fmt.Sprintf(
				"%d operations | %s",
				s.dryRun.PlannedOperations,
				formatBytes(s.dryRun.PlannedBytes),
			)
		}

	case cleanupPlanning, cleanupVerifying:
		summary = "Inspecting filesystem metadata"
		details = "Read-only operation"

	case cleanupConfirming:
		summary = "Review all verified target paths"
		details = "No execution authorization"

	case cleanupConfirmed:
		summary = "Read-only preview completed"
		details = "Execution not started"

	case cleanupExecuteConfirm:
		summary = "Permanent deletion - review paths"
		details = "No Recycle Bin | Cannot undo"

	case cleanupExecuting:
		summary = "Phase: " + string(s.executionProgress.Phase)
		details = "Deletion requests may modify files"
		if s.executionCancelling {
			details = "Cancelling - wait for final report"
		}

	case cleanupExecutionResult:
		summary = "Status: " + m.cleanupExecutionStatus()
		details = "Scan again for updated storage"
	}

	if s.err != nil && s.phase != cleanupExecutionResult {
		if s.phase == cleanupExecuteConfirm {
			details = "Execution blocked - review reason"
		} else {
			details = "Operation failed - p for details"
		}
	}

	return strings.Join([]string{
		titleStyle.Render(
			truncateText("WINZCLEAN", width),
		),
		accentStyle.Render(
			truncateText(heading, width),
		),
		textStyle.Render(
			truncateText(summary, width),
		),
		mutedStyle.Render(
			truncateText(details, width),
		),
	}, "\n")
}

func (m model) cleanupReviewPosition() string {
	total := len(m.cleanupReviewLines())

	start := min(
		total,
		m.cleanup.reviewOffset+1,
	)

	end := min(
		total,
		m.cleanup.reviewOffset+
			m.cleanupVisibleRows(),
	)

	return fmt.Sprintf(
		"Lines %d-%d of %d",
		start,
		end,
		total,
	)
}

func (m model) renderCleanupFooter(width int) string {
	s := &m.cleanup

	first := ""
	second := ""
	third := "Read-only | q Quit"

	switch {
	case s.phase == cleanupExecuting:
		first = "Esc / Ctrl+C / q Cancel"
		second = "Wait until execution finishes"
		third = "Completed actions cannot be undone"

	case s.phase == cleanupExecutionResult:
		first = m.cleanupReviewPosition()
		second = "Up/Down PgUp/PgDn Home/End"
		third = "Enter/Esc Drives | q Quit"

	case s.phase == cleanupExecuteConfirm:
		first = "Type DELETE: " + s.confirmation + "_"
		second = "Up/Down PgUp/PgDn Esc Back"
		switch {
		case !s.canConfirm():
			third = "Execution blocked"
		case !m.cleanupReviewAtEnd():
			third = "Scroll to end before Enter"
		default:
			third = "Enter PERMANENTLY DELETE"
		}

	case s.phase == cleanupConfirming:
		first = "Type CLEAN: " + s.confirmation + "_"
		second = "Up/Down PgUp/PgDn Esc Back"

		switch {
		case !s.canConfirm():
			third = "Confirmation blocked"

		case !m.cleanupReviewAtEnd():
			third = "Scroll to end before Enter"

		default:
			third = "Enter Acknowledge | Read-only"
		}

	case s.detailsOpen:
		first = m.cleanupReviewPosition()
		second = "Up/Down PgUp/PgDn Home/End"
		third = "Esc/p Close | q Quit"

	default:
		switch s.phase {
		case cleanupSelecting:
			first = "Space Toggle | a All | x Clear"
			second = "Enter Plan | p Details | Esc Back"

		case cleanupPlanning, cleanupVerifying:
			first = "Esc / Ctrl+C Cancel"
			second = "Waiting for filesystem inspection"

		case cleanupPlanReview:
			if s.canVerify() {
				first = "Enter Dry run"
			} else {
				first = "Dry run blocked - edit selection"
			}

			second = "p Details | Esc Back"

		case cleanupDryRunReview:
			if s.canConfirm() {
				first = "Enter Confirm preview"
			} else {
				first = "Confirmation blocked"
			}

			second = "p Details | Esc Back"

		case cleanupConfirmed:
			first = "Enter Close | Esc Back"
			second = "d Review permanent deletion"
		}
	}

	return strings.Join([]string{
		mutedStyle.Render(
			truncateText(first, width),
		),
		mutedStyle.Render(
			truncateText(second, width),
		),
		warningStyle.Render(
			truncateText(third, width),
		),
	}, "\n")
}

func cleanupTargetStatusLabel(
	status cleaner.TargetStatus,
) string {
	switch status {
	case cleaner.StatusValidated:
		return "VALIDATED"

	case cleaner.StatusRejected:
		return "REJECTED"

	case cleaner.StatusRecommendation:
		return "ADVISORY"

	default:
		return "UNKNOWN"
	}
}

func (m model) renderCleanupRow(
	index int,
	label string,
	value string,
	width int,
) string {
	prefix := "  "

	if index == m.cleanup.cursor {
		prefix = "> "
	}

	valueWidth := lipgloss.Width(value)
	labelWidth := max(1, width-valueWidth-1)

	line := truncateText(prefix+label, width)

	if value != "" && valueWidth+4 < width {
		line = padRight(
			truncateText(prefix+label, labelWidth),
			labelWidth,
		) + " " + value
	}

	if index == m.cleanup.cursor {
		return explorerSelectedStyle.Render(line)
	}

	return textStyle.Render(line)
}

func (m model) renderCleanupList(width int) []string {
	s := &m.cleanup
	count := m.cleanupItemCount()

	if count == 0 {
		return []string{"No targets available."}
	}

	start := max(
		0,
		min(s.offset, count-1),
	)

	end := min(
		count,
		start+m.cleanupVisibleRows(),
	)

	lines := make([]string, 0, end-start)

	for i := start; i < end; i++ {
		label := ""
		value := ""

		switch s.phase {
		case cleanupSelecting:
			opportunity := s.opportunities[i]

			marker := "[ ] "

			if s.selected[i] {
				marker = "[x] "
			}

			label = marker + opportunity.Name
			value = formatBytes(opportunity.LogicalBytes)

		case cleanupPlanReview:
			target := s.plan.Targets[i]

			label = "[" +
				cleanupTargetStatusLabel(target.Status) +
				"] " + target.Name

			if target.Status == cleaner.StatusValidated {
				value = formatBytes(target.LogicalBytes)
			}

		case cleanupDryRunReview:
			target := s.dryRun.Targets[i]

			status := "REJECTED"

			if target.Status == cleaner.DryRunVerified {
				status = "VERIFIED"
				value = formatBytes(target.LogicalBytes)
			}

			label = "[" + status + "] " +
				cleanupDisplayPath(target.Path)
		}

		lines = append(
			lines,
			m.renderCleanupRow(
				i,
				safeTerminalText(label),
				value,
				width,
			),
		)
	}

	return lines
}

func (m model) renderCleanupBody(width int) []string {
	s := &m.cleanup
	rows := m.cleanupVisibleRows()

	if m.cleanupDetailsMode() {
		lines := m.cleanupReviewLines()

		start := max(
			0,
			min(s.reviewOffset, len(lines)),
		)

		end := min(len(lines), start+rows)

		return lines[start:end]
	}

	switch s.phase {
	case cleanupExecuting:
		return m.renderCleanupExecution(width)

	case cleanupPlanning, cleanupVerifying:
		return []string{
			m.spinner.View() + " Working...",
			"",
			"No filesystem changes are made.",
		}

	case cleanupConfirmed:
		return []string{
			successStyle.Render(
				"Confirmation acknowledged.",
			),
			"",
			"No authorization was created.",
			"No files or directories deleted.",
		}

	default:
		return m.renderCleanupList(width)
	}
}

func (m model) viewCleanup() string {
	m.adjustCleanupOffset()

	width := m.cleanupWidth()
	rows := m.cleanupVisibleRows()

	body := m.renderCleanupBody(width)

	if len(body) > rows {
		body = body[:rows]
	}

	lines := []string{
		m.renderCleanupHeader(width),
	}

	lines = append(lines, body...)

	// Keep controls in the same location when
	// the number of visible entries changes.
	for i := len(body); i < rows; i++ {
		lines = append(lines, "")
	}

	lines = append(
		lines,
		m.renderCleanupFooter(width),
	)

	return strings.Join(lines, "\n")
}
