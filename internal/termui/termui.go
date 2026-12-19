// Package termui composes the left information sidebar and the right embedded
// terminal into a single Bubble Tea model. The sidebar shows git worktree and
// code information (refreshed on demand and on an interval); the terminal pane
// hosts a live child process. Focus is toggled with ctrl+o.
package termui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/hillfolk/asciicat/internal/devterm"
	"github.com/hillfolk/asciicat/internal/gitinfo"
)

type focus int

const (
	focusTerminal focus = iota
	focusSidebar
)

var (
	activeBorder   = lipgloss.Color("12") // blue: focused pane
	inactiveBorder = lipgloss.Color("8")  // gray: unfocused pane
	titleStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	headStyle      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	dimStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	curStyle       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("2"))
	addStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	delStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	footerStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Italic(true)
	errStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	selBarStyle    = lipgloss.NewStyle().Background(lipgloss.Color("12")).Foreground(lipgloss.Color("0"))
)

// Options configures the composite model.
type Options struct {
	Dir      string        // repository directory to inspect and run the child in
	Command  []string      // child argv (e.g. ["claude"])
	Interval time.Duration // sidebar auto-refresh interval; <=0 disables it
}

// fileRow is one selectable entry in the sidebar's file list.
type fileRow struct {
	code string // git status code ("  " for an unchanged tracked file)
	path string // repo-relative path
}

// Model is the top-level Bubble Tea model.
type Model struct {
	opts          Options
	term          *devterm.Model
	info          *gitinfo.Info
	files         []fileRow   // selectable file list (changed first, then tracked)
	cursor        int         // index into files of the highlighted row
	viewer        *fileViewer // non-nil while a file is open in the right pane
	width         int
	height        int
	focus         focus
	sidebarHidden bool // when true the right pane takes the full width
	ended         bool
	endErr        error
}

// New builds the composite model. The terminal pane starts focused.
func New(opts Options) Model {
	t := devterm.New(devterm.Options{Command: opts.Command, Dir: opts.Dir})
	t.Focus()
	return Model{opts: opts, term: t, focus: focusTerminal}
}

// EndErr returns the error that terminated the session, if any. It is meaningful
// after Run completes.
func (m Model) EndErr() error { return m.endErr }

type infoMsg struct{ info *gitinfo.Info }
type tickMsg struct{}

// Init kicks off the first info refresh and the auto-refresh ticker.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.refreshCmd()}
	if m.opts.Interval > 0 {
		cmds = append(cmds, m.tickCmd())
	}
	return tea.Batch(cmds...)
}

func (m Model) refreshCmd() tea.Cmd {
	dir := m.opts.Dir
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		info, _ := gitinfo.Gather(ctx, dir)
		return infoMsg{info: info}
	}
}

func (m Model) tickCmd() tea.Cmd {
	return tea.Tick(m.opts.Interval, func(time.Time) tea.Msg { return tickMsg{} })
}

// Update routes messages between the two panes and handles global hotkeys.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, m.resizeTerm()

	case infoMsg:
		m.info = msg.info
		m.files = buildFileList(msg.info)
		if m.cursor >= len(m.files) {
			m.cursor = max(0, len(m.files)-1)
		}
		return m, nil

	case fileLoadedMsg:
		// Ignore a stale load if the user moved on to another file.
		if m.viewer != nil && m.viewer.path == msg.path {
			m.viewer.loading = false
			m.viewer.lines = msg.lines
			m.viewer.err = msg.err
			m.viewer.binary = msg.binary
			m.viewer.truncated = msg.truncated
		}
		return m, nil

	case tickMsg:
		return m, tea.Batch(m.refreshCmd(), m.tickCmd())

	case devterm.ExitMsg:
		m.ended = true
		m.endErr = msg.Err
		return m, tea.Quit

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	// Any other message — notably devterm's own output messages, which Bubble
	// Tea routes to the root model — is forwarded to the terminal component.
	return m, m.term.Update(msg)
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Global: ctrl+b shows/hides the sidebar (the right pane then fills the
	// width). Intercepted in every mode so it is never sent to the child.
	if msg.Type == tea.KeyCtrlB {
		return m.toggleSidebar()
	}

	// A file viewer, when open, captures all other keys (it replaces the terminal).
	if m.viewer != nil {
		return m.handleViewerKey(msg)
	}

	// Global: ctrl+o toggles focus regardless of the active pane. With the
	// sidebar hidden there is nothing to focus, so it is a no-op.
	if msg.Type == tea.KeyCtrlO {
		if !m.sidebarHidden {
			m.toggleFocus()
		}
		return m, nil
	}

	if m.focus == focusTerminal {
		// Forward everything to the child while the terminal is focused.
		return m, m.term.Update(msg)
	}

	// Sidebar-focused key handling: navigate and open the file list.
	switch msg.String() {
	case "q", "ctrl+c":
		m.term.Close()
		return m, tea.Quit
	case "r":
		return m, m.refreshCmd()
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.files)-1 {
			m.cursor++
		}
	case "g", "home":
		m.cursor = 0
	case "G", "end":
		m.cursor = max(0, len(m.files)-1)
	case "enter":
		return m.openSelected()
	}
	return m, nil
}

