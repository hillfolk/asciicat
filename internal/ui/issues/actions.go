package issues

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// actionDoneMsg is the result of a single-issue action. refresh asks the tab
// to reload the list and issue n; branchChanged tells the root to re-read git.
type actionDoneMsg struct {
	n             int
	text          string
	err           error
	refresh       bool
	branchChanged bool
}

// runAction runs fn through kit.RunAction (ActionTimeout) and wraps the result.
func runAction(done actionDoneMsg, fn func(ctx context.Context) error) tea.Cmd {
	return kit.RunAction(fn, func(err error) tea.Msg { done.err = err; return done })
}

// closeRequest asks for confirmation before closing issue n. title is
// already sanitized (it comes from a safe.Line).
func closeRequest(d kit.Deps, n int, title string) kit.ConfirmRequest {
	return kit.ConfirmRequest{
		Tab:    i18n.T(tabName),
		Prompt: fmt.Sprintf(i18n.T("이슈 #%d 을 닫습니다: %s"), n, title),
		Run:    func(int, bool) tea.Cmd { return closeCmd(d, n) },
	}
}

// closeFn is the call that closes issue n, shared by the single and bulk close.
func closeFn(d kit.Deps, n int) func(ctx context.Context) error {
	return func(ctx context.Context) error { return d.GH.CloseIssue(ctx, n) }
}

// closeCmd builds the command that closes issue n.
func closeCmd(d kit.Deps, n int) tea.Cmd {
	done := actionDoneMsg{n: n, text: fmt.Sprintf(i18n.T("이슈 #%d 을 닫았습니다"), n), refresh: true}
	return runAction(done, closeFn(d, n))
}

// tagBulkClose tags the BulkDoneMsg of a bulk close.
const tagBulkClose = "issues-close"

var errNothingToClose = i18n.Err("닫을 수 있는 열린 이슈가 없습니다")

// bulkCloseKey asks before closing every marked issue that is still open.
func (t *tab) bulkCloseKey() tea.Cmd {
	var items []kit.BulkItem
	excluded := 0
	for _, r := range t.list.MarkedVisible() {
		n, err := strconv.Atoi(r.ID)
		if err != nil || t.summary[n].State != "OPEN" {
			excluded++
			continue
		}
		items = append(items, kit.BulkItem{ID: r.ID, Label: fmt.Sprintf("#%d", n)})
	}
	if len(t.list.MarkedVisible()) == 0 {
		return kit.StatusErrCmd(kit.ErrMarksHidden)
	}
	if len(items) == 0 {
		return kit.StatusErrCmd(errNothingToClose)
	}
	return kit.ConfirmCmd(kit.ConfirmRequest{
		Tab:    i18n.T(tabName),
		Prompt: kit.BulkPrompt(i18n.T("이슈 닫기"), items, excluded, t.list.HiddenMarked()),
		Run: func(int, bool) tea.Cmd {
			return t.bulk.Start(func(ctx context.Context) tea.Cmd {
				return kit.RunBulk(ctx, tagBulkClose, items, func(ctx context.Context, id string) error {
					n, err := strconv.Atoi(id)
					if err != nil {
						return err
					}
					return closeFn(t.d, n)(ctx)
				})
			})
		},
	})
}

// commentCmd posts the file's contents as a comment on issue n and deletes the
// file afterwards, whether or not posting succeeded.
func commentCmd(d kit.Deps, n int, path string) tea.Cmd {
	done := actionDoneMsg{n: n, text: fmt.Sprintf(i18n.T("이슈 #%d 에 코멘트를 남겼습니다"), n), refresh: true}
	return runAction(done, func(ctx context.Context) error {
		defer kit.RemoveTemp(path)
		return d.GH.CommentIssue(ctx, n, path)
	})
}

// developCmd creates and checks out a branch for issue n based on base.
func developCmd(d kit.Deps, n int, base string) tea.Cmd {
	done := actionDoneMsg{n: n, text: fmt.Sprintf(i18n.T("이슈 #%d 의 브랜치를 만들고 전환했습니다"), n), refresh: true, branchChanged: true}
	return runAction(done, func(ctx context.Context) error { return d.GH.DevelopIssue(ctx, n, base) })
}

// openCmd opens issue n in the browser.
func openCmd(d kit.Deps, n int) tea.Cmd {
	done := actionDoneMsg{n: n, text: fmt.Sprintf(i18n.T("이슈 #%d 을 브라우저로 열었습니다"), n)}
	return runAction(done, func(ctx context.Context) error {
		return d.GH.OpenInBrowser(ctx, "issue", strconv.Itoa(n))
	})
}

// developBases lists the base branches to offer: the default branch first,
// then the current one unless it is the same, empty or a detached HEAD.
func developBases(defaultBranch, current string) []string {
	var bases []string
	if defaultBranch != "" {
		bases = append(bases, defaultBranch)
	}
	if current != "" && current != "HEAD" && current != defaultBranch {
		bases = append(bases, current)
	}
	return bases
}

// prepMsg carries the prepared branch prompt (or why there is none) back to
// the tab, which clears its busy flag and only then asks the root to show it.
type prepMsg struct {
	req kit.ConfirmRequest
	err error
}

// developPrepCmd reads the current branch (inside the command, never in
// Update) and answers with the confirm request for the branch action.
func developPrepCmd(d kit.Deps, n int) tea.Cmd {
	return func() tea.Msg {
		current := ""
		if d.Git != nil {
			ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
			defer cancel()
			b, _, _, _, err := d.Git.Current(ctx)
			if err != nil {
				return prepMsg{err: err}
			}
			current = b
		}
		bases := developBases(string(d.Repo.DefaultBranch), current)
		if len(bases) == 0 {
			return prepMsg{err: i18n.Err("기준 브랜치를 알 수 없습니다")}
		}
		choices := make([]string, len(bases))
		for i, b := range bases {
			choices[i] = i18n.T("기준: ") + b
		}
		return prepMsg{req: kit.ConfirmRequest{
			Tab:     i18n.T(tabName),
			Prompt:  fmt.Sprintf(i18n.T("이슈 #%d 에서 브랜치를 만들고 전환합니다"), n),
			Choices: choices,
			Run: func(choice int, _ bool) tea.Cmd {
				if choice < 0 || choice >= len(bases) {
					return nil
				}
				return developCmd(d, n, bases[choice])
			},
		}}
	}
}
