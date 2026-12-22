// Package actions is the GitHub Actions tab: workflow runs, their jobs and
// job logs. It follows the issues and PR tabs: every gh/git call runs in a
// tea.Cmd with its own timeout, results come back as unexported messages
// tagged with a generation or token so stale ones are dropped, and the
// in-flight calls' cancel funcs are kept so esc can abort them. Unlike those
// tabs it has three navigation levels (runs, jobs, log) and refreshes itself
// while a run is active.
package actions

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/safe"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// tabName is the tab's Name; confirm requests carry it so the root can drop
// one that arrives after the user moved to another tab.
const tabName = "액션"

// RefreshInterval is how often the run list reloads while a run is active.
const RefreshInterval = 10 * time.Second

// Navigation levels; esc walks back one at a time.
const (
	lvlRuns = iota
	lvlJobs
	lvlLog
)

// logNotice is the first pager line of a log whose beginning was cut.
const logNotice = "앞부분 잘림 (마지막 20,000줄)"

// listMsg is the result of a list load started in generation gen with filter f.
type listMsg struct {
	gen  int
	f    gh.RunFilter
	runs []gh.Run
	err  error
}

// jobsMsg is the result of RunJobs(run) for request token tok.
type jobsMsg struct {
	run  int64
	tok  int
	jobs []gh.Job
	err  error
}

// logKey identifies one job's log.
type logKey struct{ run, job int64 }

type logEntry struct {
	text      safe.Text
	truncated bool
}

// logMsg is the result of RunLog for key and request token tok. active says
// whether the run was still running when the load started.
type logMsg struct {
	key    logKey
	tok    int
	active bool
	entry  logEntry
	err    error
}

// tickMsg is the auto refresh timer; gen says which scheduling it belongs to.
type tickMsg struct{ gen int }

type request struct {
	tok    int
	cancel context.CancelFunc
	active bool // the run was still active when the request started
}

type liveLog struct {
	key   logKey
	entry logEntry
}

type tab struct {
	updated time.Time // last successful list load

	d kit.Deps

	list  kit.List
	pager kit.Pager
	bulk  kit.BulkState // marks and bulk runs live at the run-list level only

	filter gh.RunFilter // the filter the shown list was loaded with
	want   gh.RunFilter // the filter the user asked for; becomes filter on success
	level  int

	started, visible bool
	listGen          int
	cancelList       context.CancelFunc
	tok              int

	// tick builds the timer command; tests replace it.
	tick        func(gen int) tea.Cmd
	tickGen     int
	tickPending bool

	runs       map[int64]gh.Run
	sel        int64 // run shown in the detail pane, 0 = none
	jobs       map[int64][]gh.Job
	jobsFailed map[int64]bool
	jobsLive   map[int64]bool // cached jobs were fetched while the run was active
	jobFlight  map[int64]request
	jobSel     int64 // job under the cursor in the job list

	logs      map[logKey]logEntry // logs of completed runs only
	live      *liveLog            // latest log of a still-active run, current key only
	logFlight map[logKey]request
	logFailed map[logKey]bool

	preparing bool // the workflow prompt is being prepared; mutating keys wait
}

// New builds the actions tab.
func New(d kit.Deps) kit.Tab {
	t := &tab{
		d: d,
		tick: func(gen int) tea.Cmd {
			return tea.Tick(RefreshInterval, func(time.Time) tea.Msg { return tickMsg{gen: gen} })
		},
		runs:       map[int64]gh.Run{},
		jobs:       map[int64][]gh.Job{},
		jobsFailed: map[int64]bool{},
		jobsLive:   map[int64]bool{},
		jobFlight:  map[int64]request{},
		logs:       map[logKey]logEntry{},
		logFlight:  map[logKey]request{},
		logFailed:  map[logKey]bool{},
	}
	t.list.Markable = true
	return t
}

func (t *tab) Name() string { return i18n.T(tabName) }

// UpdatedAt is when the list was last loaded successfully.
func (t *tab) UpdatedAt() time.Time { return t.updated }

