package issues

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/ui/kit"
)

const bulkListJSON = `[
 {"number":7,"title":"Seven","state":"OPEN","author":{"login":"ann"},"labels":[],"assignees":[],"updatedAt":"2026-01-02T03:04:05Z","url":"https://x/7"},
 {"number":8,"title":"Eight","state":"OPEN","author":{"login":"bob"},"labels":[],"assignees":[],"updatedAt":"2026-01-02T03:04:05Z","url":"https://x/8"},
 {"number":9,"title":"Nine","state":"CLOSED","author":{"login":"bob"},"labels":[],"assignees":[],"updatedAt":"2026-01-02T03:04:05Z","url":"https://x/9"}
]`

var spaceKey = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}

func bulkEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	prev := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "issue list") {
			return bulkListJSON, nil
		}
		return prev(call)
	})
	e.load(t)
	return e
}

// mark toggles the mark of the row under the cursor.
func (e *env) mark(t *testing.T) {
	t.Helper()
	_, cmd := e.t.Update(spaceKey)
	drain(t, e.t, cmd)
}

func (e *env) closeCalls() []string {
	var out []string
	for _, c := range e.f.Calls() {
		if s := strings.Join(c, " "); strings.Contains(s, "issue close") {
			out = append(out, s)
		}
	}
	return out
}

func bulkConfirm(t *testing.T, e *env, k string) kit.ConfirmRequest {
	t.Helper()
	_, cmd := e.t.Update(key(k))
	msgs := flatten(cmd)
	require.Len(t, msgs, 1)
	req, ok := msgs[0].(kit.ConfirmRequest)
	require.True(t, ok, "%#v", msgs[0])
	return req
}

func TestBulkClose(t *testing.T) {
	e := bulkEnv(t)
	e.mark(t)
	e.press(t, "j")
	e.mark(t)
	assert.Contains(t, e.t.View(100, 10), "선택 2")

	req := bulkConfirm(t, e, "x")
	assert.Empty(t, e.closeCalls())
	assert.Contains(t, req.Prompt, "#7")
	assert.Contains(t, req.Prompt, "#8")
	assert.NotContains(t, req.Prompt, "해당 없음")

	lists := e.count("issue list")
	drain(t, e.t, req.Run(0, false))
	calls := e.closeCalls()
	require.Len(t, calls, 2)
	assert.Contains(t, calls[0], "issue close 7")
	assert.Contains(t, calls[1], "issue close 8")
	assert.NotContains(t, e.t.View(100, 10), "선택 ")
	assert.Equal(t, lists+1, e.count("issue list"))
	assert.False(t, e.t.Loading())
}

func TestBulkCloseKeepsFailedMarked(t *testing.T) {
	e := bulkEnv(t)
	e.mark(t)
	e.press(t, "j")
	e.mark(t)
	req := bulkConfirm(t, e, "x")
	prev := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "issue close 8") {
			return "", errors.New("boom 8\nmore")
		}
		return prev(call)
	})
	msgs := drain(t, e.t, req.Run(0, false))
	var st kit.StatusMsg
	for _, m := range msgs {
		if s, ok := m.(kit.StatusMsg); ok {
			st = s
		}
	}
	require.Error(t, st.Err)
	assert.Equal(t, "#8: boom 8", st.Err.Error())
	assert.Equal(t, "2건 중 성공 1, 실패 1", st.Text)
	v := e.t.View(100, 10)
	assert.Contains(t, v, "선택 1")
}

func TestBulkCloseExcludesClosed(t *testing.T) {
	e := bulkEnv(t)
	e.mark(t) // 7 open
	e.press(t, "j")
	e.press(t, "j")
	e.mark(t) // 9 closed
	req := bulkConfirm(t, e, "x")
	assert.Contains(t, req.Prompt, "#7")
	assert.NotContains(t, req.Prompt, "#9")
	assert.Contains(t, req.Prompt, "(해당 없음 1건 제외)")
}

func TestBulkCloseNothingEligible(t *testing.T) {
	e := bulkEnv(t)
	e.press(t, "j")
	e.press(t, "j")
	e.mark(t) // only the closed 9
	_, cmd := e.t.Update(key("x"))
	msgs := flatten(cmd)
	require.Len(t, msgs, 1)
	st, ok := msgs[0].(kit.StatusMsg)
	require.True(t, ok)
	assert.Error(t, st.Err)
}

