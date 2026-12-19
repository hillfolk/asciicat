package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/hillfolk/asciicat/internal/cmdrun"
	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/ui"
	"github.com/hillfolk/asciicat/internal/ui/actions"
	"github.com/hillfolk/asciicat/internal/ui/code"
	"github.com/hillfolk/asciicat/internal/ui/issues"
	"github.com/hillfolk/asciicat/internal/ui/kit"
	"github.com/hillfolk/asciicat/internal/ui/prs"
)

// preflightTimeout bounds the startup checks.
const preflightTimeout = 30 * time.Second

// errReported marks an error whose message was already written to stderr.
var errReported = errors.New("reported")

var rootCmd = &cobra.Command{
	Use:   "asciicat",
	Short: "현재 레포의 코드·이슈·PR·액션을 다루는 터미널 깃허브 뷰어",
	Long: `asciicat은 현재 레포를 터미널에서 탐색하는 깃허브 뷰어입니다.

탭:
  코드    레포의 파일과 디렉터리를 탐색합니다.
  이슈    이슈 목록과 상세 내용을 확인합니다.
  PR      풀 리퀘스트 목록과 상세 내용을 확인합니다.
  액션    워크플로 실행 현황을 확인합니다.`,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runApp,
}

// fail writes msg to stderr and returns the sentinel that makes Execute exit 1.
func fail(cmd *cobra.Command, msg string) error {
	fmt.Fprintln(cmd.ErrOrStderr(), msg)
	return errReported
}

func runApp(cmd *cobra.Command, _ []string) error {
	if !isatty.IsTerminal(os.Stdout.Fd()) && !isatty.IsCygwinTerminal(os.Stdout.Fd()) {
		return fail(cmd, "asciicat은 터미널에서 실행해야 합니다.")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fail(cmd, err.Error())
	}
	runner := cmdrun.Exec{Dir: cwd}

	ctx, cancel := context.WithTimeout(cmd.Context(), preflightTimeout)
	defer cancel()
	problem, detail, err := gh.Preflight(ctx, runner)
	if err != nil {
		return fail(cmd, firstLine(err))
	}
	if problem != gh.ProblemNone {
		return fail(cmd, preflightMessage(problem, detail))
	}
	client := &gh.Client{R: runner}
	repo, err := client.Repo(ctx)
	if err != nil {
		return fail(cmd, firstLine(err))
	}
	out, err := runner.Run(ctx, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return fail(cmd, firstLine(err))
	}
	root := strings.TrimSpace(string(out))

	deps := kit.Deps{
		GH:          client,
		Git:         &gitinfo.Ops{R: runner, Dir: root},
		Repo:        repo,
		Root:        root,
		Interactive: kit.Interactive,
		Edit:        kit.Edit,
	}
	tabs := []kit.Tab{code.New(deps), issues.New(deps), prs.New(deps), actions.New(deps)}
	_, err = tea.NewProgram(ui.New(deps, tabs), tea.WithAltScreen()).Run()
	return err
}

// preflightMessage is the guidance for problem with the failing command's own
// first stderr line under it, so e.g. an offline machine is not mistaken for a
// missing login.
func preflightMessage(problem gh.PreflightProblem, detail string) string {
	if detail == "" {
		return problem.Message()
	}
	return problem.Message() + "\n  " + detail
}

// firstLine returns the error's first line; cmdrun errors already read well.
func firstLine(err error) string {
	var ce *cmdrun.Error
	if errors.As(err, &ce) {
		return ce.FirstLine()
	}
	line, _, _ := strings.Cut(err.Error(), "\n")
	return line
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		if !errors.Is(err, errReported) {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}
