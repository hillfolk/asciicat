package issues

import (
	"context"
	"fmt"
	"os"
	"strconv"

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

// runAction runs fn in a tea.Cmd under its own timeout and wraps the result.
func runAction(done actionDoneMsg, fn func(ctx context.Context) error) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
		defer cancel()
		done.err = fn(ctx)
		return done
	}
}

func confirmCmd(r kit.ConfirmRequest) tea.Cmd {
	return func() tea.Msg { return r }
}

// closeRequest asks for confirmation before closing issue n. title is
// already sanitized (it comes from a safe.Line).
func closeRequest(d kit.Deps, n int, title string) kit.ConfirmRequest {
	return kit.ConfirmRequest{
		Prompt: fmt.Sprintf("이슈 #%d 을 닫습니다: %s", n, title),
		Run:    func(int, bool) tea.Cmd { return closeCmd(d, n) },
	}
}

// closeCmd builds the command that closes issue n.
func closeCmd(d kit.Deps, n int) tea.Cmd {
	done := actionDoneMsg{n: n, text: fmt.Sprintf("이슈 #%d 을 닫았습니다", n), refresh: true}
	return runAction(done, func(ctx context.Context) error { return d.GH.CloseIssue(ctx, n) })
}

// commentCmd posts the file's contents as a comment on issue n and deletes the
// file afterwards, whether or not posting succeeded.
func commentCmd(d kit.Deps, n int, path string) tea.Cmd {
	done := actionDoneMsg{n: n, text: fmt.Sprintf("이슈 #%d 에 코멘트를 남겼습니다", n), refresh: true}
	return runAction(done, func(ctx context.Context) error {
		defer func() { _ = os.Remove(path) }()
		return d.GH.CommentIssue(ctx, n, path)
	})
}

// developCmd creates and checks out a branch for issue n based on base.
func developCmd(d kit.Deps, n int, base string) tea.Cmd {
	done := actionDoneMsg{n: n, text: fmt.Sprintf("이슈 #%d 의 브랜치를 만들고 전환했습니다", n), refresh: true, branchChanged: true}
	return runAction(done, func(ctx context.Context) error { return d.GH.DevelopIssue(ctx, n, base) })
}

// openCmd opens issue n in the browser.
func openCmd(d kit.Deps, n int) tea.Cmd {
	done := actionDoneMsg{n: n, text: fmt.Sprintf("이슈 #%d 을 브라우저로 열었습니다", n)}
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
				return kit.StatusMsg{Err: err}
			}
			current = b
		}
		bases := developBases(string(d.Repo.DefaultBranch), current)
		if len(bases) == 0 {
			return kit.StatusMsg{Err: fmt.Errorf("기준 브랜치를 알 수 없습니다")}
		}
		choices := make([]string, len(bases))
		for i, b := range bases {
			choices[i] = "기준: " + b
		}
		return kit.ConfirmRequest{
			Prompt:  fmt.Sprintf("이슈 #%d 에서 브랜치를 만들고 전환합니다", n),
			Choices: choices,
			Run: func(choice int, _ bool) tea.Cmd {
				if choice < 0 || choice >= len(bases) {
					return nil
				}
				return developCmd(d, n, bases[choice])
			},
		}
	}
}
