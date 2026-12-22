package code

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// protectedBranches are never offered by the merged-branch cleanup, whatever
// they are merged into.
var protectedBranches = map[string]bool{"main": true, "master": true, "develop": true}

var (
	errRemoteBranch   = i18n.Err("원격 브랜치는 삭제하지 않습니다 (로컬 브랜치만)")
	errCurrentBranch  = i18n.Err("체크아웃된 브랜치는 삭제할 수 없습니다")
	errMainWorktree   = i18n.Err("메인 워크트리는 제거할 수 없습니다")
	errCurrentWT      = i18n.Err("지금 열려 있는 워크트리는 제거할 수 없습니다")
	errLockedWT       = i18n.Err("잠긴 워크트리입니다 (git worktree unlock 후 제거하세요)")
	errPrunableWT     = i18n.Err("폴더가 이미 없습니다. c 로 기록을 정리하세요")
	errNoForceWT      = i18n.Err("워크트리 강제 제거는 지원하지 않습니다 (변경을 먼저 정리하세요)")
	textNothingMerged = "머지된 브랜치가 없습니다"
	textNothingStale  = "정리할 워크트리 기록이 없습니다"
)

// worktreeRow is one worktree line: "*" before the one this session runs in,
// its branch and state on the right (where a long path cannot push them out),
// a stale registration dimmed.
func worktreeRow(w gitinfo.Worktree) kit.Row {
	text := "  " + shortPath(w.Path)
	if w.IsCurrent {
		text = "* " + shortPath(w.Path)
	}
	mark := w.Branch
	switch {
	case w.Prunable:
		mark += i18n.T(" · 폴더 없음")
	case w.Locked:
		mark += i18n.T(" · 잠김")
	}
	return kit.Row{ID: w.Path, Text: text, Mark: mark, Dim: w.Prunable}
}

// shortPath writes the user's home directory as "~".
func shortPath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" || home == "/" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+"/") {
		return "~" + p[len(home):]
	}
	return p
}

func (t *tab) worktreeByPath(path string) (gitinfo.Worktree, bool) {
	for _, w := range t.worktrees {
		if w.Path == path {
			return w, true
		}
	}
	return gitinfo.Worktree{}, false
}

// worktreeDetail describes w and lists its uncommitted changes, which are what
// makes git refuse to remove it.
func worktreeDetail(ctx context.Context, git *gitinfo.Ops, w gitinfo.Worktree) detailMsg {
	var state []string
	if w.Main {
		state = append(state, i18n.T("메인"))
	}
	if w.IsCurrent {
		state = append(state, i18n.T("현재"))
	}
	if w.Locked {
		state = append(state, i18n.T("잠김"))
	}
	if w.Prunable {
		state = append(state, i18n.T("폴더 없음"))
	}
	if len(state) == 0 {
		state = []string{i18n.T("연결된 워크트리")}
	}
	lines := []string{
		i18n.T("경로    ") + w.Path,
		i18n.T("브랜치  ") + kit.StyleBranch.Render(w.Branch),
		"HEAD    " + kit.StyleHash.Render(w.Head),
		i18n.T("상태    ") + strings.Join(state, ", "),
		"",
	}
	if w.Prunable {
		return detailMsg{lines: append(lines, kit.StyleDim.Render(i18n.T("폴더가 없어 기록만 남아 있습니다. c 로 정리합니다.")))}
	}
	st, err := git.WorktreeStatus(ctx, w.Path)
	if err != nil {
		return detailMsg{lines: lines, err: err}
	}
	if strings.TrimSpace(string(st)) == "" {
		return detailMsg{lines: append(lines, kit.StyleOK.Render(i18n.T("커밋하지 않은 변경 없음")))}
	}
	lines = append(lines, kit.StyleWarn.Render(i18n.T("커밋하지 않은 변경 (제거하려면 먼저 정리해야 합니다)")))
	return detailMsg{lines: append(lines, strings.Split(strings.TrimRight(string(st), "\n"), "\n")...)}
}

// deleteRefusal explains why b cannot be deleted, or returns nil.
func deleteRefusal(b gitinfo.Branch) error {
	switch {
	case b.Remote:
		return errRemoteBranch
	case b.Current:
		return errCurrentBranch
	case b.Worktree != "":
		return fmt.Errorf(i18n.T("다른 워크트리에 체크아웃되어 있습니다: %s"), b.Worktree)
	}
	return nil
}

// removeRefusal explains why w cannot be removed, or returns nil.
func removeRefusal(w gitinfo.Worktree) error {
	switch {
	case w.Main:
		return errMainWorktree
	case w.IsCurrent:
		return errCurrentWT
	case w.Prunable:
		return errPrunableWT
	case w.Locked:
		return errLockedWT
	}
	return nil
}

