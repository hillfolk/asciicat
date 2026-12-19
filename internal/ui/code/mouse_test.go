package code

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/ui/kit"
)

// mouseAt sends a mouse event at body position (x, y) of a 120x20 body, whose
// list panel is 48 columns wide and whose detail panel starts at column 48.
func (e *env) mouseAt(t *testing.T, kind kit.MouseKind, x, y int) {
	t.Helper()
	e.t.View(120, 20) // the list records its scroll offset when drawn
	_, cmd := e.t.Update(kit.MouseMsg{X: x, Y: y, W: 120, H: 20, Kind: kind})
	drain(t, e.t, cmd)
}

func TestMouseSelectsRowSwitchesSectionAndFocusesDetail(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.mouseAt(t, kit.MouseClick, 5, 2)
	r, ok := e.t.list.Selected()
	require.True(t, ok)
	assert.Equal(t, e.t.branches[1].Name, r.ID, "the second branch row")

	e.mouseAt(t, kit.MouseClick, 80, 6)
	assert.True(t, e.t.focusDetail)

	e.mouseAt(t, kit.MouseClick, 5, 0) // the panel title: next section
	assert.Equal(t, secChanged, e.t.section)
	assert.False(t, e.t.focusDetail)

	e.mouseAt(t, kit.MouseWheelDown, 5, 5)
	r, _ = e.t.list.Selected()
	assert.Equal(t, e.t.info.Status[1].Path, r.ID, "the wheel moves the selection")
	assert.Zero(t, e.count(" switch ")+e.count(" pull")+e.count(" push"), "the mouse never starts an action")
}
