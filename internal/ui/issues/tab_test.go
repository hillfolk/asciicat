package issues

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/cmdrun"
	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/gitinfo"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

const listJSON = `[
 {"number":7,"title":"Seven title","state":"OPEN","author":{"login":"ann"},"labels":[{"name":"bug"}],"assignees":[],"updatedAt":"2026-01-02T03:04:05Z","url":"https://x/7"},
 {"number":8,"title":"Eight title","state":"CLOSED","author":{"login":"bob"},"labels":[],"assignees":[],"updatedAt":"2026-01-02T03:04:05Z","url":"https://x/8"}
]`

func viewJSON(n, title, body string) string {
	return `{"number":` + n + `,"title":"` + title + `","state":"OPEN","author":{"login":"ann"},"labels":[],"assignees":[],` +
		`"updatedAt":"2026-01-02T03:04:05Z","url":"https://x/` + n + `","body":"` + body + `",` +
		`"comments":[{"author":{"login":"cy"},"body":"COMMENT-` + n + `","createdAt":"2026-01-03T00:00:00Z"}]}`
}

// env bundles a tab with its fake runner and the recorded interactive calls.
type env struct {
	t     kit.Tab
	f     *cmdrun.Fake
	mu    sync.Mutex
	reply func(call string) (string, error)
	tags  []string
}

type envOpt func(*env)

func newEnv(t *testing.T, opts ...envOpt) *env {
	t.Helper()
	e := &env{}
	e.reply = func(call string) (string, error) {
		switch {
		case strings.Contains(call, "issue list"):
			return listJSON, nil
		case strings.Contains(call, "issue view 7"):
			return viewJSON("7", "Seven title", "BODY-SEVEN"), nil
		case strings.Contains(call, "issue view 8"):
			return viewJSON("8", "Eight title", "BODY-EIGHT"), nil
		case strings.Contains(call, "--abbrev-ref"):
			return "develop\n", nil
		case strings.Contains(call, "rev-list"):
			return "", errors.New("no upstream")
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
	for _, o := range opts {
		o(e)
	}
	d := kit.Deps{
		GH:   &gh.Client{R: e.f},
		Git:  &gitinfo.Ops{R: e.f, Dir: "."},
		Repo: gh.Repo{DefaultBranch: "main"},
		Interactive: func(tag, name string, args ...string) tea.Cmd {
			e.tags = append(e.tags, tag+"|"+name+" "+strings.Join(args, " "))
			return func() tea.Msg { return kit.ExecDoneMsg{Tag: tag} }
		},
		Edit: func(tag string) tea.Cmd {
			e.tags = append(e.tags, tag)
			return func() tea.Msg { return kit.EditorDoneMsg{Tag: tag} }
		},
	}
	e.t = New(d)
	return e
}

func (e *env) setReply(fn func(call string) (string, error)) {
	e.mu.Lock()
	e.reply = fn
	e.mu.Unlock()
}

// count returns how many recorded calls contain sub.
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

// flatten runs cmd and returns the messages it produces; batches are expanded.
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

// drain executes cmd, feeds every resulting message back into the tab and keeps
// going until no commands remain. It returns every message seen.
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

// press sends a key and drains the resulting commands.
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

func TestActivateLoadsOnce(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.load(t)
	assert.Equal(t, 1, e.count("issue list"))
	assert.Contains(t, e.t.View(100, 20), "#7 Seven title")
}

func TestEmptyList(t *testing.T) {
	e := newEnv(t)
	e.setReply(func(string) (string, error) { return "[]", nil })
	e.load(t)
	assert.Contains(t, e.t.View(100, 20), "이슈 없음")
	before := len(e.f.Calls())
	for _, k := range []string{"enter", "x", "b", "c", "o"} {
		msgs := e.press(t, k)
		_, isConfirm := find[kit.ConfirmRequest](msgs)
		assert.False(t, isConfirm, k)
	}
	assert.Equal(t, before, len(e.f.Calls()))
	assert.Empty(t, e.tags)
}

func TestCloseRequiresConfirm(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	_, cmd := e.t.Update(key("x"))
	msgs := flatten(cmd)
	require.Len(t, msgs, 1)
	req, ok := msgs[0].(kit.ConfirmRequest)
	require.True(t, ok)
	assert.Contains(t, req.Prompt, "#7")
	assert.Contains(t, req.Prompt, "Seven title")
	assert.Equal(t, 0, e.count("issue close"))

	lists := e.count("issue list")
	drain(t, e.t, req.Run(0, false))
	assert.Equal(t, 1, e.count("issue close 7"))
	assert.Equal(t, lists+1, e.count("issue list"))
}

func TestCloseFailureKeepsList(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "issue close") {
			return "", errors.New("boom")
		}
		return listJSON, nil
	})
	lists := e.count("issue list")
	msgs := drain(t, e.t, mustConfirm(t, e).Run(0, false))
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Error(t, st.Err)
	assert.Equal(t, lists, e.count("issue list"))
}

