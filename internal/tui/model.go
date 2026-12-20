package tui

import (
	"context"
	"github.com/blitzbugg/winzclean/internal/analyzer"
	"github.com/blitzbugg/winzclean/internal/scanner"
	"github.com/blitzbugg/winzclean/internal/windows"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"time"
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
	screen         screen
	drives         []windows.Drive
	cursor         int
	offset         int
	width          int
	height         int
	loading        bool
	err            error
	selected       *windows.Drive
	spinner        spinner.Model
	scanID         uint64
	scanStarted    time.Time
	scanWorkers    int
	scanCancel     context.CancelFunc
	scanResult     *scanner.Result
	explorerCursor int
	explorerOffset int
	currentPath    string
	scanPath       string
	history        []navigationFrame
	scanCache      map[string]*scanner.Result
	cacheHit       bool
	searchQuery    string
	searchActive   bool
	sortMode       sortMode
	sortAscending  bool
	entryFilter    entryFilter
	showHelp       bool
	showPath       bool
	// Storage intelligence
	intelligenceEngine *analyzer.Analyzer
	discoveryEngine    *analyzer.DiscoveryEngine

	showIntelligence       bool
	showOpportunities      bool
	showOpportunityDetails bool

	opportunityReport *analyzer.DiscoveryReport
	opportunityError  error
	opportunityCursor int
	opportunityOffset int

	cleanup cleanupState
}

func newModel() model {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = accentStyle

	return model{
		screen:             screenDrives,
		loading:            true,
		spinner:            s,
		intelligenceEngine: analyzer.NewAnalyzer(),
		discoveryEngine:    analyzer.NewDiscoveryEngine(),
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
