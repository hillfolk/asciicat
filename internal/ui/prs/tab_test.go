package prs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/cmdrun"
	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

const listJSON = `[
 {"number":42,"title":"Forty-two title","state":"OPEN","isDraft":true,"author":{"login":"ann"},"headRefName":"feat-a","baseRefName":"main","updatedAt":"2026-01-02T03:04:05Z","url":"https://x/42","reviewDecision":"APPROVED","statusCheckRollup":[{"name":"build","status":"COMPLETED","conclusion":"SUCCESS"}]},
 {"number":43,"title":"Forty-three title","state":"MERGED","isDraft":false,"author":{"login":"bob"},"headRefName":"feat-b","baseRefName":"main","updatedAt":"2026-01-02T03:04:05Z","url":"https://x/43","reviewDecision":"CHANGES_REQUESTED","statusCheckRollup":[{"name":"build","status":"COMPLETED","conclusion":"FAILURE"}]},
 {"number":44,"title":"Forty-four title","state":"OPEN","isDraft":false,"author":{"login":"cy"},"headRefName":"feat-c","baseRefName":"main","updatedAt":"2026-01-02T03:04:05Z","url":"https://x/44","reviewDecision":"","statusCheckRollup":[{"name":"build","status":"IN_PROGRESS","conclusion":""}]},
 {"number":45,"title":"Forty-five title","state":"OPEN","isDraft":false,"author":{"login":"di"},"headRefName":"feat-d","baseRefName":"main","updatedAt":"2026-01-02T03:04:05Z","url":"https://x/45","reviewDecision":"REVIEW_REQUIRED","statusCheckRollup":[]}
]`

// meta is what the list fixture says about each PR: head, review decision, check conclusion.
var meta = map[string][3]string{
	"42": {"feat-a", "APPROVED", "SUCCESS"}, "43": {"feat-b", "CHANGES_REQUESTED", "FAILURE"},
	"44": {"feat-c", "", "SUCCESS"}, "45": {"feat-d", "REVIEW_REQUIRED", "SUCCESS"},
}

func viewJSON(n, state, body string) string {
	m, ok := meta[n]
	if !ok {
		m = meta["42"]
	}
	return `{"number":` + n + `,"title":"T` + n + `","state":"` + state + `","isDraft":false,"author":{"login":"ann"},"headRefName":"` + m[0] + `","baseRefName":"main",` +
		`"updatedAt":"2026-01-02T03:04:05Z","url":"https://x/` + n + `","reviewDecision":"` + m[1] + `",` +
		`"statusCheckRollup":[{"name":"CHECK-` + n + `","status":"COMPLETED","conclusion":"` + m[2] + `"}],"body":"` + body + `",` +
		`"comments":[{"author":{"login":"cy"},"body":"COMMENT-` + n + `","createdAt":"2026-01-03T00:00:00Z"}],` +
		`"files":[{"path":"a.go","additions":1,"deletions":0}],"additions":1,"deletions":0}`
}

type env struct {
	t     kit.Tab
	f     *cmdrun.Fake
	mu    sync.Mutex
	reply func(call string) (string, error)
	tags  []string
}

type envOpt func(*env, *kit.Deps)

