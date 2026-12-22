package code

import (
	"context"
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
	"github.com/hillfolk/asciicat/internal/i18n"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

const us = "\x1f"

// refs is the for-each-ref fixture: current main, a feature branch, one in
// another worktree, and one remote-only branch.
func refs() string {
	return strings.Join([]string{
		"refs/heads/main" + us + "origin/main" + us + "*" + us + "/repo" + us + "main subject",
		"refs/heads/feat/x" + us + "" + us + " " + us + "" + us + "feat subject",
		"refs/heads/wt" + us + "" + us + " " + us + "/other/wt" + us + "wt subject",
		"refs/remotes/origin/only-remote" + us + "" + us + " " + us + "" + us + "remote subject",
	}, "\n") + "\n"
}

const logOut = "abc1234" + us + "first commit" + us + "2 hours ago\n" + "def5678" + us + "second commit" + us + "3 hours ago\n"

type env struct {
	t     *tab
	f     *cmdrun.Fake
	root  string
	mu    sync.Mutex
	reply func(call string) (string, error)
	info  *gitinfo.Info
	gerr  error
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{root: t.TempDir()}
	e.info = &gitinfo.Info{
		Status:  []gitinfo.FileStatus{{Code: " M", Path: "a.go"}, {Code: "??", Path: "new.txt"}, {Code: "R ", Path: "moved.go", OldPath: "old.go"}, {Code: " M", Path: "한글.txt"}, {Code: " M", Path: "bad?.txt", Unsafe: true}},
		Commits: []gitinfo.Commit{{Hash: "abc1234", Subject: "first commit", When: "2 hours ago"}, {Hash: "def5678", Subject: "second commit", When: "3 hours ago"}},
		Tracked: []string{"a.go", "dir/b.go", "my file.txt"},
	}
	e.reply = func(call string) (string, error) {
		switch {
		case strings.Contains(call, "for-each-ref"):
			return refs(), nil
		case strings.Contains(call, " log "):
			return logOut, nil
		case strings.Contains(call, " show "):
			return "commit abc1234\n\n a.go | 1 +\n\ndiff --git a/a.go b/a.go\n@@ -1 +1 @@\n-old\n+SHOW-LINE\n", nil
		case strings.Contains(call, " diff "):
			return "diff --git a/a.go b/a.go\n@@ -1 +1 @@\n-old\n+DIFF-LINE\n", nil
		case strings.Contains(call, "rev-parse --abbrev-ref HEAD"):
			return "feat/x\n", nil
		case strings.Contains(call, "rev-list"):
			return "0\t3\n", nil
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
		Git:  &gitinfo.Ops{R: e.f, Dir: "d"},
		Root: e.root,
	}
	e.t = New(d).(*tab)
	e.t.gather = func(context.Context, string) (*gitinfo.Info, error) {
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.info, e.gerr
	}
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

func drain(t *testing.T, tb kit.Tab, cmd tea.Cmd) []tea.Msg {
	t.Helper()
	var seen []tea.Msg
	queue := []tea.Cmd{cmd}
	for steps := 0; len(queue) > 0; steps++ {
		require.Less(t, steps, 100, "drain did not settle")
		c := queue[0]
		queue = queue[1:]
		for _, m := range flatten(c) {
			seen = append(seen, m)
			_, next := tb.Update(m)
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

func (e *env) view(w, h int) string { return ansi.Strip(e.t.View(w, h)) }

// selectBranch moves the cursor in the branch section to the named branch.
func (e *env) selectBranch(t *testing.T, name string) {
	t.Helper()
	for i := 0; i < 10; i++ {
		if r, ok := e.t.list.Selected(); ok && r.ID == name {
			return
		}
		e.press(t, "j")
	}
	t.Fatalf("branch %s not found", name)
}

func TestActivateLoadsOnce(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.load(t)
	assert.Equal(t, 1, e.count("for-each-ref"))
	v := e.view(120, 20)
	assert.Contains(t, v, "브랜치 (4)")
	assert.Contains(t, v, "* main")
	assert.Contains(t, v, "feat/x")
	assert.Contains(t, v, "origin/only-remote")
	assert.Contains(t, v, "+ wt")
	assert.NotContains(t, v, "(워크트리:")
}

// statusReply answers `git status --short` with out and err, and everything
// else like the default fixture.
func (e *env) statusReply(out string, err error) {
	base := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "status --short") {
			return out, err
		}
		return base(call)
	})
}

func TestBranchDetailShowsWorktreeChanges(t *testing.T) {
	e := newEnv(t)
	e.statusReply(" M a.go\n?? n.txt\n", nil)
	e.load(t)

	// the current branch reads the open worktree
	assert.Equal(t, 1, e.count("-C "+e.root+" status --short"))
	v := e.view(120, 20)
	assert.Contains(t, v, "워크트리  "+e.root[:20]) // the temp path is wider than the pane
	assert.Contains(t, v, "커밋하지 않은 변경 (2)")

	e.selectBranch(t, "wt")
	v = e.view(120, 20)
	assert.Equal(t, 1, e.count("-C /other/wt status --short"))
	assert.Contains(t, v, "워크트리  /other/wt")
	assert.Contains(t, v, "커밋하지 않은 변경 (2)")
	assert.Contains(t, v, " M a.go")
	assert.Contains(t, v, "?? n.txt")
	assert.Contains(t, v, "최근 커밋")
	assert.Contains(t, v, "first commit")
}

func TestBranchDetailWithoutWorktreeShowsOnlyCommits(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.selectBranch(t, "feat/x")
	assert.Equal(t, 1, e.count("status --short"), "only the current branch's worktree was read")
	for _, name := range []string{"feat/x", "origin/only-remote"} {
		e.selectBranch(t, name)
		v := e.view(120, 20)
		assert.Contains(t, v, "first commit", name)
		assert.NotContains(t, v, "최근 커밋", name)
		assert.NotContains(t, v, "커밋하지 않은 변경", name)
	}
}

func TestBranchDetailSanitizesWorktreePath(t *testing.T) {
	e := newEnv(t)
	e.t.d.Root = "/repo/\x1b[31mevil"
	e.load(t)
	lines := e.t.content[detailKey(secBranch, "main")]
	require.NotEmpty(t, lines)
	assert.NotContains(t, lines[0], "\x1b")
	assert.Contains(t, lines[0], "evil")
	assert.Equal(t, 1, e.count("-C /repo/\x1b[31mevil status --short"), "git still gets the real path")
}

func TestBranchDetailCleanWorktree(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.selectBranch(t, "wt")
	v := e.view(120, 20)
	assert.Contains(t, v, "커밋하지 않은 변경 없음")
	assert.Contains(t, v, "first commit")
}

func TestBranchDetailStatusErrorKeepsCommits(t *testing.T) {
	e := newEnv(t)
	e.statusReply("", errors.New("fatal: cannot change to '/other/wt'"))
	e.load(t)
	e.selectBranch(t, "wt")
	v := e.view(120, 20)
	assert.Contains(t, v, "변경을 읽지 못했습니다")
	assert.Contains(t, v, "first commit")
}

func TestSectionsCycle(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	assert.Contains(t, e.view(120, 20), "브랜치 (4)")
	e.press(t, "l")
	assert.Contains(t, e.view(120, 20), "변경 파일 (5)")
	e.press(t, "l")
	assert.Contains(t, e.view(120, 20), "커밋 (2)")
	e.press(t, "l")
	assert.Contains(t, e.view(120, 20), "파일 (3)")
	e.press(t, "l")
	assert.Contains(t, e.view(120, 20), "워크트리 (")
	e.press(t, "l")
	assert.Contains(t, e.view(120, 20), "그래프 (")
	e.press(t, "l")
	assert.Contains(t, e.view(120, 20), "브랜치 (4)")
	e.press(t, "h")
	assert.Contains(t, e.view(120, 20), "그래프 (")
	e.press(t, "h")
	assert.Contains(t, e.view(120, 20), "워크트리 (")
	e.press(t, "h")
	assert.Contains(t, e.view(120, 20), "파일 (3)")
	// h/l also switch the section while the detail has focus
	e.press(t, "h")
	e.press(t, "enter")
	e.press(t, "l")
	assert.Contains(t, e.view(120, 20), "파일 (3)")
}

func TestDetailPerSection(t *testing.T) {
	e := newEnv(t)
	writeFile(t, e.root, "new.txt", "hello\n\tworld\n")
	writeFile(t, e.root, "dir/b.go", "package b\n")
	e.load(t)
	assert.Contains(t, e.view(120, 20), "first commit") // branch detail: Ops.Log
	assert.Equal(t, 1, e.count("log -n 10"))

	e.press(t, "l") // 변경 파일: " M a.go" -> diff
	v := e.view(120, 20)
	assert.Contains(t, v, "DIFF-LINE")
	assert.Equal(t, 1, e.count("diff --no-color"))

	e.press(t, "j") // "??" -> file content, no diff
	v = e.view(120, 20)
	assert.Contains(t, v, "hello")
	assert.Equal(t, 1, e.count("diff --no-color"))

	e.press(t, "j") // rename: new path
	assert.Contains(t, e.f.Calls()[len(e.f.Calls())-1], "moved.go")

	e.press(t, "l") // 커밋 -> show
	assert.Contains(t, e.view(120, 20), "SHOW-LINE")

	e.press(t, "l") // 파일 with line numbers
	e.press(t, "j")
	v = e.view(120, 20)
	assert.Contains(t, v, "  1 package b")
}

func TestCommitShowCachedUntilNever(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "l")
	e.press(t, "l")
	assert.Equal(t, 1, e.count(" show "))
	e.press(t, "j")
	e.press(t, "k")
	assert.Equal(t, 2, e.count(" show "), "two commits, each shown once")
	e.press(t, "r")
	e.press(t, "j")
	e.press(t, "k")
	assert.Equal(t, 2, e.count(" show "), "show results survive a reload")
}

func TestDiffNotCachedAcrossReload(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "l")
	assert.Equal(t, 1, e.count("diff --no-color"))
	e.press(t, "r")
	assert.Equal(t, 2, e.count("diff --no-color"))
}

func TestStaleDetailIgnored(t *testing.T) {
	e := newEnv(t)
	writeFile(t, e.root, "new.txt", "NEW-FILE-BODY\n")
	e.load(t)
	e.press(t, "l")
	// request the diff for a.go but do not deliver it yet
	e.t.content = map[string][]string{}
	e.t.failed = map[string]bool{}
	_, cmd := e.t.Update(key("r"))
	pending := flatten(cmd)
	var late []tea.Msg
	for _, m := range pending {
		if _, ok := m.(detailMsg); ok {
			late = append(late, m)
			continue
		}
		_, c := e.t.Update(m)
		for _, m2 := range flatten(c) {
			if _, ok := m2.(detailMsg); ok {
				late = append(late, m2)
			}
		}
	}
	e.press(t, "j") // selection moves to new.txt
	for _, m := range late {
		e.t.Update(m)
	}
	v := e.view(120, 20)
	assert.NotContains(t, v, "DIFF-LINE", "a late result must not render under another selection")
	assert.Contains(t, v, "NEW-FILE-BODY")
}

func TestSwitchLocalAndRemote(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.selectBranch(t, "feat/x")
	msgs := e.press(t, "s")
	assert.Equal(t, 1, e.count("-C d switch feat/x"))
	_, ok := find[kit.BranchChangedMsg](msgs)
	assert.True(t, ok)

	e.selectBranch(t, "origin/only-remote")
	msgs = e.press(t, "s")
	assert.Equal(t, 1, e.count("-C d switch --track origin/only-remote"))
	_, ok = find[kit.BranchChangedMsg](msgs)
	assert.True(t, ok)
}

func TestSwitchRefusedForCurrentAndWorktree(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.selectBranch(t, "main")
	msgs := e.press(t, "s")
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	require.Error(t, st.Err)
	assert.Contains(t, st.Err.Error(), "이미 체크아웃된 브랜치입니다")

	e.selectBranch(t, "wt")
	msgs = e.press(t, "s")
	st, ok = find[kit.StatusMsg](msgs)
	require.True(t, ok)
	require.Error(t, st.Err)
	assert.Contains(t, st.Err.Error(), "다른 워크트리에 체크아웃되어 있습니다: /other/wt")
	assert.Equal(t, 0, e.count(" switch "))
	_, changed := find[kit.BranchChangedMsg](msgs)
	assert.False(t, changed)
}

func TestSwitchDirtyTreeErrorShown(t *testing.T) {
	e := newEnv(t)
	base := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, " switch ") {
			return "", &cmdrun.Error{Name: "git", Args: []string{"switch"}, ExitCode: 1,
				Stderr: "error: Your local changes to the following files would be overwritten by checkout:\n\ta.go\nAborting\n"}
		}
		return base(call)
	})
	e.load(t)
	e.selectBranch(t, "feat/x")
	msgs := e.press(t, "s")
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	require.Error(t, st.Err)
	first, _, _ := strings.Cut(st.Err.Error(), "\n")
	assert.Equal(t, "error: Your local changes to the following files would be overwritten by checkout:", first)
	assert.Equal(t, 0, e.count("stash"))
	_, changed := find[kit.BranchChangedMsg](msgs)
	assert.False(t, changed)
}

