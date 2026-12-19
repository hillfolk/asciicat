package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/termui"
)

var (
	termChildCmd string
	termDir      string
	termNoTUI    bool
	termInterval time.Duration
)

var termCmd = &cobra.Command{
	Use:   "term",
	Short: "Run a child command in a live embedded terminal beside repo/code info",
	Long: `term launches a child command (default: claude) inside a live embedded
terminal in the right pane, while the left pane shows git worktree, status,
recent commits and code statistics that refresh automatically.

Focus starts on the terminal so every keystroke goes to the child. Press
ctrl+o to switch focus to the info sidebar (where r refreshes, j/k scroll and
q quits), and ctrl+o again to return to the terminal.

When stdout is not a terminal, or with --no-tui, term prints a one-shot text
snapshot of the repository information and exits instead of starting the TUI.`,
	RunE: runTerm,
}

func init() {
	termCmd.Flags().StringVar(&termChildCmd, "cmd", "claude", "child command to run in the embedded terminal")
	termCmd.Flags().StringVar(&termDir, "dir", "", "repository directory to inspect (default: current directory)")
	termCmd.Flags().BoolVar(&termNoTUI, "no-tui", false, "print a one-shot info snapshot instead of the interactive TUI")
	termCmd.Flags().DurationVar(&termInterval, "interval", 4*time.Second, "sidebar auto-refresh interval (0 disables)")
	rootCmd.AddCommand(termCmd)
}

func runTerm(_ *cobra.Command, _ []string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	dir := termDir
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("resolve working directory: %w", err)
		}
		dir = wd
	}

	argv := strings.Fields(termChildCmd)
	if len(argv) == 0 {
		return fmt.Errorf("--cmd must not be empty")
	}

	// Plain fallback: no interactive terminal when stdout is not a TTY.
	if termNoTUI || !isatty.IsTerminal(os.Stdout.Fd()) {
		info, _ := gitinfo.Gather(ctx, dir)
		fmt.Fprintln(os.Stdout, termui.FormatPlain(info))
		return nil
	}

	interval := termInterval
	if interval < 0 {
		interval = 0 // negative disables auto-refresh, same as zero
	}

	model := termui.New(termui.Options{
		Dir:      dir,
		Command:  argv,
		Interval: interval,
	})

	p := tea.NewProgram(model, tea.WithAltScreen(), tea.WithContext(ctx))
	final, err := p.Run()

	// Always tear down the child process and PTY, however the loop ended
	// (sidebar quit, child exit, or a SIGINT/SIGTERM that cancelled ctx) — the
	// sidebar 'q' path is not the only way out, so cleanup cannot live there.
	if fm, ok := final.(termui.Model); ok {
		fm.Close()
		if err == nil {
			return fm.EndErr()
		}
	}
	return err
}
