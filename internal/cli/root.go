package cli

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{
	Use:           "winzclean",
	Short:         "Windows storage analysis and cleanup utility",
	Long:          "WinzClean helps you understand and safely reclaim disk space on Windows.",
	Version:       "0.1.0-dev",
	SilenceUsage:  true,
	SilenceErrors: true,
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.AddCommand(drivesCmd)
	rootCmd.AddCommand(scanCmd)
}
