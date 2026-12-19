package tui

import (
	"fmt"
	"strings"

	"github.com/blitzbugg/winzclean/internal/windows"
	"github.com/charmbracelet/lipgloss"
	"time"
)

func (m model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Initializing WinzClean..."
	}

	if m.width < 40 || m.height < 16 {
		return "Terminal too small. Please resize.\n\nq Quit"
	}

	var content string

	switch m.screen {
	case screenDrives:
		content = m.viewDrives()

	case screenScanning:
		content = m.viewScanning()

	case screenExplorer:
		content = m.viewExplorer()

	default:
		content = "Unknown screen"
	}

	return lipgloss.NewStyle().
		Padding(1, 2).
		Render(content)
}

func (m model) viewDrives() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("WINZCLEAN"))
	b.WriteString("  ")
	b.WriteString(mutedStyle.Render("v0.1.0-dev"))
	b.WriteString("\n")

	b.WriteString(subtitleStyle.Render(
		"Understand your storage.",
	))
	b.WriteString("\n\n")

	if m.loading {
		b.WriteString(m.spinner.View())
		b.WriteString(" Detecting drives...")
		b.WriteString("\n\n")
		b.WriteString(footerStyle.Render("q Quit"))

		return b.String()
	}

	if m.err != nil {
		b.WriteString(errorStyle.Render(
			"Failed to detect drives: " + m.err.Error(),
		))
		b.WriteString("\n\n")
		b.WriteString(footerStyle.Render(
			"r Retry   q Quit",
		))

		return b.String()
	}

	if len(m.drives) == 0 {
		b.WriteString(warningStyle.Render(
			"No drives detected.",
		))
		b.WriteString("\n\n")
		b.WriteString(footerStyle.Render(
			"r Refresh   q Quit",
		))

		return b.String()
	}

	b.WriteString(textStyle.Render(
		"Select a drive to analyse",
	))
	b.WriteString("\n\n")

	end := min(
		len(m.drives),
		m.offset+m.visibleRows(),
	)

	for i := m.offset; i < end; i++ {
		b.WriteString(
			m.renderDrive(m.drives[i], i == m.cursor),
		)
		b.WriteString("\n")
	}

	b.WriteString("\n")

	b.WriteString(mutedStyle.Render(
		fmt.Sprintf(
			"Drive %d of %d",
			m.cursor+1,
			len(m.drives),
		),
	))

	b.WriteString("\n")

	b.WriteString(footerStyle.Render(
		"↑/↓ Navigate  Enter Select  r Refresh  q Quit",
	))

	return b.String()
}

func (m model) renderDrive(
	drive windows.Drive,
	selected bool,
) string {
	width := min(m.width-8, 76)

	style := normalStyle
	prefix := "  "

	if selected {
		style = selectedStyle
		prefix = "❯ "
	}

	label := drive.Label
	if label == "" {
		label = "Local Disk"
	}

	label = strings.ReplaceAll(label, "\n", " ")
	label = strings.ReplaceAll(label, "\r", " ")

	header := lipgloss.NewStyle().
		MaxWidth(width).
		Render(
			accentStyle.Render(prefix+drive.Path) +
				"  " +
				textStyle.Render(label) +
				"  " +
				mutedStyle.Render(drive.FileSystem),
		)

	if drive.TotalBytes == 0 {
		return style.Width(width).Render(
			header + "\n" +
				warningStyle.Render("Capacity unavailable") +
				"\n",
		)
	}

	percent := float64(drive.UsedBytes) /
		float64(drive.TotalBytes) * 100

	bar := usageBar(percent, max(10, width-9))

	details := fmt.Sprintf(
		"%s free / %s total",
		formatBytes(drive.FreeBytes),
		formatBytes(drive.TotalBytes),
	)

	return style.Width(width).Render(
		header + "\n" +
			bar + fmt.Sprintf(" %.0f%%", percent) + "\n" +
			mutedStyle.Render(details),
	)
}