func newEnv(t *testing.T, opts ...envOpt) *env {
	t.Helper()
	e := &env{}
	e.reply = func(call string) (string, error) {
		switch {
		case strings.Contains(call, "pr list"):
			return listJSON, nil
		case strings.Contains(call, "pr view 42"):
			return viewJSON("42", "OPEN", "BODY-42"), nil
		case strings.Contains(call, "pr view 43"):
			return viewJSON("43", "MERGED", "BODY-43"), nil
		case strings.Contains(call, "pr view 44"):
			return viewJSON("44", "OPEN", "BODY-44"), nil
		case strings.Contains(call, "pr view 45"):
			return viewJSON("45", "OPEN", "BODY-45"), nil
		case strings.Contains(call, "pr diff"):
			return "diff --git a/a.go b/a.go\n@@ -1 +1 @@\n-old\n+DIFF-LINE\n", nil
		}
		return "", nil
	}
	e.f = &cmdrun.Fake{Reply: func(c []string) ([]byte, error) {
		e.mu.Lock()
		r := e.reply
		e.mu.Unlock()
		s, err := r(strings.Join(c, " "))
		return []byte(s), err
	}}
	d := kit.Deps{
		GH:   &gh.Client{R: e.f},
		Git:  &gitinfo.Ops{R: e.f, Dir: "."},
		Repo: gh.Repo{DefaultBranch: "main", MergeMethods: []gh.MergeMethod{"merge", "squash", "rebase"}},
		Interactive: func(tag, name string, args ...string) tea.Cmd {
			e.tags = append(e.tags, tag+"|"+name+" "+strings.Join(args, " "))
			return func() tea.Msg { return kit.ExecDoneMsg{Tag: tag} }
		},
		Edit: func(tag string) tea.Cmd {
			e.tags = append(e.tags, tag)
			return func() tea.Msg { return kit.EditorDoneMsg{Tag: tag} }
		},
	}
	for _, o := range opts {
		o(e, &d)
	}
	e.t = New(d)
	return e
}

func (e *env) setReply(fn func(call string) (string, error)) {
	e.mu.Lock()
	e.reply = fn
	e.mu.Unlock()
}

func (e *env) count(sub string) int {
	n := 0
	for _, c := range e.f.Calls() {
		if strings.Contains(strings.Join(c, " "), sub) {
			n++
		}
	}
	return n
}

func key(s string) tea.KeyMsg {
	switch s {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func flatten(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if b, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, flatten(c)...)
		}
		return out
	}
	if msg == nil {
		return nil
	}
	return []tea.Msg{msg}
}

func drain(t *testing.T, tab kit.Tab, cmd tea.Cmd) []tea.Msg {
	t.Helper()
	var seen []tea.Msg
	queue := []tea.Cmd{cmd}
	for steps := 0; len(queue) > 0; steps++ {
		require.Less(t, steps, 100, "drain did not settle")
		c := queue[0]
		queue = queue[1:]
		for _, m := range flatten(c) {
			seen = append(seen, m)
			_, next := tab.Update(m)
			queue = append(queue, next)
		}
	}
	return seen
}

func (e *env) press(t *testing.T, k string) []tea.Msg {
	t.Helper()
	_, cmd := e.t.Update(key(k))
	return drain(t, e.t, cmd)
}

func (e *env) load(t *testing.T) {
	t.Helper()
	drain(t, e.t, e.t.Activate())
}

func find[T any](msgs []tea.Msg) (T, bool) {
	for _, m := range msgs {
		if v, ok := m.(T); ok {
			return v, true
		}
	}
	var zero T
	return zero, false
}

func confirmFor(t *testing.T, e *env, k string) kit.ConfirmRequest {
	t.Helper()
	_, cmd := e.t.Update(key(k))
	msgs := flatten(cmd)
	require.Len(t, msgs, 1)
	req, ok := msgs[0].(kit.ConfirmRequest)
	require.True(t, ok, "%#v", msgs[0])
	return req
}

func TestActivateLoadsOnce(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.load(t)
	assert.Equal(t, 1, e.count("pr list"))
	assert.Contains(t, e.t.View(100, 20), "#42 [초안] Forty-two title")
}

func TestEmptyList(t *testing.T) {
	e := newEnv(t)
	e.setReply(func(string) (string, error) { return "[]", nil })
	e.load(t)
	assert.Contains(t, e.t.View(100, 20), "PR 없음")
	before := len(e.f.Calls())
	for _, k := range []string{"enter", "m", "c", "C", "o", "h", "l"} {
		msgs := e.press(t, k)
		_, isConfirm := find[kit.ConfirmRequest](msgs)
		assert.False(t, isConfirm, k)
	}
	assert.Equal(t, before, len(e.f.Calls()))
	assert.Empty(t, e.tags)
}

