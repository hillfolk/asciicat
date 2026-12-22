// Package ui holds the root Bubble Tea model: the tab strip, key routing, the
// confirm dialog, the status line and the cat.
package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/cmdrun"
	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/safe"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

const (
	successWindow = 3 * time.Second // how long the cat stays happy after a success
	catWidth      = 7
	catMinHeight  = 8
)

// headerMsg carries the result of the startup / branch-change git query.
type headerMsg struct {
	branch      string
	ahead       int
	behind      int
	hasUpstream bool
	changed     int  // uncommitted paths; 0 when unknown
	ci          bool // look up the branch's CI state as well
	err         error
}

// ciMsg carries whether the newest run on branch failed.
type ciMsg struct {
	branch string
	failed bool
	err    error
}

// successExpiredMsg ends the cat's happy window opened by generation gen.
type successExpiredMsg struct{ gen int }

type overlayKind int

const (
	overlayNone overlayKind = iota
	overlayHelp
	overlayError
)

// Model is the root model.
type Model struct {
	deps   kit.Deps
	tabs   []kit.Tab
	active int

	width, height int

	// header
	branch      string
	ahead       int
	behind      int
	hasUpstream bool
	headerReady bool
	changed     int // uncommitted paths

	// status line
	status    string
	statusErr bool
	lastErr   error  // last error shown in the status line
	fullErr   string // its full text, shown by "e"

	justSucceeded bool
	succGen       int
	ciFailed      bool

	spinning bool // a spinner tick is scheduled

	confirm *kit.Confirm
	overlay overlayKind
	pager   *kit.Pager
}

// New builds the root model. tabs must not be empty.
func New(deps kit.Deps, tabs []kit.Tab) Model {
	return Model{deps: deps, tabs: tabs, pager: &kit.Pager{}}
}

// Err returns the last error shown in the status line, nil if none so far.
func (m Model) Err() error { return m.lastErr }

// Init activates the first tab and starts the header and CI lookups.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.loadHeader(true)}
	if len(m.tabs) > 0 {
		cmds = append(cmds, m.tabs[0].Activate())
	}
	return tea.Batch(cmds...)
}

// loadHeader reads the branch, its distance from upstream and the number of
// uncommitted paths. ci also refreshes the branch's CI state, which costs a
// GitHub call: a plain refresh skips it.
func (m Model) loadHeader(ci bool) tea.Cmd {
	git := m.deps.Git
	if git == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
		defer cancel()
		b, a, bh, up, err := git.Current(ctx)
		msg := headerMsg{branch: b, ahead: a, behind: bh, hasUpstream: up, ci: ci, err: err}
		if err == nil {
			msg.changed, _ = git.ChangedCount(ctx) // the count is an extra: without it the header just omits it
		}
		return msg
	}
}

func (m Model) loadCI(branch string) tea.Cmd {
	client := m.deps.GH
	if client == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), kit.QueryTimeout)
		defer cancel()
		runs, err := client.ListRuns(ctx, gh.RunsBranch, branch)
		failed := err == nil && len(runs) > 0 && runs[0].Conclusion == "failure"
		return ciMsg{branch: branch, failed: failed, err: err}
	}
}

// spinTickMsg advances the loading spinner.
type spinTickMsg struct{}

func spinTick() tea.Cmd {
	return tea.Tick(kit.SpinnerInterval, func(time.Time) tea.Msg { return spinTickMsg{} })
}

// anyLoading reports whether any tab is waiting for data.
func (m Model) anyLoading() bool {
	for _, t := range m.tabs {
		if t.Loading() {
			return true
		}
	}
	return false
}

