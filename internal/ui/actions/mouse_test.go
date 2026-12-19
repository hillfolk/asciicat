package actions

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

func TestMouseWalksRunsJobsAndBack(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.mouseAt(t, kit.MouseClick, 5, 1)
	require.NotZero(t, e.tab().sel)
	assert.Equal(t, lvlRuns, e.tab().level)

	e.mouseAt(t, kit.MouseClick, 80, jobsFirstLine) // into the jobs, on the first job
	assert.Equal(t, lvlJobs, e.tab().level)

	e.mouseAt(t, kit.MouseClick, 5, 1) // back to the run list
	assert.Equal(t, lvlRuns, e.tab().level)
	assert.Zero(t, e.count("run rerun")+e.count("run cancel")+e.count("workflow run"), "the mouse never starts an action")
}

func (e *env) tab() *tab { return e.t.(*tab) }
