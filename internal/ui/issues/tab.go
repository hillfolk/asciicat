// Package issues is the issues tab: a filterable list with a detail pane.
// It is the pattern the PR, actions and code tabs follow: every gh/git call
// runs in a tea.Cmd with its own timeout, results come back as unexported
// messages that are handled whether or not the tab is active, and the
// in-flight calls' cancel funcs are kept so esc can abort them.
package issues

import (
	"context"
	"strconv"
	"time"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// tabName is the tab's Name; confirm requests carry it so the root can drop
// one that arrives after the user moved to another tab.
const tabName = "이슈"

// Message tags shared with the exec/editor helpers.
const (
	tagCreate        = "issue-create"
	tagCommentPrefix = "issue-comment:"
)

// Detail sub-views.
const (
	subBody = iota
	subComments
)

// listMsg is the result of a list load started in generation gen.
type listMsg struct {
	gen    int
	issues []gh.Issue
	err    error
}

// detailMsg is the result of ViewIssue(n) for request token tok.
type detailMsg struct {
	n, tok int
	issue  gh.Issue
	err    error
}

type detailReq struct {
	tok    int
	cancel context.CancelFunc
}

type tab struct {
	updated time.Time // last successful list load

	d kit.Deps

	list  kit.List
	pager kit.Pager
	bulk  kit.BulkState

	filter      gh.IssueFilter
	focusDetail bool
	sub         int

	started    bool
	listGen    int
	cancelList context.CancelFunc
	inflight   map[int]detailReq
	tok        int

	preparing bool // the branch prompt is being prepared; mutating keys wait

	summary map[int]gh.Issue // from the list: title, state, author, labels
	detail  map[int]gh.Issue // from ViewIssue: adds body and comments
	failed  map[int]bool     // detail load failed or was cancelled
	sel     int              // issue number shown in the detail pane, 0 = none
}

// New builds the issues tab.
func New(d kit.Deps) kit.Tab {
	t := &tab{
		d:        d,
		inflight: map[int]detailReq{},
		summary:  map[int]gh.Issue{},
		detail:   map[int]gh.Issue{},
		failed:   map[int]bool{},
	}
	t.list.Markable = true
	return t
}

func (t *tab) Name() string { return i18n.T(tabName) }

// UpdatedAt is when the list was last loaded successfully.
func (t *tab) UpdatedAt() time.Time { return t.updated }

func (t *tab) Deactivate() {}

func (t *tab) Loading() bool {
	return t.cancelList != nil || len(t.inflight) > 0 || t.bulk.Running() || t.preparing
}

// CapturesInput is true while the user types a "/" filter.
func (t *tab) CapturesInput() bool { return t.list.Filtering() }

func (t *tab) Hints() []kit.Hint {
	return []kit.Hint{
		{Key: "enter/esc", Label: i18n.T("상세/목록")}, {Key: "h/l", Label: i18n.T("본문/코멘트")},
		{Key: "f", Label: i18n.T("필터")}, {Key: "r", Label: i18n.T("새로고침")}, {Key: "n", Label: i18n.T("새 이슈")},
		{Key: "space", Label: i18n.T("선택")}, {Key: "c", Label: i18n.TC("hint", "코멘트")}, {Key: "x", Label: i18n.T("닫기")}, {Key: "b", Label: i18n.TC("hint", "브랜치")}, {Key: "o", Label: i18n.T("브라우저")},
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
	case actionDoneMsg:
		return t, t.onAction(msg)
	case prepMsg:
		t.preparing = false
		if msg.err != nil {
			return t, statusErr(msg.err)
		}
		return t, kit.ConfirmCmd(msg.req)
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
			return t, statusErr(msg.Err)
		}
		return t, tea.Batch(status(i18n.T("이슈를 만들었습니다")), t.loadList())
	}
	return t, nil
}

// mouse handles a click or wheel event: a click selects the row or focuses the
// pane under it (or picks a sub-view label), the wheel moves the list or
// scrolls the detail. Nothing here starts a mutating action.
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
				if i := kit.LabelAt(x, t.subLabels(), 1); i >= 0 {
					t.sub = i
					t.refreshPager()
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
	case "h", "l":
		t.sub = subBody
		if k.String() == "l" {
			t.sub = subComments
		}
		t.refreshPager()
		return nil
	}
	if t.focusDetail {
		t.pager.Update(k)
		return nil
	}
	t.list.Update(k)
	return t.syncSelection()
}

// escape follows kit.NextEscStep: cancel a bulk run, leave the detail pane,
// cancel the list load, cancel the selected issue's detail load, clear the
// filter. A typed filter never gets here: the list consumes its esc.
func (t *tab) escape() tea.Cmd {
	_, detailLoading := t.inflight[t.sel]
	switch kit.NextEscStep(kit.EscState{
		BulkRunning:   t.bulk.Running(),
		Deeper:        t.focusDetail,
		ListLoading:   t.cancelList != nil,
		DetailLoading: detailLoading,
		FilterApplied: t.list.FilterApplied(),
	}) {
	case kit.EscCancelBulk:
		t.bulk.Cancel()
		return status(i18n.T("일괄 작업을 취소합니다"))
	case kit.EscFocusList:
		t.focusDetail = false
	case kit.EscCancelList:
		t.cancelListLoad()
		return status(i18n.T("불러오기를 취소했습니다"))
	case kit.EscCancelDetail:
		t.inflight[t.sel].cancel()
		delete(t.inflight, t.sel)
		t.failed[t.sel] = true
		t.refreshPager()
		return status(i18n.T("불러오기를 취소했습니다"))
	case kit.EscClearFilter:
		t.list.ClearFilter()
		return t.syncSelection()
	}
	return nil
}

