package tui

import (
	"fmt"
	"strings"

	"github.com/blitzbugg/winzclean/internal/scanner"
	"github.com/blitzbugg/winzclean/internal/version"
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m model) explorerVisibleRows() int {
	if m.scanResult == nil {
		return 1
	}

	return m.explorerLayout().rows
}

func (m model) renderExplorerHeader(width int) string {
	result := m.scanResult

	if result == nil {
		return titleStyle.Render("WINZCLEAN")
	}

	status := result.Duration.String()

	if m.cacheHit {
		status = "Cached"
	}

	heading := titleStyle.Render("WINZCLEAN") +
		"  " +
		mutedStyle.Render("v"+version.Current)

	path := truncateText(
		safeTerminalText(result.Path),
		width,
	)

	explorer := accentStyle.Render(
		"Storage Explorer",
	) + "  " + successStyle.Render(status)

	if m.height < 24 || width < 60 {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			heading,
			path,
			truncateText(
				fmt.Sprintf(
					"%s | %d files | %d dirs",
					formatBytes(result.TotalBytes),
					result.TotalFiles,
					result.TotalDirs,
				),
				width,
			),
			m.renderFilterStatus(width),
		)
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		heading,
		"",
		explorer,
		textStyle.Render(path),
		"",
		m.renderExplorerSummary(width),
		"",
		m.renderFilterStatus(width),
		"",
	)
}

func (m model) renderExplorerFooter(width int) string {
	result := m.scanResult

	if result == nil {
		return ""
	}

	count := len(m.visibleEntries())
	total := len(result.Entries)

	position := fmt.Sprintf(
		"0/%d entries",
		total,
	)

	if count > 0 {
		position = fmt.Sprintf(
			"Entry %d/%d | Total %d",
			m.explorerCursor+1,
			count,
			total,
		)
	}

	status := successStyle.Render("Scan completed")

	if !result.Complete {
		status = warningStyle.Render(
			fmt.Sprintf(
				"Partial scan | %d skipped",
				result.Skipped,
			),
		)
	}

	controls := "↑↓ Move  Enter Open  Esc Back  c Cleanups  i Info  ? Help"

	if m.searchActive {
		controls = "Type to search | Enter/Esc Done"
	}

	if m.height < 24 || width < 60 {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			status,
			mutedStyle.Render(
				truncateText(position, width),
			),
			mutedStyle.Render(
				truncateText(controls, width),
			),
		)
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		"",
		status,
		mutedStyle.Render(
			truncateText(position, width),
		),
		mutedStyle.Render(
			truncateText(
				"/ Search  x Clear  s Sort  o Order  f Filter",
				width,
			),
		),
		mutedStyle.Render(
			truncateText(controls, width),
		),
	)
}

func (m model) renderCompactDetails(width int) string {
	entries := m.visibleEntries()

	if m.explorerCursor < 0 ||
		m.explorerCursor >= len(entries) {

		return ""
	}

	entry := entries[m.explorerCursor]

	entryType := "File"

	if entry.IsDir {
		entryType = "Directory"
	}

	details := fmt.Sprintf(
		"%s | %s | %.1f%%",
		entryType,
		formatBytes(entry.Size),
		m.entryPercentage(entry),
	)

	return lipgloss.JoinVertical(
		lipgloss.Left,
		accentStyle.Render(
			truncateText(
				safeTerminalText(entry.Path),
				width,
			),
		),
		mutedStyle.Render(
			truncateText(details, width),
		),
	)
}

func (m *model) adjustExplorerOffset() {
	count := len(m.visibleEntries())

	if count == 0 {
		m.explorerCursor = 0
		m.explorerOffset = 0
		return
	}

	rows := min(m.explorerVisibleRows(), count)

	m.explorerCursor = max(
		0,
		min(m.explorerCursor, count-1),
	)

	maxOffset := max(0, count-rows)

	m.explorerOffset = max(
		0,
		min(m.explorerOffset, maxOffset),
	)

	if m.explorerCursor < m.explorerOffset {
		m.explorerOffset = m.explorerCursor
	}

	if m.explorerCursor >= m.explorerOffset+rows {
		m.explorerOffset =
			m.explorerCursor - rows + 1
	}

	m.explorerOffset = max(
		0,
		min(m.explorerOffset, maxOffset),
	)
}

