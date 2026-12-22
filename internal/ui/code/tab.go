// Package code is the code tab: the local git state as list sections
// (branches, changed files, commits, tracked files, worktrees, graph) with a
// detail pane, and switch, pull, push and cleanup actions. It follows the PR tab: every git call and
// file read runs in a tea.Cmd, detail results are keyed by section and item
// with a request token so a late result never renders under another
// selection, and the in-flight work's cancel funcs are kept so esc can abort.
package code

import (
	"context"
	"strconv"
	"time"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/safe"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// tabName is the tab's Name; confirm requests carry it so the root can drop
// one that arrives after the user moved to another tab.
const tabName = "코드"

// List sections, in the order h/l walk through them.
const (
	secBranch = iota
	secChanged
	secCommits
	secFiles
	secWorktree
	secGraph
	numSections
)

// gatherOptions are the code tab's limits: more commits than the default and
// no language walk or worktree list, which the tab does not show.
var gatherOptions = gitinfo.Options{MaxCommits: 50, MaxStatus: 50, MaxTracked: 2000, SkipLangs: true, SkipWorktrees: true}

// branchLogCount is how many recent commits the branch detail shows.
const branchLogCount = 10

// branchesMsg is the result of Ops.Branches in load generation gen.
type branchesMsg struct {
	gen      int
	branches []gitinfo.Branch
	err      error
}

// infoMsg is the result of gather in load generation gen.
type infoMsg struct {
	gen  int
	info *gitinfo.Info
	err  error
}

// detailMsg is the result of loading the detail for key under request token tok.
// hash and raw are set for a commit so the immutable text can be cached.
type detailMsg struct {
	key   string
	tok   int
	lines []string
	hash  string
	raw   safe.Text
	err   error
}

// worktreesMsg is the result of Ops.Worktrees in load generation gen.
type worktreesMsg struct {
	gen int
	wts []gitinfo.Worktree
	err error
}

// mergedMsg is the result of working out which branches are merged, in load
// generation gen.
type mergedMsg struct {
	gen  int
	base string
	git  map[string]bool // tip reachable from base
	pr   map[string]bool // tip is the head of a merged pull request
	err  error
}

type request struct {
	tok    int
	cancel context.CancelFunc
}

type tab struct {
	updated time.Time // last successful load

	d      kit.Deps
	gather func(ctx context.Context, dir string) (*gitinfo.Info, error)

	list  kit.List
	pager kit.Pager

	section     int
	focusDetail bool
	total       int // rows in the current section, ignoring the filter

	started    bool
	loadGen    int
	pending    int // load parts (branches, info) still outstanding
	cancelLoad context.CancelFunc

	branches  []gitinfo.Branch
	worktrees []gitinfo.Worktree
	info      gitinfo.Info
	merged    mergedInfo
	bulk      kit.BulkState

	graph        []gitinfo.GraphLine
	graphLoaded  bool
	graphPending bool

	tok       int
	inflight  map[string]request
	content   map[string][]string  // rendered detail lines; dropped on every reload
	failed    map[string]bool      // detail load failed or was cancelled
	commitRaw map[string]safe.Text // git show output by hash: immutable, kept across reloads
	sel       string               // detail key shown in the pager, "" = none

	preparing bool // the push prompt is being prepared; mutating keys wait
}

// New builds the code tab.
func New(d kit.Deps) kit.Tab {
	return &tab{
		d:    d,
		list: kit.List{Markable: true}, // the tab opens on the branch section
		gather: func(ctx context.Context, dir string) (*gitinfo.Info, error) {
			return gitinfo.GatherWith(ctx, dir, gatherOptions)
		},
		inflight:  map[string]request{},
		content:   map[string][]string{},
		failed:    map[string]bool{},
		commitRaw: map[string]safe.Text{},
	}
}

func (t *tab) Name() string { return i18n.T(tabName) }

// UpdatedAt is when the git state was last read successfully.
func (t *tab) UpdatedAt() time.Time { return t.updated }

func (t *tab) Deactivate() {}

func (t *tab) Loading() bool {
	return t.cancelLoad != nil || len(t.inflight) > 0 || t.preparing || t.graphPending || t.bulk.Running()
}

// CapturesInput is true while the user types a "/" filter.
func (t *tab) CapturesInput() bool { return t.list.Filtering() }

func (t *tab) Hints() []kit.Hint {
	hs := []kit.Hint{{Key: "h/l", Label: i18n.T("구역")}, {Key: "enter/esc", Label: i18n.T("상세/목록")}}
	switch t.section {
	case secBranch:
		hs = append(hs, kit.Hint{Key: "s", Label: i18n.T("전환")}, kit.Hint{Key: "space", Label: i18n.T("선택")}, kit.Hint{Key: "c", Label: i18n.T("머지된 것 선택")}, kit.Hint{Key: "d/D", Label: i18n.T("삭제/강제")})
	case secWorktree:
		hs = append(hs, kit.Hint{Key: "d", Label: i18n.T("제거")}, kit.Hint{Key: "c", Label: i18n.T("기록 정리")})
	}
	return append(hs,
		kit.Hint{Key: "b", Label: i18n.TC("hint", "일괄 정리")},
		kit.Hint{Key: "p", Label: "pull"}, kit.Hint{Key: "P", Label: "push"},
		kit.Hint{Key: "r", Label: i18n.T("새로고침")}, kit.Hint{Key: "o", Label: i18n.T("브라우저")},
	)
}

// Activate loads everything the first time the tab becomes visible.
func (t *tab) Activate() tea.Cmd {
	if t.started {
		return nil
	}
	t.started = true
	return t.load()
}

func (t *tab) Update(msg tea.Msg) (kit.Tab, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return t, t.updateKey(msg)
	case branchesMsg:
		return t, t.onBranches(msg)
	case infoMsg:
		return t, t.onInfo(msg)
	case worktreesMsg:
		return t, t.onWorktrees(msg)
	case mergedMsg:
		return t, t.onMerged(msg)
	case kit.BulkDoneMsg:
		return t, t.onBulkDone(msg)
	case kit.MouseMsg:
		return t, t.mouse(msg)
	case graphMsg:
		return t, t.onGraph(msg)
	case detailMsg:
		return t, t.onDetail(msg)
	case actionDoneMsg:
		return t, t.onAction(msg)
	case prepMsg:
		t.preparing = false
		if msg.err != nil {
			return t, kit.StatusErrCmd(msg.err)
		}
		return t, kit.ConfirmCmd(msg.req)
	case kit.BranchChangedMsg:
		if !t.started {
			return t, nil // Activate will load
		}
		return t, t.load()
	}
	return t, nil
}

