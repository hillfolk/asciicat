package actions

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

var (
	errNotActive    = errors.New("진행 중인 실행만 취소할 수 있습니다")
	errNoWorkflows  = errors.New("활성 워크플로가 없습니다")
	errDetached     = errors.New("브랜치를 체크아웃한 상태에서 실행하세요")
	errBranchFilter = errors.New("현재 브랜치 필터는 브랜치를 체크아웃한 상태에서 쓸 수 있습니다")
	errNoGit        = errors.New("현재 브랜치를 알 수 없습니다")
)

// actionDoneMsg is the result of a run action. refresh asks the tab to reload
// the list and the jobs of run.
type actionDoneMsg struct {
	run     int64
	text    string
	err     error
	refresh bool
}

// runAction runs fn in a tea.Cmd under its own timeout and wraps the result.
func runAction(done actionDoneMsg, fn func(ctx context.Context) error) tea.Cmd {
	return func() tea.Msg {
		done.err = kit.RunWithTimeout(kit.QueryTimeout, fn)
		return done
	}
}

// rerunRequest asks before rerunning run. Only a run that failed offers
// "failed jobs only"; any other run is rerun whole.
func rerunRequest(d kit.Deps, run gh.Run) kit.ConfirmRequest {
	req := kit.ConfirmRequest{Prompt: fmt.Sprintf("실행 #%d 을 재실행합니다", run.Number)}
	if run.Conclusion == "failure" {
		req.Choices = []string{"실패한 잡만", "전체"}
		req.Run = func(choice int, _ bool) tea.Cmd {
			if choice < 0 || choice > 1 {
				return nil
			}
			return rerunCmd(d, run, choice == 0)
		}
		return req
	}
	req.Run = func(int, bool) tea.Cmd { return rerunCmd(d, run, false) }
	return req
}

func rerunCmd(d kit.Deps, run gh.Run, failedOnly bool) tea.Cmd {
	done := actionDoneMsg{run: run.ID, text: fmt.Sprintf("실행 #%d 을 재실행했습니다", run.Number), refresh: true}
	return runAction(done, func(ctx context.Context) error { return d.GH.RerunRun(ctx, run.ID, failedOnly) })
}

// cancelRequest asks before cancelling run; the caller checks run.Active().
func cancelRequest(d kit.Deps, run gh.Run) kit.ConfirmRequest {
	return kit.ConfirmRequest{
		Prompt: fmt.Sprintf("실행 #%d 을 취소합니다", run.Number),
		Run:    func(int, bool) tea.Cmd { return cancelCmd(d, run) },
	}
}

func cancelCmd(d kit.Deps, run gh.Run) tea.Cmd {
	done := actionDoneMsg{run: run.ID, text: fmt.Sprintf("실행 #%d 을 취소했습니다", run.Number), refresh: true}
	return runAction(done, func(ctx context.Context) error { return d.GH.CancelRun(ctx, run.ID) })
}

// openCmd opens run id in the browser.
func openCmd(d kit.Deps, id int64) tea.Cmd {
	done := actionDoneMsg{run: id, text: "실행을 브라우저로 열었습니다"}
	return runAction(done, func(ctx context.Context) error {
		return d.GH.OpenInBrowser(ctx, "run", strconv.FormatInt(id, 10))
	})
}

// currentBranch reads the checked-out branch; a detached HEAD is reported as
// detached, which callers turn into their own message.
func currentBranch(ctx context.Context, git *gitinfo.Ops, detached error) (string, error) {
	if git == nil {
		return "", errNoGit
	}
	b, _, _, _, err := git.Current(ctx)
	if err != nil {
		return "", err
	}
	if b == "HEAD" {
		return "", detached
	}
	return b, nil
}

// workflowPrepCmd lists the active workflows and reads the current branch
// (inside the command, never in Update) and answers with the confirm request
// that dispatches one of them, or a status error.
func workflowPrepCmd(d kit.Deps) tea.Cmd {
	return func() tea.Msg {
		var wfs []gh.Workflow
		var branch string
		err := kit.RunWithTimeout(kit.QueryTimeout, func(ctx context.Context) error {
			var err error
			if wfs, err = d.GH.ListWorkflows(ctx); err != nil {
				return err
			}
			if len(wfs) == 0 {
				return errNoWorkflows
			}
			branch, err = currentBranch(ctx, d.Git, errDetached)
			return err
		})
		if err != nil {
			return kit.StatusMsg{Err: err}
		}
		choices := make([]string, len(wfs))
		for i, w := range wfs {
			choices[i] = string(w.Name)
		}
		return kit.ConfirmRequest{
			Prompt:  fmt.Sprintf("워크플로를 %s 에서 실행합니다", branch),
			Choices: choices,
			Run: func(choice int, _ bool) tea.Cmd {
				if choice < 0 || choice >= len(wfs) {
					return nil
				}
				return dispatchCmd(d, wfs[choice], branch)
			},
		}
	}
}

func dispatchCmd(d kit.Deps, w gh.Workflow, branch string) tea.Cmd {
	done := actionDoneMsg{text: fmt.Sprintf("워크플로 %s 을 %s 에서 실행했습니다", w.Name, branch), refresh: true}
	return runAction(done, func(ctx context.Context) error { return d.GH.RunWorkflow(ctx, w.ID, branch) })
}
