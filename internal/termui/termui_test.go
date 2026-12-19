package termui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/gitinfo"
)

func TestSplitWidths(t *testing.T) {
	// Wide screen: sidebar clamped to max.
	assert.Equal(t, sidebarMax, splitWidths(200))
	// Mid screen: ~34%.
	assert.Equal(t, 100*sidebarFraction/100, splitWidths(100))
	// Narrow screen: terminal keeps its minimum.
	sw := splitWidths(40)
	assert.LessOrEqual(t, sw, 40-(termColsMin+borderThickness))
	// Zero width.
	assert.Equal(t, 0, splitWidths(0))
}

func TestComputeLayout(t *testing.T) {
	l := computeLayout(120, 40, false)
	// Panes tile the full width.
	assert.Equal(t, 120, l.sidebarW+l.termW)
	// Inner dims exclude border + footer.
	assert.Equal(t, l.sidebarW-borderThickness, l.sidebarInner)
	assert.Equal(t, l.termW-borderThickness, l.termCols)
	assert.Equal(t, 40-footerRows-borderThickness, l.innerH)
}

func TestComputeLayout_SidebarHidden(t *testing.T) {
	l := computeLayout(120, 40, true)
	assert.Equal(t, 0, l.sidebarW, "no sidebar width when hidden")
	assert.Equal(t, 120, l.termW, "terminal takes the full width")
	assert.Equal(t, 120-borderThickness, l.termCols)
}

func TestComputeLayout_Tiny(t *testing.T) {
	l := computeLayout(10, 1, false)
	assert.GreaterOrEqual(t, l.innerH, 1)
	assert.GreaterOrEqual(t, l.termCols, 1)
	assert.GreaterOrEqual(t, l.sidebarInner, 1)
}

func TestTruncate(t *testing.T) {
	assert.Equal(t, "abc", truncate("abc", 5))
	assert.Equal(t, "ab", truncate("abcdef", 2))
	assert.Equal(t, "", truncate("abc", 0))
}

func TestSidebarLines_Loading(t *testing.T) {
	m := New(Options{Dir: "/x", Command: []string{"true"}})
	lines := m.sidebarLines(40)
	require.NotEmpty(t, lines)
	assert.Contains(t, strings.Join(lines, "\n"), "loading")
}

func TestSidebarLines_NotARepo(t *testing.T) {
	m := New(Options{Dir: "/x", Command: []string{"true"}})
	m.info = &gitinfo.Info{Err: assertErr{}}
	lines := m.sidebarLines(40)
	assert.Contains(t, strings.Join(lines, "\n"), "not a git repository")
}

func TestSidebarLines_Populated(t *testing.T) {
	m := New(Options{Dir: "/x", Command: []string{"true"}})
	m.info = &gitinfo.Info{
		Root:   "/repo",
		Branch: "develop",
		Head:   "abc1234",
		Worktrees: []gitinfo.Worktree{
			{Path: "/repo", Branch: "develop", Head: "abc1234", IsCurrent: true},
		},
		Status:  []gitinfo.FileStatus{{Code: " M", Path: "cmd/run.go"}},
		Tracked: []string{"cmd/run.go", "internal/x.go"},
		Langs:   []gitinfo.LangStat{{Ext: "go", Files: 12, Lines: 800}},
	}
	m.files = buildFileList(m.info)
	joined := strings.Join(m.sidebarLines(60), "\n")
	assert.Contains(t, joined, "develop")       // header branch
	assert.Contains(t, joined, "FILES (2)")     // dedup: run.go counted once
	assert.Contains(t, joined, "cmd/run.go")    // changed file
	assert.Contains(t, joined, "internal/x.go") // tracked file
	assert.Contains(t, joined, "go 800")        // compact code summary
}

func TestBuildFileList_DedupAndOrder(t *testing.T) {
	info := &gitinfo.Info{
		Status:  []gitinfo.FileStatus{{Code: " M", Path: "b.go"}, {Code: "??", Path: "z.go"}},
		Tracked: []string{"a.go", "b.go", "c.go"}, // b.go also changed -> not duplicated
	}
	rows := buildFileList(info)
	// changed files first, in status order, then tracked extras.
	require.Equal(t, []string{"b.go", "z.go", "a.go", "c.go"}, pathsOf(rows))
	assert.Equal(t, " M", rows[0].code, "changed file keeps its status code")
	assert.Equal(t, "  ", rows[2].code, "tracked-only file has blank code")
}

func pathsOf(rows []fileRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.path
	}
	return out
}

func TestFocusToggle(t *testing.T) {
	m := New(Options{Dir: "/x", Command: []string{"true"}})
	require.Equal(t, focusTerminal, m.focus)
	require.True(t, m.term.Focused())

	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	m = model.(Model)
	assert.Equal(t, focusSidebar, m.focus)
	assert.False(t, m.term.Focused(), "terminal should blur when sidebar focused")

	model, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	m = model.(Model)
	assert.Equal(t, focusTerminal, m.focus)
	assert.True(t, m.term.Focused())
}