func mustConfirm(t *testing.T, e *env) kit.ConfirmRequest {
	t.Helper()
	_, cmd := e.t.Update(key("x"))
	msgs := flatten(cmd)
	require.Len(t, msgs, 1)
	req, ok := msgs[0].(kit.ConfirmRequest)
	require.True(t, ok)
	return req
}

func TestDevelopUsesChosenBase(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	_, cmd := e.t.Update(key("b"))
	msgs := flatten(cmd)
	require.Len(t, msgs, 1)
	req, ok := msgs[0].(kit.ConfirmRequest)
	require.True(t, ok)
	assert.Contains(t, req.Prompt, "#7")
	require.Len(t, req.Choices, 2)
	assert.Equal(t, "기준: main", req.Choices[0])
	assert.Equal(t, "기준: develop", req.Choices[1])
	assert.Equal(t, 0, e.count("issue develop"))

	seen := drain(t, e.t, req.Run(1, false))
	assert.Equal(t, 1, e.count("issue develop 7 --checkout --base develop"))
	_, changed := find[kit.BranchChangedMsg](seen)
	assert.True(t, changed)

	// default == current: a single choice
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "--abbrev-ref") {
			return "main\n", nil
		}
		return listJSON, nil
	})
	_, cmd = e.t.Update(key("b"))
	req = flatten(cmd)[0].(kit.ConfirmRequest)
	assert.Len(t, req.Choices, 1)
}

func TestDetachedHeadOffersOnlyDefault(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "--abbrev-ref") {
			return "HEAD\n", nil
		}
		return listJSON, nil
	})
	_, cmd := e.t.Update(key("b"))
	req := flatten(cmd)[0].(kit.ConfirmRequest)
	assert.Equal(t, []string{"기준: main"}, req.Choices)
}

func TestStaleDetailIgnored(t *testing.T) {
	e := newEnv(t)
	msgs := flatten(e.t.Activate())
	require.Len(t, msgs, 1)
	_, c7 := e.t.Update(msgs[0]) // list arrives, detail for 7 requested
	pending7 := flatten(c7)      // run but do not deliver yet
	require.NotEmpty(t, pending7)

	_, c8 := e.t.Update(key("j"))
	for _, m := range flatten(c8) {
		e.t.Update(m)
	}
	for _, m := range pending7 {
		e.t.Update(m)
	}
	v := e.t.View(120, 30)
	assert.Contains(t, v, "Eight title")
	assert.Contains(t, v, "BODY-EIGHT")
	assert.NotContains(t, v, "BODY-SEVEN")

	// 7 was cached by its late result: moving back needs no new request.
	calls := e.count("issue view 7")
	e.press(t, "k")
	assert.Contains(t, e.t.View(120, 30), "BODY-SEVEN")
	assert.Equal(t, calls, e.count("issue view 7"))
}

func TestErrorKeepsList(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.setReply(func(string) (string, error) { return "", errors.New("network down") })
	msgs := e.press(t, "r")
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Error(t, st.Err)
	assert.Contains(t, e.t.View(100, 20), "#7 Seven title")
}