// Update implements tea.Model. It wraps update to keep one spinner tick chain
// alive exactly while some tab is loading: the tick is what redraws the screen
// between results.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(spinTickMsg); ok {
		if !m.anyLoading() {
			m.spinning = false
			return m, nil
		}
		kit.AdvanceSpinner()
		return m, spinTick()
	}
	next, cmd := m.update(msg)
	nm, ok := next.(Model)
	if !ok || nm.spinning || !nm.anyLoading() {
		return next, cmd
	}
	nm.spinning = true
	return nm, tea.Batch(cmd, spinTick())
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	if k, ok := msg.(tea.KeyMsg); ok {
		return m.updateKey(k)
	}
	if e, ok := msg.(tea.MouseMsg); ok {
		return m.updateMouse(e)
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case kit.ConfirmRequest:
		if !m.canOpenConfirm(msg) {
			cmds = append(cmds, m.setStatus(kit.StatusMsg{Err: errConfirmDropped}))
			break
		}
		c := kit.NewConfirm(msg)
		m.confirm = &c
	case kit.StatusMsg:
		cmds = append(cmds, m.setStatus(msg))
	case kit.BranchChangedMsg:
		cmds = append(cmds, m.loadHeader(true))
	case headerMsg:
		if msg.err != nil {
			cmds = append(cmds, m.setStatus(kit.StatusMsg{Err: msg.err}))
			break
		}
		if msg.branch != m.branch {
			m.ciFailed = false
		}
		m.branch, m.ahead, m.behind, m.hasUpstream, m.headerReady = msg.branch, msg.ahead, msg.behind, msg.hasUpstream, true
		m.changed = msg.changed
		if msg.ci && msg.branch != "" && msg.branch != "HEAD" {
			cmds = append(cmds, m.loadCI(msg.branch))
		}
	case ciMsg:
		if msg.err != nil {
			cmds = append(cmds, m.setStatus(kit.StatusMsg{Err: msg.err}))
		} else if msg.branch == m.branch {
			m.ciFailed = msg.failed
		}
	case successExpiredMsg:
		if msg.gen == m.succGen {
			m.justSucceeded = false
		}
	}

	return m, tea.Batch(append(cmds, m.broadcast(msg))...)
}

// errConfirmDropped is shown when a confirm request arrives at a moment it
// must not take over the keyboard; its Run is never called.
var errConfirmDropped = i18n.Err("확인 창을 열 수 없어 작업을 취소했습니다")

// canOpenConfirm reports whether r may open now: no dialog is open, the active
// tab is not taking typed input and r (when it names one) comes from the
// active tab. A request that arrives late must never replace an open dialog
// or catch keys the user meant for something else.
func (m Model) canOpenConfirm(r kit.ConfirmRequest) bool {
	if m.confirm != nil {
		return false
	}
	if len(m.tabs) == 0 {
		return r.Tab == ""
	}
	active := m.tabs[m.active]
	if active.CapturesInput() {
		return false
	}
	return r.Tab == "" || r.Tab == active.Name()
}

