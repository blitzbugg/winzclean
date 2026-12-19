package tui

import (
	"context"
	"runtime"
	"time"

	"github.com/blitzbugg/winzclean/internal/scanner"
	tea "github.com/charmbracelet/bubbletea"
)

const scanTickInterval = 100 * time.Millisecond

type scanFinishedMsg struct {
	id     uint64
	result *scanner.Result
	err    error
}

type scanTickMsg struct {
	id uint64
}

func defaultWorkers() int {
	return min(runtime.NumCPU(), 16)
}

func runScan(
	ctx context.Context,
	id uint64,
	path string,
	workers int,
) tea.Cmd {
	return func() tea.Msg {
		result, err := scanner.ScanWithWorkers(
			ctx,
			path,
			workers,
		)

		return scanFinishedMsg{
			id:     id,
			result: result,
			err:    err,
		}
	}
}

func scanTick(id uint64) tea.Cmd {
	return tea.Tick(
		scanTickInterval,
		func(time.Time) tea.Msg {
			return scanTickMsg{id: id}
		},
	)
}

func (m model) startScan() (tea.Model, tea.Cmd) {
	if m.selected == nil {
		return m, nil
	}

	m.history = nil
	m.scanCache = make(map[string]*scanner.Result)
	m.currentPath = ""
	m.scanResult = nil
	m.explorerCursor = 0
	m.explorerOffset = 0

	return m.startPathScan(m.selected.Path)
}

func (m model) startPathScan(
	path string,
) (tea.Model, tea.Cmd) {

	m.cancelScan()

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	m.scanID++
	m.scanCancel = cancel
	m.scanStarted = time.Now()
	m.scanWorkers = defaultWorkers()
	m.scanPath = path
	m.cacheHit = false
	m.err = nil
	m.screen = screenScanning

	return m, tea.Batch(
		runScan(
			ctx,
			m.scanID,
			path,
			m.scanWorkers,
		),
		scanTick(m.scanID),
		m.spinner.Tick,
	)
}

func (m *model) cancelScan() {
	if m.scanCancel != nil {
		m.scanCancel()
		m.scanCancel = nil
	}
}