func TestBulkBusyAndEscCancels(t *testing.T) {
	e := bulkEnv(t)
	e.mark(t)
	e.press(t, "j")
	e.mark(t)
	req := bulkConfirm(t, e, "x")
	run := req.Run(0, false)
	assert.True(t, e.t.Loading())

	_, cmd := e.t.Update(key("x"))
	msgs := flatten(cmd)
	require.Len(t, msgs, 1)
	st, ok := msgs[0].(kit.StatusMsg)
	require.True(t, ok)
	assert.EqualError(t, st.Err, "일괄 작업이 진행 중입니다")

	e.press(t, "esc")
	msgs = drain(t, e.t, run)
	assert.Empty(t, e.closeCalls())
	assert.False(t, e.t.Loading())
	var done kit.StatusMsg
	for _, m := range msgs {
		if s, ok := m.(kit.StatusMsg); ok {
			done = s
		}
	}
	assert.Contains(t, done.Text, "건너뜀 2")
	assert.Contains(t, e.t.View(100, 10), "선택 2")
}

func TestMarksIgnoredOutsideListFocus(t *testing.T) {
	e := bulkEnv(t)
	e.press(t, "enter")
	e.mark(t)
	assert.NotContains(t, e.t.View(100, 10), "선택 ")
	e.press(t, "esc")

	e.press(t, "/")
	e.mark(t)
	e.press(t, "u")
	assert.NotContains(t, e.t.View(100, 10), "선택 ")
	assert.Contains(t, e.t.View(100, 10), "/ u")
}

func TestSingleCloseWithoutMarks(t *testing.T) {
	e := bulkEnv(t)
	req := bulkConfirm(t, e, "x")
	assert.Contains(t, req.Prompt, "#7")
	assert.Contains(t, req.Prompt, "Seven")
}

func (e *env) filterTo(t *testing.T, text string) {
	t.Helper()
	e.press(t, "/")
	for _, r := range text {
		e.press(t, string(r))
	}
	e.press(t, "enter")
}

func TestBulkCloseOnlyVisibleMarked(t *testing.T) {
	e := bulkEnv(t)
	_, cmd := e.t.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	drain(t, e.t, cmd)
	e.filterTo(t, "seven")
	assert.Contains(t, e.t.View(100, 10), "선택 1/3")
	req := bulkConfirm(t, e, "x")
	assert.Contains(t, req.Prompt, "#7")
	assert.NotContains(t, req.Prompt, "#8")
	assert.Contains(t, req.Prompt, "(필터로 가려진 2건 제외)")
	drain(t, e.t, req.Run(0, false))
	assert.Len(t, e.closeCalls(), 1)
	assert.Contains(t, e.t.View(100, 10), "선택 0/2")
}

func TestBulkCloseAllMarkedHidden(t *testing.T) {
	e := bulkEnv(t)
	e.mark(t)
	e.filterTo(t, "zzz")
	_, cmd := e.t.Update(key("x"))
	msgs := flatten(cmd)
	require.Len(t, msgs, 1)
	st, ok := msgs[0].(kit.StatusMsg)
	require.True(t, ok, "%#v", msgs[0])
	assert.EqualError(t, st.Err, "선택한 항목이 필터에 가려져 있습니다")
}

func TestCloseInDetailFocusIsSingle(t *testing.T) {
	e := bulkEnv(t)
	e.mark(t)
	e.press(t, "j")
	e.press(t, "enter")
	req := bulkConfirm(t, e, "x")
	assert.Equal(t, "이슈 #8 을 닫습니다: Eight", req.Prompt)
}

func TestBulkRunRefusesOtherActions(t *testing.T) {
	e := bulkEnv(t)
	e.mark(t)
	req := bulkConfirm(t, e, "x")
	req.Run(0, false)
	before := len(e.f.Calls())
	for _, k := range []string{"n", "c", "x", "b"} {
		_, cmd := e.t.Update(key(k))
		msgs := flatten(cmd)
		require.Len(t, msgs, 1, k)
		st, ok := msgs[0].(kit.StatusMsg)
		require.True(t, ok, k)
		assert.ErrorIs(t, st.Err, kit.ErrBulkRunning, k)
	}
	assert.Equal(t, before, len(e.f.Calls()))
	assert.Empty(t, e.tags)
}

func TestBulkItemsFixedAtPrompt(t *testing.T) {
	e := bulkEnv(t)
	e.mark(t)
	e.press(t, "j")
	e.mark(t)
	req := bulkConfirm(t, e, "x")
	// the marks change between the prompt and the confirmation
	e.press(t, "u")
	e.press(t, "k")
	e.mark(t)
	drain(t, e.t, req.Run(0, false))
	calls := e.closeCalls()
	require.Len(t, calls, 2, "the prompted items run, not the current marks")
	assert.Contains(t, calls[0], "issue close 7")
	assert.Contains(t, calls[1], "issue close 8")
}