func (t *tab) Loading() bool {
	return t.cancelList != nil || len(t.jobFlight) > 0 || len(t.logFlight) > 0 || t.bulk.Running() || t.preparing
}

// CapturesInput is true while the user types a "/" filter.
func (t *tab) CapturesInput() bool { return t.list.Filtering() }

func (t *tab) Hints() []kit.Hint {
	return []kit.Hint{
		{Key: "enter/esc", Label: i18n.T("들어가기/뒤로")}, {Key: "f", Label: i18n.T("필터")}, {Key: "r", Label: i18n.T("새로고침")},
		{Key: "space", Label: i18n.T("선택")}, {Key: "R", Label: i18n.T("재실행")}, {Key: "x", Label: i18n.T("취소")}, {Key: "w", Label: i18n.T("워크플로 실행")}, {Key: "o", Label: i18n.T("브라우저")},
	}
}

// Activate loads the list the first time and resumes auto refresh afterwards.
func (t *tab) Activate() tea.Cmd {
	t.visible = true
	if !t.started {
		t.started = true
		return t.loadList()
	}
	return t.scheduleTick()
}

// Deactivate stops auto refresh; a tick already scheduled becomes stale.
func (t *tab) Deactivate() {
	t.visible = false
	t.tickGen++
	t.tickPending = false
}

func (t *tab) Update(msg tea.Msg) (kit.Tab, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return t, t.updateKey(msg)
	case listMsg:
		return t, t.onList(msg)
	case jobsMsg:
		return t, t.onJobs(msg)
	case logMsg:
		return t, t.onLog(msg)
	case tickMsg:
		return t, t.onTick(msg)
	case actionDoneMsg:
		return t, t.onAction(msg)
	case prepMsg:
		t.preparing = false
		if msg.err != nil {
			return t, kit.StatusErrCmd(msg.err)
		}
		return t, kit.ConfirmCmd(msg.req)
	case kit.MouseMsg:
		return t, t.mouse(msg)
	case kit.BulkDoneMsg:
		return t, t.onBulkDone(msg)
	}
	return t, nil
}

// mouse handles a click or wheel event. A click on the run list goes back to
// it and selects the run; a click on the detail enters the jobs, selects the
// job under it, and opens the log of a job that was already selected. The
// wheel moves the run list, the job selection or the log. Nothing here starts
// a mutating action.
func (t *tab) mouse(m kit.MouseMsg) tea.Cmd {
	if t.list.Filtering() {
		return nil
	}
	pane, _, y, inside := kit.HitSplit(m, t.level != lvlRuns)
	switch pane {
	case kit.PaneList:
		switch m.Kind {
		case kit.MouseWheelUp:
			t.list.Scroll(-1)
		case kit.MouseWheelDown:
			t.list.Scroll(1)
		default:
			if t.level == lvlLog {
				t.leaveLog()
			}
			t.level = lvlRuns
			if inside {
				t.list.ClickRow(y)
			}
		}
		return t.syncSelection()
	case kit.PaneDetail:
		return t.mouseDetail(m.Kind, y, m.H, inside)
	}
	return nil
}

func (t *tab) mouseDetail(kind kit.MouseKind, y, h int, inside bool) tea.Cmd {
	wheel := map[kit.MouseKind]string{kit.MouseWheelUp: "k", kit.MouseWheelDown: "j"}[kind]
	switch {
	case t.sel == 0:
		return nil
	case t.level == lvlLog:
		switch kind {
		case kit.MouseWheelUp:
			t.pager.Scroll(-kit.WheelStep)
		case kit.MouseWheelDown:
			t.pager.Scroll(kit.WheelStep)
		}
		return nil
	case wheel != "":
		if t.level == lvlJobs {
			return t.jobsKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(wheel)})
		}
		return nil
	case t.level == lvlRuns:
		t.level = lvlJobs
		t.fixJobSel()
		cmd := t.ensureJobs(t.sel)
		t.clickJob(y, h, inside)
		return cmd
	}
	if t.clickJob(y, h, inside) {
		return t.openLog() // a second click on the selected job opens its log
	}
	return nil
}