func sidebarModelWithFiles(t *testing.T, n int) Model {
	t.Helper()
	m := New(Options{Dir: "/x", Command: []string{"true"}})
	m.width, m.height = 80, 12
	tracked := make([]string, n)
	for i := range tracked {
		tracked[i] = fmt.Sprintf("dir/file%02d.go", i)
	}
	m.info = &gitinfo.Info{Root: "/repo", Branch: "develop", Head: "abc", Tracked: tracked}
	m.files = buildFileList(m.info)
	// Focus the sidebar so navigation keys apply.
	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	return model.(Model)
}

func TestToggleSidebarHidden(t *testing.T) {
	m := sidebarModelWithFiles(t, 3) // starts focused on the sidebar
	require.Equal(t, focusSidebar, m.focus)
	require.False(t, m.sidebarHidden)

	// ctrl+b hides the sidebar; focus must leave it so the child keeps input.
	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	m = model.(Model)
	assert.True(t, m.sidebarHidden)
	assert.Equal(t, focusTerminal, m.focus)
	assert.True(t, m.term.Focused())

	// The rendered view no longer contains sidebar content.
	m.width, m.height = 100, 20
	assert.NotContains(t, m.View(), "FILES (")

	// ctrl+b again shows it; ctrl+o is a no-op while hidden.
	model, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	m = model.(Model)
	assert.False(t, m.sidebarHidden)
	assert.Contains(t, m.View(), "FILES (")
}

func TestCtrlOIgnoredWhenSidebarHidden(t *testing.T) {
	m := New(Options{Dir: "/x", Command: []string{"true"}})
	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlB}) // hide
	m = model.(Model)
	require.True(t, m.sidebarHidden)
	require.Equal(t, focusTerminal, m.focus)

	model, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlO}) // should do nothing
	m = model.(Model)
	assert.Equal(t, focusTerminal, m.focus, "ctrl+o must not focus a hidden sidebar")
}

func TestFileCursorNavigation(t *testing.T) {
	m := sidebarModelWithFiles(t, 5)

	press := func(s string) {
		model, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
		m = model.(Model)
	}

	assert.Equal(t, 0, m.cursor)
	press("j")
	assert.Equal(t, 1, m.cursor)
	press("k")
	assert.Equal(t, 0, m.cursor)
	press("k") // clamps at top
	assert.Equal(t, 0, m.cursor)

	// G jumps to the last file; j there clamps.
	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("G")})
	m = model.(Model)
	assert.Equal(t, 4, m.cursor)
	press("j")
	assert.Equal(t, 4, m.cursor, "down-cursor clamps at the last file")
}

func TestOpenFileOpensViewer(t *testing.T) {
	m := sidebarModelWithFiles(t, 3)
	require.Nil(t, m.viewer)

	model, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = model.(Model)
	require.NotNil(t, m.viewer, "enter should open a viewer")
	assert.Equal(t, "dir/file00.go", m.viewer.path)
	assert.True(t, m.viewer.loading)
	require.NotNil(t, cmd, "enter should return a load command")

	// While the viewer is open, esc closes it (back to the terminal).
	model, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = model.(Model)
	assert.Nil(t, m.viewer, "esc should close the viewer")
}

func TestViewerCapturesKeysAndScrolls(t *testing.T) {
	m := sidebarModelWithFiles(t, 3)
	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = model.(Model)
	// Simulate a loaded file with many lines.
	m.viewer.loading = false
	m.viewer.lines = make([]string, 200)
	for i := range m.viewer.lines {
		m.viewer.lines[i] = fmt.Sprintf("line %d", i)
	}

	model, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = model.(Model)
	assert.Equal(t, 1, m.viewer.scroll, "j scrolls the viewer, not the file cursor")
	assert.Equal(t, 0, m.cursor, "the file cursor must not move while viewing")
}

func TestFileLoadedMsgPopulatesViewer(t *testing.T) {
	m := sidebarModelWithFiles(t, 2)
	model, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = model.(Model)
	path := m.viewer.path

	model, _ = m.Update(fileLoadedMsg{path: path, lines: []string{"hello", "world"}})
	m = model.(Model)
	assert.False(t, m.viewer.loading)
	assert.Equal(t, []string{"hello", "world"}, m.viewer.lines)

	// A stale load for a different path is ignored.
	model, _ = m.Update(fileLoadedMsg{path: "other.go", lines: []string{"x"}})
	m = model.(Model)
	assert.Equal(t, []string{"hello", "world"}, m.viewer.lines)
}

func TestFormatPlain(t *testing.T) {
	assert.Contains(t, FormatPlain(nil), "no repository")

	out := FormatPlain(&gitinfo.Info{
		Root:      "/repo",
		Branch:    "main",
		Head:      "abc",
		Worktrees: []gitinfo.Worktree{{Branch: "main", Head: "abc", IsCurrent: true}},
		Status:    nil,
		Commits:   []gitinfo.Commit{{Hash: "abc", Subject: "init", When: "now"}},
		Langs:     []gitinfo.LangStat{{Ext: "go", Files: 3, Lines: 50}},
	})
	assert.Contains(t, out, "Repository: /repo")
	assert.Contains(t, out, "main")
	assert.Contains(t, out, "clean")
	assert.Contains(t, out, "init")
}

// assertErr is a trivial error used to populate Info.Err in tests.
type assertErr struct{}

func (assertErr) Error() string { return "boom" }
