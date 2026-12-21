package tui

import (
	"fmt"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		m.adjustOffset()
		m.adjustExplorerOffset()

		if m.showOpportunities {
			m.adjustOpportunityOffset()
		}

		if m.cleanup.active {
			m.adjustCleanupOffset()
		}

	case drivesLoadedMsg:
		m.loading = false
		m.err = msg.err
		m.drives = msg.drives
		m.cursor = 0
		m.offset = 0

	case cleanupPlanMsg:
		m.handleCleanupPlan(msg)
		m.adjustCleanupOffset()

		return m, nil

	case cleanupDryRunMsg:
		m.handleCleanupDryRun(msg)
		m.adjustCleanupOffset()

		return m, nil

	case cleanupExecutionPollMsg:
		cmd := m.handleCleanupExecutionPoll(msg)
		return m, cmd

	case cleanupExecutionFinishedMsg:
		m.handleCleanupExecutionFinished(msg)
		m.adjustCleanupOffset()
		return m, nil

	case scanFinishedMsg:
		if msg.id != m.scanID ||
			m.screen != screenScanning {
			return m, nil
		}

		m.searchActive = false
		m.cancelScan()

		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}

		if msg.result == nil {
			m.err = fmt.Errorf("scan returned no result")
			return m, nil
		}

		m.scanResult = msg.result
		m.currentPath = msg.result.Path
		m.scanPath = ""
		m.cacheHit = false

		m.cacheResult(msg.result)

		m.explorerCursor = 0
		m.explorerOffset = 0
		m.screen = screenExplorer

		m.adjustExplorerOffset()

	case scanTickMsg:
		if msg.id == m.scanID &&
			m.screen == screenScanning &&
			m.err == nil {

			return m, scanTick(m.scanID)
		}

	case spinner.TickMsg:
		if m.cleanup.active && m.cleanup.busy() {
			var cmd tea.Cmd

			m.spinner, cmd = m.spinner.Update(msg)

			return m, cmd
		}
		if m.loading ||
			(m.screen == screenScanning && m.err == nil) {

			var cmd tea.Cmd

			m.spinner, cmd = m.spinner.Update(msg)

			return m, cmd
		}

	case tea.KeyMsg:

		if m.cleanup.active {
			cmd := m.updateCleanup(msg)

			return m, cmd
		}

		// 1. Cleanup opportunity overlay.
		if m.showOpportunities {
			return m.updateOpportunities(msg)
		}

		// 2. Storage intelligence overlay.
		if m.showIntelligence {
			if key.Matches(msg, keys.Quit) {
				m.cancelScan()
				return m, tea.Quit
			}

			if key.Matches(msg, keys.Back) ||
				msg.String() == "i" {

				m.showIntelligence = false
			}

			return m, nil
		}

		// 3. Active search input.
		if m.screen == screenExplorer && m.searchActive {
			return m.updateSearch(msg)
		}

		// 4. Help and full-path overlays.
		if m.showHelp || m.showPath {
			if key.Matches(msg, keys.Quit) {
				m.cancelScan()
				return m, tea.Quit
			}

			if msg.Type == tea.KeyEsc ||
				(m.showHelp && msg.String() == "?") ||
				(m.showPath && msg.String() == "p") {

				m.showHelp = false
				m.showPath = false
			}

			return m, nil
		}

		// 5. Global quit handling.
		if key.Matches(msg, keys.Quit) {
			m.cancelScan()
			return m, tea.Quit
		}

		// 6. Explorer-specific shortcuts.
		if m.screen == screenExplorer {
			switch msg.String() {

			case "?":
				m.showHelp = true
				return m, nil

			case "p":
				m.showPath = true
				return m, nil

			case "c":
				return m.openOpportunities()

			case "i":
				return m.openIntelligence()
			}
		}

		// 7. Screen-specific keyboard handling.
		switch m.screen {

		case screenDrives:
			return m.updateDrives(msg)

		case screenScanning:
			if key.Matches(msg, keys.Back) {
				return m.cancelNavigationScan()
			}

			// Retry the exact failed path, without pushing another
			// history frame or starting a second active scan.
			if key.Matches(msg, keys.Refresh) &&
				m.err != nil && m.scanPath != "" {
				return m.startPathScan(m.scanPath)
			}

		case screenExplorer:
			return m.updateExplorer(msg)
		}
	}

	return m, nil
}

func (m model) updateDrives(
	msg tea.KeyMsg,
) (tea.Model, tea.Cmd) {
	switch {

	case key.Matches(msg, keys.Refresh):
		if m.loading {
			return m, nil
		}

		m.loading = true
		m.err = nil

		return m, tea.Batch(
			loadDrives,
			m.spinner.Tick,
		)

	case key.Matches(msg, keys.Up):
		if m.cursor > 0 {
			m.cursor--
		}

	case key.Matches(msg, keys.Down):
		if m.cursor < len(m.drives)-1 {
			m.cursor++
		}

	case key.Matches(msg, keys.Home):
		m.cursor = 0

	case key.Matches(msg, keys.End):
		m.cursor = len(m.drives) - 1

	case key.Matches(msg, keys.PageUp):
		m.cursor -= m.visibleRows()

	case key.Matches(msg, keys.PageDown):
		m.cursor += m.visibleRows()

	case key.Matches(msg, keys.Enter):
		if !m.loading &&
			m.err == nil &&
			m.cursor >= 0 &&
			m.cursor < len(m.drives) {

			drive := m.drives[m.cursor]
			if drive.Error != "" {
				// Keep the list visible so another drive can be
				// selected or the available drives refreshed.
				return m, nil
			}
			m.selected = &drive

			return m.startScan()
		}
	}

	m.adjustOffset()

	return m, nil
}

func (m *model) adjustOffset() {
	rows := m.visibleRows()

	m.cursor = max(0, min(m.cursor, len(m.drives)-1))

	if m.cursor < m.offset {
		m.offset = m.cursor
	}

	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}

	m.offset = max(
		0,
		min(m.offset, len(m.drives)-rows),
	)
}
