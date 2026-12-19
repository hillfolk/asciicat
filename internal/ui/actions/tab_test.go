package actions

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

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

func runJSON(id, number int, title, wf, status, conclusion string) string {
	return fmt.Sprintf(`{"databaseId":%d,"number":%d,"displayTitle":%q,"workflowName":%q,"headBranch":"main","event":"push","status":%q,"conclusion":%q,"createdAt":"2026-01-02T03:04:05Z"}`,
		id, number, title, wf, status, conclusion)
}

// listJSON: 9 failed, 10 succeeded, 11 running.
var listJSON = "[" + strings.Join([]string{
	runJSON(9, 5, "Fix bug", "CI", "completed", "failure"),
	runJSON(10, 6, "Add thing", "Deploy", "completed", "success"),
	runJSON(11, 7, "WIP", "CI", "in_progress", ""),
}, ",") + "]"

func jobsJSON(run string) string {
	return `{"jobs":[{"databaseId":` + run + `1,"name":"build-` + run + `","status":"completed","conclusion":"failure"},` +
		`{"databaseId":` + run + `2,"name":"test-` + run + `","status":"completed","conclusion":"success"}]}`
}

const workflowsJSON = `[{"id":71,"name":"CI","path":".github/workflows/ci.yml","state":"active"},` +
	`{"id":72,"name":"Release","path":".github/workflows/rel.yml","state":"active"},` +
	`{"id":73,"name":"Old","path":".github/workflows/old.yml","state":"disabled_manually"}]`

// tickProbe stands in for the real tea.Tick so tests never wait.
type tickProbe struct{ gen int }

type env struct {
	t     kit.Tab
	f     *cmdrun.Fake
	mu    sync.Mutex
	reply func(call string) (string, error)
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{}
	e.reply = func(call string) (string, error) {
		switch {
		case strings.Contains(call, "run list"):
			return listJSON, nil
		case strings.Contains(call, "--json jobs"):
			for _, id := range []string{"9", "10", "11"} {
				if strings.Contains(call, "run view "+id+" ") {
					return jobsJSON(id), nil
				}
			}
		case strings.Contains(call, "--log-failed"):
			return "FAILED-LOG-LINE\n", nil
		case strings.Contains(call, "--log"):
			return "FULL-LOG-LINE\n", nil
		case strings.Contains(call, "workflow list"):
			return workflowsJSON, nil
		case strings.Contains(call, "rev-parse"):
			return "main\n", nil
		case strings.Contains(call, "rev-list"):
			return "0\t0\n", nil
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
		Repo: gh.Repo{DefaultBranch: "main"},
	}
	e.t = New(d)
	e.t.(*tab).tick = func(gen int) tea.Cmd { return func() tea.Msg { return tickProbe{gen} } }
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

// withList replaces the run list answer, keeping everything else.
func (e *env) withList(list string) {
	prev := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "run list") {
			return list, nil
		}
		return prev(call)
	})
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

func (e *env) load(t *testing.T) []tea.Msg {
	t.Helper()
	return drain(t, e.t, e.t.Activate())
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
	msgs := e.press(t, k)
	req, ok := find[kit.ConfirmRequest](msgs)
	require.True(t, ok, "%#v", msgs)
	return req
}

// inject delivers a tick of the generation the probe reported.
func (e *env) inject(t *testing.T, gen int) []tea.Msg {
	t.Helper()
	_, cmd := e.t.Update(tickMsg{gen: gen})
	return drain(t, e.t, cmd)
}

func TestActivateLoadsOnce(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	drain(t, e.t, e.t.Activate())
	assert.Equal(t, 1, e.count("run list"))
	v := e.t.View(100, 20)
	assert.Contains(t, v, "CI · Fix bug")
	assert.Contains(t, v, "Deploy · Add thing")
}

func TestRowMarks(t *testing.T) {
	e := newEnv(t)
	e.withList("[" + strings.Join([]string{
		runJSON(1, 1, "a", "W", "completed", "success"),
		runJSON(2, 2, "b", "W", "completed", "failure"),
		runJSON(3, 3, "c", "W", "queued", ""),
		runJSON(4, 4, "d", "W", "completed", "cancelled"),
		runJSON(5, 5, "e", "W", "completed", "skipped"),
	}, ",") + "]")
	e.load(t)
	lines := strings.Split(ansi.Strip(e.t.View(60, 12)), "\n")
	got := map[string]string{}
	for _, ln := range lines {
		for _, n := range []string{"W · a", "W · b", "W · c", "W · d", "W · e"} {
			if strings.Contains(ln, n) {
				got[n] = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(ln[strings.Index(ln, n)+len(n):]), "│")) // "│" is the panel border
			}
		}
	}
	assert.Equal(t, map[string]string{"W · a": "✓", "W · b": "✗", "W · c": "●", "W · d": "-", "W · e": "-"}, got)
}

