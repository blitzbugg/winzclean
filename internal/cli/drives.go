package cli

import (
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/blitzbugg/winzclean/internal/windows"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

var drivesCmd = newDrivesCommand()

func newDrivesCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "drives",
		Short: "List available Windows drives",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			drives, err := windows.GetDrives()
			if err != nil {
				return err
			}
			renderDrives(cmd.OutOrStdout(), drives)
			return nil
		},
	}
}

func renderDrives(out io.Writer, drives []windows.Drive) {
	header := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	fmt.Fprintln(out, header.Render("WINZCLEAN"))
	fmt.Fprintln(out, "Windows Storage Explorer")
	fmt.Fprintln(out)

	for _, drive := range drives {
		if drive.Error != "" {
			fmt.Fprintf(out, "%s — Unavailable: %s\n\n",
				terminalText(drive.Path), terminalText(drive.Error))
			continue
		}

		percentage := 0.0
		if drive.TotalBytes > 0 {
			percentage = float64(drive.UsedBytes) / float64(drive.TotalBytes) * 100
		}

		label := drive.Label
		if label == "" {
			label = "Local Disk"
		}

		filesystem := drive.FileSystem
		if filesystem == "" {
			filesystem = "Unknown filesystem"
		}

		fmt.Fprintf(out, "%s %s [%s]\n", terminalText(drive.Path),
			terminalText(label), terminalText(filesystem))

		if drive.TotalBytes == 0 {
			fmt.Fprintln(out, "Capacity unavailable")
			fmt.Fprintln(out)
			continue
		}

		fmt.Fprintf(out, "%s %.1f%%\n", renderBar(percentage, 30), percentage)
		fmt.Fprintf(out, "Total: %s | Used: %s | Free: %s\n\n",
			formatBytes(drive.TotalBytes), formatBytes(drive.UsedBytes), formatBytes(drive.FreeBytes))
	}

	fmt.Fprintf(out, "%d drives detected\n", len(drives))
}

// Terminal output is not a filesystem command. Preserve printable
// characters, but never emit control sequences or formatting characters
// from drive labels, file names or diagnostic text.
func terminalText(value string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '�'
		}
		return r
	}, value)
}

func renderBar(percent float64, width int) string {
	percent = max(0, min(100, percent))
	filled := int(percent / 100 * float64(width))

	color := "42"

	if percent >= 90 {
		color = "196"
	} else if percent >= 75 {
		color = "214"
	}

	used := lipgloss.NewStyle().
		Foreground(lipgloss.Color(color))

	free := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240"))

	return used.Render(strings.Repeat("█", filled)) +
		free.Render(strings.Repeat("░", width-filled))
}

func formatBytes(bytes uint64) string {
	const unit = 1024

	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}

	value := float64(bytes)
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	index := 0

	for value >= unit && index < len(units)-1 {
		value /= unit
		index++
	}

	return fmt.Sprintf("%.2f %s", value, units[index])
}
