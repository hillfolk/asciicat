package actions

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

var (
	errNoRunToRerun = i18n.Err("재실행할 실행이 없습니다")
	errNotActive    = i18n.Err("진행 중인 실행만 취소할 수 있습니다")
	errNoWorkflows  = i18n.Err("활성 워크플로가 없습니다")
	errDetached     = i18n.Err("브랜치를 체크아웃한 상태에서 실행하세요")
	errBranchFilter = i18n.Err("현재 브랜치 필터는 브랜치를 체크아웃한 상태에서 쓸 수 있습니다")
	errNoGit        = i18n.Err("현재 브랜치를 알 수 없습니다")
)

// actionDoneMsg is the result of a run action. refresh asks the tab to reload
// the list and the jobs of run.
type actionDoneMsg struct {
	run     int64
	text    string
	err     error
	refresh bool
}

// runAction runs fn through kit.RunAction (ActionTimeout) and wraps the result.
func runAction(done actionDoneMsg, fn func(ctx context.Context) error) tea.Cmd {
	return kit.RunAction(fn, func(err error) tea.Msg { done.err = err; return done })
}

// rerunRequest asks before rerunning run. Only a run that failed offers
// "failed jobs only"; any other run is rerun whole.
func rerunRequest(d kit.Deps, run gh.Run) kit.ConfirmRequest {
	req := kit.ConfirmRequest{Tab: i18n.T(tabName), Prompt: fmt.Sprintf(i18n.T("실행 #%d 을 재실행합니다"), run.Number)}
	if run.Conclusion == "failure" {
		req.Choices = []string{i18n.T("실패한 잡만"), i18n.T("전체")}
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

// rerunFn is the call that reruns run id, shared by the single and bulk rerun.
func rerunFn(d kit.Deps, id int64, failedOnly bool) func(ctx context.Context) error {
	return func(ctx context.Context) error { return d.GH.RerunRun(ctx, id, failedOnly) }
}

func rerunCmd(d kit.Deps, run gh.Run, failedOnly bool) tea.Cmd {
	done := actionDoneMsg{run: run.ID, text: fmt.Sprintf(i18n.T("실행 #%d 을 재실행했습니다"), run.Number), refresh: true}
	return runAction(done, rerunFn(d, run.ID, failedOnly))
}

// cancelRequest asks before cancelling run; the caller checks run.Active().
func cancelRequest(d kit.Deps, run gh.Run) kit.ConfirmRequest {
	return kit.ConfirmRequest{
		Tab:    i18n.T(tabName),
		Prompt: fmt.Sprintf(i18n.T("실행 #%d 을 취소합니다"), run.Number),
		Run:    func(int, bool) tea.Cmd { return cancelCmd(d, run) },
	}
}

// cancelFn is the call that cancels run id, shared by the single and bulk cancel.
func cancelFn(d kit.Deps, id int64) func(ctx context.Context) error {
	return func(ctx context.Context) error { return d.GH.CancelRun(ctx, id) }
}

func cancelCmd(d kit.Deps, run gh.Run) tea.Cmd {
	done := actionDoneMsg{run: run.ID, text: fmt.Sprintf(i18n.T("실행 #%d 을 취소했습니다"), run.Number), refresh: true}
	return runAction(done, cancelFn(d, run.ID))
}

// Tags of the BulkDoneMsg of each bulk action.
const (
	tagBulkRerun  = "actions-rerun"
	tagBulkCancel = "actions-cancel"
)

// bulkKey asks before rerunning (rerun) or cancelling the marked runs. Only
// the runs' list data is used: cancel skips runs that are not Active.
func (t *tab) bulkKey(rerun bool) tea.Cmd {
	var items []kit.BulkItem
	excluded, anyFailed := 0, false
	failed := map[string]bool{}
	for _, r := range t.list.MarkedVisible() {
		id, err := strconv.ParseInt(r.ID, 10, 64)
		run, ok := t.runs[id]
		if err != nil || !ok || (!rerun && !run.Active()) {
			excluded++
			continue
		}
		items = append(items, kit.BulkItem{ID: r.ID, Label: fmt.Sprintf("#%d", run.Number)})
		if run.Conclusion == "failure" {
			failed[r.ID] = true
			anyFailed = true
		}
	}
	if len(t.list.MarkedVisible()) == 0 {
		return kit.StatusErrCmd(kit.ErrMarksHidden)
	}
	if len(items) == 0 {
		if rerun {
			return kit.StatusErrCmd(errNoRunToRerun)
		}
		return kit.StatusErrCmd(errNotActive)
	}
	hidden := t.list.HiddenMarked()
	req := kit.ConfirmRequest{Tab: i18n.T(tabName)}
	tag, call := tagBulkCancel, func(id int64, _ bool) func(context.Context) error { return cancelFn(t.d, id) }
	if rerun {
		tag, call = tagBulkRerun, func(id int64, failedOnly bool) func(context.Context) error { return rerunFn(t.d, id, failedOnly) }
		req.Prompt = kit.BulkPrompt(i18n.T("재실행"), items, excluded, hidden)
		if anyFailed {
			req.Choices = []string{i18n.T("실패한 잡만"), i18n.T("전체")}
		}
	} else {
		req.Prompt = kit.BulkPrompt(i18n.T("실행 취소"), items, excluded, hidden)
	}
	req.Run = func(choice int, _ bool) tea.Cmd {
		if choice < 0 || (len(req.Choices) > 0 && choice >= len(req.Choices)) {
			return nil
		}
		failedOnly := len(req.Choices) > 0 && choice == 0
		return t.bulk.Start(func(ctx context.Context) tea.Cmd {
			return kit.RunBulk(ctx, tag, items, func(ctx context.Context, id string) error {
				n, err := strconv.ParseInt(id, 10, 64)
				if err != nil {
					return err
				}
				// --failed on a run that did not fail is an error: rerun it whole.
				return call(n, failedOnly && failed[id])(ctx)
			})
		})
	}
	return kit.ConfirmCmd(req)
}

// openCmd opens run id in the browser.
func openCmd(d kit.Deps, id int64) tea.Cmd {
	done := actionDoneMsg{run: id, text: i18n.T("실행을 브라우저로 열었습니다")}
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

// prepMsg carries the prepared workflow prompt (or why there is none) back to
// the tab, which clears its busy flag and only then asks the root to show it.
type prepMsg struct {
	req kit.ConfirmRequest
	err error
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
			return prepMsg{err: err}
		}
		choices := make([]string, len(wfs))
		for i, w := range wfs {
			choices[i] = string(w.Name)
		}
		return prepMsg{req: kit.ConfirmRequest{
			Tab:     i18n.T(tabName),
			Prompt:  fmt.Sprintf(i18n.T("워크플로를 %s 에서 실행합니다"), branch),
			Choices: choices,
			Run: func(choice int, _ bool) tea.Cmd {
				if choice < 0 || choice >= len(wfs) {
					return nil
				}
				return dispatchCmd(d, wfs[choice], branch)
			},
		}}
	}
}

func dispatchCmd(d kit.Deps, w gh.Workflow, branch string) tea.Cmd {
	done := actionDoneMsg{text: fmt.Sprintf(i18n.T("워크플로 %s 을 %s 에서 실행했습니다"), w.Name, branch), refresh: true}
	return runAction(done, func(ctx context.Context) error { return d.GH.RunWorkflow(ctx, w.ID, branch) })
}