func TestEmptyList(t *testing.T) {
	e := newEnv(t)
	e.withList("[]")
	e.load(t)
	assert.Contains(t, e.t.View(100, 20), "실행 없음")
	before := len(e.f.Calls())
	for _, k := range []string{"enter", "R", "x", "o", "j", "k"} {
		msgs := e.press(t, k)
		_, isConfirm := find[kit.ConfirmRequest](msgs)
		assert.False(t, isConfirm, k)
	}
	assert.Equal(t, before, len(e.f.Calls()))
}

func TestStaleDetailIgnored(t *testing.T) {
	e := newEnv(t)
	msgs := flatten(e.t.Activate())
	require.Len(t, msgs, 1)
	_, c9 := e.t.Update(msgs[0])
	pending9 := flatten(c9)
	require.NotEmpty(t, pending9)

	_, c10 := e.t.Update(key("j"))
	for _, m := range flatten(c10) {
		e.t.Update(m)
	}
	for _, m := range pending9 {
		e.t.Update(m)
	}
	v := e.t.View(120, 30)
	assert.Contains(t, v, "build-10")
	assert.NotContains(t, v, "build-9")

	calls := e.count("run view 9 ")
	e.press(t, "k")
	assert.Contains(t, e.t.View(120, 30), "build-9")
	assert.Equal(t, calls, e.count("run view 9 "), "completed run's jobs are cached")
}

func TestErrorKeepsList(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.setReply(func(string) (string, error) { return "", errors.New("network down") })
	msgs := e.press(t, "r")
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Error(t, st.Err)
	assert.Contains(t, e.t.View(100, 20), "Fix bug")
}

func TestFilterCycles(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "f")
	assert.Equal(t, 1, e.count("--branch main"))
	assert.Contains(t, e.t.View(100, 20), "현재 브랜치")
	e.press(t, "f")
	assert.Equal(t, 1, e.count("--status failure"))
	assert.Contains(t, e.t.View(100, 20), "실패")
	e.press(t, "f")
	assert.Equal(t, 4, e.count("run list"))
	assert.Equal(t, 1, e.count("--branch main"), "the third press went back to all")
	assert.Equal(t, 1, e.count("--status failure"))
	assert.Contains(t, e.t.View(100, 20), "전체")
}

func TestBranchFilterDetachedHeadKeepsList(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "rev-parse") {
			return "HEAD\n", nil
		}
		return listJSON, nil
	})
	lists := e.count("run list")
	msgs := e.press(t, "f")
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Error(t, st.Err)
	assert.Equal(t, lists, e.count("run list"), "no gh call with a made-up branch")
	v := e.t.View(100, 20)
	assert.Contains(t, v, "Fix bug")
	assert.Contains(t, v, "전체", "the filter did not move")
}

func TestAutoRefreshOnlyWhileActiveRuns(t *testing.T) {
	e := newEnv(t)
	msgs := e.load(t)
	probe, ok := find[tickProbe](msgs)
	require.True(t, ok, "an in_progress run schedules a tick")
	_, dup := find[tickProbe](msgs[indexOf(msgs, probe)+1:])
	assert.False(t, dup, "one tick at most")

	lists := e.count("run list")
	msgs = e.inject(t, probe.gen)
	assert.Equal(t, lists+1, e.count("run list"))
	_, again := find[tickProbe](msgs)
	assert.True(t, again, "still active: next tick scheduled")

	// All completed now.
	e.withList("[" + runJSON(9, 5, "Fix bug", "CI", "completed", "failure") + "]")
	probe, _ = find[tickProbe](msgs)
	msgs = e.inject(t, probe.gen)
	_, again = find[tickProbe](msgs)
	assert.False(t, again, "no active run: no next tick")
	lists = e.count("run list")
	e.inject(t, probe.gen)
	assert.Equal(t, lists, e.count("run list"), "a tick with nothing active does not reload")
}