// broadcast sends msg to every tab.
func (m Model) broadcast(msg tea.Msg) tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(m.tabs))
	for i, t := range m.tabs {
		nt, cmd := t.Update(msg)
		m.tabs[i] = nt
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

// setStatus applies a StatusMsg to the status line and the cat's mood.
func (m *Model) setStatus(s kit.StatusMsg) tea.Cmd {
	if s.Err == nil {
		m.status, m.statusErr = safe.CleanLine(s.Text), false
		if s.Text == "" {
			return nil
		}
		m.justSucceeded = true
		m.succGen++
		gen := m.succGen
		return tea.Tick(successWindow, func(time.Time) tea.Msg { return successExpiredMsg{gen: gen} })
	}
	first, full := s.Err.Error(), s.Err.Error()
	var ce *cmdrun.Error
	if errors.As(s.Err, &ce) {
		first = ce.FirstLine()
		if strings.TrimSpace(ce.Stderr) != "" {
			full = ce.Stderr
		}
	}
	if i := strings.IndexByte(first, '\n'); i >= 0 {
		first = first[:i]
	}
	if s.Text != "" {
		first = s.Text
	}
	m.status, m.statusErr = safe.CleanLine(first), true
	m.lastErr, m.fullErr = s.Err, safe.CleanText(full)
	m.justSucceeded = false
	return nil
}

func (m Model) updateKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := k.String()
	if s == "ctrl+c" {
		return m, tea.Quit
	}
	if m.confirm != nil {
		c, done, cmd := m.confirm.Update(k)
		if done {
			m.confirm = nil
		} else {
			m.confirm = &c
		}
		return m, cmd
	}
	if m.overlay != overlayNone {
		if s == "esc" {
			m.overlay = overlayNone
		} else {
			m.pager.Update(k)
		}
		return m, nil
	}
	if len(m.tabs) == 0 {
		if s == "q" {
			return m, tea.Quit
		}
		return m, nil
	}
	if m.tabs[m.active].CapturesInput() {
		return m.toActive(k)
	}
	switch s {
	case "q":
		return m, tea.Quit
	case "1", "2", "3", "4":
		return m.switchTo(int(s[0] - '1'))
	case "tab":
		return m.switchTo((m.active + 1) % len(m.tabs))
	case "shift+tab":
		return m.switchTo((m.active + len(m.tabs) - 1) % len(m.tabs))
	case "r": // the tab reloads its own data; the header's git state goes stale the same way
		nm, cmd := m.toActive(k)
		return nm, tea.Batch(cmd, m.loadHeader(false))
	case "?":
		m.pager.SetText(m.helpText())
		m.overlay = overlayHelp
		return m, nil
	case "e":
		if m.fullErr != "" {
			m.pager.SetText(m.fullErr)
			m.overlay = overlayError
		}
		return m, nil
	}
	return m.toActive(k)
}

func (m Model) toActive(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	t, cmd := m.tabs[m.active].Update(k)
	m.tabs[m.active] = t
	return m, cmd
}

func (m Model) switchTo(i int) (tea.Model, tea.Cmd) {
	if i < 0 || i >= len(m.tabs) || i == m.active {
		return m, nil
	}
	m.tabs[m.active].Deactivate()
	m.active = i
	m.overlay = overlayNone
	return m, m.tabs[i].Activate()
}

func (m Model) helpText() string {
	lines := []string{
		i18n.T("공통 키"),
		i18n.T("  1-4            탭 전환"),
		i18n.T("  tab/shift+tab  다음/이전 탭"),
		i18n.T("  ?              도움말"),
		i18n.T("  e              마지막 오류 전체 보기"),
		i18n.T("  q              종료"),
		i18n.T("  ctrl+c         언제나 종료"),
		"",
		m.tabs[m.active].Name() + i18n.T(" 키"),
	}
	for _, h := range m.tabs[m.active].Hints() {
		lines = append(lines, fmt.Sprintf("  %-14s %s", h.Key, h.Label))
	}
	return strings.Join(lines, "\n")
}

