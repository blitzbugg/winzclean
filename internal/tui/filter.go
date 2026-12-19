package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/blitzbugg/winzclean/internal/scanner"
	tea "github.com/charmbracelet/bubbletea"
)

type sortMode uint8

const (
	sortBySize sortMode = iota
	sortByName
	sortByFiles
	sortByDirs
	sortModeCount
)

type entryFilter uint8

const (
	filterAll entryFilter = iota
	filterDirectories
	filterFiles
	filterModeCount
)

func (s sortMode) String() string {
	switch s {
	case sortByName:
		return "Name"
	case sortByFiles:
		return "Files"
	case sortByDirs:
		return "Directories"
	default:
		return "Size"
	}
}

func (f entryFilter) String() string {
	switch f {
	case filterDirectories:
		return "Directories"
	case filterFiles:
		return "Files"
	default:
		return "All"
	}
}

func (m model) visibleEntries() []scanner.Entry {
	if m.scanResult == nil {
		return nil
	}

	return filterEntries(
		m.scanResult.Entries,
		m.searchQuery,
		m.sortMode,
		m.sortAscending,
		m.entryFilter,
	)
}

func filterEntries(
	entries []scanner.Entry,
	query string,
	mode sortMode,
	ascending bool,
	filter entryFilter,
) []scanner.Entry {

	query = strings.ToLower(
		strings.TrimSpace(query),
	)

	// Preserve the scanner's existing default ordering.
	if query == "" &&
		mode == sortBySize &&
		!ascending &&
		filter == filterAll {

		return entries
	}

	result := make([]scanner.Entry, 0, len(entries))

	for _, entry := range entries {
		if filter == filterDirectories && !entry.IsDir {
			continue
		}

		if filter == filterFiles && entry.IsDir {
			continue
		}

		if query != "" &&
			!strings.Contains(
				strings.ToLower(entry.Name),
				query,
			) {

			continue
		}

		result = append(result, entry)
	}

	slices.SortStableFunc(
		result,
		func(a, b scanner.Entry) int {
			var order int

			switch mode {
			case sortByName:
				order = strings.Compare(
					strings.ToLower(a.Name),
					strings.ToLower(b.Name),
				)

			case sortByFiles:
				order = cmp.Compare(a.Files, b.Files)

			case sortByDirs:
				order = cmp.Compare(a.Dirs, b.Dirs)

			default:
				order = cmp.Compare(a.Size, b.Size)
			}

			if !ascending {
				order = -order
			}

			if order == 0 {
				return strings.Compare(a.Name, b.Name)
			}

			return order
		},
	)

	return result
}

func (m *model) resetExplorerPosition() {
	m.explorerCursor = 0
	m.explorerOffset = 0
}

func (m *model) resetExplorerFilters() {
	m.searchQuery = ""
	m.searchActive = false
	m.entryFilter = filterAll

	m.resetExplorerPosition()
}

func (m model) updateSearch(
	msg tea.KeyMsg,
) (tea.Model, tea.Cmd) {

	switch msg.Type {
	case tea.KeyCtrlC:
		m.cancelScan()
		return m, tea.Quit

	case tea.KeyEsc, tea.KeyEnter:
		m.searchActive = false

	case tea.KeyBackspace:
		runes := []rune(m.searchQuery)

		if len(runes) > 0 {
			m.searchQuery = string(
				runes[:len(runes)-1],
			)
		}

		m.resetExplorerPosition()

	case tea.KeyCtrlU:
		m.searchQuery = ""
		m.resetExplorerPosition()

	case tea.KeySpace:
		m.searchQuery += " "
		m.resetExplorerPosition()

	case tea.KeyRunes:
		m.searchQuery += string(msg.Runes)
		m.resetExplorerPosition()
	}

	m.adjustExplorerOffset()

	return m, nil
}

func (m model) renderFilterStatus(width int) string {
	order := "DESC"

	if m.sortAscending {
		order = "ASC"
	}

	query := m.searchQuery

	if query == "" {
		query = "None"
	}

	if m.searchActive {
		query = m.searchQuery + "▏"
	}

	search := truncateText(
		"Search: "+query,
		width,
	)

	status := truncateText(
		fmt.Sprintf(
			"Sort: %s %s | Filter: %s",
			m.sortMode.String(),
			order,
			m.entryFilter.String(),
		),
		width,
	)

	if m.searchActive {
		search = accentStyle.Render(search)
	} else {
		search = mutedStyle.Render(search)
	}

	return search + "\n" + mutedStyle.Render(status)
}