func (m model) viewScanning() string {
	if m.selected == nil {
		return "No drive selected."
	}

	if m.err != nil {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			titleStyle.Render("WINZCLEAN"),
			"",
			errorStyle.Render("Scan failed"),
			textStyle.Render(m.err.Error()),
			"",
			footerStyle.Render("Esc Back   q Quit"),
		)
	}

	elapsed := time.Since(m.scanStarted)

	content := lipgloss.JoinVertical(
		lipgloss.Center,

		titleStyle.Render("WINZCLEAN"),

		"",

		textStyle.Render(
			"Analysing "+m.selected.Path,
		),

		"",

		m.spinner.View()+
			accentStyle.Render(" Scanning filesystem..."),

		"",

		titleStyle.Render(
			formatElapsed(elapsed),
		),

		mutedStyle.Render(
			fmt.Sprintf(
				"%d concurrent workers",
				m.scanWorkers,
			),
		),

		"",

		successStyle.Render("Read-only operation"),

		mutedStyle.Render(
			"No files are being modified.",
		),

		"",

		footerStyle.Render(
			"Esc Cancel scan   q Quit",
		),
	)

	return lipgloss.Place(
		max(1, m.width-4),
		max(1, m.height-2),
		lipgloss.Center,
		lipgloss.Center,
		content,
	)
}

func formatElapsed(d time.Duration) string {
	minutes := int(d.Minutes())
	seconds := int(d.Seconds()) % 60
	tenths := int(d.Milliseconds()/100) % 10

	return fmt.Sprintf(
		"%02d:%02d.%d",
		minutes,
		seconds,
		tenths,
	)
}

func usageBar(percent float64, width int) string {
	percent = max(0, min(100, percent))
	filled := int(percent / 100 * float64(width))

	color := colorSuccess

	switch {
	case percent >= 90:
		color = colorError
	case percent >= 75:
		color = colorWarning
	}

	used := lipgloss.NewStyle().
		Foreground(color).
		Render(strings.Repeat("█", filled))

	free := lipgloss.NewStyle().
		Foreground(colorBorder).
		Render(strings.Repeat("░", width-filled))

	return used + free
}

func formatBytes(size uint64) string {
	const unit = 1024

	if size < unit {
		return fmt.Sprintf("%d B", size)
	}

	div, exp := uint64(unit), 0

	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}

	return fmt.Sprintf(
		"%.2f %ciB",
		float64(size)/float64(div),
		"KMGTPE"[exp],
	)
}

func (m model) viewExplorer() string {
	result := m.scanResult

	if result == nil {
		return warningStyle.Render(
			"No scan results available.",
		)
	}

	var b strings.Builder

	b.WriteString(titleStyle.Render("WINZCLEAN"))
	b.WriteString("\n")

	b.WriteString(
		successStyle.Render("Scan completed"),
	)
	b.WriteString("\n\n")

	b.WriteString(
		textStyle.Render("Path: " + result.Path),
	)
	b.WriteString("\n")

	b.WriteString(fmt.Sprintf(
		"Logical size: %s\n",
		formatBytes(result.TotalBytes),
	))

	b.WriteString(fmt.Sprintf(
		"Files:        %d\n",
		result.TotalFiles,
	))

	b.WriteString(fmt.Sprintf(
		"Directories:  %d\n",
		result.TotalDirs,
	))

	b.WriteString(fmt.Sprintf(
		"Skipped:      %d\n",
		result.Skipped,
	))

	b.WriteString(fmt.Sprintf(
		"Duration:     %s\n",
		result.Duration.Round(time.Millisecond),
	))

	b.WriteString("\n")

	if !result.Complete {
		b.WriteString(warningStyle.Render(
			"Partial scan: some entries were skipped.",
		))
		b.WriteString("\n\n")
	}

	b.WriteString(accentStyle.Render(
		"Largest entries",
	))
	b.WriteString("\n\n")

	limit := min(
		len(result.Entries),
		10,
		max(0, m.height-19),
	)

	for _, entry := range result.Entries[:limit] {
		name := entry.Name

		if entry.IsDir {
			name += "\\"
		}

		line := fmt.Sprintf(
			"%-28s %s",
			name,
			formatBytes(entry.Size),
		)

		b.WriteString(
			lipgloss.NewStyle().
				MaxWidth(max(1, m.width-4)).
				Render(line),
		)
		b.WriteString("\n")
	}

	b.WriteString("\n")

	b.WriteString(footerStyle.Render(
		"Esc Back   r Rescan   q Quit",
	))

	return b.String()
}