// actionKey handles the keys that do something to the list or the selected issue.
func (t *tab) actionKey(k tea.KeyMsg) (tea.Cmd, bool) {
	switch k.String() {
	case "n", "c", "x", "b":
		if t.bulk.Running() {
			return statusErr(kit.ErrBulkRunning), true
		}
		if t.preparing {
			return statusErr(kit.ErrPreparing), true
		}
	}
	switch k.String() {
	case "r":
		cmds := []tea.Cmd{t.loadList()}
		if t.sel != 0 {
			delete(t.detail, t.sel)
			delete(t.failed, t.sel)
			t.refreshPager()
			cmds = append(cmds, t.loadDetail(t.sel))
		}
		return tea.Batch(cmds...), true
	case "f":
		t.filter = (t.filter + 1) % 3
		return t.loadList(), true
	case "n":
		return t.d.Interactive(tagCreate, "gh", "issue", "create"), true
	}
	if k.String() == "x" && !t.focusDetail && len(t.list.Marked()) > 0 {
		return t.bulkCloseKey(), true
	}
	n := t.sel
	switch k.String() {
	case "c", "x", "b", "o":
		if n == 0 {
			return nil, true
		}
	default:
		return nil, false
	}
	switch k.String() {
	case "c":
		return t.d.Edit(tagCommentPrefix + strconv.Itoa(n)), true
	case "x":
		return kit.ConfirmCmd(closeRequest(t.d, n, string(t.summary[n].Title))), true
	case "b":
		t.preparing = true
		return developPrepCmd(t.d, n), true
	}
	return openCmd(t.d, n), true
}

// syncSelection points the detail pane at the list's selected issue and
// requests its details when they are neither cached nor on the way.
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
	if _, ok := t.detail[n]; ok || n == 0 {
		return nil
	}
	if _, ok := t.inflight[n]; ok {
		return nil
	}
	delete(t.failed, n)
	return t.loadDetail(n)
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
		is, err := client.ListIssues(ctx, f)
		return listMsg{gen: gen, issues: is, err: err}
	}
}

func (t *tab) loadDetail(n int) tea.Cmd {
	if old, ok := t.inflight[n]; ok {
		old.cancel()
	}
	t.tok++
	tok, client := t.tok, t.d.GH
	ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
	t.inflight[n] = detailReq{tok: tok, cancel: cancel}
	return func() tea.Msg {
		is, err := client.ViewIssue(ctx, n)
		return detailMsg{n: n, tok: tok, issue: is, err: err}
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
		return statusErr(m.err)
	}
	rows := make([]kit.Row, 0, len(m.issues))
	t.summary = make(map[int]gh.Issue, len(m.issues))
	for _, is := range m.issues {
		t.summary[is.Number] = is
		rows = append(rows, kit.Row{ID: strconv.Itoa(is.Number), Text: rowText(is), Mark: stateMark(is)})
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
		return statusErr(m.err)
	}
	t.detail[m.n] = m.issue
	t.refreshIfSelected(m.n)
	return nil
}

// refreshIfSelected redraws the pager only when n is the issue on screen, so a
// late result for another issue never changes what the user sees.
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
// the touched issue, on failure it leaves them alone.
func (t *tab) onAction(m actionDoneMsg) tea.Cmd {
	if m.err != nil {
		return statusErr(m.err)
	}
	cmds := []tea.Cmd{status(m.text)}
	if m.branchChanged {
		cmds = append(cmds, func() tea.Msg { return kit.BranchChangedMsg{} })
	}
	if m.refresh {
		delete(t.detail, m.n)
		delete(t.failed, m.n)
		cmds = append(cmds, t.loadList(), t.loadDetail(m.n))
		t.refreshIfSelected(m.n)
	}
	return tea.Batch(cmds...)
}

// onBulkDone reports a finished bulk close, drops the marks of the issues that
// were closed and reloads the list.
func (t *tab) onBulkDone(m kit.BulkDoneMsg) tea.Cmd {
	if m.Tag != tagBulkClose {
		return nil
	}
	t.bulk.End()
	t.list.Unmark(m.Result.Done...)
	st := kit.BulkStatus(m.Result)
	cmds := []tea.Cmd{func() tea.Msg { return st }, t.loadList()}
	for _, id := range m.Result.Done {
		n, _ := strconv.Atoi(id)
		delete(t.detail, n)
		delete(t.failed, n)
		if n == t.sel {
			cmds = append(cmds, t.loadDetail(n))
			t.refreshPager()
		}
	}
	return tea.Batch(cmds...)
}

func status(text string) tea.Cmd { return kit.StatusCmd(text) }

func statusErr(err error) tea.Cmd { return kit.StatusErrCmd(err) }