func TestStaleDetailIgnored(t *testing.T) {
	e := newEnv(t)
	msgs := flatten(e.t.Activate())
	require.Len(t, msgs, 1)
	_, c42 := e.t.Update(msgs[0])
	pending42 := flatten(c42)
	require.NotEmpty(t, pending42)

	_, c43 := e.t.Update(key("j"))
	for _, m := range flatten(c43) {
		e.t.Update(m)
	}
	for _, m := range pending42 {
		e.t.Update(m)
	}
	v := e.t.View(120, 30)
	assert.Contains(t, v, "Forty-three title")
	assert.Contains(t, v, "BODY-43")
	assert.NotContains(t, v, "BODY-42")

	calls := e.count("pr view 42")
	e.press(t, "k")
	assert.Contains(t, e.t.View(120, 30), "BODY-42")
	assert.Equal(t, calls, e.count("pr view 42"))
}

func TestErrorKeepsList(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.setReply(func(string) (string, error) { return "", errors.New("network down") })
	msgs := e.press(t, "r")
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Error(t, st.Err)
	assert.Contains(t, e.t.View(100, 20), "#42")
}

func TestFilterCycles(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	for _, want := range []string{"--author @me", "--search review-requested:@me", "--state closed", "--state open"} {
		before := len(e.f.Calls())
		e.press(t, "f")
		var listCall string
		for _, c := range e.f.Calls()[before:] {
			if s := strings.Join(c, " "); strings.Contains(s, "pr list") {
				listCall = s
			}
		}
		assert.Contains(t, listCall, want)
	}
}

func TestMergeRequiresConfirm(t *testing.T) {
	e := newEnv(t, func(_ *env, d *kit.Deps) {
		d.Repo.MergeMethods = []gh.MergeMethod{"squash", "rebase"}
	})
	e.load(t)
	req := confirmFor(t, e, "m")
	assert.Equal(t, "PR #42 을 머지합니다: feat-a → main", req.Prompt)
	assert.Equal(t, []string{"스쿼시", "리베이스"}, req.Choices)
	assert.Equal(t, "머지 후 브랜치 삭제", req.Toggle)
	assert.Equal(t, tabName, req.Tab, "the root can tell which tab asked")
	assert.Equal(t, 0, e.count("pr merge"))
}

func TestMergeArgs(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	req := confirmFor(t, e, "m")
	assert.Equal(t, []string{"머지 커밋", "스쿼시", "리베이스"}, req.Choices)
	lists := e.count("pr list")
	drain(t, e.t, req.Run(2, true))
	assert.Equal(t, 1, e.count("gh pr merge 42 --rebase --delete-branch"))
	assert.Equal(t, lists+1, e.count("pr list"), "success refreshes the list")

	e2 := newEnv(t)
	e2.load(t)
	drain(t, e2.t, confirmFor(t, e2, "m").Run(1, false))
	assert.Equal(t, 1, e2.count("gh pr merge 42 --squash"))
	assert.Equal(t, 0, e2.count("--delete-branch"))
}

func TestMergeMapsChoiceToRepoMethods(t *testing.T) {
	e := newEnv(t, func(_ *env, d *kit.Deps) {
		d.Repo.MergeMethods = []gh.MergeMethod{"squash", "rebase"}
	})
	e.load(t)
	req := confirmFor(t, e, "m")
	assert.Nil(t, req.Run(5, false), "out of range choice does nothing")
	drain(t, e.t, req.Run(1, true))
	assert.Equal(t, 1, e.count("gh pr merge 42 --rebase --delete-branch"))
}

func TestMergeFailureKeepsList(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	req := confirmFor(t, e, "m")
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "pr merge") {
			return "", errors.New("boom")
		}
		return listJSON, nil
	})
	lists := e.count("pr list")
	msgs := drain(t, e.t, req.Run(0, false))
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Error(t, st.Err)
	assert.Equal(t, lists, e.count("pr list"))
}

