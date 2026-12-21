package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/blitzbugg/winzclean/internal/scanner"
	"github.com/blitzbugg/winzclean/internal/windows"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func releaseTUIDispatch(t *testing.T, m model, msg tea.Msg) (model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	updated, ok := next.(model)
	if !ok {
		t.Fatal("unexpected model type")
	}
	return updated, cmd
}

func requireReleaseTUILayout(t *testing.T, m model) {
	t.Helper()
	view := m.View()
	if lipgloss.Width(view) > m.width || lipgloss.Height(view) > m.height {
		t.Fatalf("view %dx%d exceeds terminal %dx%d:\n%s",
			lipgloss.Width(view), lipgloss.Height(view), m.width, m.height, view)
	}
}

func TestTUIReleaseUnavailableDrive(t *testing.T) {
	m := newModel()
	m.loading = false
	m.width, m.height = 40, 18
	m.drives = []windows.Drive{
		{Path: `X:\`, Error: "device not ready"},
		{Path: `D:\`, TotalBytes: 1024, FreeBytes: 512, UsedBytes: 512},
	}

	if !strings.Contains(m.View(), "Unavailable") {
		t.Fatal("missing unavailable-drive state")
	}
	requireReleaseTUILayout(t, m)

	m, cmd := releaseTUIDispatch(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.screen != screenDrives || m.selected != nil || m.scanCancel != nil {
		t.Fatal("unavailable drive started a scan")
	}

	m, _ = releaseTUIDispatch(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, cmd = releaseTUIDispatch(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	defer m.cancelScan()
	if cmd == nil || m.screen != screenScanning || m.scanPath != `D:\` {
		t.Fatal("available drive could not be selected")
	}
}

func TestTUIReleaseDriveNavigationBounds(t *testing.T) {
	m := newModel()
	m.loading = false
	m.width, m.height = 40, 18

	for i := 0; i < 5; i++ {
		m.drives = append(m.drives, windows.Drive{Path: string(rune('A'+i)) + `:\`})
	}

	m, _ = releaseTUIDispatch(t, m, tea.KeyMsg{Type: tea.KeyEnd})
	if m.cursor != 4 || m.offset != 4 {
		t.Fatal("End did not reveal last drive")
	}
	m, _ = releaseTUIDispatch(t, m, tea.KeyMsg{Type: tea.KeyPgUp})
	if m.cursor != 3 {
		t.Fatal("Page Up did not move by one visible page")
	}
	m, _ = releaseTUIDispatch(t, m, tea.KeyMsg{Type: tea.KeyHome})
	if m.cursor != 0 || m.offset != 0 {
		t.Fatal("Home did not restore first drive")
	}

	m.drives = nil
	m.cursor = 9
	m.offset = 9
	m.adjustOffset()
	if m.cursor != 0 || m.offset != 0 {
		t.Fatal("empty drive list retained invalid navigation")
	}
}

func TestTUIReleaseRetryFailedScan(t *testing.T) {
	m := newModel()
	m.screen = screenScanning
	m.loading = false
	m.width, m.height = 40, 18
	m.selected = &windows.Drive{Path: `D:\`}
	m.scanID = 7
	m.scanPath = `D:\fixture\child`
	m.history = []navigationFrame{{path: `D:\fixture`}}
	m.err = errors.New("access denied")

	m, cmd := releaseTUIDispatch(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	defer m.cancelScan()
	if cmd == nil || m.scanID != 8 || m.err != nil ||
		m.scanPath != `D:\fixture\child` || len(m.history) != 1 {
		t.Fatal("retry did not preserve the failed path and navigation history")
	}

	m, cmd = releaseTUIDispatch(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	if cmd != nil || m.scanID != 8 {
		t.Fatal("retry started a second scan while one was active")
	}

	m, _ = releaseTUIDispatch(t, m, scanFinishedMsg{id: 7, err: errors.New("old error")})
	if m.err != nil || m.screen != screenScanning {
		t.Fatal("stale failure replaced current scan")
	}
}

func TestTUIReleaseNilScanResult(t *testing.T) {
	m := newModel()
	m.screen = screenScanning
	m.loading = false
	m.width, m.height = 40, 18
	m.scanPath = `D:\fixture`
	m.scanID = 3

	m, _ = releaseTUIDispatch(t, m, scanFinishedMsg{id: 3})
	if m.err == nil ||
		!strings.Contains(m.err.Error(), "scan returned no result") ||
		m.screen != screenScanning {
		t.Fatal("missing scan result did not produce recoverable failure")
	}
	if !strings.Contains(m.View(), "r Retry") {
		t.Fatal("retry control not visible")
	}
}

func TestTUIReleaseCompactScanLayout(t *testing.T) {
	m := newModel()
	m.screen = screenScanning
	m.loading = false
	m.width, m.height = 40, 18
	m.scanPath = `D:\fixture\` + strings.Repeat("very-long-directory-", 20)

	requireReleaseTUILayout(t, m)
	if !strings.Contains(m.View(), "Esc Cancel scan") {
		t.Fatal("scan cancellation control not visible")
	}

	m.err = errors.New(strings.Repeat("very-long-error ", 100))
	requireReleaseTUILayout(t, m)
	if !strings.Contains(m.View(), "r Retry") ||
		!strings.Contains(m.View(), "Esc Back") {
		t.Fatal("recovery controls not visible after long error")
	}
}

func TestTUIReleaseCompactDriveLayout(t *testing.T) {
	m := newModel()
	m.loading = false
	m.width, m.height = 40, 18
	m.drives = []windows.Drive{{
		Path: `D:\`, Label: strings.Repeat("long label ", 40),
		FileSystem: "NTFS", TotalBytes: 1 << 40,
		FreeBytes: 1 << 39, UsedBytes: 1 << 39,
	}}
	requireReleaseTUILayout(t, m)
}

func TestTUIReleaseSuccessfulScanAfterRetry(t *testing.T) {
	m := newModel()
	m.screen = screenScanning
	m.loading = false
	m.width, m.height = 80, 24
	m.scanPath = `D:\fixture`
	m.scanID = 9
	result := &scanner.Result{Path: m.scanPath, Complete: true}

	m, _ = releaseTUIDispatch(t, m, scanFinishedMsg{id: 9, result: result})
	if m.screen != screenExplorer || m.scanResult != result ||
		m.currentPath != result.Path || m.scanPath != "" ||
		m.scanCache[cacheKey(result.Path)] != result {
		t.Fatal("successful retry did not refresh explorer state")
	}
}