// View implements tea.Model. It never returns a line wider than the window or
// more lines than its height.
func (m Model) View() string {
	w, h := m.width, m.height
	if w <= 0 || h <= 0 {
		return ""
	}
	showCat := w >= kit.CatMinWidth && h >= catMinHeight
	leftW := w
	if showCat {
		leftW = w - catWidth - 1
	}

	// The cat is 3 rows tall, so with it the top chrome is 3 rows. A wide
	// window fills them with the logo beside the repository and the git state,
	// then the tab strip. A narrower one keeps the one-line header and leaves
	// the third row to the cat's last line. The body never overlaps the chrome.
	var lines []string
	switch {
	case m.wide():
		lines = []string{
			" " + kit.StyleLogo.Render(logo[0]) + "   " + kit.StyleRepo.Render(string(m.deps.Repo.NameWithOwner)),
			" " + kit.StyleLogo.Render(logo[1]) + "   " + m.gitInfo(),
			m.tabStrip(),
		}
	case showCat:
		lines = []string{m.headerLine(), m.tabStrip(), ""}
	default:
		lines = []string{m.headerLine(), m.tabStrip()}
	}
	bodyH := max(0, h-len(lines)-2)
	lines = append(lines, m.bodyLines(w, bodyH)...)
	lines = append(lines, m.statusLine(), m.hintLine())

	if showCat {
		mood := kit.PickMood(kit.MoodInput{
			Err:           m.statusErr,
			Loading:       len(m.tabs) > 0 && m.tabs[m.active].Loading(),
			JustSucceeded: m.justSucceeded,
			CIFailed:      m.ciFailed,
		})
		cat := kit.Cat(mood)
		// The cat sits at the right edge of the three top rows; the text on
		// those rows is shortened to make room.
		for i := range cat {
			lines[i] = kit.PadRight(kit.Truncate(lines[i], leftW), leftW) + " " + kit.CatStyle(mood).Render(cat[i])
		}
	}
	lines = lines[:min(len(lines), h)]
	for i := range lines {
		lines[i] = kit.Truncate(lines[i], w)
	}
	return strings.Join(lines, "\n")
}

// logo is the app name in block letters, two rows tall.
var logo = [2]string{
	"▄▀█ █▀ █▀▀ █ █ █▀▀ ▄▀█ ▀█▀",
	"█▀█ ▄█ █▄▄ █ █ █▄▄ █▀█  █ ",
}

// logoMinWidth is the window width from which the logo header is used.
const logoMinWidth = 80

// wide reports that the window has room for the three-row logo header.
func (m Model) wide() bool {
	return m.width >= logoMinWidth && m.height >= catMinHeight
}

// tabRow is the screen row of the tab strip.
func (m Model) tabRow() int {
	if m.wide() {
		return 2
	}
	return 1
}

// headerLine is the one-line header of a window too small for the logo.
func (m Model) headerLine() string {
	s := kit.StyleBrand.Render(" asciicat ") + " " + kit.StyleRepo.Render(string(m.deps.Repo.NameWithOwner))
	if info := m.gitInfo(); info != "" {
		s += "   " + info
	}
	return s
}

// gitInfo is the branch with its distance from upstream, the number of
// uncommitted paths when there are any, and when the active tab last loaded.
func (m Model) gitInfo() string {
	var parts []string
	if m.headerReady {
		s := kit.StyleBranch.Render(m.branch)
		if m.hasUpstream {
			sync := fmt.Sprintf(" ↑%d ↓%d", m.ahead, m.behind)
			if m.ahead > 0 || m.behind > 0 {
				sync = kit.StyleWarn.Render(sync)
			} else {
				sync = kit.StyleDim.Render(sync)
			}
			s += sync
		} else {
			s += kit.StyleWarn.Render(i18n.T(" upstream 없음"))
		}
		parts = append(parts, s)
		if m.changed > 0 {
			parts = append(parts, kit.StyleWarn.Render(fmt.Sprintf(i18n.T("변경 %d"), m.changed)))
		}
	}
	if len(m.tabs) > 0 {
		if st, ok := m.tabs[m.active].(kit.Stamped); ok {
			if txt := kit.UpdatedText(st.UpdatedAt(), time.Now()); txt != "" {
				parts = append(parts, kit.StyleDim.Render(txt))
			}
		}
	}
	return strings.Join(parts, kit.StyleDim.Render(" · "))
}

// tabCells are the tab strip's labels, unstyled; tabStrip draws them one
// column apart and tabAt hit-tests the same layout.
func (m Model) tabCells() []string {
	cells := make([]string, len(m.tabs))
	for i, t := range m.tabs {
		cells[i] = fmt.Sprintf(" %d %s ", i+1, t.Name())
		if t.Loading() {
			cells[i] = fmt.Sprintf(" %d %s %s ", i+1, t.Name(), kit.SpinnerFrameText())
		}
	}
	return cells
}