// confirmFor presses k and returns the confirm request it ends in (the push
// prompt goes through the tab's prepMsg first).
func confirmFor(t *testing.T, e *env, k string) kit.ConfirmRequest {
	t.Helper()
	msgs := e.press(t, k)
	req, ok := find[kit.ConfirmRequest](msgs)
	require.True(t, ok, "%#v", msgs)
	return req
}

func TestPushConfirmWithUpstream(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	req := confirmFor(t, e, "P")
	assert.Equal(t, "feat/x 를 push 합니다 (↑3)", req.Prompt)
	assert.Equal(t, 0, e.count(" push"))
	msgs := drain(t, e.t, req.Run(0, false))
	assert.Equal(t, 1, e.count("-C d push"))
	assert.Equal(t, 0, e.count("--set-upstream"))
	_, ok := find[kit.StatusMsg](msgs)
	assert.True(t, ok)
	assert.GreaterOrEqual(t, e.count("for-each-ref"), 2, "reload after push")
}

func TestPushConfirmWithoutUpstream(t *testing.T) {
	e := newEnv(t)
	base := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "rev-list") {
			return "", &cmdrun.Error{Name: "git", ExitCode: 128, Stderr: "fatal: no upstream configured"}
		}
		return base(call)
	})
	e.load(t)
	req := confirmFor(t, e, "P")
	assert.Equal(t, "feat/x 를 origin 에 새로 push 합니다 (--set-upstream)", req.Prompt)
	assert.Equal(t, 0, e.count(" push"))
	drain(t, e.t, req.Run(0, false))
	assert.Equal(t, 1, e.count("-C d push --set-upstream origin feat/x"))
}

