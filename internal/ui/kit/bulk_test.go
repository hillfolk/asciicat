package kit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func markRows(n int) []Row {
	rows := make([]Row, n)
	for i := range rows {
		rows[i] = Row{ID: fmt.Sprint(i + 1), Text: fmt.Sprintf("item %d", i+1)}
	}
	return rows
}

func ids(rs []Row) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return out
}

func TestListMarks(t *testing.T) {
	l := List{Markable: true}
	l.SetRows([]Row{{ID: "1", Text: "alpha"}, {ID: "2", Text: "beta"}, {ID: "3", Text: "alpine"}})
	typeKeys(&l, "space")
	assert.Equal(t, []string{"1"}, ids(l.Marked()))
	typeKeys(&l, "space")
	assert.Empty(t, l.Marked())

	l.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	assert.Equal(t, []string{"1", "2", "3"}, ids(l.Marked()))
	typeKeys(&l, "u")
	assert.Empty(t, l.Marked())

	typeKeys(&l, "/", "a", "l", "enter") // alpha, alpine
	l.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	assert.Equal(t, []string{"1", "3"}, ids(l.Marked()))
	assert.Contains(t, l.View("t", 40, 6, true, "-"), "◉")
	assert.Contains(t, l.View("t", 40, 6, true, "-"), "선택 2")

	l.SetRows([]Row{{ID: "1", Text: "alpha"}, {ID: "2", Text: "beta"}})
	assert.Equal(t, []string{"1"}, ids(l.Marked()))
	l.Unmark("1")
	assert.Empty(t, l.Marked())
	l.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	l.ClearMarks()
	assert.Empty(t, l.Marked())
}

func TestListMarksOptIn(t *testing.T) {
	var l List
	l.SetRows(markRows(2))
	assert.False(t, l.Update(key("space")))
	assert.False(t, l.Update(key("u")))
	assert.False(t, l.Update(tea.KeyMsg{Type: tea.KeyCtrlA}))
	assert.Empty(t, l.Marked())
}

func TestListSpaceWhileFiltering(t *testing.T) {
	l := List{Markable: true}
	l.SetRows([]Row{{ID: "1", Text: "a b"}, {ID: "2", Text: "ab"}})
	typeKeys(&l, "/", "a", "space", "b", "u")
	assert.True(t, l.Filtering())
	assert.Empty(t, l.Marked())
	assert.Contains(t, l.View("t", 40, 5, true, "-"), "/a bu")
}

func TestListViewExactSizeWithMarks(t *testing.T) {
	l := List{Markable: true}
	var rows []Row
	for i := 0; i < 20; i++ {
		rows = append(rows, Row{ID: fmt.Sprint(i), Text: "한글 제목 번호 " + fmt.Sprint(i), Mark: "✓"})
	}
	l.SetRows(rows)
	typeKeys(&l, "space", "j", "j", "space")
	for w := 0; w <= 14; w++ {
		for h := 0; h <= 6; h++ {
			out := l.View("제목", w, h, true, "비어 있음")
			if w == 0 || h == 0 {
				assert.Equal(t, "", out)
				continue
			}
			ls := strings.Split(out, "\n")
			require.Len(t, ls, h, "w=%d h=%d", w, h)
			for _, ln := range ls {
				assert.LessOrEqual(t, lipgloss.Width(ln), w, "w=%d h=%d %q", w, h, ln)
			}
		}
	}
}

func TestListUnmarkedViewUnchanged(t *testing.T) {
	a, b := List{Markable: true}, List{}
	a.SetRows(markRows(3))
	b.SetRows(markRows(3))
	assert.Equal(t, b.View("t", 30, 5, true, "-"), a.View("t", 30, 5, true, "-"))
}

func TestBulkPrompt(t *testing.T) {
	mk := func(n int) []BulkItem {
		var out []BulkItem
		for i := 1; i <= n; i++ {
			out = append(out, BulkItem{ID: fmt.Sprint(i), Label: fmt.Sprintf("#%d", i)})
		}
		return out
	}
	assert.Equal(t, "이슈 닫기 3건: #1, #2, #3", BulkPrompt("이슈 닫기", mk(3), 0, 0))
	assert.Equal(t, "이슈 닫기 12건: #1, #2, #3, #4, #5, #6, #7, #8, #9, #10 외 2건", BulkPrompt("이슈 닫기", mk(12), 0, 0))
	assert.Equal(t, "이슈 닫기 3건: #1, #2, #3 (해당 없음 2건 제외)", BulkPrompt("이슈 닫기", mk(3), 2, 0))
	assert.Equal(t, "이슈 닫기 1건: #1 (필터로 가려진 2건 제외)", BulkPrompt("이슈 닫기", mk(1), 0, 2))
	assert.Equal(t, "이슈 닫기 1건: #1 (해당 없음 1건 제외) (필터로 가려진 2건 제외)", BulkPrompt("이슈 닫기", mk(1), 1, 2))
}