func TestFilterCycles(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	for _, want := range []string{"--assignee @me", "--state closed", "--state open"} {
		before := len(e.f.Calls())
		e.press(t, "f")
		var listCall string
		for _, c := range e.f.Calls()[before:] {
			if s := strings.Join(c, " "); strings.Contains(s, "issue list") {
				listCall = s
			}
		}
		assert.Contains(t, listCall, want)
	}
}

func TestEmptyCommentCancelled(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	drain(t, e.t, func() tea.Msg { return kit.EditorDoneMsg{Tag: "issue-comment:7", Path: ""} })
	assert.Equal(t, 0, e.count("issue comment"))
}

func TestCommentPostsAndRemovesTempFile(t *testing.T) {
	for _, fail := range []bool{false, true} {
		e := newEnv(t)
		e.load(t)
		p := filepath.Join(t.TempDir(), "c.md")
		require.NoError(t, os.WriteFile(p, []byte("hi"), 0o600))
		if fail {
			e.setReply(func(call string) (string, error) {
				if strings.Contains(call, "issue comment") {
					return "", errors.New("nope")
				}
				return listJSON, nil
			})
		}
		msgs := drain(t, e.t, func() tea.Msg { return kit.EditorDoneMsg{Tag: "issue-comment:7", Path: p} })
		assert.Equal(t, 1, e.count("issue comment 7 --body-file "+p))
		_, err := os.Stat(p)
		assert.True(t, os.IsNotExist(err), "temp file must be deleted (fail=%v)", fail)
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
	drain(t, e.t, func() tea.Msg { return kit.EditorDoneMsg{Tag: "pr-comment:7", Path: p} })
	drain(t, e.t, func() tea.Msg { return kit.ExecDoneMsg{Tag: "pr-create"} })
	assert.Equal(t, before, len(e.f.Calls()))
	_, err := os.Stat(p)
	assert.NoError(t, err, "a foreign temp file must not be touched")
}

func TestCreateRefreshesList(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	msgs := e.press(t, "n")
	assert.Equal(t, []string{"issue-create|gh issue create"}, e.tags)
	assert.Equal(t, 2, e.count("issue list"))
	_, ok := find[kit.ExecDoneMsg](msgs)
	assert.True(t, ok)

	// a failed create does not refresh
	drain(t, e.t, func() tea.Msg { return kit.ExecDoneMsg{Tag: "issue-create", Err: errors.New("x")} })
	assert.Equal(t, 2, e.count("issue list"))
}

func TestOpenInBrowser(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "o")
	assert.Equal(t, 1, e.count("issue view 7 --web"))
}

func TestEscCancelsInFlightLoad(t *testing.T) {
	e := newEnv(t)
	cmd := e.t.Activate()
	assert.True(t, e.t.Loading())
	_, c := e.t.Update(key("esc"))
	assert.False(t, e.t.Loading())
	// the late result of the cancelled load is dropped
	for _, m := range flatten(cmd) {
		e.t.Update(m)
	}
	_ = c
	assert.NotContains(t, e.t.View(100, 20), "#7 Seven title")
}

func TestFocusAndSubviews(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	assert.Contains(t, e.t.View(80, 20), "#7 Seven title") // narrow: list only
	assert.NotContains(t, e.t.View(80, 20), "BODY-SEVEN")
	e.press(t, "enter")
	narrow := e.t.View(80, 20)
	assert.Contains(t, narrow, "BODY-SEVEN")
	assert.NotContains(t, narrow, "#8 Eight title")
	e.press(t, "l")
	assert.Contains(t, e.t.View(80, 20), "COMMENT-7")
	e.press(t, "h")
	assert.Contains(t, e.t.View(80, 20), "BODY-SEVEN")
	e.press(t, "esc")
	assert.Contains(t, e.t.View(80, 20), "#8 Eight title")
}

func TestRowMarks(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	v := e.t.View(100, 20)
	assert.Contains(t, v, "●")
	assert.Contains(t, v, "✓")
}