// mouse handles a click or wheel event: a click selects the row or focuses the
// pane under it, the wheel moves the list or scrolls the detail. Nothing here
// starts a mutating action.
func (t *tab) mouse(m kit.MouseMsg) tea.Cmd {
	if t.list.Filtering() {
		return nil
	}
	pane, x, y, inside := kit.HitSplit(m, t.focusDetail)
	switch pane {
	case kit.PaneList:
		switch m.Kind {
		case kit.MouseWheelUp:
			t.list.Scroll(-1)
		case kit.MouseWheelDown:
			t.list.Scroll(1)
		default:
			t.focusDetail = false
			if y == 0 { // the panel title: next section
				return t.setSection((t.section + 1) % numSections)
			}
			if inside {
				t.list.ClickRow(y)
			}
		}
		return t.syncSelection()
	case kit.PaneDetail:
		switch m.Kind {
		case kit.MouseWheelUp:
			t.pager.Scroll(-kit.WheelStep)
		case kit.MouseWheelDown:
			t.pager.Scroll(kit.WheelStep)
		default:
			_ = x
			if t.sel != "" {
				t.focusDetail = true
			}
		}
	}
	return nil
}

func (t *tab) updateKey(k tea.KeyMsg) tea.Cmd {
	if t.list.Filtering() {
		t.list.Update(k)
		return t.syncSelection()
	}
	if k.String() == "esc" {
		return t.escape()
	}
	switch k.String() {
	case "h":
		return t.setSection((t.section + numSections - 1) % numSections)
	case "l":
		return t.setSection((t.section + 1) % numSections)
	case "enter":
		if t.sel != "" {
			t.focusDetail = true
		}
		return nil
	}
	if cmd, ok := t.actionKey(k); ok {
		return cmd
	}
	if t.focusDetail {
		t.pager.Update(k)
		return nil
	}
	t.list.Update(k)
	return t.syncSelection()
}