// openSelected opens the file under the cursor in the right-pane viewer.
func (m Model) openSelected() (tea.Model, tea.Cmd) {
	if m.info == nil || m.cursor < 0 || m.cursor >= len(m.files) {
		return m, nil
	}
	path := m.files[m.cursor].path
	m.viewer = &fileViewer{path: path, loading: true}
	return m, openFileCmd(m.info.Root, path)
}

// handleViewerKey drives the file viewer and closes it on esc/q.
func (m Model) handleViewerKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	viewportH := computeLayout(m.width, m.height, m.sidebarHidden).innerH - 1 // minus the title row
	switch msg.String() {
	case "esc", "q":
		m.viewer = nil // back to the terminal; the child kept running underneath
	case "up", "k":
		m.viewer.scrollBy(-1, viewportH)
	case "down", "j":
		m.viewer.scrollBy(1, viewportH)
	case "pgup", "b":
		m.viewer.scrollBy(-viewportH, viewportH)
	case "pgdown", " ", "f":
		m.viewer.scrollBy(viewportH, viewportH)
	case "g", "home":
		m.viewer.toTop()
	case "G", "end":
		m.viewer.toBottom(viewportH)
	}
	return m, nil
}

// buildFileList combines changed files (with their status code) and the rest of
// the tracked files into a single de-duplicated, selectable list.
func buildFileList(info *gitinfo.Info) []fileRow {
	if info == nil {
		return nil
	}
	seen := make(map[string]bool, len(info.Status)+len(info.Tracked))
	var rows []fileRow
	for _, s := range info.Status {
		if seen[s.Path] {
			continue
		}
		seen[s.Path] = true
		rows = append(rows, fileRow{code: s.Code, path: s.Path})
	}
	for _, p := range info.Tracked {
		if seen[p] {
			continue
		}
		seen[p] = true
		rows = append(rows, fileRow{code: "  ", path: p})
	}
	return rows
}

// Close releases the embedded terminal's child process and PTY. Call it after
// the program loop ends, regardless of how it exited (sidebar quit, child exit,
// or signal), so the child is never orphaned.
func (m Model) Close() {
	if m.term != nil {
		m.term.Close()
	}
}

// toggleSidebar shows or hides the sidebar and resizes the terminal to match.
// Hiding the sidebar while it is focused moves focus to the terminal so the
// child keeps receiving input.
func (m Model) toggleSidebar() (tea.Model, tea.Cmd) {
	m.sidebarHidden = !m.sidebarHidden
	if m.sidebarHidden && m.focus == focusSidebar {
		m.focus = focusTerminal
		m.term.Focus()
	}
	return m, m.resizeTerm()
}

// toggleFocus swaps the active pane and updates the terminal's focus state.
func (m *Model) toggleFocus() {
	if m.focus == focusTerminal {
		m.focus = focusSidebar
		m.term.Blur()
	} else {
		m.focus = focusTerminal
		m.term.Focus()
	}
}

