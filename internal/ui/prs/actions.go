package prs

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// actionDoneMsg is the result of a single-PR action. refresh asks the tab to
// reload the list and PR n; branchChanged tells the root to re-read git.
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

// mergeLabels are the Korean names of the merge methods.
var mergeLabels = map[gh.MergeMethod]string{"merge": "머지 커밋", "squash": "스쿼시", "rebase": "리베이스"}

func mergeLabel(m gh.MergeMethod) string {
	if l, ok := mergeLabels[m]; ok {
		return i18n.T(l)
	}
	return string(m)
}

// errNotOpen is reported when merging a PR that is not open.
var errNotOpen = i18n.Err("열린 PR만 머지할 수 있습니다")

// errNoMergeMethod is reported when the repository allows no merge method.
var errNoMergeMethod = i18n.Err("이 레포는 허용된 머지 방식이 없습니다")

// mergeRequest asks for confirmation before merging pr. The choices are the
// repository's allowed methods in order; Run maps the chosen index back to
// that slice. head and base come from safe.Line fields.
func mergeRequest(d kit.Deps, pr gh.PR) (kit.ConfirmRequest, error) {
	if pr.State != "OPEN" {
		return kit.ConfirmRequest{}, errNotOpen
	}
	methods := d.Repo.MergeMethods
	if len(methods) == 0 {
		return kit.ConfirmRequest{}, errNoMergeMethod
	}
	choices := make([]string, len(methods))
	for i, m := range methods {
		choices[i] = mergeLabel(m)
	}
	n := pr.Number
	return kit.ConfirmRequest{
		Tab:     i18n.T(tabName),
		Prompt:  fmt.Sprintf(i18n.T("PR #%d 을 머지합니다: %s → %s"), n, pr.Head, pr.Base),
		Choices: choices,
		Toggle:  i18n.T("머지 후 브랜치 삭제"),
		Run: func(choice int, deleteBranch bool) tea.Cmd {
			if choice < 0 || choice >= len(methods) {
				return nil
			}
			return mergeCmd(d, n, methods[choice], deleteBranch)
		},
	}, nil
}

// mergeFn is the call that merges PR n, shared by the single and bulk merge.
func mergeFn(d kit.Deps, n int, m gh.MergeMethod, deleteBranch bool) func(ctx context.Context) error {
	return func(ctx context.Context) error { return d.GH.MergePR(ctx, n, m, deleteBranch) }
}

// mergeCmd builds the command that merges PR n.
func mergeCmd(d kit.Deps, n int, m gh.MergeMethod, deleteBranch bool) tea.Cmd {
	// Deleting the head branch can make gh switch the local branch away from it.
	done := actionDoneMsg{n: n, text: fmt.Sprintf(i18n.T("PR #%d 을 머지했습니다"), n), refresh: true, branchChanged: deleteBranch}
	return runAction(done, mergeFn(d, n, m, deleteBranch))
}

// tagBulkMerge tags the BulkDoneMsg of a bulk merge.
const tagBulkMerge = "prs-merge"

// bulkMergeKey asks for the merge method, then merges every marked PR that is
// still open with it. The list's state is used; nothing is fetched.
func (t *tab) bulkMergeKey() tea.Cmd {
	methods := t.d.Repo.MergeMethods
	if len(methods) == 0 {
		return kit.StatusErrCmd(errNoMergeMethod)
	}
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
		return kit.StatusErrCmd(errNotOpen)
	}
	choices := make([]string, len(methods))
	for i, m := range methods {
		choices[i] = mergeLabel(m)
	}
	return kit.ConfirmCmd(kit.ConfirmRequest{
		Tab:     i18n.T(tabName),
		Prompt:  kit.BulkPrompt(i18n.T("PR 머지"), items, excluded, t.list.HiddenMarked()),
		Choices: choices,
		Toggle:  i18n.T("머지 후 브랜치 삭제"),
		Run: func(choice int, deleteBranch bool) tea.Cmd {
			if choice < 0 || choice >= len(methods) {
				return nil
			}
			return t.bulk.Start(func(ctx context.Context) tea.Cmd {
				return kit.RunBulk(ctx, tagBulkMerge, items, func(ctx context.Context, id string) error {
					n, err := strconv.Atoi(id)
					if err != nil {
						return err
					}
					return mergeFn(t.d, n, methods[choice], deleteBranch)(ctx)
				})
			})
		},
	})
}

// checkoutCmd checks out PR n and tells the root the branch changed.
func checkoutCmd(d kit.Deps, n int) tea.Cmd {
	done := actionDoneMsg{n: n, text: fmt.Sprintf(i18n.T("PR #%d 브랜치로 전환했습니다"), n), branchChanged: true}
	return runAction(done, func(ctx context.Context) error { return d.GH.CheckoutPR(ctx, n) })
}

// commentCmd posts the file's contents as a comment on PR n and deletes the
// file afterwards, whether or not posting succeeded.
func commentCmd(d kit.Deps, n int, path string) tea.Cmd {
	done := actionDoneMsg{n: n, text: fmt.Sprintf(i18n.T("PR #%d 에 코멘트를 남겼습니다"), n), refresh: true}
	return runAction(done, func(ctx context.Context) error {
		defer kit.RemoveTemp(path)
		return d.GH.CommentPR(ctx, n, path)
	})
}

// openCmd opens PR n in the browser.
func openCmd(d kit.Deps, n int) tea.Cmd {
	done := actionDoneMsg{n: n, text: fmt.Sprintf(i18n.T("PR #%d 을 브라우저로 열었습니다"), n)}
	return runAction(done, func(ctx context.Context) error {
		return d.GH.OpenInBrowser(ctx, "pr", strconv.Itoa(n))
	})
}
