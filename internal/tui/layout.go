package tui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
)

type layoutMode uint8

const (
	layoutMinimal layoutMode = iota
	layoutCompact
	layoutWide
)

type explorerLayout struct {
	mode         layoutMode
	width        int
	height       int
	listWidth    int
	detailsWidth int
	rows         int
}

func calculateExplorerLayout(
	width int,
	height int,
	headerHeight int,
	footerHeight int,
	detailsHeight int,
) explorerLayout {

	layout := explorerLayout{
		mode:      layoutMinimal,
		width:     max(1, width),
		height:    max(1, height),
		listWidth: max(1, width),
	}

	// Reserve one line for the entry-list heading.
	available := max(
		1,
		height-headerHeight-footerHeight-1,
	)

	layout.rows = available

	if width >= 100 &&
		height >= 28 &&
		detailsHeight <= available+1 {

		layout.mode = layoutWide
		layout.detailsWidth = 30
		layout.listWidth =
			layout.width - layout.detailsWidth - 1

	} else if width >= 60 && available >= 5 {

		layout.mode = layoutCompact

		// Reserve two lines for selected-entry details.
		layout.rows = max(1, available-2)
	}

	return layout
}

func (m model) explorerLayout() explorerLayout {
	width := max(1, m.width-4)
	height := max(1, m.height-2)

	header := m.renderExplorerHeader(width)
	footer := m.renderExplorerFooter(width)

	detailsHeight := 0

	if width >= 100 && m.height >= 28 {
		detailsHeight = lipgloss.Height(
			m.renderEntryDetails(30),
		)
	}

	return calculateExplorerLayout(
		width,
		height,
		lipgloss.Height(header),
		lipgloss.Height(footer),
		detailsHeight,
	)
}

// Prevent filesystem names from injecting terminal
// control sequences or unexpected line breaks.
func safeTerminalText(value string) string {
	return strings.Map(
		func(r rune) rune {
			if unicode.IsControl(r) {
				return '�'
			}

			return r
		},
		value,
	)
}