// resizeTerm recomputes the split and notifies the terminal of its inner size.
func (m Model) resizeTerm() tea.Cmd {
	l := computeLayout(m.width, m.height, m.sidebarHidden)
	return m.term.Update(devterm.ResizeMsg{Cols: l.termCols, Rows: l.innerH})
}

// View renders the full screen: the two bordered panes plus a footer.
func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "initializing…"
	}
	l := computeLayout(m.width, m.height, m.sidebarHidden)

	sideColor, termColor := inactiveBorder, activeBorder
	if m.focus == focusSidebar {
		sideColor, termColor = activeBorder, inactiveBorder
	}

	// The right pane shows the file viewer when one is open, otherwise the
	// live terminal.
	var rightContent string
	if m.viewer != nil {
		rightContent = m.viewer.render(l.termCols, l.innerH)
		termColor = activeBorder // the viewer owns input while open
	} else {
		rightContent = m.term.View()
		if m.ended {
			rightContent = strings.TrimRight(rightContent, "\n") + "\n" +
				dimStyle.Render("— session ended —")
		}
	}
	right := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(termColor).
		Width(l.termCols).
		Height(l.innerH).
		Render(rightContent)

	// With the sidebar hidden the right pane fills the width.
	if m.sidebarHidden {
		return lipgloss.JoinVertical(lipgloss.Left, right, m.footer())
	}

	sidebar := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(sideColor).
		Width(l.sidebarInner).
		Height(l.innerH).
		Render(m.renderSidebar(l.sidebarInner, l.innerH))

	body := lipgloss.JoinHorizontal(lipgloss.Top, sidebar, right)
	return lipgloss.JoinVertical(lipgloss.Left, body, m.footer())
}

func (m Model) footer() string {
	switch {
	case m.viewer != nil:
		return footerStyle.Render("VIEWER · [j/k] scroll · [g/G] top/bottom · [ctrl+b] sidebar · [esc] close")
	case m.sidebarHidden:
		return footerStyle.Render("TERMINAL (full) · keys go to the child · [ctrl+b] show sidebar")
	case m.focus == focusSidebar:
		return footerStyle.Render("SIDEBAR · [j/k] select · [enter] open · [r] refresh · [ctrl+b] hide · [ctrl+o] terminal · [q] quit")
	default:
		return footerStyle.Render("TERMINAL · keys go to the child · [ctrl+o] file list · [ctrl+b] hide sidebar")
	}
}

// renderSidebar draws a compact repo/code header followed by the selectable
// file list. The file list is windowed around the cursor so the selection is
// always visible regardless of how many files the repo has.
func (m Model) renderSidebar(width, height int) string {
	if m.info == nil {
		return dimStyle.Render("loading repository info…")
	}
	if m.info.Err != nil {
		return errStyle.Render("not a git repository") + "\n" + dimStyle.Render(m.opts.Dir)
	}

	header := m.sidebarHeader(width)
	regionH := height - len(header)
	if regionH < 1 {
		// Header alone fills the pane; show as much of it as fits.
		if len(header) > height {
			header = header[:height]
		}
		return strings.Join(header, "\n")
	}

	// Window the file list so the cursor stays on screen.
	start := 0
	if m.cursor >= regionH {
		start = m.cursor - regionH + 1
	}
	end := start + regionH
	if end > len(m.files) {
		end = len(m.files)
	}

	lines := append([]string(nil), header...)
	for i := start; i < end; i++ {
		lines = append(lines, m.renderFileRow(m.files[i], width, i == m.cursor))
	}
	return strings.Join(lines, "\n")
}

// sidebarHeader renders the non-selectable, compact repo/worktree/code summary
// shown above the file list.
func (m Model) sidebarHeader(width int) []string {
	info := m.info
	var out []string
	add := func(s string) { out = append(out, truncate(s, width)) }

	add(titleStyle.Render("REPOSITORY"))
	add("⎇ " + curStyle.Render(orDash(info.Branch)) + dimStyle.Render(" @"+info.Head))
	add(dimStyle.Render(shortPath(info.Root)))

	current := ""
	for _, w := range info.Worktrees {
		if w.IsCurrent {
			current = w.Branch
			break
		}
	}
	add(dimStyle.Render(fmt.Sprintf("worktrees: %d", len(info.Worktrees))) +
		curStyle.Render("  ▸ "+current))

	if len(info.Langs) > 0 {
		parts := make([]string, 0, 3)
		for i, lg := range info.Langs {
			if i >= 3 {
				break
			}
			parts = append(parts, fmt.Sprintf("%s %d", lg.Ext, lg.Lines))
		}
		add(dimStyle.Render("code: " + strings.Join(parts, " · ")))
	}
	add("")
	add(headStyle.Render(fmt.Sprintf("FILES (%d)", len(m.files))))
	return out
}