// escape follows kit.NextEscStep: leave the detail pane, cancel the load,
// cancel the selected item's detail load, clear the filter. A typed filter
// never gets here: the list consumes its esc.
func (t *tab) escape() tea.Cmd {
	_, detailLoading := t.inflight[t.sel]
	switch kit.NextEscStep(kit.EscState{
		BulkRunning:   t.bulk.Running(),
		Deeper:        t.focusDetail,
		ListLoading:   t.cancelLoad != nil,
		DetailLoading: detailLoading,
		FilterApplied: t.list.FilterApplied(),
	}) {
	case kit.EscCancelBulk:
		t.bulk.Cancel()
		return kit.StatusCmd(i18n.T("일괄 삭제를 중단합니다 (진행 중인 항목은 끝까지 실행)"))
	case kit.EscFocusList:
		t.focusDetail = false
	case kit.EscCancelList:
		t.cancelLoading()
		return kit.StatusCmd(i18n.T("불러오기를 취소했습니다"))
	case kit.EscCancelDetail:
		t.inflight[t.sel].cancel()
		delete(t.inflight, t.sel)
		t.failed[t.sel] = true
		t.refreshPager()
		return kit.StatusCmd(i18n.T("불러오기를 취소했습니다"))
	case kit.EscClearFilter:
		t.list.ClearFilter()
		return t.syncSelection()
	}
	return nil
}

// actionKey handles the keys that act on git. They are single actions kept in actions.go.
func (t *tab) actionKey(k tea.KeyMsg) (tea.Cmd, bool) {
	switch k.String() {
	case "s", "p", "P", "d", "D", "c", "b":
		if t.preparing {
			return kit.StatusErrCmd(kit.ErrPreparing), true
		}
		if t.bulk.Running() {
			return kit.StatusErrCmd(kit.ErrBulkRunning), true
		}
	}
	switch k.String() {
	case "r":
		return t.load(), true
	case "s":
		return t.switchKey(), true
	case "p":
		return pullCmd(t.d), true
	case "P":
		t.preparing = true
		return pushPrepCmd(t.d), true
	case "o":
		return openCmd(t.d), true
	case "b":
		return t.bulkMenuKey(), true
	case "d", "D", "c":
		if t.section != secBranch && t.section != secWorktree {
			return nil, false
		}
		if k.String() == "c" {
			return t.cleanupKey(), true
		}
		return t.deleteKey(k.String() == "D"), true
	}
	return nil, false
}

// switchKey switches to the selected branch, or explains why it cannot.
func (t *tab) switchKey() tea.Cmd {
	if t.section != secBranch {
		return nil
	}
	r, ok := t.list.Selected()
	if !ok {
		return nil
	}
	b, ok := t.branchByName(r.ID)
	if !ok {
		return nil
	}
	if err := switchRefusal(b); err != nil {
		return kit.StatusErrCmd(err)
	}
	return switchCmd(t.d, b)
}

func (t *tab) branchByName(name string) (gitinfo.Branch, bool) {
	for _, b := range t.branches {
		if b.Name == name {
			return b, true
		}
	}
	return gitinfo.Branch{}, false
}

// setSection shows section s with a fresh list (cursor and filter reset).
func (t *tab) setSection(s int) tea.Cmd {
	t.section = s
	t.list = kit.List{Markable: s == secBranch}
	t.rebuild()
	cmd := t.syncSelection()
	if s == secGraph && !t.graphLoaded {
		return tea.Batch(cmd, t.loadGraph())
	}
	return cmd
}

// load drops every detail cache that can go stale, cancels what is in flight
// and re-reads branches and git state.
func (t *tab) load() tea.Cmd {
	t.cancelLoading()
	for _, req := range t.inflight {
		req.cancel()
	}
	t.inflight = map[string]request{}
	t.content = map[string][]string{}
	t.failed = map[string]bool{}
	t.graphLoaded = false

	gen, ops, gather, root := t.loadGen, t.d.Git, t.gather, t.d.Root
	deps := t.d
	t.pending = 4
	ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
	t.cancelLoad = cancel
	var graph tea.Cmd
	if t.section == secGraph {
		graph = t.loadGraph()
	}
	return tea.Batch(
		graph,
		func() tea.Msg {
			bs, err := ops.Branches(ctx)
			return branchesMsg{gen: gen, branches: bs, err: err}
		},
		func() tea.Msg {
			info, err := gather(ctx, root)
			return infoMsg{gen: gen, info: info, err: err}
		},
		func() tea.Msg {
			wts, err := ops.Worktrees(ctx)
			return worktreesMsg{gen: gen, wts: wts, err: err}
		},
		func() tea.Msg {
			m := findMerged(ctx, deps)
			m.gen = gen
			return m
		},
	)
}

// cancelLoading aborts the load; its late results are dropped.
func (t *tab) cancelLoading() {
	if t.cancelLoad != nil {
		t.cancelLoad()
		t.cancelLoad = nil
	}
	t.pending = 0
	t.loadGen++
}

