package prs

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
	e.mouseAt(t, kit.MouseClick, 5, 3)
	third := e.tab().sel
	require.NotZero(t, first)
	assert.NotEqual(t, first, third)

	e.mouseAt(t, kit.MouseClick, 80, 9)
	assert.True(t, e.tab().focusDetail)

	// labels: " 본문 "(6) gap " 변경 파일 "(11) gap " 체크 "(6) gap " 코멘트 "
	e.mouseAt(t, kit.MouseClick, 48+1+6+1+11+1+2, subLabelLine)
	assert.Equal(t, 2, e.tab().sub, "체크")
	e.mouseAt(t, kit.MouseClick, 48+1+8, subLabelLine)
	assert.Equal(t, 1, e.tab().sub, "변경 파일")

	e.mouseAt(t, kit.MouseWheelUp, 5, 5)
	e.mouseAt(t, kit.MouseClick, 5, 1)
	assert.False(t, e.tab().focusDetail)
	assert.Equal(t, first, e.tab().sel)
	assert.Zero(t, e.count("pr merge")+e.count("pr checkout")+e.count("pr comment"), "the mouse never starts an action")
}

func (e *env) tab() *tab { return e.t.(*tab) }
