package prs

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

func (e *env) mergeCalls() []string {
	var out []string
	for _, c := range e.f.Calls() {
		if s := strings.Join(c, " "); strings.Contains(s, "pr merge") {
			out = append(out, s)
		}
	}
	return out
}

// markRows marks the PRs at the given list positions (42, 43, 44, 45 = 0..3).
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

func TestBulkMerge(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.markRows(t, 0, 1, 2) // 42 open, 43 merged, 44 open
	req := confirmFor(t, e, "m")
	assert.Empty(t, e.mergeCalls())
	assert.Contains(t, req.Prompt, "#42")
	assert.Contains(t, req.Prompt, "#44")
	assert.NotContains(t, req.Prompt, "#43")
	assert.Contains(t, req.Prompt, "(해당 없음 1건 제외)")
	assert.Equal(t, []string{"머지 커밋", "스쿼시", "리베이스"}, req.Choices)
	assert.Equal(t, "머지 후 브랜치 삭제", req.Toggle)

	lists := e.count("pr list")
	drain(t, e.t, req.Run(0, true))
	calls := e.mergeCalls()
	require.Len(t, calls, 2)
	assert.Equal(t, "gh pr merge 42 --merge --delete-branch", calls[0])
	assert.Equal(t, "gh pr merge 44 --merge --delete-branch", calls[1])
	assert.Equal(t, lists+1, e.count("pr list"))
	assert.Contains(t, e.t.View(100, 10), "선택 1", "only the ineligible merged PR stays marked")
	assert.False(t, e.t.Loading())
}

func TestBulkMergeAllMerged(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.markRows(t, 1)
	_, cmd := e.t.Update(key("m"))
	msgs := flatten(cmd)
	_, isConfirm := find[kit.ConfirmRequest](msgs)
	assert.False(t, isConfirm)
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Error(t, st.Err)
}

func TestBulkMergeFailureKeepsMarked(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.markRows(t, 0, 2)
	req := confirmFor(t, e, "m")
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "pr merge 44") {
			return "", assertErr("conflict\nmore")
		}
		return listJSON, nil
	})
	msgs := drain(t, e.t, req.Run(1, false))
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	require.Error(t, st.Err)
	assert.Equal(t, "#44: conflict", st.Err.Error())
	assert.Contains(t, e.t.View(100, 10), "선택 1")
}

type assertErr string

func (e assertErr) Error() string { return string(e) }

func TestBulkMergeBusyAndEscCancels(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.markRows(t, 0, 2)
	run := confirmFor(t, e, "m").Run(0, false)
	assert.True(t, e.t.Loading())

	_, cmd := e.t.Update(key("m"))
	msgs := flatten(cmd)
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.EqualError(t, st.Err, "일괄 작업이 진행 중입니다")

	e.press(t, "esc")
	msgs = drain(t, e.t, run)
	assert.Empty(t, e.mergeCalls())
	assert.False(t, e.t.Loading())
	st, ok = find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Contains(t, st.Text, "건너뜀 2")
}

func TestMarksIgnoredInDetailFocusAndFilter(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "enter")
	e.mark(t)
	assert.NotContains(t, e.t.View(100, 10), "선택 ")
	e.press(t, "esc")
	e.press(t, "/")
	e.mark(t)
	e.press(t, "u")
	assert.NotContains(t, e.t.View(100, 10), "선택 ")
}

func (e *env) filterTo(t *testing.T, text string) {
	t.Helper()
	e.press(t, "/")
	for _, r := range text {
		e.press(t, string(r))
	}
	e.press(t, "enter")
}

func TestBulkMergeOnlyVisibleMarked(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	_, cmd := e.t.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	drain(t, e.t, cmd)
	e.filterTo(t, "forty-two")
	assert.Contains(t, e.t.View(100, 10), "선택 1/4")
	req := confirmFor(t, e, "m")
	assert.Contains(t, req.Prompt, "#42")
	assert.NotContains(t, req.Prompt, "#44")
	assert.Contains(t, req.Prompt, "(필터로 가려진 3건 제외)")
	drain(t, e.t, req.Run(0, false))
	assert.Len(t, e.mergeCalls(), 1)
}

func TestBulkMergeAllMarkedHidden(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.mark(t)
	e.filterTo(t, "zzz")
	_, cmd := e.t.Update(key("m"))
	st, ok := find[kit.StatusMsg](flatten(cmd))
	require.True(t, ok)
	assert.EqualError(t, st.Err, "선택한 항목이 필터에 가려져 있습니다")
}

func TestMergeInDetailFocusIsSingle(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.mark(t)
	e.markRows(t, 2)
	e.press(t, "enter")
	req := confirmFor(t, e, "m")
	assert.Equal(t, "PR #44 을 머지합니다: feat-c → main", req.Prompt)
}

func TestBulkRunRefusesOtherActions(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.mark(t)
	confirmFor(t, e, "m").Run(0, false)
	before := len(e.f.Calls())
	for _, k := range []string{"n", "c", "m", "C"} {
		_, cmd := e.t.Update(key(k))
		st, ok := find[kit.StatusMsg](flatten(cmd))
		require.True(t, ok, k)
		assert.ErrorIs(t, st.Err, kit.ErrBulkRunning, k)
	}
	assert.Equal(t, before, len(e.f.Calls()))
	assert.Empty(t, e.tags)
}
