package tui

import (
	"github.com/blitzbugg/winzclean/internal/windows"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

type screen uint8

const (
	screenDrives screen = iota
	screenScanning
	screenExplorer
)

type drivesLoadedMsg struct {
	drives []windows.Drive
	err    error
}

type model struct {
	screen   screen
	drives   []windows.Drive
	cursor   int
	offset   int
	width    int
	height   int
	loading  bool
	err      error
	selected *windows.Drive
	spinner  spinner.Model
}

func newModel() model {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = accentStyle

	return model{
		screen:  screenDrives,
		loading: true,
		spinner: s,
	}
}

func loadDrives() tea.Msg {
	drives, err := windows.GetDrives()

	return drivesLoadedMsg{
		drives: drives,
		err:    err,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(
		loadDrives,
		m.spinner.Tick,
	)
}

func (m model) visibleRows() int {
	return max(1, (m.height-12)/5)
}
