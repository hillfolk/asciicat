package kit

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBoxIsExactSizeWithTitleOnBorder(t *testing.T) {
	for _, sz := range [][2]int{{4, 3}, {10, 3}, {20, 6}, {40, 12}} {
		w, h := sz[0], sz[1]
		out := Box("한글 제목 title", []string{"a", "가나다라마바사아자차카타파하", "c"}, w, h, true)
		require.Len(t, out, h)
		for _, ln := range out {
			assert.Equal(t, w, lipgloss.Width(ln), "%dx%d %q", w, h, ln)
		}
		assert.True(t, strings.HasPrefix(out[0], "╭─"))
		assert.True(t, strings.HasSuffix(out[h-1], "╯"))
	}
	assert.Contains(t, Box("제목", nil, 20, 3, false)[0], "제목")
}

func TestHitSplit(t *testing.T) {
	wide := MouseMsg{W: 120, H: 20} // ListW 48
	hit := func(m MouseMsg, x, y int, focusDetail bool) (Pane, int, int, bool) {
		m.X, m.Y = x, y
		return HitSplit(m, focusDetail)
	}
	p, x, y, in := hit(wide, 5, 3, false)
	assert.Equal(t, []any{PaneList, 4, 3, true}, []any{p, x, y, in})
	p, _, _, in = hit(wide, 0, 3, false)
	assert.Equal(t, []any{PaneList, false}, []any{p, in}, "left border")
	p, x, _, in = hit(wide, 49, 2, false)
	assert.Equal(t, []any{PaneDetail, 0, true}, []any{p, x, in})
	_, _, _, in = hit(wide, 60, 19, false)
	assert.False(t, in, "bottom border")
	p, _, _, _ = hit(wide, 120, 3, false)
	assert.Equal(t, PaneNone, p)

	narrow := MouseMsg{W: 60, H: 20}
	p, _, _, _ = hit(narrow, 30, 3, false)
	assert.Equal(t, PaneList, p)
	p, _, _, _ = hit(narrow, 30, 3, true)
	assert.Equal(t, PaneDetail, p)
}

func TestLabelAt(t *testing.T) {
	labels := []string{" 본문 ", " 변경 파일 ", " 체크 "}
	assert.Equal(t, 0, LabelAt(0, labels, 1))
	assert.Equal(t, 0, LabelAt(5, labels, 1))
	assert.Equal(t, -1, LabelAt(6, labels, 1), "the gap")
	assert.Equal(t, 1, LabelAt(7, labels, 1))
	assert.Equal(t, 2, LabelAt(19, labels, 1))
	assert.Equal(t, -1, LabelAt(99, labels, 1))
}

func TestListClickRowFollowsScrollOffset(t *testing.T) {
	var l List
	rows := make([]Row, 30)
	for i := range rows {
		rows[i] = Row{ID: string(rune('A' + i)), Text: string(rune('A' + i))}
	}
	l.SetRows(rows)
	l.View("t", 20, 6, true, "") // title + 5 rows
	require.True(t, l.ClickRow(3))
	r, _ := l.Selected()
	assert.Equal(t, "C", r.ID)
	assert.False(t, l.ClickRow(0), "the title is not a row")

	for range 10 {
		l.Scroll(1)
	}
	l.View("t", 20, 6, true, "") // scrolled: cursor row 12 is the last visible line
	require.True(t, l.ClickRow(1))
	r, _ = l.Selected()
	assert.Equal(t, string(rune('A'+8)), r.ID)
	assert.False(t, l.ClickRow(40))
}
