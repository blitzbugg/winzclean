package cli

import (
	"github.com/blitzbugg/winzclean/internal/tui"
	"github.com/blitzbugg/winzclean/internal/version"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:           "winzclean",
	Short:         "Windows storage analysis and cleanup utility",
	Long:          "WinzClean helps you understand and safely reclaim disk space on Windows.",
	Version:       version.Current,
	SilenceUsage:  true,
	SilenceErrors: true,

	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return tui.Run()
	},
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.AddCommand(drivesCmd)
	rootCmd.AddCommand(scanCmd)
}