func indexOf(msgs []tea.Msg, m tea.Msg) int {
	for i := range msgs {
		if msgs[i] == m {
			return i
		}
	}
	return -1
}

func TestNoRefreshWhenHidden(t *testing.T) {
	e := newEnv(t)
	msgs := e.load(t)
	probe, _ := find[tickProbe](msgs)
	e.t.Deactivate()
	lists := e.count("run list")
	out := e.inject(t, probe.gen)
	assert.Equal(t, lists, e.count("run list"))
	_, scheduled := find[tickProbe](out)
	assert.False(t, scheduled)
}

func TestReactivateResumesTicks(t *testing.T) {
	e := newEnv(t)
	msgs := e.load(t)
	old, _ := find[tickProbe](msgs)
	e.t.Deactivate()
	back := drain(t, e.t, e.t.Activate())
	fresh, ok := find[tickProbe](back)
	require.True(t, ok)
	assert.NotEqual(t, old.gen, fresh.gen)
	lists := e.count("run list")
	e.inject(t, old.gen)
	assert.Equal(t, lists, e.count("run list"), "a tick from before Deactivate is ignored")
	e.inject(t, fresh.gen)
	assert.Equal(t, lists+1, e.count("run list"))
}

func TestTickSkippedWhileLoading(t *testing.T) {
	e := newEnv(t)
	msgs := e.load(t)
	probe, _ := find[tickProbe](msgs)
	_, cmd := e.t.Update(key("r")) // list load now in flight, not delivered
	pending := flatten(cmd)
	lists := e.count("run list")
	e.inject(t, probe.gen)
	assert.Equal(t, lists, e.count("run list"), "skipped while a load is in flight")
	out := drain(t, e.t, func() tea.Msg { return tea.BatchMsg(msgCmds(pending)) })
	_, ok := find[tickProbe](out)
	assert.True(t, ok, "the load's own result schedules the next tick")
}

func msgCmds(msgs []tea.Msg) []tea.Cmd {
	out := make([]tea.Cmd, len(msgs))
	for i, m := range msgs {
		out[i] = func() tea.Msg { return m }
	}
	return out
}

func TestAutoRefreshKeepsCursorAndLogState(t *testing.T) {
	e := newEnv(t)
	e.withList("[" + strings.Join([]string{
		runJSON(9, 5, "Fix bug", "CI", "completed", "failure"),
		runJSON(11, 7, "WIP", "CI", "in_progress", ""),
	}, ",") + "]")
	msgs := e.load(t)
	probe, _ := find[tickProbe](msgs)
	var big []string
	for i := 1; i <= 200; i++ {
		big = append(big, fmt.Sprintf("log line %d", i))
	}
	prev := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "--log") {
			return strings.Join(big, "\n"), nil
		}
		return prev(call)
	})
	e.press(t, "enter") // jobs
	e.press(t, "enter") // log
	e.t.View(100, 10)   // the pager learns its height when first drawn
	e.press(t, "G")
	before := e.t.View(100, 10)
	require.Contains(t, before, "log line 200")

	e.inject(t, probe.gen)
	assert.Equal(t, before, e.t.View(100, 10), "log level and scroll survive a refresh")
	e.press(t, "esc")
	e.press(t, "esc")
	assert.Contains(t, ansi.Strip(e.t.View(60, 10)), "CI · Fix bug")
}

func TestRerunChoices(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	req := confirmFor(t, e, "R")
	assert.Equal(t, "실행 #5 을 재실행합니다", req.Prompt)
	require.Len(t, req.Choices, 2)
	assert.Equal(t, []string{"실패한 잡만", "전체"}, req.Choices)
	assert.Equal(t, 0, e.count("run rerun"))
	drain(t, e.t, req.Run(0, false))
	assert.Equal(t, 1, e.count("gh run rerun 9 --failed"))
	drain(t, e.t, req.Run(1, false))
	assert.Equal(t, 2, e.count("gh run rerun 9"))
	assert.Equal(t, 1, e.count("gh run rerun 9 --failed"), "choice 1 reruns everything")

	e2 := newEnv(t)
	e2.withList("[" + runJSON(9, 5, "Fix bug", "CI", "completed", "success") + "]")
	e2.load(t)
	req = confirmFor(t, e2, "R")
	assert.Len(t, req.Choices, 0)
	drain(t, e2.t, req.Run(0, false))
	assert.Equal(t, 1, e2.count("run rerun 9"))
	assert.Equal(t, 0, e2.count("--failed"))
}

