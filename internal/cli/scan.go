package cli

import (
	"fmt"
	"os"
	"os/signal"
	"runtime"

	"github.com/blitzbugg/winzclean/internal/scanner"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

var scanLimit int
var scanWorkers int

var scanCmd = &cobra.Command{
	Use:   "scan [path]",
	Short: "Analyse storage consumption in a directory",
	Args:  cobra.ExactArgs(1),

	RunE: func(cmd *cobra.Command, args []string) error {
		if scanLimit < 0 {
			return fmt.Errorf("limit cannot be negative")
		}

		ctx, stop := signal.NotifyContext(
			cmd.Context(),
			os.Interrupt,
		)
		defer stop()

		fmt.Printf(
			"Scanning %s with %d workers ...\n\n",
			args[0],
			scanWorkers,
		)

		result, err := scanner.ScanWithWorkers(
			ctx,
			args[0],
			scanWorkers,
		)

		if result == nil {
			return err
		}

		renderScanResult(result)

		return err
	},
}

func init() {
	scanCmd.Flags().IntVarP(
		&scanLimit,
		"limit",
		"n",
		20,
		"Maximum number of entries to display (0 for all)",
	)

	scanCmd.Flags().IntVarP(
		&scanWorkers,
		"workers",
		"w",
		min(runtime.NumCPU(), 8),
		"Number of concurrent scanning workers",
	)
}

func renderScanResult(result *scanner.Result) {
	header := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("39"))

	warning := lipgloss.NewStyle().
		Foreground(lipgloss.Color("214"))

	success := lipgloss.NewStyle().
		Foreground(lipgloss.Color("42"))

	fmt.Println(header.Render("WINZCLEAN — STORAGE ANALYSIS"))
	fmt.Println()

	fmt.Printf("Path:        %s\n", result.Path)
	fmt.Printf("Size:        %s (logical)\n", formatBytes(result.TotalBytes))
	fmt.Printf("Files:       %d\n", result.TotalFiles)
	fmt.Printf("Directories: %d\n", result.TotalDirs)
	fmt.Printf("Skipped:     %d\n", result.Skipped)
	fmt.Printf("Duration:    %s\n", result.Duration.Round(1000000))
	fmt.Println()

	entries := result.Entries

	if scanLimit > 0 && len(entries) > scanLimit {
		entries = entries[:scanLimit]
	}

	for _, entry := range entries {
		percent := 0.0

		if result.TotalBytes > 0 {
			percent = float64(entry.Size) /
				float64(result.TotalBytes) * 100
		}

		name := entry.Name

		if entry.IsDir {
			name += "\\"
		}

		fmt.Printf("%-32s %12s\n",
			name,
			formatBytes(entry.Size),
		)

		fmt.Printf("%s %5.1f%%\n\n",
			renderBar(percent, 30),
			percent,
		)
	}

	fmt.Printf("Showing %d of %d entries\n",
		len(entries),
		len(result.Entries),
	)

	if !result.Complete {
		fmt.Println(warning.Render(
			"Partial scan: some entries were skipped or inaccessible.",
		))
	} else {
		fmt.Println(success.Render("Scan completed successfully."))
	}

	fmt.Println("No files modified.")
}