// clickJob selects the job drawn on detail line y and reports whether that
// job was already the selected one.
func (t *tab) clickJob(y, h int, inside bool) (wasSelected bool) {
	js := t.jobs[t.sel]
	if !inside || y < jobsFirstLine || len(js) == 0 {
		return false
	}
	cur := t.jobIndex()
	avail := (h - 1) - jobsFirstLine // pane lines minus the bottom border and the head
	start := min(max(cur-max(avail, 1)+1, 0), len(js))
	i := start + y - jobsFirstLine
	if i < 0 || i >= len(js) {
		return false
	}
	wasSelected = i == cur
	t.jobSel = js[i].ID
	return wasSelected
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
	switch t.level {
	case lvlLog:
		t.pager.Update(k)
		return nil
	case lvlJobs:
		return t.jobsKey(k)
	}
	if k.String() == "enter" {
		if t.sel != 0 {
			t.level = lvlJobs
			t.fixJobSel()
			return t.ensureJobs(t.sel)
		}
		return nil
	}
	t.list.Update(k)
	return t.syncSelection()
}

func (t *tab) jobsKey(k tea.KeyMsg) tea.Cmd {
	js := t.jobs[t.sel]
	i := t.jobIndex()
	switch k.String() {
	case "j", "down":
		i = min(i+1, len(js)-1)
	case "k", "up":
		i = max(i-1, 0)
	case "g":
		i = 0
	case "G":
		i = len(js) - 1
	case "enter":
		return t.openLog()
	default:
		return nil
	}
	if i >= 0 && i < len(js) {
		t.jobSel = js[i].ID
	}
	return nil
}

// escape follows kit.NextEscStep: cancel a bulk run, walk back one level
// (log, jobs, runs), cancel the list load, cancel the selected run's job load,
// clear the filter. A typed filter never gets here: the list consumes its esc.
func (t *tab) escape() tea.Cmd {
	_, jobsLoading := t.jobFlight[t.sel]
	switch kit.NextEscStep(kit.EscState{
		BulkRunning:   t.bulk.Running(),
		Deeper:        t.level != lvlRuns,
		ListLoading:   t.cancelList != nil,
		DetailLoading: jobsLoading,
		FilterApplied: t.list.FilterApplied(),
	}) {
	case kit.EscCancelBulk:
		return t.cancelBulk()
	case kit.EscFocusList:
		if t.level == lvlLog {
			t.leaveLog()
			t.level = lvlJobs
			return nil
		}
		t.level = lvlRuns
	case kit.EscCancelList:
		t.cancelListLoad()
		return tea.Batch(kit.StatusCmd(i18n.T("불러오기를 취소했습니다")), t.scheduleTick())
	case kit.EscCancelDetail:
		t.jobFlight[t.sel].cancel()
		delete(t.jobFlight, t.sel)
		t.jobsFailed[t.sel] = true
		return kit.StatusCmd(i18n.T("불러오기를 취소했습니다"))
	case kit.EscClearFilter:
		t.list.ClearFilter()
		return t.syncSelection()
	}
	return nil
}

// actionKey handles the keys that act on the list or the selected run.
func (t *tab) actionKey(k tea.KeyMsg) (tea.Cmd, bool) {
	switch k.String() {
	case "r":
		return t.refreshKey(), true
	case "f":
		t.want = (t.want + 1) % 3
		return t.loadList(), true
	case "w":
		if t.bulk.Running() {
			return kit.StatusErrCmd(kit.ErrBulkRunning), true
		}
		if t.preparing {
			return kit.StatusErrCmd(kit.ErrPreparing), true
		}
		t.preparing = true
		return workflowPrepCmd(t.d), true
	case "R", "x", "o":
	default:
		return nil, false
	}
	if k.String() == "R" || k.String() == "x" {
		if t.bulk.Running() {
			return kit.StatusErrCmd(kit.ErrBulkRunning), true
		}
		if t.preparing {
			return kit.StatusErrCmd(kit.ErrPreparing), true
		}
		if t.level == lvlRuns && len(t.list.Marked()) > 0 {
			return t.bulkKey(k.String() == "R"), true
		}
	}
	run, ok := t.runs[t.sel]
	if !ok {
		return nil, true
	}
	switch k.String() {
	case "R":
		return kit.ConfirmCmd(rerunRequest(t.d, run)), true
	case "x":
		if !run.Active() {
			return kit.StatusErrCmd(errNotActive), true
		}
		return kit.ConfirmCmd(cancelRequest(t.d, run)), true
	}
	return openCmd(t.d, run.ID), true
}