func TestRerunRefreshesList(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	req := confirmFor(t, e, "R")
	lists := e.count("run list")
	msgs := drain(t, e.t, req.Run(1, false))
	assert.Equal(t, lists+1, e.count("run list"))
	assert.Equal(t, 2, e.count("run view 9 --json jobs"), "the rerun run's jobs are reloaded")
	_, dup := find[tickProbe](msgs)
	assert.False(t, dup, "a tick is already pending")
}

func TestRerunFailureReports(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	req := confirmFor(t, e, "R")
	prev := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "run rerun") {
			return "", errors.New("boom")
		}
		return prev(call)
	})
	lists := e.count("run list")
	st, ok := find[kit.StatusMsg](drain(t, e.t, req.Run(1, false)))
	require.True(t, ok)
	assert.Error(t, st.Err)
	assert.Equal(t, lists, e.count("run list"))
}

func TestCancelOnlyActive(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	msgs := e.press(t, "x") // run 9 is completed
	_, isConfirm := find[kit.ConfirmRequest](msgs)
	assert.False(t, isConfirm)
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	require.Error(t, st.Err)
	assert.Contains(t, st.Err.Error(), "진행 중인 실행만 취소할 수 있습니다")

	e.press(t, "j")
	e.press(t, "j") // run 11 is in_progress
	req := confirmFor(t, e, "x")
	assert.Equal(t, "실행 #7 을 취소합니다", req.Prompt)
	assert.Equal(t, 0, e.count("run cancel"))
	drain(t, e.t, req.Run(0, false))
	assert.Equal(t, 1, e.count("gh run cancel 11"))
}

func TestWorkflowRun(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	req := confirmFor(t, e, "w")
	assert.Equal(t, 1, e.count("workflow list"))
	assert.Equal(t, "워크플로를 main 에서 실행합니다", req.Prompt)
	assert.Equal(t, []string{"CI", "Release"}, req.Choices, "active workflows only, in list order")
	assert.Equal(t, 0, e.count("workflow run"))
	assert.Nil(t, req.Run(5, false))
	drain(t, e.t, req.Run(1, false))
	assert.Equal(t, 1, e.count("gh workflow run 72 --ref main"))
}

func TestWorkflowRunDetachedHead(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	prev := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "rev-parse") {
			return "HEAD\n", nil
		}
		return prev(call)
	})
	msgs := e.press(t, "w")
	_, isConfirm := find[kit.ConfirmRequest](msgs)
	assert.False(t, isConfirm)
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	require.Error(t, st.Err)
	assert.Contains(t, st.Err.Error(), "브랜치를 체크아웃한 상태에서 실행하세요")
}

func TestWorkflowRunNoWorkflows(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	prev := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "workflow list") {
			return "[]", nil
		}
		return prev(call)
	})
	msgs := e.press(t, "w")
	_, isConfirm := find[kit.ConfirmRequest](msgs)
	assert.False(t, isConfirm)
	st, ok := find[kit.StatusMsg](msgs)
	require.True(t, ok)
	assert.Contains(t, st.Err.Error(), "활성 워크플로가 없습니다")
}

func TestWorkflowRunErrorSurfaced(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	req := confirmFor(t, e, "w")
	prev := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "workflow run") {
			return "", &cmdrun.Error{Name: "gh", Args: []string{"workflow", "run"}, ExitCode: 1,
				Stderr: "could not create workflow dispatch event: HTTP 422\nmore detail"}
		}
		return prev(call)
	})
	st, ok := find[kit.StatusMsg](drain(t, e.t, req.Run(0, false)))
	require.True(t, ok)
	require.Error(t, st.Err)
	first, _, _ := strings.Cut(st.Err.Error(), "\n")
	assert.Contains(t, first, "could not create workflow dispatch event: HTTP 422")
}

func TestOpenInBrowser(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "o")
	assert.Equal(t, 1, e.count("gh run view 9 --web"))
}

