package actions

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/ui/kit"
)

var spaceKey = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}

func (e *env) mark(t *testing.T) {
	t.Helper()
	_, cmd := e.t.Update(spaceKey)
	drain(t, e.t, cmd)
}

// markRows marks the runs at the given list positions (9, 10, 11 = 0..2).
func (e *env) markRows(t *testing.T, idx ...int) {
	t.Helper()
	pos := 0
	for _, i := range idx {
		for ; pos < i; pos++ {
			e.press(t, "j")
		}
		e.mark(t)
	}
}

func (e *env) callsOf(sub string) []string {
	var out []string
	for _, c := range e.f.Calls() {
		if s := strings.Join(c, " "); strings.Contains(s, sub) {
			out = append(out, s)
		}
	}
	return out
}

func confirmOf(t *testing.T, e *env, k string) kit.ConfirmRequest {
	t.Helper()
	_, cmd := e.t.Update(key(k))
	msgs := flatten(cmd)
	require.Len(t, msgs, 1)
	req, ok := msgs[0].(kit.ConfirmRequest)
	require.True(t, ok, "%#v", msgs[0])
	return req
}

func statusOf(t *testing.T, e *env, k string) kit.StatusMsg {
	t.Helper()
	_, cmd := e.t.Update(key(k))
	msgs := flatten(cmd)
	require.Len(t, msgs, 1)
	st, ok := msgs[0].(kit.StatusMsg)
	require.True(t, ok, "%#v", msgs[0])
	return st
}

func TestBulkRerunAndCancel(t *testing.T) {
	e := newEnv(t)
	drain(t, e.t, e.t.Activate())
	e.markRows(t, 0, 1) // failed #5 and successful #6
	assert.Contains(t, e.t.View(100, 10), "선택 2")

	req := confirmOf(t, e, "R")
	assert.Empty(t, e.callsOf("run rerun"))
	assert.Contains(t, req.Prompt, "#5")
	assert.Contains(t, req.Prompt, "#6")
	assert.Equal(t, []string{"실패한 잡만", "전체"}, req.Choices)

	lists := e.count("run list")
	drain(t, e.t, req.Run(0, false))
	calls := e.callsOf("run rerun")
	require.Len(t, calls, 2)
	assert.Equal(t, "gh run rerun 9 --failed", calls[0])
	assert.Equal(t, "gh run rerun 10", calls[1], "a successful run is rerun in full")
	assert.Greater(t, e.count("run list"), lists)
	assert.NotContains(t, e.t.View(100, 10), "선택 ")

	e.press(t, "g")
	e.markRows(t, 0, 1)
	drain(t, e.t, confirmOf(t, e, "R").Run(1, false))
	calls = e.callsOf("run rerun")
	assert.Equal(t, "gh run rerun 9", calls[2])
	assert.Equal(t, "gh run rerun 10", calls[3])
}

func TestBulkRerunNoChoiceWithoutFailures(t *testing.T) {
	e := newEnv(t)
	drain(t, e.t, e.t.Activate())
	e.markRows(t, 1, 2)
	req := confirmOf(t, e, "R")
	assert.Empty(t, req.Choices)
	drain(t, e.t, req.Run(0, false))
	assert.Equal(t, []string{"gh run rerun 10", "gh run rerun 11"}, e.callsOf("run rerun"))
}

func TestBulkCancelOnlyActive(t *testing.T) {
	e := newEnv(t)
	drain(t, e.t, e.t.Activate())
	e.markRows(t, 0, 1, 2)
	req := confirmOf(t, e, "x")
	assert.Empty(t, e.callsOf("run cancel"))
	assert.Contains(t, req.Prompt, "#7")
	assert.NotContains(t, req.Prompt, "#5")
	assert.Contains(t, req.Prompt, "(해당 없음 2건 제외)")
	drain(t, e.t, req.Run(0, false))
	assert.Equal(t, []string{"gh run cancel 11"}, e.callsOf("run cancel"))
}

func TestBulkCancelNothingActive(t *testing.T) {
	e := newEnv(t)
	drain(t, e.t, e.t.Activate())
	e.markRows(t, 0)
	assert.Error(t, statusOf(t, e, "x").Err)
}