// refreshKey reloads the list, the selected run's jobs and an open log.
func (t *tab) refreshKey() tea.Cmd {
	cmds := []tea.Cmd{t.loadList()}
	if t.sel != 0 {
		cmds = append(cmds, t.loadJobs(t.sel))
		if key, ok := t.curKey(); ok && t.level == lvlLog {
			delete(t.logs, key)
			t.live = nil
			cmds = append(cmds, t.loadLog(key))
			t.refreshPager()
		}
	}
	return tea.Batch(cmds...)
}

// syncSelection points the detail pane at the list's selected run. A different
// run resets navigation to the run list; the same run (an auto refresh) keeps
// the level and the open log's scroll position.
func (t *tab) syncSelection() tea.Cmd {
	var n int64
	if r, ok := t.list.Selected(); ok {
		n, _ = strconv.ParseInt(r.ID, 10, 64)
	}
	if n == t.sel {
		return nil
	}
	for key, req := range t.logFlight {
		if key.run == t.sel {
			req.cancel()
			delete(t.logFlight, key)
		}
	}
	t.sel, t.level, t.jobSel, t.live = n, lvlRuns, 0, nil
	t.pager.SetText("")
	t.fixJobSel()
	return t.ensureJobs(n)
}

// jobIndex is the cursor position in the selected run's job list.
func (t *tab) jobIndex() int {
	for i, j := range t.jobs[t.sel] {
		if j.ID == t.jobSel {
			return i
		}
	}
	return 0
}

// fixJobSel keeps the job cursor on a job of the selected run.
func (t *tab) fixJobSel() {
	js := t.jobs[t.sel]
	for _, j := range js {
		if j.ID == t.jobSel {
			return
		}
	}
	t.jobSel = 0
	if len(js) > 0 {
		t.jobSel = js[0].ID
	}
}

func (t *tab) curKey() (logKey, bool) {
	if t.sel == 0 || t.jobSel == 0 {
		return logKey{}, false
	}
	return logKey{run: t.sel, job: t.jobSel}, true
}

func (t *tab) selectedJob() (gh.Job, bool) {
	for _, j := range t.jobs[t.sel] {
		if j.ID == t.jobSel {
			return j, true
		}
	}
	return gh.Job{}, false
}

func (t *tab) loadList() tea.Cmd {
	if t.cancelList != nil {
		t.cancelList()
	}
	t.listGen++
	gen, f, client, git := t.listGen, t.want, t.d.GH, t.d.Git
	ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
	t.cancelList = cancel
	return func() tea.Msg {
		branch := ""
		if f == gh.RunsBranch {
			b, err := currentBranch(ctx, git, errBranchFilter)
			if err != nil {
				return listMsg{gen: gen, f: f, err: err}
			}
			branch = b
		}
		runs, err := client.ListRuns(ctx, f, branch)
		return listMsg{gen: gen, f: f, runs: runs, err: err}
	}
}

// cancelListLoad aborts the list load; its late result is dropped.
func (t *tab) cancelListLoad() {
	t.cancelList()
	t.cancelList = nil
	t.listGen++
	t.want = t.filter
}

func (t *tab) onList(m listMsg) tea.Cmd {
	if m.gen != t.listGen || t.cancelList == nil {
		return nil
	}
	t.cancelList()
	t.cancelList = nil
	if m.err != nil {
		t.want = t.filter // the shown list still belongs to the old filter
		return tea.Batch(kit.StatusErrCmd(m.err), t.scheduleTick())
	}
	t.filter = m.f
	rows := make([]kit.Row, 0, len(m.runs))
	t.runs = make(map[int64]gh.Run, len(m.runs))
	for _, r := range m.runs {
		t.runs[r.ID] = r
		rows = append(rows, kit.Row{ID: strconv.FormatInt(r.ID, 10), Text: rowText(r), Mark: runMark(r.Status, r.Conclusion)})
	}
	t.list.SetRows(rows)
	t.updated = time.Now()
	return tea.Batch(t.syncSelection(), t.reloadStaleJobs(), t.scheduleTick())
}

