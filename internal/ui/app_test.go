package ui

import (
	"errors"
	"strings"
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

type stubTab struct {
	name      string
	captures  bool
	loading   bool
	activated int
	deactiv   int
	msgs      []tea.Msg
	views     [][2]int
	fill      bool // View returns h rows of w '#' characters
}

func (s *stubTab) Name() string        { return s.name }
func (s *stubTab) Activate() tea.Cmd   { s.activated++; return nil }
func (s *stubTab) Deactivate()         { s.deactiv++ }
func (s *stubTab) Hints() []kit.Hint   { return []kit.Hint{{Key: "x", Label: "stubhint"}} }
func (s *stubTab) Loading() bool       { return s.loading }
func (s *stubTab) CapturesInput() bool { return s.captures }
func (s *stubTab) Update(msg tea.Msg) (kit.Tab, tea.Cmd) {
	s.msgs = append(s.msgs, msg)
	return s, nil
}
func (s *stubTab) View(w, h int) string {
	s.views = append(s.views, [2]int{w, h})
	if s.fill {
		return strings.TrimSuffix(strings.Repeat(strings.Repeat("#", max(w, 0))+"\n", max(h, 0)), "\n")
	}
	return strings.Repeat(s.name+"\n", max(h, 0))
}
func (s *stubTab) keys() (n int) {
	for _, m := range s.msgs {
		if _, ok := m.(tea.KeyMsg); ok {
			n++
		}
	}
	return n
}

type testMsg struct{}

func key(s string) tea.KeyMsg {
	switch s {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func newModel(t *testing.T, git *cmdrun.Fake) (Model, []*stubTab) {
	t.Helper()
	stubs := []*stubTab{{name: "A"}, {name: "B"}, {name: "C"}, {name: "D"}}
	tabs := make([]kit.Tab, len(stubs))
	for i, s := range stubs {
		tabs[i] = s
	}
	if git == nil {
		git = &cmdrun.Fake{}
	}
	deps := kit.Deps{
		GH:   &gh.Client{R: &cmdrun.Fake{}},
		Git:  &gitinfo.Ops{R: git},
		Repo: gh.Repo{NameWithOwner: "o/r"},
	}
	m := New(deps, tabs)
	return send(m, tea.WindowSizeMsg{Width: 100, Height: 30}), stubs
}

func send(m Model, msgs ...tea.Msg) Model {
	for _, msg := range msgs {
		nm, _ := m.Update(msg)
		m = nm.(Model)
	}
	return m
}

func TestNumberKeysSwitchTabs(t *testing.T) {
	m, s := newModel(t, nil)
	m = send(m, key("3"))
	assert.Equal(t, 2, m.active)
	assert.Equal(t, 1, s[2].activated)
	assert.Equal(t, 1, s[0].deactiv)
	m = send(m, key("tab"))
	assert.Equal(t, 3, m.active)
	m = send(m, key("tab"))
	assert.Equal(t, 0, m.active, "wraps forward")
	m = send(m, key("shift+tab"))
	assert.Equal(t, 3, m.active, "wraps backward")
	m = send(m, key("shift+tab"))
	assert.Equal(t, 2, m.active)
}

func TestKeysGoOnlyToActiveTab(t *testing.T) {
	m, s := newModel(t, nil)
	send(m, key("j"))
	assert.Equal(t, 1, s[0].keys())
	assert.Zero(t, s[1].keys()+s[2].keys()+s[3].keys())
}

func TestNonKeyMsgsBroadcast(t *testing.T) {
	m, s := newModel(t, nil)
	send(m, testMsg{})
	for _, st := range s {
		assert.Contains(t, st.msgs, tea.Msg(testMsg{}))
	}
}

func TestCapturesInputBypassesGlobals(t *testing.T) {
	m, s := newModel(t, nil)
	s[0].captures = true
	nm, cmd := m.Update(key("q"))
	assert.Nil(t, cmd)
	m = nm.(Model)
	m = send(m, key("2"))
	assert.Equal(t, 0, m.active)
	assert.Equal(t, 2, s[0].keys())
}

func TestCtrlCAlwaysQuits(t *testing.T) {
	m, s := newModel(t, nil)
	s[0].captures = true
	_, cmd := m.Update(key("ctrl+c"))
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())

	m = send(m, kit.ConfirmRequest{Prompt: "p"})
	_, cmd = m.Update(key("ctrl+c"))
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())
	assert.Zero(t, s[0].keys())
}

func TestQuitKey(t *testing.T) {
	m, _ := newModel(t, nil)
	_, cmd := m.Update(key("q"))
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

func TestConfirmBlocksTabs(t *testing.T) {
	m, s := newModel(t, nil)
	runs := 0
	req := kit.ConfirmRequest{Prompt: "정말?", Run: func(int, bool) tea.Cmd { runs++; return nil }}
	m = send(m, req)
	assert.Contains(t, m.View(), "정말?")
	m = send(m, key("j"), key("m"))
	assert.Zero(t, s[0].keys())
	m = send(m, key("enter"))
	assert.Nil(t, m.confirm)
	assert.Zero(t, runs)
	m = send(m, req, key("y"))
	assert.Equal(t, 1, runs)
	assert.Nil(t, m.confirm)
}

func TestErrorStatusPersists(t *testing.T) {
	m, _ := newModel(t, nil)
	m = send(m, kit.StatusMsg{Err: &cmdrun.Error{Stderr: "first\nsecond"}})
	assert.Contains(t, m.View(), "first")
	assert.NotContains(t, m.View(), "second")
	m = send(m, testMsg{}, key("2"), key("1"))
	assert.Contains(t, m.View(), "first")
	m = send(m, key("e"))
	assert.Contains(t, m.View(), "second")
	m = send(m, key("esc"))
	assert.NotContains(t, m.View(), "second")
	assert.Error(t, m.Err())
}

func TestBulkStatusShowsTextAndFullErr(t *testing.T) {
	m, _ := newModel(t, nil)
	st := kit.BulkStatus(kit.BulkResult{
		Done:   []string{"1"},
		Failed: []string{"2", "3"},
		Errs:   map[string]error{"2": errors.New("boom two"), "3": errors.New("boom three")},
		Labels: map[string]string{"2": "#42", "3": "#43"},
	})
	m = send(m, st)
	assert.Contains(t, m.View(), "3건 중 성공 1, 실패 2")
	assert.NotContains(t, m.View(), "#43: boom three")
	assert.True(t, m.statusErr)
	m = send(m, key("e"))
	assert.Contains(t, m.View(), "#42: boom two")
	assert.Contains(t, m.View(), "#43: boom three")
}

func TestErrorKeyWithoutErrorDoesNothing(t *testing.T) {
	m, _ := newModel(t, nil)
	before := m.View()
	m = send(m, key("e"))
	assert.Equal(t, before, m.View())
}

func TestHelpOverlay(t *testing.T) {
	m, _ := newModel(t, nil)
	m = send(m, key("?"))
	assert.Contains(t, m.View(), "stubhint")
	assert.Contains(t, m.View(), "탭 전환")
	m = send(m, key("esc"))
	assert.NotContains(t, m.View(), "탭 전환")
}

func TestBodyIsNotOverlapped(t *testing.T) {
	for _, tc := range []struct{ w, h, bodyH int }{{100, 30, 25}, {59, 30, 26}} {
		m, s := newModel(t, nil)
		s[0].fill = true
		m = send(m, tea.WindowSizeMsg{Width: tc.w, Height: tc.h})
		v := m.View()
		assert.Equal(t, [2]int{tc.w, tc.bodyH}, s[0].views[len(s[0].views)-1])
		full := 0
		for _, ln := range strings.Split(v, "\n") {
			if strings.Count(ln, "#") == tc.w {
				full++
			}
		}
		assert.Equal(t, tc.bodyH, full, "every body row keeps all %d columns", tc.w)
		assert.Equal(t, tc.h, len(strings.Split(v, "\n")))
	}
}

func TestTinyWindow(t *testing.T) {
	for _, sz := range [][2]int{{20, 5}, {0, 0}, {200, 2}, {1, 1}, {59, 30}, {100, 7}, {100, 8}} {
		m, s := newModel(t, nil)
		s[0].fill = true
		m = send(m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]},
			kit.StatusMsg{Err: errors.New("한글 오류 메시지가 아주 길게 이어집니다")})
		v := m.View()
		lines := strings.Split(v, "\n")
		if v == "" {
			lines = nil
		}
		assert.LessOrEqual(t, len(lines), sz[1], "size %v", sz)
		for _, ln := range lines {
			assert.LessOrEqual(t, lipgloss.Width(ln), sz[0], "size %v line %q", sz, ln)
		}
		for _, a := range s[0].views {
			assert.GreaterOrEqual(t, a[0], 0)
			assert.GreaterOrEqual(t, a[1], 0)
		}
		if sz[0] > 0 && sz[1] > 0 {
			bodyH := max(0, sz[1]-4)
			if sz[0] >= kit.CatMinWidth && sz[1] >= catMinHeight {
				bodyH = max(0, sz[1]-5)
			}
			assert.Equal(t, [2]int{sz[0], bodyH}, s[0].views[len(s[0].views)-1], "size %v", sz)
			if bodyH > 0 {
				full := 0
				for _, ln := range lines {
					if strings.Count(ln, "#") == sz[0] {
						full++
					}
				}
				assert.Equal(t, bodyH, full, "body rows intact at %v", sz)
			}
		}
		if sz[0] == 20 {
			assert.NotContains(t, v, `/\_/\`)
		}
	}
	m, _ := newModel(t, nil)
	assert.Contains(t, m.View(), `/\_/\`, "cat shows at 100x30")
}

// gitSub returns the git subcommand of a hardened ops call (after "-C <dir>").
func gitSub(call []string) string {
	for i, a := range call {
		if a == "-C" && i+2 < len(call) {
			return call[i+2]
		}
	}
	return ""
}

func gitReply(call []string) ([]byte, error) {
	switch gitSub(call) {
	case "rev-parse":
		return []byte("feat\n"), nil
	case "rev-list":
		return []byte("1\t2\n"), nil
	}
	return nil, nil
}

// runInit executes Init and feeds the resulting messages back into the model.
func runInit(t *testing.T, m Model) Model {
	t.Helper()
	var drain func(cmd tea.Cmd)
	drain = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				drain(c)
			}
		case nil:
		default:
			nm, next := m.Update(msg)
			m = nm.(Model)
			drain(next)
		}
	}
	drain(m.Init())
	return m
}

func TestHeaderWithUpstream(t *testing.T) {
	m, s := newModel(t, &cmdrun.Fake{Reply: func(c []string) ([]byte, error) { return gitReply(c) }})
	m = runInit(t, m)
	assert.Equal(t, 1, s[0].activated)
	v := m.View()
	assert.Contains(t, v, "o/r")
	assert.Contains(t, v, "feat ↑2 ↓1")
}

func TestHeaderNoUpstream(t *testing.T) {
	m, _ := newModel(t, &cmdrun.Fake{Reply: func(c []string) ([]byte, error) {
		if gitSub(c) == "rev-list" {
			return nil, &cmdrun.Error{ExitCode: 128}
		}
		return gitReply(c)
	}})
	m = runInit(t, m)
	assert.Contains(t, m.View(), "upstream 없음")
}

func TestStartupFailureShowsStatusAndKeepsWorking(t *testing.T) {
	m, _ := newModel(t, &cmdrun.Fake{Reply: func([]string) ([]byte, error) {
		return nil, &cmdrun.Error{ExitCode: 128, Stderr: "fatal: boom"}
	}})
	m = runInit(t, m)
	assert.Contains(t, m.View(), "fatal: boom")
	m = send(m, key("2"))
	assert.Equal(t, 1, m.active)
}

func TestCIFailedLookup(t *testing.T) {
	ghFake := &cmdrun.Fake{Reply: func([]string) ([]byte, error) {
		return []byte(`[{"databaseId":1,"number":1,"displayTitle":"t","workflowName":"w","headBranch":"feat","event":"push","status":"completed","conclusion":"failure","createdAt":"2026-01-01T00:00:00Z"}]`), nil
	}}
	m, _ := newModel(t, &cmdrun.Fake{Reply: func(c []string) ([]byte, error) { return gitReply(c) }})
	m.deps.GH = &gh.Client{R: ghFake}
	m = runInit(t, m)
	assert.True(t, m.ciFailed)
	require.Len(t, ghFake.Calls(), 1)
	assert.Contains(t, ghFake.Calls()[0], "feat")
}

func TestDetachedHeadSkipsCI(t *testing.T) {
	ghFake := &cmdrun.Fake{}
	m, _ := newModel(t, &cmdrun.Fake{Reply: func(c []string) ([]byte, error) {
		if gitSub(c) == "rev-parse" {
			return []byte("HEAD\n"), nil
		}
		return nil, nil
	}})
	m.deps.GH = &gh.Client{R: ghFake}
	m = runInit(t, m)
	assert.Empty(t, ghFake.Calls())
	assert.Contains(t, m.View(), "HEAD")
}

func TestSuccessWindow(t *testing.T) {
	m, _ := newModel(t, nil)
	nm, cmd := m.Update(kit.StatusMsg{Text: "완료"})
	m = nm.(Model)
	require.NotNil(t, cmd)
	assert.True(t, m.justSucceeded)
	assert.Contains(t, m.View(), "^.^")
	m = send(m, successExpiredMsg{gen: m.succGen - 1})
	assert.True(t, m.justSucceeded, "a stale tick does not end the window")
	m = send(m, successExpiredMsg{gen: m.succGen})
	assert.False(t, m.justSucceeded)
	assert.NotContains(t, m.View(), "^.^")
	assert.Contains(t, m.View(), "완료")
}

func TestBranchChangedReloadsHeader(t *testing.T) {
	branch := "one"
	m, _ := newModel(t, &cmdrun.Fake{Reply: func(c []string) ([]byte, error) {
		if gitSub(c) == "rev-parse" {
			return []byte(branch + "\n"), nil
		}
		return nil, &cmdrun.Error{ExitCode: 1}
	}})
	m = runInit(t, m)
	assert.Contains(t, m.View(), "one")
	branch = "two"
	nm, cmd := m.Update(kit.BranchChangedMsg{})
	m = nm.(Model)
	require.NotNil(t, cmd)
	hm := cmd()
	require.IsType(t, headerMsg{}, hm)
	m = send(m, hm)
	assert.Contains(t, m.View(), "two")
}

func TestConfirmHintDescribesEnter(t *testing.T) {
	m, _ := newModel(t, nil)
	m = send(m, kit.ConfirmRequest{Prompt: "정말?"})
	v := m.View()
	assert.Contains(t, v, "y 실행")
	assert.Contains(t, v, "enter 선택한 버튼")
	assert.Contains(t, v, "n/esc 취소")
	assert.NotContains(t, v, "enter 확인")
}

const droppedText = "확인 창을 열 수 없어 작업을 취소했습니다"

func TestLateConfirmDoesNotReplaceOpenDialog(t *testing.T) {
	m, _ := newModel(t, nil)
	runs := 0
	first := kit.ConfirmRequest{Prompt: "첫 확인", Tab: "A"}
	late := kit.ConfirmRequest{Prompt: "늦은 확인", Tab: "A", Run: func(int, bool) tea.Cmd { runs++; return nil }}
	m = send(m, first, late)
	v := m.View()
	assert.Contains(t, v, "첫 확인")
	assert.NotContains(t, v, "늦은 확인")
	assert.Contains(t, v, droppedText)
	assert.True(t, m.statusErr)
	m = send(m, key("y"))
	assert.Nil(t, m.confirm)
	assert.Zero(t, runs, "the dropped request never runs")
}

func TestConfirmDroppedWhileTabCapturesInput(t *testing.T) {
	m, s := newModel(t, nil)
	s[0].captures = true
	runs := 0
	m = send(m, kit.ConfirmRequest{Prompt: "늦은 확인", Tab: "A", Run: func(int, bool) tea.Cmd { runs++; return nil }})
	assert.Nil(t, m.confirm)
	assert.Contains(t, m.View(), droppedText)
	m = send(m, key("y"))
	assert.Equal(t, 1, s[0].keys(), "y goes to the typing tab")
	assert.Zero(t, runs)
}

func TestConfirmDroppedFromInactiveTab(t *testing.T) {
	m, _ := newModel(t, nil)
	runs := 0
	m = send(m, kit.ConfirmRequest{Prompt: "다른 탭", Tab: "B", Run: func(int, bool) tea.Cmd { runs++; return nil }})
	assert.Nil(t, m.confirm)
	assert.Contains(t, m.View(), droppedText)
	m = send(m, key("y"))
	assert.Zero(t, runs)

	m = send(m, kit.ConfirmRequest{Prompt: "이 탭", Tab: "A"})
	require.NotNil(t, m.confirm, "a request from the active tab opens")
	assert.Contains(t, m.View(), "이 탭")
}
