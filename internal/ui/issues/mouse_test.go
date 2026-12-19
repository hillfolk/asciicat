package issues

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

func TestMouseSelectsRowFocusesPaneAndPicksSubView(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.mouseAt(t, kit.MouseClick, 5, 1)
	first := e.tab().sel
	e.mouseAt(t, kit.MouseClick, 5, 2)
	second := e.tab().sel
	require.NotZero(t, first)
	require.NotZero(t, second)
	assert.NotEqual(t, first, second, "clicking the second row selects it")
	assert.False(t, e.tab().focusDetail)

	e.mouseAt(t, kit.MouseClick, 80, 8)
	assert.True(t, e.tab().focusDetail, "clicking the detail panel focuses it")
	assert.Equal(t, second, e.tab().sel)

	e.mouseAt(t, kit.MouseClick, 48+1+7, subLabelLine) // inside " 코멘트 … ", after " 본문 " and the gap
	assert.Equal(t, subComments, e.tab().sub)
	e.mouseAt(t, kit.MouseClick, 48+1+2, subLabelLine)
	assert.Equal(t, subBody, e.tab().sub)

	e.mouseAt(t, kit.MouseClick, 5, 1)
	assert.False(t, e.tab().focusDetail, "clicking the list focuses it again")
	assert.Equal(t, first, e.tab().sel)

	e.mouseAt(t, kit.MouseWheelDown, 5, 5)
	assert.Equal(t, second, e.tab().sel, "the wheel moves the list selection")
	assert.Zero(t, e.count("issue close")+e.count("issue comment")+e.count("issue develop"), "the mouse never starts an action")
}

func (e *env) tab() *tab { return e.t.(*tab) }
