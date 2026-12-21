package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"

	"github.com/blitzbugg/winzclean/internal/scanner"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

var scanCmd = newScanCommand()

func newScanCommand() *cobra.Command {
	var limit int
	var workers int

	cmd := &cobra.Command{
		Use:   "scan [path]",
		Short: "Analyse storage consumption in a directory",
		Args:  cobra.ExactArgs(1),

		RunE: func(cmd *cobra.Command, args []string) error {
			// Reject invalid requests before announcing a scan.
			if strings.TrimSpace(args[0]) == "" {
				return fmt.Errorf("scan path cannot be empty")
			}
			if limit < 0 {
				return fmt.Errorf("limit cannot be negative")
			}
			if workers < 1 || workers > 128 {
				return fmt.Errorf("workers must be between 1 and 128")
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()

			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Scanning %s with %d workers ...\n\n", terminalText(args[0]), workers)

			result, err := scanner.ScanWithWorkers(ctx, args[0], workers)
			if result == nil {
				if err == nil {
					return fmt.Errorf("scan returned no result")
				}
				return err
			}

			renderScanResult(out, result, limit, err)
			return err
		},
	}

	cmd.Flags().IntVarP(&limit, "limit", "n", 20,
		"Maximum number of entries to display (0 for all)")
	cmd.Flags().IntVarP(&workers, "workers", "w", min(runtime.NumCPU(), 8),
		"Number of concurrent scanning workers (1-128)")

	return cmd
}

func renderScanResult(out io.Writer, result *scanner.Result, limit int, scanErr error) {
	header := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	warning := lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	success := lipgloss.NewStyle().Foreground(lipgloss.Color("42"))

	fmt.Fprintln(out, header.Render("WINZCLEAN — STORAGE ANALYSIS"))
	fmt.Fprintln(out)
	fmt.Fprintf(out, "Path:        %s\n", terminalText(result.Path))
	fmt.Fprintf(out, "Size:        %s (logical)\n", formatBytes(result.TotalBytes))
	fmt.Fprintf(out, "Files:       %d\n", result.TotalFiles)
	fmt.Fprintf(out, "Directories: %d\n", result.TotalDirs)
	fmt.Fprintf(out, "Skipped:     %d\n", result.Skipped)
	fmt.Fprintf(out, "Duration:    %s\n\n", result.Duration.Round(1000000))

	entries := result.Entries
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}

	for _, entry := range entries {
		percent := 0.0
		if result.TotalBytes > 0 {
			percent = float64(entry.Size) / float64(result.TotalBytes) * 100
		}

		name := terminalText(entry.Name)
		if entry.IsDir {
			name += "\\"
		}
		fmt.Fprintf(out, "%-32s %12s\n", name, formatBytes(entry.Size))
		fmt.Fprintf(out, "%s %5.1f%%\n\n", renderBar(percent, 30), percent)
	}

	fmt.Fprintf(out, "Showing %d of %d entries\n", len(entries), len(result.Entries))

	switch {
	case errors.Is(scanErr, context.Canceled):
		fmt.Fprintln(out, warning.Render("Scan cancelled; results are incomplete."))
	case errors.Is(scanErr, context.DeadlineExceeded):
		fmt.Fprintln(out, warning.Render("Scan timed out; results are incomplete."))
	case scanErr != nil:
		fmt.Fprintln(out, warning.Render("Scan stopped with an error; results are incomplete."))
	case !result.Complete:
		fmt.Fprintln(out, warning.Render("Partial scan: some entries were skipped or inaccessible."))
	default:
		fmt.Fprintln(out, success.Render("Scan completed successfully."))
	}

	// The scanner records at most 100 errors. Limit terminal diagnostics
	// to a few examples; skips also include deliberately excluded entries.
	const maxDisplayedErrors = 5
	if len(result.Errors) > 0 {
		n := min(maxDisplayedErrors, len(result.Errors))
		fmt.Fprintf(out, "\nRecorded errors (%d of %d shown):\n", n, len(result.Errors))
		for _, issue := range result.Errors[:n] {
			fmt.Fprintf(out, "  %s: %s\n", terminalText(issue.Path), terminalText(issue.Message))
		}
	}

	fmt.Fprintln(out, "No files modified.")
}