// partDone counts one load part as finished and releases the load's context after the last.
func (t *tab) partDone() {
	t.pending--
	if t.pending <= 0 && t.cancelLoad != nil {
		t.cancelLoad()
		t.cancelLoad = nil
	}
}

func (t *tab) onBranches(m branchesMsg) tea.Cmd {
	if m.gen != t.loadGen || t.cancelLoad == nil {
		return nil
	}
	t.partDone()
	if m.err != nil {
		return kit.StatusErrCmd(actionErr(m.err))
	}
	t.branches = m.branches
	if t.section != secBranch {
		return nil
	}
	t.rebuild()
	return t.syncSelection()
}

func (t *tab) onWorktrees(m worktreesMsg) tea.Cmd {
	if m.gen != t.loadGen || t.cancelLoad == nil {
		return nil
	}
	t.partDone()
	if m.err != nil {
		return kit.StatusErrCmd(actionErr(m.err))
	}
	t.worktrees = m.wts
	if t.section != secWorktree {
		return nil
	}
	t.rebuild()
	return t.syncSelection()
}

func (t *tab) onInfo(m infoMsg) tea.Cmd {
	if m.gen != t.loadGen || t.cancelLoad == nil {
		return nil
	}
	t.partDone()
	if m.err != nil || m.info == nil {
		if m.err == nil {
			return nil
		}
		return kit.StatusErrCmd(actionErr(m.err))
	}
	t.info = *m.info
	t.updated = time.Now()
	if t.section == secBranch || t.section == secWorktree {
		return nil
	}
	t.rebuild()
	return t.syncSelection()
}

// rebuild fills the list with the current section's rows.
func (t *tab) rebuild() {
	rows := t.rows()
	t.total = len(rows)
	t.list.SetRows(rows)
}

func detailKey(section int, id string) string { return strconv.Itoa(section) + "|" + id }

// syncSelection points the detail pane at the list's selected item and
// requests its detail when it is neither cached nor on the way.
func (t *tab) syncSelection() tea.Cmd {
	r, ok := t.list.Selected()
	if !ok {
		t.sel = ""
		t.focusDetail = false
		t.refreshPager()
		return nil
	}
	key := detailKey(t.section, r.ID)
	if key != t.sel {
		t.sel = key
		delete(t.failed, key)
	}
	cmd := t.ensureDetail(key, t.section, r.ID)
	t.refreshPager()
	return cmd
}

// ensureDetail starts loading the detail for (section, id) unless it is known.
func (t *tab) ensureDetail(key string, section int, id string) tea.Cmd {
	if _, ok := t.content[key]; ok || t.failed[key] {
		return nil
	}
	if _, ok := t.inflight[key]; ok {
		return nil
	}
	if raw, ok := t.commitRaw[id]; ok && (section == secCommits || section == secGraph) {
		t.content[key] = diffLines(raw)
		return nil
	}
	work := t.detailWork(section, id)
	if work == nil {
		return nil
	}
	t.tok++
	tok := t.tok
	ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
	t.inflight[key] = request{tok: tok, cancel: cancel}
	return func() tea.Msg {
		m := work(ctx)
		m.key, m.tok = key, tok
		return m
	}
}

func (t *tab) onDetail(m detailMsg) tea.Cmd {
	req, ok := t.inflight[m.key]
	if !ok || req.tok != m.tok {
		return nil // cancelled or superseded
	}
	req.cancel()
	delete(t.inflight, m.key)
	if m.err != nil {
		t.failed[m.key] = true
		if m.key == t.sel {
			t.refreshPager()
		}
		return kit.StatusErrCmd(actionErr(m.err))
	}
	if m.hash != "" {
		t.commitRaw[m.hash] = m.raw
	}
	t.content[m.key] = m.lines
	if m.key == t.sel {
		t.refreshPager()
	}
	return nil
}

// onAction reports an action's result. A branch change goes through
// BranchChangedMsg, which the root hands back to this tab to reload; other
// successes reload directly.
func (t *tab) onAction(m actionDoneMsg) tea.Cmd {
	if m.err != nil {
		return kit.StatusErrCmd(m.err)
	}
	cmds := []tea.Cmd{kit.StatusCmd(m.text)}
	switch {
	case m.branchChanged:
		cmds = append(cmds, func() tea.Msg { return kit.BranchChangedMsg{} })
	case m.refresh:
		cmds = append(cmds, t.load())
	}
	return tea.Batch(cmds...)
}