func TestBulkFailureKeepsMarked(t *testing.T) {
	e := newEnv(t)
	drain(t, e.t, e.t.Activate())
	e.markRows(t, 0, 1)
	req := confirmOf(t, e, "R")
	prev := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "run rerun 10") {
			return "", assertErr("denied\nmore")
		}
		return prev(call)
	})
	msgs := drain(t, e.t, req.Run(1, false))
	var st kit.StatusMsg
	for _, m := range msgs {
		if s, ok := m.(kit.StatusMsg); ok && s.Err != nil {
			st = s
		}
	}
	require.Error(t, st.Err)
	assert.Equal(t, "#6: denied", st.Err.Error())
	assert.Contains(t, e.t.View(100, 10), "선택 1")
}

type assertErr string

func (e assertErr) Error() string { return string(e) }

func TestBulkBusyAndEscCancels(t *testing.T) {
	e := newEnv(t)
	drain(t, e.t, e.t.Activate())
	e.markRows(t, 0, 1)
	run := confirmOf(t, e, "R").Run(1, false)
	assert.True(t, e.t.Loading())
	assert.EqualError(t, statusOf(t, e, "R").Err, kit.ErrBulkRunning.Error())
	assert.EqualError(t, statusOf(t, e, "x").Err, kit.ErrBulkRunning.Error())

	e.press(t, "esc")
	msgs := drain(t, e.t, run)
	assert.Empty(t, e.callsOf("run rerun"))
	assert.False(t, e.t.Loading())
	found := false
	for _, m := range msgs {
		if s, ok := m.(kit.StatusMsg); ok && strings.Contains(s.Text, "건너뜀 2") {
			found = true
		}
	}
	assert.True(t, found)
}

func TestMarksOnlyAtRunLevel(t *testing.T) {
	e := newEnv(t)
	drain(t, e.t, e.t.Activate())
	e.press(t, "enter") // job list
	e.mark(t)
	e.press(t, "esc")
	assert.NotContains(t, e.t.View(100, 10), "선택 ")

	e.press(t, "/")
	e.mark(t)
	e.press(t, "u")
	assert.NotContains(t, e.t.View(100, 10), "선택 ")
}

func TestBulkRerunOnlyVisibleMarked(t *testing.T) {
	e := newEnv(t)
	drain(t, e.t, e.t.Activate())
	_, cmd := e.t.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	drain(t, e.t, cmd)
	e.press(t, "/")
	for _, r := range "fix" {
		e.press(t, string(r))
	}
	e.press(t, "enter")
	assert.Contains(t, e.t.View(100, 10), "선택 1/3")
	req := confirmOf(t, e, "R")
	assert.Contains(t, req.Prompt, "#5")
	assert.NotContains(t, req.Prompt, "#6")
	assert.Contains(t, req.Prompt, "(필터로 가려진 2건 제외)")
	drain(t, e.t, req.Run(1, false))
	assert.Len(t, e.callsOf("run rerun"), 1)
}

func TestBulkAllMarkedHidden(t *testing.T) {
	e := newEnv(t)
	drain(t, e.t, e.t.Activate())
	e.mark(t)
	e.press(t, "/")
	e.press(t, "z")
	e.press(t, "enter")
	assert.EqualError(t, statusOf(t, e, "R").Err, "선택한 항목이 필터에 가려져 있습니다")
}

func TestBulkRerunNothingResolvesMessage(t *testing.T) {
	e := newEnv(t)
	drain(t, e.t, e.t.Activate())
	e.mark(t)
	e.withList("[]")
	drain(t, e.t, e.t.(*tab).loadList())
	e.t.(*tab).list.SetRows([]kit.Row{{ID: "9", Text: "x"}})
	e.t.(*tab).list.Update(spaceKey)
	assert.EqualError(t, statusOf(t, e, "R").Err, "재실행할 실행이 없습니다")
}

func TestBulkRunRefusesOtherActions(t *testing.T) {
	e := newEnv(t)
	drain(t, e.t, e.t.Activate())
	e.mark(t)
	confirmOf(t, e, "R").Run(1, false)
	before := len(e.f.Calls())
	for _, k := range []string{"R", "x", "w"} {
		assert.ErrorIs(t, statusOf(t, e, k).Err, kit.ErrBulkRunning, k)
	}
	assert.Equal(t, before, len(e.f.Calls()))
}