func TestJobsThenLog(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "enter")
	v := e.t.View(80, 20)
	assert.Contains(t, v, "build-9")
	assert.NotContains(t, v, "FAILED-LOG-LINE")
	e.press(t, "enter")
	assert.Equal(t, 1, e.count("gh run view 9 --log-failed --job 91"))
	assert.Contains(t, e.t.View(80, 20), "FAILED-LOG-LINE")
	e.press(t, "esc")
	assert.Contains(t, e.t.View(80, 20), "build-9")
	assert.NotContains(t, e.t.View(80, 20), "FAILED-LOG-LINE")
	e.press(t, "j")
	e.press(t, "enter")
	assert.Equal(t, 1, e.count("gh run view 9 --log --job 92"), "a job that did not fail gets the full log")
	assert.Contains(t, e.t.View(80, 20), "FULL-LOG-LINE")
}

func TestFailedLogFallsBackToFull(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	prev := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "--log-failed") {
			return "", nil
		}
		return prev(call)
	})
	e.press(t, "enter")
	e.press(t, "enter")
	assert.Equal(t, 1, e.count("--log-failed"))
	assert.Equal(t, 1, e.count("gh run view 9 --log --job 91"))
	assert.Contains(t, e.t.View(80, 20), "FULL-LOG-LINE")
}

func TestTruncatedLogNotice(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	var b strings.Builder
	for i := 1; i <= 25000; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	prev := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "--log") {
			return b.String(), nil
		}
		return prev(call)
	})
	e.press(t, "enter")
	e.press(t, "enter")
	v := e.t.View(100, 12)
	assert.Contains(t, v, "앞부분 잘림 (마지막 20,000줄)")
	e.press(t, "G")
	v = e.t.View(100, 12)
	assert.Contains(t, v, "line 25000", "the end of the log is never cut")
	assert.NotContains(t, v, "최대 20000줄", "the pager's own notice does not appear")
}

func TestLogCachedOnlyForCompletedRuns(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "enter")
	e.press(t, "enter")
	e.press(t, "esc")
	e.press(t, "enter")
	assert.Equal(t, 1, e.count("--log-failed --job 91"), "completed run: cached")
	e.press(t, "esc")
	e.press(t, "esc")

	e.press(t, "j")
	e.press(t, "j") // run 11, in progress
	e.press(t, "enter")
	e.press(t, "enter")
	e.press(t, "esc")
	e.press(t, "enter")
	assert.Equal(t, 2, e.count("--job 111"), "active run: loaded again")
}

func TestStaleLogNotRendered(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "enter")
	_, cmd := e.t.Update(key("enter")) // log of job 91 in flight
	pending := flatten(cmd)
	require.NotEmpty(t, pending)
	e.t.Update(key("esc")) // cancels it
	assert.False(t, e.t.Loading())
	e.t.Update(key("j"))
	_, cmd = e.t.Update(key("enter")) // log of job 92
	for _, m := range flatten(cmd) {
		e.t.Update(m)
	}
	for _, m := range pending {
		e.t.Update(m)
	}
	v := e.t.View(80, 20)
	assert.Contains(t, v, "FULL-LOG-LINE")
	assert.NotContains(t, v, "FAILED-LOG-LINE")
}

func TestEscWalksBackThenCancels(t *testing.T) {
	e := newEnv(t)
	msgs := flatten(e.t.Activate())
	_, c9 := e.t.Update(msgs[0])
	jobsPending := flatten(c9)
	for _, m := range jobsPending {
		e.t.Update(m)
	}
	e.t.Update(key("enter"))
	e.t.Update(key("enter"))
	assert.True(t, e.t.Loading(), "log in flight")
	e.t.Update(key("esc"))
	assert.False(t, e.t.Loading(), "leaving the log cancels its load")
	assert.Contains(t, e.t.View(80, 20), "build-9", "now on the jobs level")
	e.t.Update(key("esc"))
	assert.Contains(t, ansi.Strip(e.t.View(80, 20)), "CI · Fix bug", "back on the run list")

	// Top level: list load first, then the selected run's job load.
	_, cmd := e.t.Update(key("r"))
	require.True(t, e.t.Loading())
	_ = cmd
	e.t.Update(key("esc"))
	assert.True(t, e.t.Loading(), "the list load is cancelled, the job load is not")
	e.t.Update(key("esc"))
	assert.False(t, e.t.Loading(), "now the selected run's job load is cancelled too")
	assert.Contains(t, e.t.View(100, 20), "build-9", "cached jobs stay on screen")
}