func TestMergeWithDeleteReportsBranchChange(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	seen := drain(t, e.t, confirmFor(t, e, "m").Run(0, true))
	_, changed := find[kit.BranchChangedMsg](seen)
	assert.True(t, changed, "gh may switch the local branch when it deletes the head")

	e2 := newEnv(t)
	e2.load(t)
	seen = drain(t, e2.t, confirmFor(t, e2, "m").Run(0, false))
	_, changed = find[kit.BranchChangedMsg](seen)
	assert.False(t, changed)
}

func TestMergeClosedPRRefused(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "j") // #43 is MERGED
	_, cmd := e.t.Update(key("m"))
	msgs := flatten(cmd)
	_, isConfirm := find[kit.ConfirmRequest](msgs)
	assert.False(t, isConfirm)
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	require.Error(t, st.Err)
	assert.Contains(t, st.Err.Error(), "열린 PR만 머지할 수 있습니다")
	assert.Equal(t, 0, e.count("pr merge"))
}

func TestMergeNoMethodsRefused(t *testing.T) {
	e := newEnv(t, func(_ *env, d *kit.Deps) { d.Repo.MergeMethods = nil })
	e.load(t)
	_, cmd := e.t.Update(key("m"))
	msgs := flatten(cmd)
	_, isConfirm := find[kit.ConfirmRequest](msgs)
	assert.False(t, isConfirm)
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Error(t, st.Err)
}

func TestCheckoutEmitsBranchChanged(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	msgs := e.press(t, "c")
	assert.Equal(t, 1, e.count("gh pr checkout 42"))
	_, ok := find[kit.BranchChangedMsg](msgs)
	assert.True(t, ok)
	_, isConfirm := find[kit.ConfirmRequest](msgs)
	assert.False(t, isConfirm)
}

func TestCheckoutFailureReports(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "pr checkout") {
			return "", errors.New("dirty tree")
		}
		return listJSON, nil
	})
	msgs := e.press(t, "c")
	_, changed := find[kit.BranchChangedMsg](msgs)
	assert.False(t, changed)
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Error(t, st.Err)
}

func TestDiffLoadedLazily(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "enter")
	assert.Equal(t, 0, e.count("pr diff"))
	e.press(t, "l") // files
	assert.Equal(t, 1, e.count("pr diff 42"))
	assert.Contains(t, ansi.Strip(e.t.View(80, 20)), "DIFF-LINE")
	e.press(t, "l") // checks
	e.press(t, "h") // files again
	e.press(t, "h") // body
	e.press(t, "l")
	assert.Equal(t, 1, e.count("pr diff"))
}

func TestDiffSanitized(t *testing.T) {
	e := newEnv(t)
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "pr diff") {
			return "+evil \x1b[31m red \x1b]0;title\x07\n-gone\n", nil
		}
		if strings.Contains(call, "pr view") {
			return viewJSON("42", "OPEN", "b"), nil
		}
		return listJSON, nil
	})
	e.load(t)
	e.press(t, "enter")
	e.press(t, "l")
	v := ansi.Strip(e.t.View(100, 20))
	assert.Contains(t, v, "^[[31m")
	assert.NotContains(t, v, "\x1b")
	assert.NotContains(t, v, "\x07")
}

func TestDiffFailureShown(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "enter")
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "pr diff") {
			return "", errors.New("diff too large")
		}
		return listJSON, nil
	})
	msgs := e.press(t, "l")
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Error(t, st.Err)
	assert.Contains(t, e.t.View(80, 20), "불러오지 못했습니다")
}

func TestChecksAndCommentsSubviews(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "enter")
	assert.Contains(t, e.t.View(80, 20), "BODY-42")
	e.press(t, "l")
	e.press(t, "l")
	assert.Contains(t, e.t.View(80, 20), "CHECK-42")
	e.press(t, "l")
	assert.Contains(t, e.t.View(80, 20), "COMMENT-42")
	e.press(t, "l") // clamped
	assert.Contains(t, e.t.View(80, 20), "COMMENT-42")
	e.press(t, "h")
	e.press(t, "h")
	e.press(t, "h")
	assert.Contains(t, e.t.View(80, 20), "BODY-42")
}

