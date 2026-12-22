package code

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hillfolk/asciicat/internal/i18n"

	"github.com/charmbracelet/x/ansi"

	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/safe"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

var sectionNames = [numSections]string{"브랜치", "변경 파일", "커밋", "파일", "워크트리", "그래프"}

var emptyTexts = [numSections]string{"브랜치 없음", "변경 없음", "커밋 없음", "파일 없음", "워크트리 없음", "커밋 없음"}

const untrackedCode = "??"

// branchRow is one branch line, marked the way `git branch` marks it: "*"
// before the current branch, "+" before one checked out in another worktree.
// Remote-only branches are dimmed.
func branchRow(b gitinfo.Branch) kit.Row {
	mark := "  "
	switch {
	case b.Current:
		mark = "* "
	case b.Worktree != "":
		mark = "+ "
	}
	return kit.Row{ID: b.Name, Text: mark + b.Name, Dim: b.Remote}
}

// branchDetail lists the recent commits of the branch name. When the branch is
// checked out in the worktree at wt, that worktree's uncommitted changes come
// first. A status that cannot be read costs only its own lines: the commits
// still show.
func branchDetail(ctx context.Context, git *gitinfo.Ops, name, wt string) detailMsg {
	cs, err := git.Log(ctx, name, branchLogCount)
	if err != nil || wt == "" {
		return detailMsg{lines: logLines(cs), err: err}
	}
	lines := []string{i18n.T("워크트리  ") + safe.CleanLine(wt)} // display only; git gets the real path
	st, err := git.WorktreeStatus(ctx, wt)
	changed := strings.TrimRight(string(st), "\n")
	switch {
	case err != nil:
		lines = append(lines, kit.StyleDim.Render(i18n.T("변경을 읽지 못했습니다")))
	case strings.TrimSpace(changed) == "":
		lines = append(lines, kit.StyleOK.Render(i18n.T("커밋하지 않은 변경 없음")))
	default:
		files := strings.Split(changed, "\n")
		lines = append(lines, kit.StyleWarn.Render(fmt.Sprintf(i18n.T("커밋하지 않은 변경 (%d)"), len(files))))
		lines = append(lines, files...)
	}
	lines = append(lines, "", kit.StyleTitle.Render(i18n.T("최근 커밋")))
	return detailMsg{lines: append(lines, logLines(cs)...)}
}

func (t *tab) rows() []kit.Row {
	var rows []kit.Row
	switch t.section {
	case secBranch:
		for _, b := range t.branches {
			r := branchRow(b)
			r.Mark = mergedLabel(t.merged.kind(b))
			rows = append(rows, r)
		}
	case secChanged:
		for _, s := range t.info.Status {
			rows = append(rows, kit.Row{ID: s.Path, Text: s.Code + " " + s.Path})
		}
	case secCommits:
		for _, c := range t.info.Commits {
			rows = append(rows, kit.Row{ID: c.Hash, Text: c.Hash + " " + c.Subject, Mark: c.When})
		}
	case secGraph:
		rows = graphRows(t.graph)
	case secWorktree:
		for _, w := range t.worktrees {
			rows = append(rows, worktreeRow(w))
		}
	default:
		for _, p := range t.info.Tracked {
			rows = append(rows, kit.Row{ID: p, Text: p})
		}
	}
	return rows
}

// detailWork returns the function that loads the detail of (section, id), or
// nil when there is nothing to load. The function runs inside a tea.Cmd.
func (t *tab) detailWork(section int, id string) func(ctx context.Context) detailMsg {
	git, root := t.d.Git, t.d.Root
	switch section {
	case secBranch:
		wt := ""
		if b, ok := t.branchByName(id); ok {
			wt = b.Worktree
			if b.Current {
				wt = root
			}
		}
		return func(ctx context.Context) detailMsg { return branchDetail(ctx, git, id, wt) }
	case secChanged:
		var st gitinfo.FileStatus
		for _, s := range t.info.Status {
			if s.Path == id {
				st = s
			}
		}
		path := id
		if st.Unsafe {
			return failWork(errUnsafePath)
		}
		if st.Code == untrackedCode {
			if strings.HasSuffix(path, "/") {
				return func(context.Context) detailMsg {
					return detailMsg{lines: []string{kit.StyleDim.Render(i18n.T("(추적되지 않는 디렉터리)"))}}
				}
			}
			return func(context.Context) detailMsg { return readFileMsg(root, path) }
		}
		return func(ctx context.Context) detailMsg {
			diff, err := git.Diff(ctx, path)
			return detailMsg{lines: diffLines(diff), err: err}
		}
	case secWorktree:
		w, ok := t.worktreeByPath(id)
		if !ok {
			return nil
		}
		return func(ctx context.Context) detailMsg { return worktreeDetail(ctx, git, w) }
	case secGraph:
		if strings.HasPrefix(id, connectorPrefix) {
			return func(context.Context) detailMsg {
				return detailMsg{lines: []string{kit.StyleDim.Render(i18n.T("(브랜치를 잇는 선입니다)"))}}
			}
		}
		fallthrough
	case secCommits:
		return func(ctx context.Context) detailMsg {
			raw, err := git.Show(ctx, id)
			return detailMsg{lines: diffLines(raw), hash: id, raw: raw, err: err}
		}
	}
	if t.info.UnsafeTracked[id] {
		return failWork(errUnsafePath)
	}
	return func(context.Context) detailMsg { return readFileMsg(root, id) }
}