func TestFocusAndFilterTyping(t *testing.T) {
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
	check := func(level string) {
		for _, sz := range [][2]int{{0, 0}, {0, 5}, {-3, 4}, {1, 1}, {20, 5}, {40, 2}, {80, 24}, {99, 10}, {100, 10}, {120, 30}} {
			w, h := sz[0], sz[1]
			out := e.t.View(w, h)
			if h <= 0 {
				assert.Equal(t, "", out, "%s %v", level, sz)
				continue
			}
			lines := strings.Split(out, "\n")
			assert.Len(t, lines, h, "%s %v", level, sz)
			for _, ln := range lines {
				assert.LessOrEqual(t, lipgloss.Width(ln), max(w, 0), "%s %v: %q", level, sz, ln)
			}
		}
	}
	check("runs")
	e.press(t, "enter")
	check("jobs")
	e.press(t, "enter")
	check("log")
}

func TestHintsAndName(t *testing.T) {
	e := newEnv(t)
	assert.Equal(t, "액션", e.t.Name())
	assert.NotEmpty(t, e.t.Hints())
	assert.Equal(t, 10*time.Second, RefreshInterval)
}

func TestEscCancelListLoadKeepsRefreshAlive(t *testing.T) {
	e := newEnv(t)
	msgs := e.load(t)
	probe, ok := find[tickProbe](msgs)
	require.True(t, ok)

	_, cmd := e.t.Update(tickMsg(probe)) // list load starts, tick no longer pending
	pending := flatten(cmd)
	require.True(t, e.t.Loading())
	out := e.press(t, "esc") // cancels the load
	again, ok := find[tickProbe](out)
	require.True(t, ok, "cancelling the load re-arms the timer while a run is active")
	assert.NotEqual(t, probe.gen, again.gen)

	for _, m := range pending { // the cancelled load's late result is dropped
		_, c := e.t.Update(m)
		_, dup := find[tickProbe](flatten(c))
		assert.False(t, dup, "never more than one pending tick")
	}
	lists := e.count("run list")
	e.inject(t, again.gen)
	assert.Equal(t, lists+1, e.count("run list"))
}

func TestEscCancelListLoadNoTickWhenHidden(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	_, cmd := e.t.Update(key("r"))
	flatten(cmd)
	e.t.Deactivate()
	out := e.press(t, "esc")
	_, ok := find[tickProbe](out)
	assert.False(t, ok)
}

func TestJobsReloadedOnceAfterRunCompletes(t *testing.T) {
	e2 := newEnv(t)
	e2.withList("[" + strings.Join([]string{
		runJSON(9, 5, "Fix bug", "CI", "in_progress", ""),
		runJSON(10, 6, "Add thing", "Deploy", "completed", "success"),
	}, ",") + "]")
	e2.load(t)
	assert.Equal(t, 1, e2.count("run view 9 "))
	e2.press(t, "j") // away from run 9
	e2.withList("[" + strings.Join([]string{
		runJSON(9, 5, "Fix bug", "CI", "completed", "failure"),
		runJSON(10, 6, "Add thing", "Deploy", "completed", "success"),
	}, ",") + "]")
	e2.press(t, "r") // the list now says run 9 completed
	before := e2.count("run view 9 ")
	e2.press(t, "k")
	assert.Equal(t, before+1, e2.count("run view 9 "), "jobs cached while active are reloaded once")
	e2.press(t, "j")
	e2.press(t, "k")
	assert.Equal(t, before+1, e2.count("run view 9 "), "and cached after that")
}

func TestSelectedRunJobsReloadedWhenListFlipsToCompleted(t *testing.T) {
	e := newEnv(t)
	e.withList("[" + runJSON(9, 5, "Fix bug", "CI", "in_progress", "") + "]")
	msgs := e.load(t)
	probe, ok := find[tickProbe](msgs)
	require.True(t, ok)
	require.Equal(t, 1, e.count("run view 9 "))

	// The jobs response is fetched while the run is active, the list after it completed.
	e.withList("[" + runJSON(9, 5, "Fix bug", "CI", "completed", "failure") + "]")
	e.inject(t, probe.gen)
	assert.Equal(t, 3, e.count("run view 9 "), "tick reload, then one reload for the completed run")

	lists := e.count("run list")
	e.press(t, "f")
	e.press(t, "f")
	e.press(t, "f")
	assert.Equal(t, lists+3, e.count("run list"))
	assert.Equal(t, 3, e.count("run view 9 "), "later refreshes do not reload again")
}