func TestRowMarksAndDetailHead(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	v := e.t.View(120, 30)
	for _, want := range []string{"✓", "✗", "●", "[초안]"} {
		assert.Contains(t, v, want)
	}
	assert.Contains(t, v, "main ← feat-a   CI ✓   리뷰 승인")
	e.press(t, "j")
	assert.Contains(t, e.t.View(120, 30), "main ← feat-b   CI ✗   리뷰 변경 요청")
	e.press(t, "j")
	e.press(t, "j")
	assert.Contains(t, e.t.View(120, 30), "리뷰 리뷰 필요")
	assert.Equal(t, "-", reviewText(""))
}

func TestCreateRefreshesList(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	msgs := e.press(t, "n")
	assert.Equal(t, []string{"pr-create|gh pr create"}, e.tags)
	assert.Equal(t, 2, e.count("pr list"))
	_, ok := find[kit.ExecDoneMsg](msgs)
	assert.True(t, ok)

	drain(t, e.t, func() tea.Msg { return kit.ExecDoneMsg{Tag: "pr-create", Err: errors.New("x")} })
	assert.Equal(t, 2, e.count("pr list"))
}

func TestOpenInBrowser(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "o")
	assert.Equal(t, 1, e.count("pr view 42 --web"))
}

func TestEmptyCommentCancelled(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "C")
	assert.Equal(t, []string{"pr-comment:42"}, e.tags)
	drain(t, e.t, func() tea.Msg { return kit.EditorDoneMsg{Tag: "pr-comment:42"} })
	assert.Equal(t, 0, e.count("pr comment"))
}

func TestCommentPostsAndRemovesTempFile(t *testing.T) {
	for _, fail := range []bool{false, true} {
		e := newEnv(t)
		e.load(t)
		p := filepath.Join(t.TempDir(), "c.md")
		require.NoError(t, os.WriteFile(p, []byte("hi"), 0o600))
		if fail {
			e.setReply(func(call string) (string, error) {
				if strings.Contains(call, "pr comment") {
					return "", errors.New("nope")
				}
				return listJSON, nil
			})
		}
		msgs := drain(t, e.t, func() tea.Msg { return kit.EditorDoneMsg{Tag: "pr-comment:42", Path: p} })
		assert.Equal(t, 1, e.count("pr comment 42 --body-file "+p))
		_, err := os.Stat(p)
		assert.True(t, os.IsNotExist(err), "fail=%v", fail)
		st, ok := find[kit.StatusMsg](msgs)
		require.True(t, ok)
		assert.Equal(t, fail, st.Err != nil)
	}
}

func TestForeignTagsIgnored(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	p := filepath.Join(t.TempDir(), "c.md")
	require.NoError(t, os.WriteFile(p, []byte("hi"), 0o600))
	before := len(e.f.Calls())
	drain(t, e.t, func() tea.Msg { return kit.EditorDoneMsg{Tag: "issue-comment:42", Path: p} })
	drain(t, e.t, func() tea.Msg { return kit.ExecDoneMsg{Tag: "issue-create"} })
	assert.Equal(t, before, len(e.f.Calls()))
	_, err := os.Stat(p)
	assert.NoError(t, err, "a foreign temp file must not be touched")
}

func TestEditorErrRemovesTempFile(t *testing.T) {
	for _, tc := range []struct {
		tag string
		err error
	}{
		{"pr-comment:42", errors.New("x")},
		{"pr-comment:xyz", errors.New("x")},
		{"pr-comment:xyz", nil},
	} {
		e := newEnv(t)
		e.load(t)
		p := filepath.Join(t.TempDir(), "c.md")
		require.NoError(t, os.WriteFile(p, []byte("hi"), 0o600))
		before := len(e.f.Calls())
		drain(t, e.t, func() tea.Msg { return kit.EditorDoneMsg{Tag: tc.tag, Path: p, Err: tc.err} })
		_, err := os.Stat(p)
		assert.True(t, os.IsNotExist(err), tc.tag)
		assert.Equal(t, before, len(e.f.Calls()))
	}
}

