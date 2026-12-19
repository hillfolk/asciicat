package actions

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEscFromJobsKeepsFilterAndSelection(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	tb := e.t.(*tab)
	for _, k := range []string{"/", "C", "I", "enter", "j", "enter"} {
		e.press(t, k)
	}
	require.Equal(t, lvlJobs, tb.level)
	require.Equal(t, int64(11), tb.sel)

	e.press(t, "esc")
	assert.Equal(t, lvlRuns, tb.level)
	assert.True(t, tb.list.FilterApplied())
	assert.Equal(t, int64(11), tb.sel)

	e.press(t, "esc")
	assert.False(t, tb.list.FilterApplied())
	r, ok := tb.list.Selected()
	require.True(t, ok)
	assert.Equal(t, "11", r.ID)
}