// chromeRows returns the number of rows above the body and the body height.
func (m Model) chromeRows() (top, bodyH int) {
	top = 2
	if m.width >= kit.CatMinWidth && m.height >= catMinHeight {
		top = 3
	}
	return top, max(0, m.height-top-2)
}

// updateMouse handles clicks and the wheel: the tab strip switches tabs, the
// body goes to the active tab. A confirm dialog takes the keyboard only, so a
// stray click can never confirm an action.
func (m Model) updateMouse(e tea.MouseMsg) (tea.Model, tea.Cmd) {
	kind := kit.MouseClick
	switch {
	case e.Button == tea.MouseButtonWheelUp:
		kind = kit.MouseWheelUp
	case e.Button == tea.MouseButtonWheelDown:
		kind = kit.MouseWheelDown
	case e.Button != tea.MouseButtonLeft || e.Action != tea.MouseActionPress:
		return m, nil
	}
	if m.confirm != nil {
		return m, nil
	}
	if m.overlay != overlayNone {
		switch kind {
		case kit.MouseWheelUp:
			m.pager.Scroll(-kit.WheelStep)
		case kit.MouseWheelDown:
			m.pager.Scroll(kit.WheelStep)
		}
		return m, nil
	}
	top, bodyH := m.chromeRows()
	if e.Y == m.tabRow() && kind == kit.MouseClick {
		if i := kit.LabelAt(e.X, m.tabCells(), 1); i >= 0 {
			return m.switchTo(i)
		}
		return m, nil
	}
	if e.Y < top || e.Y >= top+bodyH || len(m.tabs) == 0 {
		return m, nil
	}
	t, cmd := m.tabs[m.active].Update(kit.MouseMsg{X: e.X, Y: e.Y - top, W: m.width, H: bodyH, Kind: kind})
	m.tabs[m.active] = t
	return m, cmd
}

func (m Model) tabStrip() string {
	cells := m.tabCells()
	for i, c := range cells {
		if i == m.active {
			c = kit.StyleTabActive.Render(c)
		} else {
			c = kit.StyleTab.Render(c)
		}
		cells[i] = c
	}
	return strings.Join(cells, " ")
}

// bodyLines returns exactly h lines for the area between the tab strip and the status line.
func (m Model) bodyLines(w, h int) []string {
	var raw string
	switch {
	case m.confirm != nil:
		raw = m.confirm.View(w, h)
	case m.overlay != overlayNone:
		raw = m.pager.View(w, h)
	case len(m.tabs) > 0:
		raw = m.tabs[m.active].View(w, h)
	}
	out := strings.Split(raw, "\n")
	out = append(out, make([]string, h)...)[:h]
	return out
}

func (m Model) statusLine() string {
	if m.statusErr {
		return kit.StyleErr.Render(m.status)
	}
	return kit.StyleInfo.Render(m.status)
}

func (m Model) hintLine() string {
	var parts []string
	switch {
	case m.confirm != nil:
		parts = []string{kit.RenderHint("y", i18n.T("실행")), kit.RenderHint("enter", i18n.T("선택한 버튼")), kit.RenderHint("n/esc", i18n.T("취소")), kit.RenderHint("j/k", i18n.T("선택")), kit.RenderHint("space", i18n.T("토글"))}
	case m.overlay != overlayNone:
		parts = []string{kit.RenderHint("j/k", i18n.T("스크롤")), kit.RenderHint("esc", i18n.T("닫기"))}
	default:
		if len(m.tabs) > 0 {
			for _, h := range m.tabs[m.active].Hints() {
				parts = append(parts, kit.RenderHint(h.Key, h.Label))
			}
		}
		parts = append(parts, kit.RenderHint("?", i18n.T("도움말")), kit.RenderHint("q", i18n.T("종료")))
		if m.fullErr != "" {
			parts = append(parts, kit.RenderHint("e", i18n.T("오류")))
		}
	}
	return strings.Join(parts, "  ")
}