func TestEscCancelsInFlightLoad(t *testing.T) {
	e := newEnv(t)
	cmd := e.t.Activate()
	assert.True(t, e.t.Loading())
	e.t.Update(key("esc"))
	assert.False(t, e.t.Loading())
	for _, m := range flatten(cmd) {
		e.t.Update(m)
	}
	assert.NotContains(t, e.t.View(100, 20), "#42")
}

func TestEscInDetailReturnsToListWithoutCancelling(t *testing.T) {
	e := newEnv(t)
	msgs := flatten(e.t.Activate())
	_, c42 := e.t.Update(msgs[0])
	pending := flatten(c42)
	require.NotEmpty(t, pending)

	e.t.Update(key("enter"))
	e.t.Update(key("esc"))
	assert.True(t, e.t.Loading())
	assert.Contains(t, e.t.View(80, 20), "#43", "focus is back on the list")
	for _, m := range pending {
		e.t.Update(m)
	}
	e.t.Update(key("enter"))
	assert.Contains(t, e.t.View(80, 20), "BODY-42")
}

func TestEscInListCancelsSelectedDetailLoad(t *testing.T) {
	e := newEnv(t)
	msgs := flatten(e.t.Activate())
	_, c42 := e.t.Update(msgs[0])
	pending := flatten(c42)
	e.t.Update(key("esc"))
	assert.False(t, e.t.Loading())
	for _, m := range pending {
		e.t.Update(m)
	}
	assert.NotContains(t, e.t.View(120, 30), "BODY-42")
}

func TestEscCancelsSelectedDiffLoad(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "enter")
	_, c := e.t.Update(key("l"))
	pending := flatten(c)
	require.True(t, e.t.Loading())
	e.t.Update(key("esc")) // detail focus -> list, nothing cancelled
	assert.True(t, e.t.Loading())
	e.t.Update(key("esc")) // now cancels
	assert.False(t, e.t.Loading())
	for _, m := range pending {
		e.t.Update(m)
	}
	assert.NotContains(t, ansi.Strip(e.t.View(120, 30)), "DIFF-LINE")
}

func TestFocusAndFilterTyping(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	assert.NotContains(t, e.t.View(80, 20), "BODY-42")
	e.press(t, "enter")
	assert.Contains(t, e.t.View(80, 20), "BODY-42")
	e.press(t, "esc")
	assert.False(t, e.t.CapturesInput())
	e.press(t, "/")
	assert.True(t, e.t.CapturesInput())
	e.press(t, "esc")
	assert.False(t, e.t.CapturesInput())
}

func TestViewHonorsSize(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	for _, sub := range []string{"", "l", "l", "l"} { // body, files, checks, comments
		e.press(t, "enter")
		if sub != "" {
			e.press(t, sub)
		}
		for _, sz := range [][2]int{{0, 0}, {0, 5}, {-3, 4}, {1, 1}, {20, 5}, {40, 2}, {80, 24}, {99, 10}, {100, 10}, {120, 30}} {
			w, h := sz[0], sz[1]
			out := e.t.View(w, h)
			if h == 0 {
				assert.Equal(t, "", out, "%v", sz)
				continue
			}
			lines := strings.Split(out, "\n")
			assert.Len(t, lines, h, "%v", sz)
			for _, ln := range lines {
				assert.LessOrEqual(t, lipgloss.Width(ln), max(w, 0), "%v: %q", sz, ln)
			}
		}
		e.press(t, "esc")
		for _, sz := range [][2]int{{0, 5}, {20, 5}, {120, 30}} {
			lines := strings.Split(e.t.View(sz[0], sz[1]), "\n")
			assert.Len(t, lines, sz[1])
			for _, ln := range lines {
				assert.LessOrEqual(t, lipgloss.Width(ln), sz[0])
			}
		}
	}
}

func TestHintsAndName(t *testing.T) {
	e := newEnv(t)
	assert.Equal(t, "PR", e.t.Name())
	assert.NotEmpty(t, e.t.Hints())
}