func TestRunBulkContinuesAfterFailure(t *testing.T) {
	items := []BulkItem{{ID: "1", Label: "#1"}, {ID: "2", Label: "#2"}, {ID: "3", Label: "#3"}}
	var calls []string
	cmd := RunBulk(context.Background(), "tag", items, func(_ context.Context, id string) error {
		calls = append(calls, id)
		if id == "2" {
			return errors.New("boom")
		}
		return nil
	})
	m, ok := cmd().(BulkDoneMsg)
	require.True(t, ok)
	assert.Equal(t, "tag", m.Tag)
	assert.Equal(t, []string{"1", "3"}, m.Result.Done)
	assert.Equal(t, []string{"2"}, m.Result.Failed)
	assert.Equal(t, []string{"1", "2", "3"}, calls)
	assert.EqualError(t, m.Result.Errs["2"], "boom")
	assert.Zero(t, m.Result.Skipped)
}

func TestRunBulkCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	items := []BulkItem{{ID: "1"}, {ID: "2"}, {ID: "3"}}
	var calls []string
	m := RunBulk(ctx, "t", items, func(c context.Context, id string) error {
		calls = append(calls, id)
		cancel()
		return nil
	})().(BulkDoneMsg)
	assert.Equal(t, []string{"1"}, calls)
	assert.Equal(t, []string{"1"}, m.Result.Done)
	assert.Equal(t, 2, m.Result.Skipped)
}

func TestRunBulkPerItemTimeout(t *testing.T) {
	var deadlines int
	RunBulk(context.Background(), "t", []BulkItem{{ID: "1"}, {ID: "2"}}, func(c context.Context, _ string) error {
		if _, ok := c.Deadline(); ok {
			deadlines++
		}
		return nil
	})()
	assert.Equal(t, 2, deadlines)
}

func TestBulkStatus(t *testing.T) {
	r := BulkResult{
		Done:   []string{"1", "3"},
		Failed: []string{"2"},
		Errs:   map[string]error{"2": errors.New("first line\nsecond line")},
		Labels: map[string]string{"2": "#42"},
	}
	s := BulkStatus(r)
	assert.Equal(t, "3건 중 성공 2, 실패 1", s.Text)
	require.Error(t, s.Err)
	assert.Equal(t, "#42: first line", s.Err.Error())

	r.Failed = []string{"2", "9"}
	r.Errs["9"] = errors.New("nope")
	r.Labels["9"] = "#43"
	assert.Equal(t, "#42: first line\n#43: nope", BulkStatus(r).Err.Error())

	ok := BulkStatus(BulkResult{Done: []string{"1", "2"}})
	assert.Nil(t, ok.Err)
	assert.Equal(t, "2건 중 성공 2, 실패 0", ok.Text)

	sk := BulkStatus(BulkResult{Done: []string{"1"}, Skipped: 2})
	assert.Equal(t, "3건 중 성공 1, 실패 0, 건너뜀 2", sk.Text)
}

func TestListMarkedVisibleAndHidden(t *testing.T) {
	l := List{Markable: true}
	l.SetRows([]Row{{ID: "1", Text: "alpha"}, {ID: "2", Text: "beta"}, {ID: "3", Text: "gamma"}})
	l.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	assert.Contains(t, l.View("t", 40, 6, true, "-"), "선택 3")
	assert.Equal(t, 0, l.HiddenMarked())
	typeKeys(&l, "/", "b", "e", "enter")
	assert.Equal(t, []string{"2"}, ids(l.MarkedVisible()))
	assert.Equal(t, 2, l.HiddenMarked())
	assert.Len(t, l.Marked(), 3)
	assert.Contains(t, l.View("t", 40, 6, true, "-"), "선택 1/3")
	typeKeys(&l, "/", "z")
	assert.Empty(t, l.MarkedVisible())
	assert.Equal(t, 3, l.HiddenMarked())
}
