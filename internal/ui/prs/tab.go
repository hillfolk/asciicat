// Package prs is the pull requests tab. It follows the issues tab: every gh
// call runs in a tea.Cmd with its own timeout, results come back as
// unexported messages tagged with a generation or token so stale ones are
// dropped, and the in-flight calls' cancel funcs are kept so esc can abort them.
package prs

import (
	"context"
	"strconv"
	"time"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/safe"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// tabName is the tab's Name; confirm requests carry it so the root can drop
// one that arrives after the user moved to another tab.
const tabName = "PR"

// Message tags shared with the exec/editor helpers.
const (
	tagCreate        = "pr-create"
	tagCommentPrefix = "pr-comment:"
)

// Detail sub-views, in the order h/l walk through them.
const (
	subBody = iota
	subFiles
	subChecks
	subComments
)

// listMsg is the result of a list load started in generation gen.
type listMsg struct {
	gen int
	prs []gh.PR
	err error
}

// detailMsg is the result of ViewPR(n) for request token tok.
type detailMsg struct {
	n, tok int
	pr     gh.PR
	err    error
}

// diffMsg is the result of DiffPR(n) for request token tok.
type diffMsg struct {
	n, tok int
	diff   safe.Text
	err    error
}

type request struct {
	tok    int
	cancel context.CancelFunc
}

type tab struct {
	updated time.Time // last successful list load

	d kit.Deps

	list  kit.List
	pager kit.Pager
	bulk  kit.BulkState

	filter      gh.PRFilter
	focusDetail bool
	sub         int

	started    bool
	listGen    int
	cancelList context.CancelFunc
	inflight   map[int]request // ViewPR calls
	diffFlight map[int]request // DiffPR calls
	tok        int

	summary    map[int]gh.PR     // from the list
	detail     map[int]gh.PR     // from ViewPR: adds body, comments, checks
	diff       map[int]safe.Text // from DiffPR, loaded when the files view is first shown
	failed     map[int]bool      // detail load failed or was cancelled
	diffFailed map[int]bool      // diff load failed or was cancelled
	sel        int               // PR number shown in the detail pane, 0 = none
}

// New builds the pull requests tab.
func New(d kit.Deps) kit.Tab {
	t := &tab{
		d:          d,
		inflight:   map[int]request{},
		diffFlight: map[int]request{},
		summary:    map[int]gh.PR{},
		detail:     map[int]gh.PR{},
		diff:       map[int]safe.Text{},
		failed:     map[int]bool{},
		diffFailed: map[int]bool{},
	}
	t.list.Markable = true
	return t
}

func (t *tab) Name() string { return i18n.T(tabName) }

// UpdatedAt is when the list was last loaded successfully.
func (t *tab) UpdatedAt() time.Time { return t.updated }

func (t *tab) Deactivate() {}

func (t *tab) Loading() bool {
	return t.cancelList != nil || len(t.inflight) > 0 || len(t.diffFlight) > 0 || t.bulk.Running()
}

// CapturesInput is true while the user types a "/" filter.
func (t *tab) CapturesInput() bool { return t.list.Filtering() }

func (t *tab) Hints() []kit.Hint {
	return []kit.Hint{
		{Key: "enter/esc", Label: i18n.T("상세/목록")}, {Key: "h/l", Label: i18n.T("하위 보기")},
		{Key: "f", Label: i18n.T("필터")}, {Key: "r", Label: i18n.T("새로고침")}, {Key: "n", Label: i18n.T("새 PR")},
		{Key: "c", Label: i18n.T("체크아웃")}, {Key: "space", Label: i18n.T("선택")}, {Key: "m", Label: i18n.T("머지")}, {Key: "C", Label: i18n.TC("hint", "코멘트")}, {Key: "o", Label: i18n.T("브라우저")},
	}
}

// Activate loads the list the first time the tab becomes visible.
func (t *tab) Activate() tea.Cmd {
	if t.started {
		return nil
	}
	t.started = true
	return t.loadList()
}

func (t *tab) Update(msg tea.Msg) (kit.Tab, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return t, t.updateKey(msg)
	case listMsg:
		return t, t.onList(msg)
	case detailMsg:
		return t, t.onDetail(msg)
	case diffMsg:
		return t, t.onDiff(msg)
	case actionDoneMsg:
		return t, t.onAction(msg)
	case kit.MouseMsg:
		return t, t.mouse(msg)
	case kit.BulkDoneMsg:
		return t, t.onBulkDone(msg)
	case kit.EditorDoneMsg:
		return t, t.onEditorDone(msg)
	case kit.ExecDoneMsg:
		if msg.Tag != tagCreate {
			return t, nil
		}
		if msg.Err != nil {
			return t, kit.StatusErrCmd(msg.Err)
		}
		return t, tea.Batch(kit.StatusCmd(i18n.T("PR을 만들었습니다")), t.loadList())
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
			if t.sel == 0 {
				return nil
			}
			t.focusDetail = true
			if inside && y == subLabelLine {
				labels := make([]string, len(subNames))
				for i, n := range subNames {
					labels[i] = " " + i18n.T(n) + " "
				}
				if i := kit.LabelAt(x, labels, 1); i >= 0 {
					t.sub = i
					t.refreshPager()
					return t.ensureDiff(t.sel)
				}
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
	if cmd, ok := t.actionKey(k); ok {
		return cmd
	}
	switch k.String() {
	case "enter":
		if t.sel != 0 {
			t.focusDetail = true
		}
		return nil
	case "h":
		t.sub = max(t.sub-1, subBody)
		t.refreshPager()
		return t.ensureDiff(t.sel)
	case "l":
		t.sub = min(t.sub+1, subComments)
		t.refreshPager()
		return t.ensureDiff(t.sel)
	}
	if t.focusDetail {
		t.pager.Update(k)
		return nil
	}
	t.list.Update(k)
	return t.syncSelection()
}

// escape follows kit.NextEscStep: cancel a bulk run, leave the detail pane,
// cancel the list load, cancel the selected PR's detail and diff loads, clear
// the filter. A typed filter never gets here: the list consumes its esc.
func (t *tab) escape() tea.Cmd {
	_, detailLoading := t.inflight[t.sel]
	_, diffLoading := t.diffFlight[t.sel]
	switch kit.NextEscStep(kit.EscState{
		BulkRunning:   t.bulk.Running(),
		Deeper:        t.focusDetail,
		ListLoading:   t.cancelList != nil,
		DetailLoading: detailLoading || diffLoading,
		FilterApplied: t.list.FilterApplied(),
	}) {
	case kit.EscCancelBulk:
		t.bulk.Cancel()
		return kit.StatusCmd(i18n.T("일괄 작업을 취소합니다"))
	case kit.EscFocusList:
		t.focusDetail = false
	case kit.EscCancelList:
		t.cancelListLoad()
		return kit.StatusCmd(i18n.T("불러오기를 취소했습니다"))
	case kit.EscCancelDetail:
		if req, ok := t.inflight[t.sel]; ok {
			req.cancel()
			delete(t.inflight, t.sel)
			t.failed[t.sel] = true
		}
		if req, ok := t.diffFlight[t.sel]; ok {
			req.cancel()
			delete(t.diffFlight, t.sel)
			t.diffFailed[t.sel] = true
		}
		t.refreshPager()
		return kit.StatusCmd(i18n.T("불러오기를 취소했습니다"))
	case kit.EscClearFilter:
		t.list.ClearFilter()
		return t.syncSelection()
	}
	return nil
}

// actionKey handles the keys that do something to the list or the selected PR.
func (t *tab) actionKey(k tea.KeyMsg) (tea.Cmd, bool) {
	switch k.String() {
	case "r":
		cmds := []tea.Cmd{t.loadList()}
		if t.sel != 0 {
			cmds = append(cmds, t.reloadSelected(t.sel)...)
		}
		return tea.Batch(cmds...), true
	case "f":
		t.filter = (t.filter + 1) % 4
		return t.loadList(), true
	case "n":
		if t.bulk.Running() {
			return kit.StatusErrCmd(kit.ErrBulkRunning), true
		}
		return t.d.Interactive(tagCreate, "gh", "pr", "create"), true
	}
	switch k.String() {
	case "c", "m", "C", "o":
	default:
		return nil, false
	}
	if t.bulk.Running() && k.String() != "o" {
		return kit.StatusErrCmd(kit.ErrBulkRunning), true
	}
	if k.String() == "m" && !t.focusDetail && len(t.list.Marked()) > 0 {
		return t.bulkMergeKey(), true
	}
	n := t.sel
	if n == 0 {
		return nil, true
	}
	switch k.String() {
	case "c":
		return checkoutCmd(t.d, n), true
	case "m":
		return t.mergeKey(n), true
	case "C":
		return t.d.Edit(tagCommentPrefix + strconv.Itoa(n)), true
	}
	return openCmd(t.d, n), true
}

// mergeKey asks for confirmation, or explains why PR n cannot be merged.
func (t *tab) mergeKey(n int) tea.Cmd {
	pr, ok := t.detail[n]
	if !ok {
		pr = t.summary[n]
	}
	req, err := mergeRequest(t.d, pr)
	if err != nil {
		return kit.StatusErrCmd(err)
	}
	return kit.ConfirmCmd(req)
}

// reloadSelected drops what is cached for PR n and requests it again; the diff
// is only requested when the files view is on screen.
func (t *tab) reloadSelected(n int) []tea.Cmd {
	delete(t.detail, n)
	delete(t.failed, n)
	if req, ok := t.diffFlight[n]; ok {
		req.cancel()
		delete(t.diffFlight, n)
	}
	delete(t.diff, n)
	delete(t.diffFailed, n)
	cmds := []tea.Cmd{t.loadDetail(n)}
	if n == t.sel {
		cmds = append(cmds, t.ensureDiff(n))
		t.refreshPager()
	}
	return cmds
}

// syncSelection points the detail pane at the list's selected PR and requests
// its details when they are neither cached nor on the way.
func (t *tab) syncSelection() tea.Cmd {
	n := 0
	if r, ok := t.list.Selected(); ok {
		n, _ = strconv.Atoi(r.ID)
	}
	if n == t.sel {
		return nil
	}
	t.sel = n
	if n == 0 {
		t.focusDetail = false
	}
	t.refreshPager()
	if n == 0 {
		return nil
	}
	cmds := []tea.Cmd{t.ensureDiff(n)}
	if _, ok := t.detail[n]; !ok {
		if _, flying := t.inflight[n]; !flying {
			delete(t.failed, n)
			cmds = append(cmds, t.loadDetail(n))
		}
	}
	return tea.Batch(cmds...)
}

func (t *tab) loadList() tea.Cmd {
	if t.cancelList != nil {
		t.cancelList()
	}
	t.listGen++
	gen, f, client := t.listGen, t.filter, t.d.GH
	ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
	t.cancelList = cancel
	return func() tea.Msg {
		ps, err := client.ListPRs(ctx, f)
		return listMsg{gen: gen, prs: ps, err: err}
	}
}

func (t *tab) loadDetail(n int) tea.Cmd {
	if old, ok := t.inflight[n]; ok {
		old.cancel()
	}
	t.tok++
	tok, client := t.tok, t.d.GH
	ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
	t.inflight[n] = request{tok: tok, cancel: cancel}
	return func() tea.Msg {
		p, err := client.ViewPR(ctx, n)
		return detailMsg{n: n, tok: tok, pr: p, err: err}
	}
}

// ensureDiff requests the diff of PR n when the files view is showing and the
// diff is neither cached nor on the way. A failed earlier attempt is retried.
func (t *tab) ensureDiff(n int) tea.Cmd {
	if t.sub != subFiles || n == 0 {
		return nil
	}
	if _, ok := t.diff[n]; ok {
		return nil
	}
	if _, ok := t.diffFlight[n]; ok {
		return nil
	}
	delete(t.diffFailed, n)
	t.refreshPager()
	t.tok++
	tok, client := t.tok, t.d.GH
	ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
	t.diffFlight[n] = request{tok: tok, cancel: cancel}
	return func() tea.Msg {
		df, err := client.DiffPR(ctx, n)
		return diffMsg{n: n, tok: tok, diff: df, err: err}
	}
}

// cancelListLoad aborts the list load; its late result is dropped.
func (t *tab) cancelListLoad() {
	t.cancelList()
	t.cancelList = nil
	t.listGen++
}

func (t *tab) onList(m listMsg) tea.Cmd {
	if m.gen != t.listGen || t.cancelList == nil {
		return nil
	}
	t.cancelList()
	t.cancelList = nil
	if m.err != nil {
		return kit.StatusErrCmd(m.err)
	}
	rows := make([]kit.Row, 0, len(m.prs))
	t.summary = make(map[int]gh.PR, len(m.prs))
	for _, p := range m.prs {
		t.summary[p.Number] = p
		rows = append(rows, kit.Row{ID: strconv.Itoa(p.Number), Text: rowText(p), Mark: checkMark(p.Checks)})
	}
	t.list.SetRows(rows)
	t.updated = time.Now()
	return t.syncSelection()
}

func (t *tab) onDetail(m detailMsg) tea.Cmd {
	req, ok := t.inflight[m.n]
	if !ok || req.tok != m.tok {
		return nil // cancelled or superseded
	}
	req.cancel()
	delete(t.inflight, m.n)
	if m.err != nil {
		t.failed[m.n] = true
		t.refreshIfSelected(m.n)
		return kit.StatusErrCmd(m.err)
	}
	t.detail[m.n] = m.pr
	t.refreshIfSelected(m.n)
	return nil
}

func (t *tab) onDiff(m diffMsg) tea.Cmd {
	req, ok := t.diffFlight[m.n]
	if !ok || req.tok != m.tok {
		return nil // cancelled or superseded
	}
	req.cancel()
	delete(t.diffFlight, m.n)
	if m.err != nil {
		t.diffFailed[m.n] = true
		t.refreshIfSelected(m.n)
		return kit.StatusErrCmd(m.err)
	}
	t.diff[m.n] = m.diff
	t.refreshIfSelected(m.n)
	return nil
}

// refreshIfSelected redraws the pager only when n is the PR on screen, so a
// late result for another PR never changes what the user sees.
func (t *tab) refreshIfSelected(n int) {
	if n == t.sel {
		t.refreshPager()
	}
}

func (t *tab) onEditorDone(m kit.EditorDoneMsg) tea.Cmd {
	n, out := kit.ClassifyEditorDone(m, tagCommentPrefix)
	switch out {
	case kit.EditorFailed:
		return kit.StatusErrCmd(m.Err)
	case kit.EditorReady:
		return commentCmd(t.d, n, m.Path)
	}
	return nil // foreign, unparseable (file removed) or an empty comment
}

// onAction reports an action's result; on success it refreshes the list and
// the touched PR, on failure it leaves them alone.
func (t *tab) onAction(m actionDoneMsg) tea.Cmd {
	if m.err != nil {
		return kit.StatusErrCmd(m.err)
	}
	cmds := []tea.Cmd{kit.StatusCmd(m.text)}
	if m.branchChanged {
		cmds = append(cmds, func() tea.Msg { return kit.BranchChangedMsg{} })
	}
	if m.refresh {
		cmds = append(cmds, t.loadList())
		cmds = append(cmds, t.reloadSelected(m.n)...)
	}
	return tea.Batch(cmds...)
}

// onBulkDone reports a finished bulk merge, drops the marks of the PRs that
// were merged and reloads the list.
func (t *tab) onBulkDone(m kit.BulkDoneMsg) tea.Cmd {
	if m.Tag != tagBulkMerge {
		return nil
	}
	t.bulk.End()
	t.list.Unmark(m.Result.Done...)
	st := kit.BulkStatus(m.Result)
	cmds := []tea.Cmd{func() tea.Msg { return st }, t.loadList()}
	for _, id := range m.Result.Done {
		if n, err := strconv.Atoi(id); err == nil && n == t.sel {
			cmds = append(cmds, t.reloadSelected(n)...)
		}
	}
	return tea.Batch(cmds...)
}