func TestPushDetachedRefused(t *testing.T) {
	e := newEnv(t)
	base := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "rev-parse --abbrev-ref HEAD") {
			return "HEAD\n", nil
		}
		return base(call)
	})
	e.load(t)
	msgs := e.press(t, "P")
	_, isConfirm := find[kit.ConfirmRequest](msgs)
	assert.False(t, isConfirm)
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok, "%#v", msgs)
	require.Error(t, st.Err)
	assert.Contains(t, st.Err.Error(), "브랜치를 체크아웃한 상태에서 push 하세요")
	assert.False(t, e.t.Loading(), "a refused prompt clears the busy flag")
	assert.Equal(t, 0, e.count(" push"))
}

func TestPullNoConfirm(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	_, cmd := e.t.Update(key("p"))
	msgs := drain(t, e.t, cmd)
	_, confirm := find[kit.ConfirmRequest](msgs)
	assert.False(t, confirm)
	assert.Equal(t, 1, e.count("-C d pull --ff-only"))
	_, ok := find[kit.BranchChangedMsg](msgs)
	assert.True(t, ok)
}

func TestReloadOnBranchChanged(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	before := e.count("for-each-ref")
	drain(t, e.t, func() tea.Msg { return nil })
	_, cmd := e.t.Update(kit.BranchChangedMsg{})
	drain(t, e.t, cmd)
	assert.Equal(t, before+1, e.count("for-each-ref"))
}

