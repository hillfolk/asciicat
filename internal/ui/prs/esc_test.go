package prs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEscFromDetailKeepsFilterAndSelection(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	tb := e.t.(*tab)
	for _, k := range []string{"/", "-", "f", "enter", "j", "enter"} {
		e.press(t, k)
	}
	require.True(t, tb.focusDetail)
	require.Equal(t, 45, tb.sel)

	e.press(t, "esc")
	assert.False(t, tb.focusDetail)
	assert.True(t, tb.list.FilterApplied())
	assert.Equal(t, 45, tb.sel)

	e.press(t, "esc")
	assert.False(t, tb.list.FilterApplied())
	assert.Equal(t, 45, tb.sel)
	r, ok := tb.list.Selected()
	require.True(t, ok)
	assert.Equal(t, "45", r.ID)
}