var errUnsafePath = i18n.Err("제어 문자가 포함된 경로는 열 수 없습니다")

func failWork(err error) func(context.Context) detailMsg {
	return func(context.Context) detailMsg { return detailMsg{err: err} }
}

func logLines(cs []gitinfo.Commit) []string {
	if len(cs) == 0 {
		return []string{kit.StyleDim.Render(i18n.T("(커밋 없음)"))}
	}
	lines := make([]string, len(cs))
	for i, c := range cs {
		lines[i] = fmt.Sprintf("%s %s  %s", kit.StyleHash.Render(c.Hash), c.Subject, kit.StyleDim.Render(c.When))
	}
	return lines
}

func diffLines(diff safe.Text) []string {
	if strings.TrimSpace(string(diff)) == "" {
		return []string{kit.StyleDim.Render(i18n.T("(변경 없음)"))}
	}
	return kit.ColorDiff(string(diff))
}

// readFileMsg reads root/rel and renders it with line numbers.
func readFileMsg(root, rel string) detailMsg {
	lines, binary, truncated, err := kit.ReadFile(root, rel)
	switch {
	case err != nil:
		return detailMsg{err: err}
	case binary:
		return detailMsg{lines: []string{kit.StyleDim.Render(i18n.T("[바이너리 파일 — 표시하지 않음]"))}}
	case len(lines) == 0:
		return detailMsg{lines: []string{kit.StyleDim.Render(i18n.T("(빈 파일)"))}}
	}
	gutter := max(len(strconv.Itoa(len(lines))), 3)
	out := make([]string, len(lines), len(lines)+1)
	for i, ln := range lines {
		out[i] = kit.StyleNumber.Render(fmt.Sprintf("%*d ", gutter, i+1)) + ln
	}
	if truncated {
		out = append(out, kit.StyleDim.Render(i18n.T("… 잘림")))
	}
	return detailMsg{lines: out}
}

// refreshPager loads the pager with what the selected item's detail shows.
func (t *tab) refreshPager() {
	lines, ok := t.content[t.sel]
	switch {
	case t.sel == "":
		t.pager.SetText("")
	case ok:
		t.pager.SetStyledLines(lines)
	case t.failed[t.sel]:
		t.pager.SetText(i18n.T("불러오지 못했습니다. r 로 다시 시도합니다."))
	default:
		t.pager.SetText(i18n.T("불러오는 중…"))
	}
}

// View renders exactly h lines of at most w columns.
func (t *tab) View(w, h int) string {
	return kit.RenderSplit(w, h, t.focusDetail, t.listLines, t.detailLines)
}

func (t *tab) listLines(w, h int) []string {
	count := strconv.Itoa(t.total)
	if t.truncated() {
		count += "+"
	}
	title := fmt.Sprintf("%s (%s)", i18n.T(sectionNames[t.section]), count)
	if t.Loading() {
		title += " " + kit.Spinner()
	}
	empty := i18n.T(emptyTexts[t.section])
	if t.cancelLoad != nil {
		empty = kit.LoadingText()
	}
	return strings.Split(t.list.View(title, w, h, !t.focusDetail, empty), "\n")
}

// truncated reports that the current section holds more entries than the
// list shows.
func (t *tab) truncated() bool {
	switch t.section {
	case secChanged:
		return t.info.StatusTruncated
	case secCommits:
		return t.info.CommitsTruncated
	case secFiles:
		return t.info.TrackedTruncated
	}
	return false
}

func (t *tab) detailLines(w, h int) []string {
	r, ok := t.list.Selected()
	if t.sel == "" || !ok {
		return []string{kit.StyleDim.Render(i18n.T("선택된 항목 없음"))}
	}
	head := []string{
		kit.StyleTitle.Render(ansi.Strip(r.Text)),
		kit.StyleDim.Render(i18n.T(sectionNames[t.section])),
	}
	return append(head, strings.Split(t.pager.View(w, h-len(head)), "\n")...)
}
