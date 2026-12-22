package code

import (
	"context"
	"errors"
	"strings"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// tagBulkDelete names the bulk branch delete in its BulkDoneMsg.
const tagBulkDelete = "code-branch-delete"

// mergedKind says how a branch is known to be merged.
type mergedKind int

const (
	notMerged   mergedKind = iota
	mergedByGit            // its tip is reachable from the default branch
	mergedByPR             // its tip is the head commit of a merged pull request
)

func mergedLabel(k mergedKind) string {
	switch k {
	case mergedByGit:
		return i18n.T("머지됨")
	case mergedByPR:
		return i18n.T("PR 머지됨")
	}
	return ""
}

// mergedInfo is what the last load learned about merged branches.
type mergedInfo struct {
	base string
	git  map[string]bool
	pr   map[string]bool
}

// kind reports how b is merged, counting only branches that may be deleted:
// local, not checked out anywhere, not protected and not the base itself.
func (m mergedInfo) kind(b gitinfo.Branch) mergedKind {
	if deleteRefusal(b) != nil {
		return notMerged
	}
	return m.tip(b.Name)
}

// tip reports how the local branch name is merged, whether or not it could be
// deleted right now: a branch checked out in a worktree counts. Protected
// branches and the base itself never do.
func (m mergedInfo) tip(name string) mergedKind {
	baseShort := m.base
	if _, short, ok := strings.Cut(m.base, "/"); ok {
		baseShort = short
	}
	if protectedBranches[name] || name == m.base || name == baseShort {
		return notMerged
	}
	switch {
	case m.git[name]:
		return mergedByGit
	case m.pr[name]:
		return mergedByPR
	}
	return notMerged
}

// findMerged works out which local branches are merged: by git against the
// default branch, and by GitHub when a branch still points at the head commit
// of a merged pull request (which is how a squash merge shows). A GitHub
// failure only loses the second kind.
func findMerged(ctx context.Context, d kit.Deps) mergedMsg {
	m := mergedMsg{git: map[string]bool{}, pr: map[string]bool{}}
	base, err := d.Git.DefaultBase(ctx)
	switch {
	case errors.Is(err, gitinfo.ErrNoBase):
		// nothing to compare against; pull requests can still tell
	case err != nil:
		m.err = err
		return m
	default:
		m.base = base
		names, err := d.Git.MergedBranches(ctx, base)
		if err != nil {
			m.err = err
			return m
		}
		for _, n := range names {
			m.git[n] = true
		}
	}
	heads, err := d.GH.MergedPRHeads(ctx)
	if err != nil || len(heads) == 0 {
		return m
	}
	tips, err := d.Git.BranchTips(ctx)
	if err != nil {
		return m
	}
	for name, tip := range tips {
		for _, oid := range heads[name] {
			if oid == tip {
				m.pr[name] = true
			}
		}
	}
	return m
}

func (t *tab) onMerged(m mergedMsg) tea.Cmd {
	if m.gen != t.loadGen || t.cancelLoad == nil {
		return nil
	}
	t.partDone()
	if m.err != nil {
		return kit.StatusErrCmd(actionErr(m.err))
	}
	t.merged = mergedInfo{base: m.base, git: m.git, pr: m.pr}
	if t.section != secBranch {
		return nil
	}
	t.rebuild()
	return t.syncSelection()
}

// bulkDeleteKey asks to delete the marked branches. Without force a branch
// merged by git is deleted with -d, one whose merged pull request holds its tip
// with -D (nothing is lost), and any other is left to git's -d to refuse.
func (t *tab) bulkDeleteKey(force bool) tea.Cmd {
	visible := t.list.MarkedVisible()
	if len(visible) == 0 {
		return kit.StatusErrCmd(kit.ErrMarksHidden)
	}
	var items []kit.BulkItem
	forceID := map[string]bool{}
	excluded := 0
	for _, r := range visible {
		b, ok := t.branchByName(r.ID)
		if !ok || deleteRefusal(b) != nil {
			excluded++
			continue
		}
		items = append(items, kit.BulkItem{ID: b.Name, Label: b.Name})
		forceID[b.Name] = force || t.merged.kind(b) == mergedByPR
	}
	if len(items) == 0 {
		return kit.StatusErrCmd(i18n.Err("선택한 브랜치 중 삭제할 수 있는 것이 없습니다"))
	}
	verb := i18n.T("브랜치 삭제")
	note := i18n.T("\n머지되지 않은 브랜치는 git 이 거부합니다.")
	if force {
		verb = i18n.T("브랜치 강제 삭제 (git branch -D)")
		note = i18n.T("\n머지되지 않은 커밋은 그 브랜치에서 사라집니다.")
	}
	return kit.ConfirmCmd(kit.ConfirmRequest{
		Tab:    i18n.T(tabName),
		Prompt: kit.BulkPrompt(verb, items, excluded, t.list.HiddenMarked()) + note,
		Run: func(int, bool) tea.Cmd {
			return t.bulkDeleteBranches(items, forceID)
		},
	})
}

// onBulkDone reports a finished bulk delete or worktree removal and reloads.
func (t *tab) onBulkDone(m kit.BulkDoneMsg) tea.Cmd {
	if m.Tag != tagBulkDelete && m.Tag != tagBulkWorktrees {
		return nil
	}
	t.bulk.End()
	t.list.Unmark(m.Result.Done...)
	st := kit.BulkStatus(m.Result)
	return tea.Batch(func() tea.Msg { return st }, t.load())
}