func (m model) updateExplorer(
	msg tea.KeyMsg,
) (tea.Model, tea.Cmd) {

	if m.scanResult == nil {
		return m, nil
	}

	count := len(m.visibleEntries())
	last := max(0, count-1)
	page := m.explorerVisibleRows()

	switch {
	case msg.String() == "/":
		m.searchActive = true
		return m, nil

	case msg.String() == "x":
		m.searchQuery = ""
		m.resetExplorerPosition()

	case msg.String() == "s":
		m.sortMode =
			(m.sortMode + 1) % sortModeCount

		m.resetExplorerPosition()

	case msg.String() == "o":
		m.sortAscending = !m.sortAscending
		m.resetExplorerPosition()

	case msg.String() == "f":
		m.entryFilter =
			(m.entryFilter + 1) % filterModeCount

		m.resetExplorerPosition()

	case key.Matches(msg, keys.Back):
		return m.goBack()

	case key.Matches(msg, keys.Refresh):
		return m.refreshDirectory()

	case key.Matches(msg, keys.Enter):
		return m.openDirectory()

	case key.Matches(msg, keys.Up):
		m.explorerCursor--

	case key.Matches(msg, keys.Down):
		m.explorerCursor++

	case msg.Type == tea.KeyHome ||
		key.Matches(msg, keys.Home):

		m.explorerCursor = 0

	case msg.Type == tea.KeyEnd ||
		key.Matches(msg, keys.End):

		m.explorerCursor = last

	case msg.Type == tea.KeyPgUp ||
		key.Matches(msg, keys.PageUp):

		m.explorerCursor -= page

	case msg.Type == tea.KeyPgDown ||
		key.Matches(msg, keys.PageDown):

		m.explorerCursor += page
	}

	m.explorerCursor = max(
		0,
		min(m.explorerCursor, last),
	)

	m.adjustExplorerOffset()

	return m, nil
}

func (m model) renderExplorerSummary(
	width int,
) string {
	result := m.scanResult

	size := fmt.Sprintf(
		"Logical: %s",
		formatBytes(result.TotalBytes),
	)

	files := fmt.Sprintf(
		"Files: %d",
		result.TotalFiles,
	)

	dirs := fmt.Sprintf(
		"Dirs: %d",
		result.TotalDirs,
	)

	summary := strings.Join(
		[]string{size, files, dirs},
		"  |  ",
	)

	if lipgloss.Width(summary) > width {
		return strings.Join(
			[]string{size, files, dirs},
			"\n",
		)
	}

	return textStyle.Render(summary)
}

func (m model) renderEntryList(width int) string {
	entries := m.visibleEntries()

	if len(entries) == 0 {
		if len(m.scanResult.Entries) == 0 {
			return mutedStyle.Render("No entries found.")
		}

		return warningStyle.Render("No matching entries.")
	}

	sizeWidth := 12
	percentWidth := 7
	barWidth := 0

	if width < 60 {
		sizeWidth = 10
		percentWidth = 6
	}

	if width >= 60 {
		barWidth = min(20, width/4)
	}

	nameWidth := width -
		sizeWidth -
		percentWidth -
		4

	if barWidth > 0 {
		nameWidth -= barWidth + 1
	}

	nameWidth = max(1, nameWidth)

	var b strings.Builder

	header := padRight("NAME", nameWidth) +
		"  " +
		padLeft("SIZE", sizeWidth) +
		"  " +
		padLeft("SHARE", percentWidth)

	if barWidth > 0 {
		header += " " + "USAGE"
	}

	b.WriteString(
		explorerHeadingStyle.Render(header),
	)

	b.WriteString("\n")

	end := min(
		len(entries),
		m.explorerOffset+m.explorerVisibleRows(),
	)

	for i := m.explorerOffset; i < end; i++ {
		b.WriteString(
			m.renderEntryRow(
				entries[i],
				i == m.explorerCursor,
				nameWidth,
				sizeWidth,
				percentWidth,
				barWidth,
			),
		)

		if i < end-1 {
			b.WriteString("\n")
		}
	}

	return b.String()
}

func (m model) renderEntryRow(
	entry scanner.Entry,
	selected bool,
	nameWidth int,
	sizeWidth int,
	percentWidth int,
	barWidth int,
) string {

	prefix := "  "

	if selected {
		prefix = "❯ "
	}

	name := safeTerminalText(entry.Name)

	if entry.IsDir {
		name += "\\"
	}

	name = padRight(
		prefix+name,
		nameWidth,
	)

	percent := m.entryPercentage(entry)

	size := padLeft(
		formatBytes(entry.Size),
		sizeWidth,
	)

	share := padLeft(
		fmt.Sprintf("%.1f%%", percent),
		percentWidth,
	)

	row := name + "  " + size + "  " + share

	if selected {
		row = explorerSelectedStyle.Render(row)
	} else {
		row = textStyle.Render(row)
	}

	if barWidth > 0 {
		row += " " + explorerUsageBar(
			percent,
			barWidth,
		)
	}

	return row
}

