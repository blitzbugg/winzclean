package tui

import (
	"fmt"
	"strings"

	"github.com/blitzbugg/winzclean/internal/version"
	"github.com/blitzbugg/winzclean/internal/windows"
	"github.com/charmbracelet/lipgloss"
	"time"
)

func (m model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Initializing WinzClean..."
	}

	if m.width < 40 || m.height < 18 {
		return "Terminal too small. Please resize to at least 40x18."
	}

	var content string

	switch m.screen {
	case screenDrives:
		content = m.viewDrives()

	case screenScanning:
		content = m.viewScanning()

	case screenExplorer:
		switch {
		case m.cleanup.active:
			content = m.viewCleanup()

		case m.showOpportunities:
			content = m.viewOpportunities()

		case m.showIntelligence:
			content = m.viewIntelligence()

		case m.showHelp:
			content = m.viewHelp()

		case m.showPath:
			content = m.viewFullPath()

		default:
			content = m.viewExplorer()
		}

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
	b.WriteString(mutedStyle.Render("v" + version.Current))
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
			truncateText("Failed to detect drives: "+m.err.Error(), max(1, m.width-4)),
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

	controls := "↑/↓ Navigate  Enter Select  r Refresh  q Quit"
	if m.width < 60 {
		controls = "↑↓ Move Enter Open r Refresh q Quit"
	}
	if m.cursor >= 0 && m.cursor < len(m.drives) &&
		m.drives[m.cursor].Error != "" {
		controls = "Unavailable | r Refresh | q Quit"
	}
	b.WriteString(footerStyle.Render(truncateText(controls, max(1, m.width-4))))

	return b.String()
}

func (m model) renderDrive(drive windows.Drive, selected bool) string {
	width := max(1, min(m.width-8, 76))
	contentWidth := max(1, width-2)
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

	header := truncateText(prefix+drive.Path+"  "+label+"  "+drive.FileSystem, contentWidth)
	heading := accentStyle.Render(header)

	if drive.Error != "" {
		return style.Width(width).Render(
			heading + "\n" +
				warningStyle.Render("Unavailable") + "\n" +
				mutedStyle.Render(truncateText(drive.Error, contentWidth)),
		)
	}

	if drive.TotalBytes == 0 {
		return style.Width(width).Render(
			heading + "\n" + warningStyle.Render("Capacity unavailable") + "\n",
		)
	}

	percent := float64(drive.UsedBytes) / float64(drive.TotalBytes) * 100
	percent = max(0, min(100, percent))
	bar := usageBar(percent, max(1, contentWidth-8))
	details := fmt.Sprintf("%s free / %s total",
		formatBytes(drive.FreeBytes), formatBytes(drive.TotalBytes))

	return style.Width(width).Render(
		heading + "\n" +
			bar + fmt.Sprintf(" %.0f%%", percent) + "\n" +
			mutedStyle.Render(truncateText(details, contentWidth)),
	)
}

func (m model) viewScanning() string {
	if m.selected == nil && m.scanPath == "" {
		return "No drive selected."
	}

	if m.err != nil {
		// Wrap and bound diagnostics so the recovery controls remain on
		// screen, even with a long Windows path or a compact terminal.
		width := max(1, m.width-4)
		reason := strings.Split(wrapIntelligenceText(m.err.Error(), width), "\n")
		maxReasonRows := max(1, m.height-2-7)
		if len(reason) > maxReasonRows {
			reason = append(reason[:maxReasonRows-1], "Additional details truncated.")
		}
		lines := []string{
			titleStyle.Render("WINZCLEAN"), "",
			errorStyle.Render("Scan failed"),
			textStyle.Render(truncateText(m.scanPath, width)), "",
		}
		lines = append(lines, reason...)
		lines = append(lines, "", mutedStyle.Render("r Retry | Esc Back | q Quit"))
		return strings.Join(lines, "\n")
	}

	elapsed := time.Since(m.scanStarted)

	// Keep the spinner and cancel controls visible at 40x18.
	if m.height < 24 || m.width < 60 {
		width := max(1, m.width-4)
		content := strings.Join([]string{
			titleStyle.Render("WINZCLEAN"),
			"",
			truncateText("Analyzing "+m.scanPath, width),
			"",
			m.spinner.View() + accentStyle.Render(" Scanning filesystem..."),
			formatElapsed(elapsed),
			fmt.Sprintf("%d concurrent workers", m.scanWorkers),
			"",
			successStyle.Render("Read-only operation"),
			mutedStyle.Render("Esc Cancel scan | q Quit"),
		}, "\n")
		return lipgloss.Place(width, max(1, m.height-2), lipgloss.Center, lipgloss.Center, content)
	}

	content := lipgloss.JoinVertical(
		lipgloss.Center,

		titleStyle.Render("WINZCLEAN"),

		"",

		textStyle.Render(
			truncateText(
				"Analyzing "+m.scanPath,
				max(1, m.width-8),
			),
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
