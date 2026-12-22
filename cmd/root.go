package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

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
	Use:   "asciicat [경로]",
	Short: "현재 레포의 코드·이슈·PR·액션을 다루는 터미널 깃허브 뷰어",
	Long: `asciicat은 현재 레포를 터미널에서 탐색하는 깃허브 뷰어입니다.

경로를 주면 그 디렉터리의 레포를 엽니다(레포 안의 하위 디렉터리도 됩니다).
경로가 없으면 현재 디렉터리를 씁니다.

탭:
  코드    레포의 파일과 디렉터리를 탐색합니다.
  이슈    이슈 목록과 상세 내용을 확인합니다.
  PR      풀 리퀘스트 목록과 상세 내용을 확인합니다.
  액션    워크플로 실행 현황을 확인합니다.`,
	Args:          cobra.MaximumNArgs(1),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE:          runApp,
}

// fail writes msg to stderr and returns the sentinel that makes Execute exit 1.
func fail(cmd *cobra.Command, msg string) error {
	fmt.Fprintln(cmd.ErrOrStderr(), msg)
	return errReported
}

var (
	noMouse  bool
	langFlag string
)

// The flag help is still Korean here: init runs before the language is known,
// and localize translates it afterwards.
func init() {
	rootCmd.Flags().BoolVar(&noMouse, "no-mouse", false, i18n.T("마우스 입력을 끕니다(터미널의 드래그 선택을 그대로 쓰려면)"))
	rootCmd.PersistentFlags().StringVar(&langFlag, "lang", "", i18n.T("화면 언어: ko 또는 en (기본: 시스템 언어)"))
}

// chooseLang picks the display language before cobra parses anything, because
// the help text itself is translated: a --lang argument wins, then the
// environment and the system language. bad is the value of an unsupported
// --lang; lang is then what the environment chose, for reporting it.
func chooseLang(args []string, getenv func(string) string, system func() string) (lang i18n.Lang, bad string) {
	lang = i18n.FromEnv(getenv, system)
	for i, a := range args {
		if a == "--" {
			break
		}
		v, ok := strings.CutPrefix(a, "--lang=")
		if !ok {
			if a != "--lang" || i+1 >= len(args) {
				continue
			}
			v = args[i+1]
		}
		l, ok := i18n.Parse(v)
		if !ok {
			return lang, v
		}
		return l, ""
	}
	return lang, ""
}

// localize translates the text cobra prints: it is written in Korean in the
// command definitions, which are built before the language is known.
func localize(c *cobra.Command) {
	c.Use, c.Short, c.Long = i18n.T(c.Use), i18n.T(c.Short), i18n.T(c.Long)
	c.LocalFlags().VisitAll(func(f *pflag.Flag) { f.Usage = i18n.T(f.Usage) })
	for _, sub := range c.Commands() {
		localize(sub)
	}
}

// enterDir makes path the working directory, so git, gh and every program
// asciicat hands the terminal to all run in the chosen repository.
func enterDir(path string) error {
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return fmt.Errorf(i18n.T("경로를 열 수 없습니다: %s"), path)
	case !info.IsDir():
		return fmt.Errorf(i18n.T("디렉터리가 아닙니다: %s"), path)
	}
	if err := os.Chdir(path); err != nil {
		return fmt.Errorf(i18n.T("경로로 이동할 수 없습니다: %s"), path)
	}
	return nil
}

func runApp(cmd *cobra.Command, args []string) error {
	if !isatty.IsTerminal(os.Stdout.Fd()) && !isatty.IsCygwinTerminal(os.Stdout.Fd()) {
		return fail(cmd, i18n.T("asciicat은 터미널에서 실행해야 합니다."))
	}
	if len(args) == 1 {
		if err := enterDir(args[0]); err != nil {
			return fail(cmd, err.Error())
		}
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
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if !noMouse {
		opts = append(opts, tea.WithMouseCellMotion())
	}
	_, err = tea.NewProgram(ui.New(deps, tabs), opts...).Run()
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
	lang, bad := chooseLang(os.Args[1:], os.Getenv, i18n.SystemLanguage)
	i18n.Set(lang)
	if bad != "" {
		fmt.Fprintln(os.Stderr, i18n.F("지원하지 않는 언어입니다: %s (ko 또는 en)", bad))
		os.Exit(1)
	}
	localize(rootCmd)
	if err := rootCmd.Execute(); err != nil {
		if !errors.Is(err, errReported) {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}