func (m model) renderEntryDetails(width int) string {
	entries := m.visibleEntries()

	if len(entries) == 0 ||
		m.explorerCursor < 0 ||
		m.explorerCursor >= len(entries) {

		return ""
	}

	entry := entries[m.explorerCursor]
	innerWidth := max(1, width-4)

	entryType := "File"

	if entry.IsDir {
		entryType = "Directory"
	}

	percent := m.entryPercentage(entry)

	lines := []string{
		explorerHeadingStyle.Render("ENTRY DETAILS"),
		"",
		accentStyle.Render(
			truncateText(
				safeTerminalText(entry.Name),
				innerWidth,
			),
		),
		mutedStyle.Render(entryType),
		"",
		mutedStyle.Render("Logical size"),
		titleStyle.Render(formatBytes(entry.Size)),
		"",
		mutedStyle.Render("Share of scanned size"),
		explorerUsageBar(percent, innerWidth),
		fmt.Sprintf("%.2f%%", percent),
	}

	if entry.IsDir {
		lines = append(
			lines,
			"",
			mutedStyle.Render("Files"),
			fmt.Sprintf("%d", entry.Files),
			mutedStyle.Render("Directories (incl. self)"),
			fmt.Sprintf("%d", entry.Dirs),
		)
	}

	lines = append(
		lines,
		"",
		mutedStyle.Render("Full path"),
		truncateText(
			safeTerminalText(entry.Path),
			innerWidth,
		),
	)

	if assessment, ok := m.selectedAssessment(); ok {
		lines = append(
			lines,
			"",
			explorerHeadingStyle.Render("INTELLIGENCE"),
			truncateText(
				safeTerminalText(assessment.Classification.Name),
				innerWidth,
			),
			"Risk: "+renderRisk(
				assessment.EffectiveRisk,
			),
		)
	}

	return explorerPanelStyle.
		Width(innerWidth).
		Render(strings.Join(lines, "\n"))
}

func (m model) entryPercentage(
	entry scanner.Entry,
) float64 {

	if m.scanResult == nil ||
		m.scanResult.TotalBytes == 0 {
		return 0
	}

	return float64(entry.Size) /
		float64(m.scanResult.TotalBytes) * 100
}

func (m model) renderExplorerPosition() string {
	count := len(m.visibleEntries())
	total := len(m.scanResult.Entries)

	if count == 0 {
		return mutedStyle.Render(
			fmt.Sprintf("0 of %d entries", total),
		)
	}

	start := m.explorerOffset + 1

	end := min(
		count,
		m.explorerOffset+m.explorerVisibleRows(),
	)

	return mutedStyle.Render(
		fmt.Sprintf(
			"Entry %d/%d | Showing %d-%d | Total %d",
			m.explorerCursor+1,
			count,
			start,
			end,
			total,
		),
	)
}

func explorerUsageBar(
	percent float64,
	width int,
) string {

	width = max(1, width)
	percent = max(0, min(100, percent))

	// Eight levels of precision per character.
	blocks := []string{
		"",
		"▏",
		"▎",
		"▍",
		"▌",
		"▋",
		"▊",
		"▉",
	}

	units := int(
		percent / 100 * float64(width*8),
	)

	full := units / 8
	remainder := units % 8

	bar := strings.Repeat("█", full)
	used := full

	if remainder > 0 && full < width {
		bar += blocks[remainder]
		used++
	}

	return explorerBarStyle.Render(bar) +
		explorerEmptyBarStyle.Render(
			strings.Repeat(
				"░",
				max(0, width-used),
			),
		)
}

func truncateText(value string, width int) string {
	width = max(0, width)
	value = safeTerminalText(value)

	if lipgloss.Width(value) <= width {
		return value
	}

	if width == 0 {
		return ""
	}

	if width == 1 {
		return "…"
	}

	var b strings.Builder
	used := 0

	for _, r := range value {
		runeWidth := lipgloss.Width(string(r))

		if used+runeWidth > width-1 {
			break
		}

		b.WriteRune(r)
		used += runeWidth
	}

	return b.String() + "…"
}

func padRight(value string, width int) string {
	value = truncateText(value, width)

	return value + strings.Repeat(
		" ",
		max(0, width-lipgloss.Width(value)),
	)
}

func padLeft(value string, width int) string {
	value = truncateText(value, width)

	return strings.Repeat(
		" ",
		max(0, width-lipgloss.Width(value)),
	) + value
}

func (m model) viewExplorer() string {
	if m.scanResult == nil {
		return warningStyle.Render(
			"No scan results available.",
		)
	}

	layout := m.explorerLayout()

	header := m.renderExplorerHeader(layout.width)
	footer := m.renderExplorerFooter(layout.width)

	var body string

	switch layout.mode {

	case layoutWide:
		body = lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.renderEntryList(layout.listWidth),
			" ",
			m.renderEntryDetails(layout.detailsWidth),
		)

	case layoutCompact:
		body = lipgloss.JoinVertical(
			lipgloss.Left,
			m.renderEntryList(layout.listWidth),
			m.renderCompactDetails(layout.width),
		)

	default:
		body = m.renderEntryList(layout.listWidth)
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		body,
		footer,
	)
}
