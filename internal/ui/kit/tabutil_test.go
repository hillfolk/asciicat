package kit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFitLines(t *testing.T) {
	out := FitLines([]string{"abcdef", "x"}, 4, 3)
	require.Len(t, out, 3)
	assert.Equal(t, "abc…", out[0])
	assert.Equal(t, "x", out[1])
	assert.Equal(t, "", out[2])
}

func TestRenderSplitHonorsSize(t *testing.T) {
	list := func(w, h int) []string { return []string{"LIST-ROW-LONG-LONG-LONG-LONG-LONG-LONG-LONG"} }
	detail := func(w, h int) []string { return []string{"DETAIL"} }
	for _, focus := range []bool{false, true} {
		for _, sz := range [][2]int{{0, 0}, {0, 5}, {-2, 3}, {1, 1}, {20, 5}, {99, 10}, {100, 10}, {120, 30}} {
			w, h := sz[0], sz[1]
			out := RenderSplit(w, h, focus, list, detail)
			if h <= 0 {
				assert.Equal(t, "", out)
				continue
			}
			lines := strings.Split(out, "\n")
			assert.Len(t, lines, h, "%v", sz)
			for _, ln := range lines {
				assert.LessOrEqual(t, lipgloss.Width(ln), max(w, 0), "%v %q", sz, ln)
			}
		}
	}
	narrow := RenderSplit(80, 3, false, list, detail)
	assert.Contains(t, narrow, "LIST-ROW")
	assert.NotContains(t, narrow, "DETAIL")
	assert.Contains(t, RenderSplit(80, 3, true, list, detail), "DETAIL")
	wide := RenderSplit(120, 3, false, list, detail)
	assert.Contains(t, wide, "LIST-ROW")
	assert.Contains(t, wide, "DETAIL")
	assert.Contains(t, wide, "│")
}

func TestNextEscStep(t *testing.T) {
	all := EscState{Typing: true, BulkRunning: true, Deeper: true, ListLoading: true, DetailLoading: true, FilterApplied: true}
	assert.Equal(t, EscStopTyping, NextEscStep(all))
	all.Typing = false
	assert.Equal(t, EscCancelBulk, NextEscStep(all))
	all.BulkRunning = false
	assert.Equal(t, EscFocusList, NextEscStep(all))
	all.Deeper = false
	assert.Equal(t, EscCancelList, NextEscStep(all))
	all.ListLoading = false
	assert.Equal(t, EscCancelDetail, NextEscStep(all))
	all.DetailLoading = false
	assert.Equal(t, EscClearFilter, NextEscStep(all))
	all.FilterApplied = false
	assert.Equal(t, EscNone, NextEscStep(all))
}

func TestClassifyEditorDone(t *testing.T) {
	mk := func(t *testing.T) string {
		p := filepath.Join(t.TempDir(), "c.md")
		require.NoError(t, os.WriteFile(p, []byte("hi"), 0o600))
		return p
	}
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }

	p := mk(t)
	_, out := ClassifyEditorDone(EditorDoneMsg{Tag: "other:7", Path: p}, "x:")
	assert.Equal(t, EditorForeign, out)
	assert.True(t, exists(p), "foreign file untouched")

	n, out := ClassifyEditorDone(EditorDoneMsg{Tag: "x:7", Path: p}, "x:")
	assert.Equal(t, EditorReady, out)
	assert.Equal(t, 7, n)
	assert.True(t, exists(p), "ready file is kept for the caller")

	_, out = ClassifyEditorDone(EditorDoneMsg{Tag: "x:7"}, "x:")
	assert.Equal(t, EditorCancelled, out)

	_, out = ClassifyEditorDone(EditorDoneMsg{Tag: "x:7", Path: p, Err: errors.New("e")}, "x:")
	assert.Equal(t, EditorFailed, out)
	assert.False(t, exists(p))

	p = mk(t)
	_, out = ClassifyEditorDone(EditorDoneMsg{Tag: "x:zz", Path: p}, "x:")
	assert.Equal(t, EditorDropped, out)
	assert.False(t, exists(p))

	RemoveTemp("") // must not panic or remove anything
}

func TestStatusAndConfirmCmds(t *testing.T) {
	assert.Equal(t, StatusMsg{Text: "ok"}, StatusCmd("ok")())
	err := errors.New("e")
	assert.Equal(t, StatusMsg{Err: err}, StatusErrCmd(err)())
	r := ConfirmRequest{Prompt: "p"}
	assert.Equal(t, r, ConfirmCmd(r)())
}

func TestRunWithTimeout(t *testing.T) {
	sentinel := errors.New("boom")
	var got context.Context
	err := RunWithTimeout(time.Minute, func(ctx context.Context) error {
		got = ctx
		dl, ok := ctx.Deadline()
		assert.True(t, ok)
		assert.WithinDuration(t, time.Now().Add(time.Minute), dl, 5*time.Second)
		return sentinel
	})
	assert.ErrorIs(t, err, sentinel)
	assert.Error(t, got.Err(), "context is cancelled once fn returns")

	err = RunWithTimeout(10*time.Millisecond, func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.NoError(t, RunWithTimeout(time.Second, func(context.Context) error { return nil }))
}