func TestOpenInBrowser(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "o")
	assert.Equal(t, 1, e.count("browse"))
}

func TestEmptyRepoSections(t *testing.T) {
	e := newEnv(t)
	e.info = &gitinfo.Info{}
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "for-each-ref") {
			return "refs/heads/main" + us + us + "*" + us + us + "s\n", nil
		}
		return "", nil
	})
	e.load(t)
	wants := []string{"브랜치 (1)", "변경 없음", "커밋 없음", "파일 없음"}
	for i, w := range wants {
		assert.Contains(t, e.view(100, 10), w)
		e.press(t, "enter")
		e.press(t, "esc")
		e.press(t, "j")
		e.press(t, "k")
		if i < len(wants)-1 {
			e.press(t, "l")
		}
	}
}

func TestEscSteps(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "enter")
	assert.True(t, e.t.focusDetail)
	e.press(t, "esc")
	assert.False(t, e.t.focusDetail)
	// filter first
	e.press(t, "/")
	assert.True(t, e.t.CapturesInput())
	e.press(t, "esc")
	assert.False(t, e.t.CapturesInput())
}

func TestListLoadErrorShown(t *testing.T) {
	e := newEnv(t)
	e.gerr = errors.New("boom")
	e.info = &gitinfo.Info{Err: e.gerr}
	e.setReply(func(string) (string, error) { return "", nil })
	msgs := drain(t, e.t, e.t.Activate())
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Error(t, st.Err)
}

