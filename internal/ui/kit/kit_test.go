package kit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func key(s string) tea.KeyMsg {
	switch s {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "space":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func typeKeys(l *List, keys ...string) {
	for _, k := range keys {
		l.Update(key(k))
	}
}

func TestComputeSplit(t *testing.T) {
	assert.Equal(t, Split{48, 72, 30, true}, ComputeSplit(120, 30))
	assert.Equal(t, Split{40, 60, 30, true}, ComputeSplit(100, 30))
	assert.Equal(t, Split{99, 99, 30, false}, ComputeSplit(99, 30))
	assert.Equal(t, 50, ComputeSplit(200, 30).ListW)
	assert.Equal(t, Split{20, 20, 5, false}, ComputeSplit(20, 5))
	assert.Equal(t, Split{}, ComputeSplit(0, 0))
	assert.Equal(t, Split{}, ComputeSplit(-3, -1))
}

func TestTruncateWide(t *testing.T) {
	got := Truncate("한글제목🐱abc", 6)
	assert.LessOrEqual(t, lipgloss.Width(got), 6)
	assert.True(t, strings.HasSuffix(got, "…"))
	assert.Equal(t, "", Truncate("abc", 0))
	assert.Equal(t, "abc", Truncate("abc", 10))
}

func TestPadRight(t *testing.T) {
	assert.Equal(t, 6, lipgloss.Width(PadRight("한글", 6)))
	assert.Equal(t, "한글", PadRight("한글", 2))
}

func TestListEmpty(t *testing.T) {
	var l List
	assert.Contains(t, l.View("이슈", 30, 10, true, "이슈 없음"), "이슈 없음")
	_, ok := l.Selected()
	assert.False(t, ok)
	assert.NotPanics(t, func() { typeKeys(&l, "j", "k", "G") })
}

func TestListKeepsSelectionByID(t *testing.T) {
	rows := func(ids ...string) []Row {
		var r []Row
		for _, id := range ids {
			r = append(r, Row{ID: id, Text: id})
		}
		return r
	}
	var l List
	l.SetRows(rows("a", "b", "c"))
	typeKeys(&l, "j")
	l.SetRows(rows("b", "c", "d"))
	sel, _ := l.Selected()
	assert.Equal(t, "b", sel.ID)
	l.SetRows(rows("c", "d"))
	sel, _ = l.Selected()
	assert.Equal(t, "c", sel.ID)
	assert.Equal(t, 0, l.cursor)
}

func TestListFilter(t *testing.T) {
	var l List
	l.SetRows([]Row{{ID: "1", Text: "Fix crash"}, {ID: "2", Text: "add docs"}, {ID: "3", Text: "prefix"}})
	typeKeys(&l, "/", "f", "i", "x")
	assert.True(t, l.Filtering())
	assert.Len(t, l.visible, 2)
	l.Update(key("esc"))
	assert.False(t, l.Filtering())
	assert.Len(t, l.visible, 3)
}

func TestListFilterKeepsSelection(t *testing.T) {
	var l List
	l.SetRows([]Row{{ID: "1", Text: "bug one"}, {ID: "2", Text: "docs"}, {ID: "3", Text: "bug three"}, {ID: "4", Text: "bug four"}})
	typeKeys(&l, "j", "j", "j") // "4"
	typeKeys(&l, "/", "b", "u", "g", "enter")
	sel, _ := l.Selected()
	assert.Equal(t, "4", sel.ID, "narrowing keeps the selected row when it stays visible")
	assert.True(t, l.FilterApplied())
	typeKeys(&l, "k") // "3"
	l.ClearFilter()
	assert.False(t, l.FilterApplied())
	sel, _ = l.Selected()
	assert.Equal(t, "3", sel.ID, "clearing keeps the selected row")
	assert.Equal(t, 2, l.cursor)

	typeKeys(&l, "/", "d", "o", "c", "s")
	sel, _ = l.Selected()
	assert.Equal(t, "2", sel.ID, "a hidden selection falls back to the first visible row")
}

func TestListViewExactSize(t *testing.T) {
	var l List
	var rows []Row
	for i := 0; i < 50; i++ {
		rows = append(rows, Row{ID: fmt.Sprint(i), Text: "한글 제목 번호 " + fmt.Sprint(i), Mark: "✓"})
	}
	for _, withRows := range []bool{false, true} {
		if withRows {
			l.SetRows(rows)
			typeKeys(&l, "G")
		}
		for w := 0; w <= 12; w++ {
			for h := 0; h <= 6; h++ {
				out := l.View("x", w, h, true, "비어 있음")
				if w == 0 || h == 0 {
					assert.Equal(t, "", out)
					continue
				}
				ls := strings.Split(out, "\n")
				require.Len(t, ls, h, "w=%d h=%d", w, h)
				for _, ln := range ls {
					assert.LessOrEqual(t, lipgloss.Width(ln), w)
				}
			}
		}
	}
}

func TestListScrollKeepsCursorVisible(t *testing.T) {
	var l List
	for i := 0; i < 20; i++ {
		l.SetRows(append(l.rows, Row{ID: fmt.Sprint(i), Text: fmt.Sprint("row", i)}))
	}
	typeKeys(&l, "G")
	assert.Contains(t, l.View("t", 20, 5, true, ""), "row19")
}

func TestPagerTruncates(t *testing.T) {
	var p Pager
	p.SetText(strings.Repeat("line\n", 25000))
	assert.Contains(t, p.View(40, 10), "잘림")
	assert.Equal(t, MaxPagerLines, len(p.lines))
}

func TestPagerStripsEscapesAndScrolls(t *testing.T) {
	var p Pager
	p.SetText("a\x1b[31mred\x1b[0m\nb\nc\nd")
	assert.NotContains(t, p.View(20, 4), "\x1b")
	assert.True(t, p.Update(key("G")))
	assert.Contains(t, p.View(20, 2), "d")
	assert.False(t, p.Update(key("z")))
}

func TestPagerViewExactSize(t *testing.T) {
	var p Pager
	p.SetStyledLines([]string{StyleErr.Render("한글한글한글한글"), "short", "", "x"})
	for _, big := range []bool{false, true} {
		if big {
			p.SetText(strings.Repeat("한글 line\n", MaxPagerLines+5))
		}
		for w := 0; w <= 10; w++ {
			for h := 0; h <= 6; h++ {
				out := p.View(w, h)
				if w == 0 || h == 0 {
					assert.Equal(t, "", out)
					continue
				}
				ls := strings.Split(out, "\n")
				require.Len(t, ls, h, "w=%d h=%d", w, h)
				for _, ln := range ls {
					assert.LessOrEqual(t, lipgloss.Width(ln), w)
				}
			}
		}
	}
}

func TestConfirmEnterDefaultsToCancel(t *testing.T) {
	c := NewConfirm(ConfirmRequest{Prompt: "p", Run: func(int, bool) tea.Cmd { return func() tea.Msg { return nil } }})
	_, done, cmd := c.Update(key("enter"))
	assert.True(t, done)
	assert.Nil(t, cmd)
}

func TestConfirmYRuns(t *testing.T) {
	var gotChoice int
	var gotToggle bool
	c := NewConfirm(ConfirmRequest{Prompt: "p", Choices: []string{"a", "b"}, Toggle: "t",
		Run: func(ch int, tg bool) tea.Cmd {
			gotChoice, gotToggle = ch, tg
			return func() tea.Msg { return nil }
		}})
	c, _, _ = c.Update(key("j"))
	c, _, _ = c.Update(key("space"))
	_, done, cmd := c.Update(key("y"))
	assert.True(t, done)
	assert.NotNil(t, cmd)
	assert.Equal(t, 1, gotChoice)
	assert.True(t, gotToggle)
}

func TestConfirmTabThenEnterRuns(t *testing.T) {
	c := NewConfirm(ConfirmRequest{Prompt: "p", Run: func(int, bool) tea.Cmd { return func() tea.Msg { return nil } }})
	c, done, _ := c.Update(key("tab"))
	assert.False(t, done)
	_, done, cmd := c.Update(key("enter"))
	assert.True(t, done)
	assert.NotNil(t, cmd)
}

func TestConfirmEscCancels(t *testing.T) {
	c := NewConfirm(ConfirmRequest{Prompt: "p", Run: func(int, bool) tea.Cmd { return func() tea.Msg { return nil } }})
	_, done, cmd := c.Update(key("esc"))
	assert.True(t, done)
	assert.Nil(t, cmd)
	assert.Contains(t, c.View(40, 10), "p")
}

func TestPickMood(t *testing.T) {
	assert.Equal(t, MoodUpset, PickMood(MoodInput{Err: true, Loading: true}))
	assert.Equal(t, MoodLoading, PickMood(MoodInput{Loading: true, CIFailed: true}))
	assert.Equal(t, MoodHappy, PickMood(MoodInput{JustSucceeded: true, CIFailed: true}))
	assert.Equal(t, MoodUpset, PickMood(MoodInput{CIFailed: true}))
	assert.Equal(t, MoodIdle, PickMood(MoodInput{}))
}

func TestCatWidthAndEyes(t *testing.T) {
	for m, eyes := range map[Mood]string{MoodIdle: "o.o", MoodLoading: "-.-", MoodHappy: "^.^", MoodUpset: ">.<"} {
		cat := Cat(m)
		for _, ln := range cat {
			assert.Equal(t, 7, lipgloss.Width(ln))
		}
		assert.Contains(t, cat[1], eyes)
	}
}

func TestColorDiff(t *testing.T) {
	in := "+a\n-b\n c"
	got := ColorDiff(in)
	require.Len(t, got, 3)
	assert.Equal(t, in, ansi.Strip(strings.Join(got, "\n")))
}

func TestFinishEdit(t *testing.T) {
	dir := t.TempDir()
	write := func(s string) string {
		p := filepath.Join(dir, "f.md")
		require.NoError(t, os.WriteFile(p, []byte(s), 0o600))
		return p
	}
	p := write("hello")
	assert.Equal(t, EditorDoneMsg{Tag: "t", Path: p}, finishEdit("t", p, nil))
	assert.FileExists(t, p)

	p = write(" \n\t\n")
	assert.Equal(t, EditorDoneMsg{Tag: "t"}, finishEdit("t", p, nil))
	assert.NoFileExists(t, p)

	p = write("hello")
	msg := finishEdit("t", p, assert.AnError)
	assert.Equal(t, assert.AnError, msg.Err)
	assert.Empty(t, msg.Path)
	assert.NoFileExists(t, p)
}

func TestEditorCommand(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	assert.Equal(t, []string{"vi", "/x"}, editorCommand("/x").Args)
	t.Setenv("EDITOR", "nano -w")
	assert.Equal(t, []string{"nano", "-w", "/x"}, editorCommand("/x").Args)
	t.Setenv("VISUAL", "code --wait")
	assert.Equal(t, []string{"code", "--wait", "/x"}, editorCommand("/x").Args)
}

func TestPagerStyledLinesExpandTabs(t *testing.T) {
	var p Pager
	p.SetStyledLines(ColorDiff("diff --git a b\n+\tfoo := bar\n-\t\tbaz\n \tctx"))
	for _, ln := range p.lines {
		assert.NotContains(t, ln, "\t")
	}
	for _, w := range []int{4, 6, 12} {
		out := p.View(w, 4)
		assert.NotContains(t, out, "\t", "w=%d", w)
		for _, ln := range strings.Split(out, "\n") {
			assert.LessOrEqual(t, lipgloss.Width(ln), w, "w=%d", w)
		}
	}
}

func TestListDimRowFiltersOnPlainText(t *testing.T) {
	var l List
	l.SetRows([]Row{{ID: "a", Text: "origin/xyz", Dim: true}, {ID: "b", Text: "main"}})
	l.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	l.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("m")})
	r, ok := l.Selected()
	require.True(t, ok)
	assert.Equal(t, "b", r.ID, "ANSI bytes of the dim style must not match")
	l.Update(tea.KeyMsg{Type: tea.KeyEsc})
	out := l.View("t", 20, 4, false, "empty")
	assert.Contains(t, out, "origin/xyz")
}
