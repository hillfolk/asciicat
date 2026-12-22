package code

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/i18n"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// tagBulkWorktrees names the bulk worktree removal in its BulkDoneMsg.
const tagBulkWorktrees = "code-worktree-remove"

// maxMenuLabels is how many names the bulk menu lists per action.
const maxMenuLabels = 8

var errStillLoading = i18n.Err("불러오는 중입니다. 잠시 후 다시 시도하세요")

// mergedWorktrees lists the worktrees that can be removed and whose branch is
// merged. The kind of merge decides how the branch is deleted afterwards.
func (t *tab) mergedWorktrees() (wts []gitinfo.Worktree, kinds map[string]mergedKind) {
	kinds = map[string]mergedKind{}
	for _, w := range t.worktrees {
		k := t.merged.tip(w.Branch)
		if k == notMerged || removeRefusal(w) != nil {
			continue
		}
		wts = append(wts, w)
		kinds[w.Path] = k
	}
	return wts, kinds
}

// menuLabels joins up to maxMenuLabels names for the bulk menu's prompt.
func menuLabels(names []string) string {
	s := strings.Join(names[:min(len(names), maxMenuLabels)], ", ")
	if rest := len(names) - maxMenuLabels; rest > 0 {
		s += fmt.Sprintf(i18n.T(" 외 %d건"), rest)
	}
	return s
}

// bulkMenuKey opens the bulk cleanup menu: one confirmation that offers every
// cleanup with something to do, from any section. Nothing runs before it is
// answered.
func (t *tab) bulkMenuKey() tea.Cmd {
	if t.cancelLoad != nil {
		return kit.StatusErrCmd(errStillLoading) // the merged state is not known yet
	}
	var (
		choices []string
		runs    []func(alsoBranches bool) tea.Cmd
		detail  []string
	)

	var branches []kit.BulkItem
	force := map[string]bool{}
	for _, b := range t.branches {
		if k := t.merged.kind(b); k != notMerged {
			branches = append(branches, kit.BulkItem{ID: b.Name, Label: b.Name})
			force[b.Name] = k == mergedByPR
		}
	}
	if len(branches) > 0 {
		names := make([]string, len(branches))
		for i, it := range branches {
			names[i] = it.Label
		}
		choices = append(choices, fmt.Sprintf(i18n.T("머지된 브랜치 %d개 삭제"), len(branches)))
		detail = append(detail, i18n.T("브랜치: ")+menuLabels(names))
		runs = append(runs, func(bool) tea.Cmd { return t.bulkDeleteBranches(branches, force) })
	}

	wts, kinds := t.mergedWorktrees()
	toggle := ""
	if len(wts) > 0 {
		names := make([]string, len(wts))
		for i, w := range wts {
			names[i] = shortPath(w.Path)
		}
		choices = append(choices, fmt.Sprintf(i18n.T("머지된 워크트리 %d개 제거"), len(wts)))
		detail = append(detail, i18n.T("워크트리: ")+menuLabels(names))
		toggle = i18n.T("제거한 워크트리의 브랜치도 삭제")
		runs = append(runs, func(alsoBranches bool) tea.Cmd { return t.bulkRemoveWorktrees(wts, kinds, alsoBranches) })
	}

	stale := 0
	for _, w := range t.worktrees {
		if w.Prunable {
			stale++
		}
	}
	if stale > 0 {
		choices = append(choices, fmt.Sprintf(i18n.T("폴더 없는 워크트리 기록 %d개 정리"), stale))
		prune := pruneRequest(t.d, stale)
		runs = append(runs, func(bool) tea.Cmd { return prune.Run(0, false) })
	}

	if len(choices) == 0 {
		return kit.StatusCmd(i18n.T("정리할 것이 없습니다"))
	}
	prompt := i18n.T("일괄 정리")
	if len(detail) > 0 {
		prompt += "\n" + strings.Join(detail, "\n")
	}
	if len(wts) > 0 {
		prompt += i18n.T("\n커밋하지 않은 변경이 있는 워크트리는 git 이 거부합니다.")
	}
	return kit.ConfirmCmd(kit.ConfirmRequest{
		Tab:     i18n.T(tabName),
		Prompt:  prompt,
		Choices: choices,
		Toggle:  toggle,
		Run: func(choice int, alsoBranches bool) tea.Cmd {
			if choice < 0 || choice >= len(runs) {
				return nil
			}
			return runs[choice](alsoBranches)
		},
	})
}

// bulkDeleteBranches deletes items one by one, with -D where force says the
// branch loses nothing by it.
func (t *tab) bulkDeleteBranches(items []kit.BulkItem, force map[string]bool) tea.Cmd {
	git := t.d.Git
	return t.bulk.Start(func(ctx context.Context) tea.Cmd {
		return kit.RunBulk(ctx, tagBulkDelete, items, func(ctx context.Context, id string) error {
			_, err := git.DeleteBranch(ctx, id, force[id])
			return err
		})
	})
}

// bulkRemoveWorktrees removes wts one by one. git refuses a worktree with
// uncommitted changes, which counts as a failure and keeps its branch. With
// alsoBranches the branch of each removed worktree is deleted too.
func (t *tab) bulkRemoveWorktrees(wts []gitinfo.Worktree, kinds map[string]mergedKind, alsoBranches bool) tea.Cmd {
	git := t.d.Git
	items := make([]kit.BulkItem, len(wts))
	branch := map[string]string{}
	for i, w := range wts {
		items[i] = kit.BulkItem{ID: w.Path, Label: shortPath(w.Path)}
		branch[w.Path] = w.Branch
	}
	return t.bulk.Start(func(ctx context.Context) tea.Cmd {
		return kit.RunBulk(ctx, tagBulkWorktrees, items, func(ctx context.Context, path string) error {
			if err := git.RemoveWorktree(ctx, path); err != nil {
				return err
			}
			if !alsoBranches {
				return nil
			}
			if _, err := git.DeleteBranch(ctx, branch[path], kinds[path] == mergedByPR); err != nil {
				return fmt.Errorf(i18n.T("워크트리는 제거했지만 브랜치 %s 는 남았습니다: %w"), branch[path], err)
			}
			return nil
		})
	})
}
