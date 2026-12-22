package code

import (
	"context"
	"errors"
	"fmt"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/cmdrun"
	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// actionDoneMsg is the result of a single action. branchChanged asks the root
// to re-read git (and every tab to reload); refresh reloads this tab only.
type actionDoneMsg struct {
	text          string
	err           error
	refresh       bool
	branchChanged bool
}

// actionErr reduces a git failure to its first stderr line.
func actionErr(err error) error {
	var ce *cmdrun.Error
	if errors.As(err, &ce) {
		return errors.New(ce.FirstLine())
	}
	return err
}

// runAction runs fn through kit.RunAction (ActionTimeout) and wraps the result.
func runAction(done actionDoneMsg, fn func(ctx context.Context) error) tea.Cmd {
	return kit.RunAction(fn, func(err error) tea.Msg { done.err = actionErr(err); return done })
}

var (
	errAlreadyCurrent = i18n.Err("이미 체크아웃된 브랜치입니다")
	errDetached       = i18n.Err("브랜치를 체크아웃한 상태에서 push 하세요")
)

// switchRefusal explains why b cannot be switched to, or returns nil.
func switchRefusal(b gitinfo.Branch) error {
	switch {
	case b.Current:
		return errAlreadyCurrent
	case b.Worktree != "":
		return fmt.Errorf(i18n.T("다른 워크트리에 체크아웃되어 있습니다: %s"), b.Worktree)
	}
	return nil
}

// switchCmd switches to b. A dirty tree makes git refuse; its message is shown and nothing is stashed.
func switchCmd(d kit.Deps, b gitinfo.Branch) tea.Cmd {
	done := actionDoneMsg{text: fmt.Sprintf(i18n.T("%s 로 전환했습니다"), b.Name), branchChanged: true}
	return runAction(done, func(ctx context.Context) error { return d.Git.Switch(ctx, b) })
}

// pullCmd fast-forwards the current branch; no confirmation.
func pullCmd(d kit.Deps) tea.Cmd {
	done := actionDoneMsg{text: i18n.T("pull 했습니다"), branchChanged: true}
	return runAction(done, func(ctx context.Context) error { return d.Git.Pull(ctx) })
}

// prepMsg carries the prepared push prompt (or why there is none) back to the
// tab, which clears its busy flag and only then asks the root to show it.
type prepMsg struct {
	req kit.ConfirmRequest
	err error
}

// pushPrepCmd reads the current branch inside the cmd and answers with the
// ConfirmRequest for pushing it, or a StatusMsg when pushing is not possible.
func pushPrepCmd(d kit.Deps) tea.Cmd {
	return func() tea.Msg {
		var (
			branch      string
			ahead       int
			hasUpstream bool
		)
		err := kit.RunWithTimeout(kit.QueryTimeout, func(ctx context.Context) error {
			var err error
			branch, ahead, _, hasUpstream, err = d.Git.Current(ctx)
			return err
		})
		switch {
		case err != nil:
			return prepMsg{err: actionErr(err)}
		case branch == "" || branch == "HEAD":
			return prepMsg{err: errDetached}
		}
		return prepMsg{req: pushRequest(d, branch, ahead, hasUpstream)}
	}
}

// pushRequest builds the confirmation for pushing branch.
func pushRequest(d kit.Deps, branch string, ahead int, hasUpstream bool) kit.ConfirmRequest {
	prompt := fmt.Sprintf(i18n.T("%s 를 origin 에 새로 push 합니다 (--set-upstream)"), branch)
	if hasUpstream {
		prompt = fmt.Sprintf(i18n.T("%s 를 push 합니다 (↑%d)"), branch, ahead)
	}
	return kit.ConfirmRequest{
		Tab:    i18n.T(tabName),
		Prompt: prompt,
		Run: func(int, bool) tea.Cmd {
			done := actionDoneMsg{text: fmt.Sprintf(i18n.T("%s 를 push 했습니다"), branch), branchChanged: true}
			return runAction(done, func(ctx context.Context) error { return d.Git.Push(ctx, branch, !hasUpstream) })
		},
	}
}

// openCmd opens the repository in the browser.
func openCmd(d kit.Deps) tea.Cmd {
	done := actionDoneMsg{text: i18n.T("레포를 브라우저로 열었습니다")}
	return runAction(done, func(ctx context.Context) error { return d.GH.OpenInBrowser(ctx, "repo", "") })
}
