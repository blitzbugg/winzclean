package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m model) viewHelp() string {
	width := max(1, m.width-4)

	lines := []string{
		titleStyle.Render("WINZCLEAN — HELP"),
		"",
		accentStyle.Render("NAVIGATION"),
		"Up / k       Move up",
		"Down / j     Move down",
		"Home / g     First entry",
		"End / G      Last entry",
		"PgUp         Previous page",
		"PgDn         Next page",
		"Enter / →    Open directory",
		"Esc / ←      Return to parent",
		"",
		accentStyle.Render("SEARCH AND FILTER"),
		"/            Search",
		"x            Clear search",
		"s            Sort criteria",
		"o            Sort order",
		"f            Entry type filter",
		"",
		accentStyle.Render("CLEANUP WORKFLOW"),
		"b            Open cleanup selection",
		"Space        Toggle selected target",
		"a            Select all opportunities",
		"x            Clear selection",
		"Enter        Continue / review",
		"Esc          Back / cancel",
		"Ctrl+C       Cancel pending operation",
		"Ctrl+U       Clear confirmation input",
		"q            Quit",
		"",
		mutedStyle.Render("Cleanup planning and dry-run verification are read-only."),
		mutedStyle.Render("Public destructive execution is disabled."),
		"",
		accentStyle.Render("GENERAL"),
		"r            Refresh directory",
		"p            Inspect full path",
		"?            Toggle help",
		"q / Ctrl+C   Quit",
		"",
		mutedStyle.Render("Esc or ? to close"),
	}

	if m.height < 28 {
		lines = []string{
			titleStyle.Render("WINZCLEAN — HELP"),
			"",
			"↑↓ / jk      Move",
			"Home/End     First/last",
			"PgUp/PgDn    Page navigation",
			"Enter/→      Open",
			"Esc/←        Back",
			"/ / x        Search/clear",
			"s / o / f    Sort/order/filter",
			"r / p        Refresh/path",
			"q            Quit",
			"",
			accentStyle.Render("CLEANUP"),
			"b / Space    Open/toggle",
			"a / x        All/clear",
			"Enter/Esc    Review/back",
			"Ctrl+C/U     Cancel/clear input",
			mutedStyle.Render("Read-only planning; destructive execution disabled."),
			"",
			"Esc or ? to close",
			"c          Cleanup opportunities",
			"i          Inspect storage intelligence",
		}
	}

	return lipgloss.NewStyle().
		MaxWidth(width).
		Render(strings.Join(lines, "\n"))
}

func (m model) viewFullPath() string {
	width := max(1, m.width-4)

	path := m.currentPath
	entries := m.visibleEntries()

	if m.explorerCursor >= 0 &&
		m.explorerCursor < len(entries) {

		path = entries[m.explorerCursor].Path
	}

	path = safeTerminalText(path)

	return lipgloss.JoinVertical(
		lipgloss.Left,
		titleStyle.Render("WINZCLEAN"),
		"",
		accentStyle.Render("FULL PATH"),
		"",
		lipgloss.NewStyle().
			Width(width).
			Render(path),
		"",
		mutedStyle.Render("Esc or p to close"),
	)
}