func TestFilterTypingCapturesInput(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	assert.False(t, e.t.CapturesInput())
	e.press(t, "/")
	assert.True(t, e.t.CapturesInput())
	e.press(t, "esc")
	assert.False(t, e.t.CapturesInput())
}

func TestViewHonorsSize(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "enter")
	for _, sz := range [][2]int{{0, 0}, {1, 1}, {20, 5}, {40, 2}, {80, 24}, {99, 10}, {100, 10}, {120, 30}} {
		w, h := sz[0], sz[1]
		out := e.t.View(w, h)
		if h == 0 {
			assert.Equal(t, "", out, "%v", sz)
			continue
		}
		lines := strings.Split(out, "\n")
		assert.Len(t, lines, h, "%v", sz)
		for _, ln := range lines {
			assert.LessOrEqual(t, lipgloss.Width(ln), w, "%v: %q", sz, ln)
		}
	}
	e.press(t, "esc")
	for _, sz := range [][2]int{{20, 5}, {120, 30}} {
		lines := strings.Split(e.t.View(sz[0], sz[1]), "\n")
		assert.Len(t, lines, sz[1])
		for _, ln := range lines {
			assert.LessOrEqual(t, lipgloss.Width(ln), sz[0])
		}
	}
}

func TestHintsAndName(t *testing.T) {
	e := newEnv(t)
	assert.Equal(t, "이슈", e.t.Name())
	assert.NotEmpty(t, e.t.Hints())
}

func TestViewZeroWidthKeepsHeight(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	for _, sz := range [][2]int{{0, 5}, {-3, 4}, {0, 1}} {
		assert.Len(t, strings.Split(e.t.View(sz[0], sz[1]), "\n"), sz[1], "%v", sz)
	}
}

func TestEscInDetailReturnsToListWithoutCancelling(t *testing.T) {
	e := newEnv(t)
	msgs := flatten(e.t.Activate())
	_, c7 := e.t.Update(msgs[0])
	pending7 := flatten(c7) // detail load for 7 stays in flight
	require.NotEmpty(t, pending7)
	require.True(t, e.t.Loading())

	e.t.Update(key("enter"))
	e.t.Update(key("esc"))
	assert.True(t, e.t.Loading(), "esc from the detail pane must not cancel the load")
	assert.Contains(t, e.t.View(80, 20), "#8 Eight title", "focus is back on the list")

	for _, m := range pending7 {
		e.t.Update(m)
	}
	e.t.Update(key("enter"))
	assert.Contains(t, e.t.View(80, 20), "BODY-SEVEN")
}

func TestEscInListCancelsSelectedDetailLoad(t *testing.T) {
	e := newEnv(t)
	msgs := flatten(e.t.Activate())
	_, c7 := e.t.Update(msgs[0])
	pending7 := flatten(c7)
	e.t.Update(key("esc"))
	assert.False(t, e.t.Loading())
	for _, m := range pending7 {
		e.t.Update(m)
	}
	assert.NotContains(t, e.t.View(120, 30), "BODY-SEVEN")
}

func TestEditorErrRemovesTempFile(t *testing.T) {
	for _, tag := range []string{"issue-comment:7", "issue-comment:xyz"} {
		e := newEnv(t)
		e.load(t)
		p := filepath.Join(t.TempDir(), "c.md")
		require.NoError(t, os.WriteFile(p, []byte("hi"), 0o600))
		before := len(e.f.Calls())
		drain(t, e.t, func() tea.Msg { return kit.EditorDoneMsg{Tag: tag, Path: p, Err: errors.New("x")} })
		_, err := os.Stat(p)
		assert.True(t, os.IsNotExist(err), tag)
		assert.Equal(t, before, len(e.f.Calls()))
	}
	// unparseable number without an error
	e := newEnv(t)
	e.load(t)
	p := filepath.Join(t.TempDir(), "c.md")
	require.NoError(t, os.WriteFile(p, []byte("hi"), 0o600))
	drain(t, e.t, func() tea.Msg { return kit.EditorDoneMsg{Tag: "issue-comment:xyz", Path: p} })
	_, err := os.Stat(p)
	assert.True(t, os.IsNotExist(err))
}
