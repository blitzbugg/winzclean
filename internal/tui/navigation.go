package tui

import (
	"path/filepath"

	"github.com/blitzbugg/winzclean/internal/scanner"
	tea "github.com/charmbracelet/bubbletea"
)

type navigationFrame struct {
	path     string
	result   *scanner.Result
	cursor   int
	offset   int
	cacheHit bool
}

func cacheKey(path string) string {
	return filepath.Clean(path)
}

func (m *model) cacheResult(result *scanner.Result) {
	if result == nil {
		return
	}

	if m.scanCache == nil {
		m.scanCache = make(map[string]*scanner.Result)
	}

	m.scanCache[cacheKey(result.Path)] = result
}

func (m model) openDirectory() (tea.Model, tea.Cmd) {
	if m.scanResult == nil {
		return m, nil
	}

	entries := m.scanResult.Entries

	if m.explorerCursor < 0 ||
		m.explorerCursor >= len(entries) {
		return m, nil
	}

	entry := entries[m.explorerCursor]

	if !entry.IsDir {
		return m, nil
	}

	m.history = append(
		m.history,
		navigationFrame{
			path:     m.currentPath,
			result:   m.scanResult,
			cursor:   m.explorerCursor,
			offset:   m.explorerOffset,
			cacheHit: m.cacheHit,
		},
	)

	if cached, exists := m.scanCache[cacheKey(entry.Path)]; exists {

		m.currentPath = entry.Path
		m.scanResult = cached
		m.explorerCursor = 0
		m.explorerOffset = 0
		m.cacheHit = true
		m.err = nil
		m.screen = screenExplorer

		m.adjustExplorerOffset()

		return m, nil
	}

	return m.startPathScan(entry.Path)
}

func (m model) goBack() (tea.Model, tea.Cmd) {
	m.cancelScan()
	m.scanID++

	if len(m.history) == 0 {
		m.screen = screenDrives
		m.selected = nil
		m.scanResult = nil
		m.currentPath = ""
		m.scanPath = ""
		m.err = nil
		m.cacheHit = false
		m.scanCache = nil

		return m, nil
	}

	last := len(m.history) - 1
	frame := m.history[last]

	m.history[last] = navigationFrame{}
	m.history = m.history[:last]

	m.currentPath = frame.path
	m.scanPath = ""
	m.scanResult = frame.result
	m.explorerCursor = frame.cursor
	m.explorerOffset = frame.offset
	m.cacheHit = frame.cacheHit
	m.err = nil
	m.screen = screenExplorer

	m.adjustExplorerOffset()

	return m, nil
}

func (m model) refreshDirectory() (tea.Model, tea.Cmd) {
	if m.currentPath == "" {
		return m, nil
	}

	// Clear cached results to prevent stale descendants
	// from being displayed after a refresh.
	m.scanCache = make(map[string]*scanner.Result)

	return m.startPathScan(m.currentPath)
}

func (m model) cancelNavigationScan() (tea.Model, tea.Cmd) {
	m.cancelScan()
	m.scanID++

	// A refresh retains the previous result.
	if m.scanResult != nil &&
		cacheKey(m.scanResult.Path) == cacheKey(m.scanPath) {

		m.screen = screenExplorer
		m.scanPath = ""
		m.err = nil

		m.adjustExplorerOffset()

		return m, nil
	}

	return m.goBack()
}