// anyActive reports whether the list holds a run that has not completed.
func (t *tab) anyActive() bool {
	for _, r := range t.runs {
		if r.Active() {
			return true
		}
	}
	return false
}

// scheduleTick arms the auto refresh timer: only while the tab is visible,
// something is running and no tick is pending already.
func (t *tab) scheduleTick() tea.Cmd {
	if !t.visible || t.tickPending || !t.anyActive() {
		return nil
	}
	t.tickPending = true
	t.tickGen++
	return t.tick(t.tickGen)
}

// onTick reloads the list (and the selected run's jobs while it runs). A tick
// that finds a load in flight does nothing: that load's result re-arms the timer.
func (t *tab) onTick(m tickMsg) tea.Cmd {
	if m.gen != t.tickGen || !t.visible {
		return nil
	}
	t.tickPending = false
	if !t.anyActive() || t.cancelList != nil {
		return nil
	}
	cmds := []tea.Cmd{t.loadList()}
	if run, ok := t.runs[t.sel]; ok && run.Active() {
		cmds = append(cmds, t.loadJobs(t.sel))
	}
	return tea.Batch(cmds...)
}

// ensureJobs requests the jobs of run n unless they are cached (completed
// runs only, their jobs no longer change) or on the way.
func (t *tab) ensureJobs(n int64) tea.Cmd {
	if n == 0 {
		return nil
	}
	if _, flying := t.jobFlight[n]; flying {
		return nil
	}
	if _, cached := t.jobs[n]; cached && !t.runs[n].Active() && !t.jobsStale(n) {
		return nil
	}
	return t.loadJobs(n)
}

// jobsStale reports cached jobs of a run that completed after they were
// fetched: they may still show a running job.
func (t *tab) jobsStale(n int64) bool {
	run, known := t.runs[n]
	_, cached := t.jobs[n]
	return known && cached && !run.Active() && t.jobsLive[n]
}

// reloadStaleJobs reloads the selected run's jobs once after it completed.
func (t *tab) reloadStaleJobs() tea.Cmd {
	if _, flying := t.jobFlight[t.sel]; flying || !t.jobsStale(t.sel) {
		return nil
	}
	return t.loadJobs(t.sel)
}

func (t *tab) loadJobs(n int64) tea.Cmd {
	if old, ok := t.jobFlight[n]; ok {
		old.cancel()
	}
	delete(t.jobsFailed, n)
	t.tok++
	tok, client := t.tok, t.d.GH
	ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
	t.jobFlight[n] = request{tok: tok, cancel: cancel, active: t.runs[n].Active()}
	return func() tea.Msg {
		js, err := client.RunJobs(ctx, n)
		return jobsMsg{run: n, tok: tok, jobs: js, err: err}
	}
}

// onJobs caches the jobs of m.run; only the selected run's cursor is touched,
// so a late result for another run never changes what is on screen.
func (t *tab) onJobs(m jobsMsg) tea.Cmd {
	req, ok := t.jobFlight[m.run]
	if !ok || req.tok != m.tok {
		return nil // cancelled or superseded
	}
	req.cancel()
	delete(t.jobFlight, m.run)
	if m.err != nil {
		t.jobsFailed[m.run] = true
		return kit.StatusErrCmd(m.err)
	}
	t.jobs[m.run] = m.jobs
	t.jobsLive[m.run] = req.active
	if m.run == t.sel {
		t.fixJobSel()
		return t.reloadStaleJobs()
	}
	return nil
}

