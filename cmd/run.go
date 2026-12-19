package cmd

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/hillfolk/asciicat/app/handler"
	"github.com/hillfolk/asciicat/internal/progress"
)

var noTUI bool

var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Run the demo pipeline with a Bubble Tea progress TUI",
	Long: `Run the demo pipeline. By default, an interactive Bubble Tea TUI is shown
when stdout is a terminal; otherwise plain line output is written to stderr.

Use --no-tui to force plain mode (useful in CI).`,
	RunE: runE,
}

func init() {
	runCmd.Flags().BoolVar(&noTUI, "no-tui", false, "force plain output (no TUI)")
	rootCmd.AddCommand(runCmd)
}

func runE(_ *cobra.Command, _ []string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	h := handler.NewSampleHandler()

	useTUI := !noTUI && isatty.IsTerminal(os.Stdout.Fd())
	if !useTUI {
		return h.Handle(ctx, progress.NewPlainReporter(os.Stderr))
	}

	model := progress.NewModel("Running pipeline")
	p := tea.NewProgram(model, tea.WithAltScreen(), tea.WithContext(ctx))
	reporter := progress.NewTUIReporter(p)

	var handlerErr error
	go func() {
		handlerErr = h.Handle(ctx, reporter)
	}()
	if _, err := p.Run(); err != nil {
		return err
	}
	if handlerErr != nil && !errors.Is(handlerErr, context.Canceled) {
		return handlerErr
	}
	return nil
}
