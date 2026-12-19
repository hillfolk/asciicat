package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "asciicat",
	Short: "A CLI application template with a Bubble Tea progress TUI",
	Long: `asciicat is a starting point for new Go CLI applications.

It ships with a 'run' subcommand that demonstrates a multi-step progress
TUI built on charmbracelet/bubbletea, with an automatic plain-output
fallback when stdout is not a terminal.`,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