// renderFileRow renders one file entry. The selected row is drawn as a full
// highlight bar; others keep their status-code colour.
func (m Model) renderFileRow(r fileRow, width int, selected bool) string {
	if selected {
		return selBarStyle.Render(padRight(truncate("▸ "+r.code+" "+r.path, width), width))
	}
	return truncate("  "+statusStyle(r.code).Render(r.code)+" "+r.path, width)
}

// sidebarLines returns the full (unwindowed) sidebar content. It exists for
// tests and is the conceptual union of the header and the whole file list.
func (m Model) sidebarLines(width int) []string {
	if m.info == nil {
		return []string{dimStyle.Render("loading repository info…")}
	}
	if m.info.Err != nil {
		return []string{errStyle.Render("not a git repository"), dimStyle.Render(m.opts.Dir)}
	}
	lines := m.sidebarHeader(width)
	for i, r := range m.files {
		lines = append(lines, m.renderFileRow(r, width, i == m.cursor))
	}
	return lines
}

// FormatPlain renders a one-shot, non-interactive snapshot of info for non-TTY
// output (pipes, --no-tui).
func FormatPlain(info *gitinfo.Info) string {
	if info == nil {
		return "no repository info"
	}
	if info.Err != nil {
		return "not a git repository: " + info.Err.Error()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Repository: %s\n", info.Root)
	fmt.Fprintf(&b, "Branch:     %s @%s\n", orDash(info.Branch), info.Head)

	fmt.Fprintf(&b, "\nWorktrees (%d):\n", len(info.Worktrees))
	for _, w := range info.Worktrees {
		cur := " "
		if w.IsCurrent {
			cur = "*"
		}
		fmt.Fprintf(&b, "  %s %-20s %s\n", cur, w.Branch, w.Head)
	}

	fmt.Fprintf(&b, "\nStatus (%d):\n", len(info.Status))
	if len(info.Status) == 0 {
		b.WriteString("  clean\n")
	}
	for _, s := range info.Status {
		fmt.Fprintf(&b, "  %s %s\n", s.Code, s.Path)
	}

	fmt.Fprintf(&b, "\nRecent commits:\n")
	for _, c := range info.Commits {
		fmt.Fprintf(&b, "  %s %s (%s)\n", c.Hash, c.Subject, c.When)
	}

	fmt.Fprintf(&b, "\nCode:\n")
	for _, lg := range info.Langs {
		fmt.Fprintf(&b, "  %-8s %4d files  %6d lines\n", lg.Ext, lg.Files, lg.Lines)
	}
	return b.String()
}

func statusStyle(code string) lipgloss.Style {
	switch {
	case strings.Contains(code, "?"):
		return dimStyle
	case strings.ContainsAny(code, "D"):
		return delStyle
	default:
		return addStyle
	}
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func shortPath(p string) string {
	const maxLen = 40
	r := []rune(p)
	if len(r) <= maxLen {
		return p
	}
	return "…" + string(r[len(r)-maxLen+1:])
}

// truncate clips a (possibly styled) string to w display columns using lipgloss
// width accounting; it leaves shorter strings untouched.
func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	// Re-cut on rune boundaries until it fits; styled escape codes are preserved
	// because lipgloss.Width ignores them.
	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes)) > w {
		runes = runes[:len(runes)-1]
	}
	return string(runes)
}

// padRight pads s with spaces to exactly w display columns so a background
// highlight spans the full row width. It assumes s already fits in w.
func padRight(s string, w int) string {
	if gap := w - lipgloss.Width(s); gap > 0 {
		return s + strings.Repeat(" ", gap)
	}
	return s
}
