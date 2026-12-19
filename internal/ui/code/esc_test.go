package code

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEscFromDetailKeepsFilterAndSelection(t *testing.T) {
	e := newEnv(t)
	e.info.Tracked = []string{"bug1.go", "docs.md", "bug3.go", "bug4.go", "bug5.go"}
	e.load(t)
	for _, k := range []string{"l", "l", "l", "/", "b", "u", "g", "enter", "j", "j", "enter"} {
		e.press(t, k)
	}
	require.True(t, e.t.focusDetail)
	require.Equal(t, detailKey(secFiles, "bug4.go"), e.t.sel)

	e.press(t, "esc")
	assert.False(t, e.t.focusDetail)
	assert.True(t, e.t.list.FilterApplied())
	assert.Equal(t, detailKey(secFiles, "bug4.go"), e.t.sel)

	e.press(t, "esc")
	assert.False(t, e.t.list.FilterApplied())
	r, ok := e.t.list.Selected()
	require.True(t, ok)
	assert.Equal(t, "bug4.go", r.ID)
}
