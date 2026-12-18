package cli

import (
	"fmt"
	"strings"

	"github.com/blitzbugg/winzclean/internal/windows"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

var drivesCmd = &cobra.Command{
	Use:   "drives",
	Short: "List available Windows drives",
	RunE: func(cmd *cobra.Command, args []string) error {
		drives, err := windows.GetDrives()
		if err != nil {
			return err
		}

		header := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("39"))

		fmt.Println(header.Render("WINZCLEAN"))
		fmt.Println("Windows Storage Explorer")
		fmt.Println()

		for _, drive := range drives {
			if drive.Error != "" {
				fmt.Printf("%s — Unavailable\n", drive.Path)
				continue
			}

			percentage := 0.0

			if drive.TotalBytes > 0 {
				percentage = float64(drive.UsedBytes) /
					float64(drive.TotalBytes) * 100
			}

			label := drive.Label
			if label == "" {
				label = "Local Disk"
			}

			fmt.Printf("%s %s [%s]\n",
				drive.Path,
				label,
				drive.FileSystem,
			)

			fmt.Printf("%s %.1f%%\n",
				renderBar(percentage, 30),
				percentage,
			)

			fmt.Printf("Total: %s | Used: %s | Free: %s\n\n",
				formatBytes(drive.TotalBytes),
				formatBytes(drive.UsedBytes),
				formatBytes(drive.FreeBytes),
			)
		}

		fmt.Printf("%d drives detected\n", len(drives))

		return nil
	},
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