func TestViewDimensions(t *testing.T) {
	e := newEnv(t)
	writeFile(t, e.root, "new.txt", strings.Repeat("긴줄", 80)+"\n")
	e.load(t)
	sizes := [][2]int{{0, 0}, {0, 5}, {1, 1}, {20, 5}, {40, 3}, {99, 12}, {100, 12}, {120, 30}}
	for sec := 0; sec < 4; sec++ {
		for _, focus := range []bool{false, true} {
			if focus {
				e.press(t, "enter")
			}
			for _, s := range sizes {
				w, h := s[0], s[1]
				out := e.t.View(w, h)
				lines := strings.Split(out, "\n")
				if h == 0 {
					assert.Equal(t, "", out)
					continue
				}
				require.Len(t, lines, h, "section %d size %v", sec, s)
				for _, l := range lines {
					assert.LessOrEqual(t, lipgloss.Width(l), w, "section %d size %v", sec, s)
				}
			}
			e.press(t, "esc")
		}
		e.press(t, "l")
	}
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
}

func TestKoreanAndSpacedPaths(t *testing.T) {
	e := newEnv(t)
	writeFile(t, e.root, "my file.txt", "SPACED-BODY\n")
	e.load(t)
	e.press(t, "l")
	for i := 0; i < 3; i++ {
		e.press(t, "j") // a.go, new.txt, moved.go, 한글.txt
	}
	last := e.f.Calls()[len(e.f.Calls())-1]
	assert.Equal(t, []string{"한글.txt"}, last[len(last)-1:])
	assert.Contains(t, strings.Join(last, " "), "diff")
	assert.Contains(t, strings.Join(last, " "), "-- 한글.txt")

	e.press(t, "l")
	e.press(t, "l")
	e.press(t, "G")
	assert.Contains(t, e.view(120, 20), "SPACED-BODY")
}

func TestUnsafePathRefused(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "l")
	before := e.count("diff --no-color")
	msgs := e.press(t, "G") // the last changed file has a control character in its name
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Contains(t, st.Err.Error(), "제어 문자가 포함된 경로는 열 수 없습니다")
	assert.Equal(t, before, e.count("diff --no-color"), "no diff for the unsafe path")
}

func TestRemoteBranchRowIsDimWithPlainText(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	for _, r := range e.t.rows() {
		assert.Equal(t, ansi.Strip(r.Text), r.Text, "row text is plain")
		assert.Equal(t, r.ID == "origin/only-remote", r.Dim, r.ID)
	}
}

func TestMarkKeysWorkOnlyInTheBranchSection(t *testing.T) {
	var l kit.List
	l.SetRows([]kit.Row{{ID: "a", Text: "a"}})
	assert.False(t, l.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}))
	assert.False(t, l.Update(tea.KeyMsg{Type: tea.KeyCtrlA}))
	assert.Empty(t, l.Marked())
	tb := New(kit.Deps{}).(*tab)
	assert.True(t, tb.list.Markable, "branches can be marked for a bulk delete")
	for sec := secChanged; sec < numSections; sec++ {
		tb.setSection(sec)
		assert.False(t, tb.list.Markable, "section %d", sec)
	}
}

func TestEnglish(t *testing.T) {
	i18n.Set(i18n.En)
	t.Cleanup(func() { i18n.Set(i18n.Ko) })
	e := newEnv(t)
	e.statusReply(" M a.go\n", nil)
	e.load(t)

	assert.Equal(t, "Code", e.t.Name())
	v := e.view(120, 20)
	assert.Contains(t, v, "Branches (4)")
	assert.Contains(t, v, "Uncommitted changes (1)")
	assert.Contains(t, v, "Recent commits")
	for _, r := range v {
		require.False(t, r >= 0xAC00 && r <= 0xD7A3, "Korean left in the English view:\n%s", v)
	}

	req := confirmFor(t, e, "P")
	assert.Equal(t, "Push feat/x (↑3)", req.Prompt)
	assert.Equal(t, e.t.Name(), req.Tab, "the root matches a confirm request by the tab's name")

	e.selectBranch(t, "wt")
	msgs := e.press(t, "s")
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Equal(t, "Checked out in another worktree: /other/wt", st.Err.Error())
}