// deleteKey asks to delete the marked branches (or the selected one), or to
// remove the selected worktree.
func (t *tab) deleteKey(force bool) tea.Cmd {
	if t.section == secBranch && len(t.list.Marked()) > 0 {
		return t.bulkDeleteKey(force)
	}
	r, ok := t.list.Selected()
	if !ok {
		return nil
	}
	if t.section == secWorktree {
		w, ok := t.worktreeByPath(r.ID)
		if !ok {
			return nil
		}
		if force {
			return kit.StatusErrCmd(errNoForceWT)
		}
		if err := removeRefusal(w); err != nil {
			return kit.StatusErrCmd(err)
		}
		return kit.ConfirmCmd(removeWorktreeRequest(t.d, w))
	}
	b, ok := t.branchByName(r.ID)
	if !ok {
		return nil
	}
	if err := deleteRefusal(b); err != nil {
		return kit.StatusErrCmd(err)
	}
	return kit.ConfirmCmd(deleteBranchRequest(t.d, b.Name, force, t.merged.kind(b)))
}

func deleteBranchRequest(d kit.Deps, name string, force bool, kind mergedKind) kit.ConfirmRequest {
	prompt := fmt.Sprintf(i18n.T("브랜치 %s 를 삭제합니다 (git branch -d)\n머지되지 않은 커밋이 있으면 git 이 거부합니다."), name)
	switch {
	case force:
		prompt = fmt.Sprintf(i18n.T("브랜치 %s 를 강제로 삭제합니다 (git branch -D)\n머지되지 않은 커밋은 이 브랜치에서 사라집니다."), name)
	case kind == mergedByPR:
		prompt = fmt.Sprintf(i18n.T("브랜치 %s 를 삭제합니다 (git branch -D)\n머지된 PR 의 마지막 커밋과 같아서 잃는 커밋이 없습니다."), name)
	}
	force = force || kind == mergedByPR
	return kit.ConfirmRequest{
		Tab:    i18n.T(tabName),
		Prompt: prompt,
		Run: func(int, bool) tea.Cmd {
			var was string
			return kit.RunAction(func(ctx context.Context) error {
				var err error
				was, err = d.Git.DeleteBranch(ctx, name, force)
				return err
			}, func(err error) tea.Msg {
				text := fmt.Sprintf(i18n.T("브랜치 %s 를 삭제했습니다"), name)
				if was != "" {
					text += fmt.Sprintf(i18n.T(" (마지막 커밋 %s)"), was)
				}
				return actionDoneMsg{text: text, err: actionErr(err), refresh: true}
			})
		},
	}
}

func removeWorktreeRequest(d kit.Deps, w gitinfo.Worktree) kit.ConfirmRequest {
	return kit.ConfirmRequest{
		Tab:    i18n.T(tabName),
		Prompt: fmt.Sprintf(i18n.T("워크트리 %s 를 제거합니다 (git worktree remove)\n폴더가 지워집니다. 브랜치 %s 는 남습니다.\n커밋하지 않은 변경이 있으면 git 이 거부합니다."), w.Path, w.Branch),
		Run: func(int, bool) tea.Cmd {
			done := actionDoneMsg{text: fmt.Sprintf(i18n.T("워크트리 %s 를 제거했습니다"), w.Path), refresh: true}
			return runAction(done, func(ctx context.Context) error { return d.Git.RemoveWorktree(ctx, w.Path) })
		},
	}
}

// cleanupKey starts the section's cleanup: it marks every merged branch for a
// bulk delete, or asks to drop stale worktree registrations.
func (t *tab) cleanupKey() tea.Cmd {
	if t.section == secWorktree {
		n := 0
		for _, w := range t.worktrees {
			if w.Prunable {
				n++
			}
		}
		if n == 0 {
			return kit.StatusCmd(i18n.T(textNothingStale))
		}
		return kit.ConfirmCmd(pruneRequest(t.d, n))
	}
	var ids []string
	for _, b := range t.branches {
		if t.merged.kind(b) != notMerged {
			ids = append(ids, b.Name)
		}
	}
	if len(ids) == 0 {
		return kit.StatusCmd(i18n.T(textNothingMerged))
	}
	t.list.ClearFilter() // a hidden mark would not be deleted
	t.list.ClearMarks()
	t.list.Mark(ids...)
	return kit.StatusCmd(fmt.Sprintf(i18n.T("머지된 브랜치 %d개를 선택했습니다. d 삭제 · space 제외 · u 선택 해제"), len(ids)))
}

func pruneRequest(d kit.Deps, n int) kit.ConfirmRequest {
	return kit.ConfirmRequest{
		Tab:    i18n.T(tabName),
		Prompt: fmt.Sprintf(i18n.T("폴더가 없는 워크트리 기록 %d개를 정리합니다 (git worktree prune)"), n),
		Run: func(int, bool) tea.Cmd {
			done := actionDoneMsg{text: fmt.Sprintf(i18n.T("워크트리 기록 %d개를 정리했습니다"), n), refresh: true}
			return runAction(done, func(ctx context.Context) error { return d.Git.PruneWorktrees(ctx) })
		},
	}
}