// openLog shows the log of the job under the cursor, loading it unless a
// completed run's log is cached.
func (t *tab) openLog() tea.Cmd {
	key, ok := t.curKey()
	if !ok {
		return nil
	}
	t.level = lvlLog
	if t.live != nil && t.live.key != key {
		t.live = nil
	}
	if _, cached := t.logs[key]; cached {
		t.refreshPager()
		return nil
	}
	if _, flying := t.logFlight[key]; flying {
		t.refreshPager()
		return nil
	}
	cmd := t.loadLog(key)
	t.refreshPager()
	return cmd
}

// leaveLog cancels the load of the log being left.
func (t *tab) leaveLog() {
	if key, ok := t.curKey(); ok {
		if req, flying := t.logFlight[key]; flying {
			req.cancel()
			delete(t.logFlight, key)
		}
	}
}

func (t *tab) loadLog(key logKey) tea.Cmd {
	if old, ok := t.logFlight[key]; ok {
		old.cancel()
	}
	delete(t.logFailed, key)
	failedOnly := false
	for _, j := range t.jobs[key.run] {
		if j.ID == key.job {
			failedOnly = j.Conclusion == "failure"
		}
	}
	active := t.runs[key.run].Active()
	t.tok++
	tok, client := t.tok, t.d.GH
	ctx, cancel := context.WithTimeout(context.Background(), kit.LogTimeout)
	t.logFlight[key] = request{tok: tok, cancel: cancel}
	return func() tea.Msg {
		text, trunc, err := client.RunLog(ctx, key.run, key.job, failedOnly)
		if err == nil && failedOnly && strings.TrimSpace(string(text)) == "" {
			text, trunc, err = client.RunLog(ctx, key.run, key.job, false)
		}
		return logMsg{key: key, tok: tok, active: active, entry: logEntry{text: text, truncated: trunc}, err: err}
	}
}

// onLog stores a log. Completed runs' logs are cached under their key; a
// running run's log is only kept while it is the one on screen. Whatever the
// key, it is rendered only when it is the current job's.
func (t *tab) onLog(m logMsg) tea.Cmd {
	req, ok := t.logFlight[m.key]
	if !ok || req.tok != m.tok {
		return nil // cancelled or superseded
	}
	req.cancel()
	delete(t.logFlight, m.key)
	cur, isCur := t.curKey()
	isCur = isCur && cur == m.key
	if m.err != nil {
		t.logFailed[m.key] = true
		if isCur && t.level == lvlLog {
			t.refreshPager()
		}
		return kit.StatusErrCmd(m.err)
	}
	switch {
	case !m.active:
		t.logs[m.key] = m.entry
	case isCur:
		t.live = &liveLog{key: m.key, entry: m.entry}
	}
	if isCur && t.level == lvlLog {
		t.refreshPager()
	}
	return nil
}

// onAction reports an action's result; on success it reloads the list and
// the touched run's jobs, on failure it leaves them alone.
func (t *tab) onAction(m actionDoneMsg) tea.Cmd {
	if m.err != nil {
		return kit.StatusErrCmd(m.err)
	}
	cmds := []tea.Cmd{kit.StatusCmd(m.text)}
	if m.refresh {
		cmds = append(cmds, t.loadList())
		if m.run != 0 && m.run == t.sel {
			cmds = append(cmds, t.loadJobs(m.run))
		}
	}
	return tea.Batch(cmds...)
}

func (t *tab) cancelBulk() tea.Cmd {
	t.bulk.Cancel()
	return kit.StatusCmd(i18n.T("일괄 작업을 취소합니다"))
}

// onBulkDone reports a finished bulk action, drops the marks of the runs it
// handled and reloads the list (and the jobs of the selected run).
func (t *tab) onBulkDone(m kit.BulkDoneMsg) tea.Cmd {
	if m.Tag != tagBulkRerun && m.Tag != tagBulkCancel {
		return nil
	}
	t.bulk.End()
	t.list.Unmark(m.Result.Done...)
	st := kit.BulkStatus(m.Result)
	cmds := []tea.Cmd{func() tea.Msg { return st }, t.loadList()}
	for _, id := range m.Result.Done {
		if n, err := strconv.ParseInt(id, 10, 64); err == nil && n == t.sel && t.sel != 0 {
			cmds = append(cmds, t.loadJobs(n))
		}
	}
	return tea.Batch(cmds...)
}
