package issues

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/ui/kit"
)

func TestBranchPrepBusyRefusesMutatingKeys(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	_, prep := e.t.Update(key("b"))
	require.NotNil(t, prep)
	assert.True(t, e.t.Loading(), "the tab is busy while the branch prompt is prepared")
	for _, k := range []string{"x", "c", "n", "b"} {
		msgs := e.press(t, k)
		_, isConfirm := find[kit.ConfirmRequest](msgs)
		assert.False(t, isConfirm, k)
		st, ok := find[kit.StatusMsg](msgs)
		require.True(t, ok, k)
		assert.ErrorIs(t, st.Err, kit.ErrPreparing, k)
	}
	assert.Empty(t, e.tags, "no editor or gh issue create was started")

	req, ok := find[kit.ConfirmRequest](drain(t, e.t, prep))
	require.True(t, ok)
	assert.Equal(t, e.t.Name(), req.Tab)
	assert.False(t, e.t.Loading())
	_, ok = find[kit.ConfirmRequest](e.press(t, "x"))
	assert.True(t, ok, "keys work again once the prompt was produced")
}

func TestRequestsCarryTabName(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	req, ok := find[kit.ConfirmRequest](e.press(t, "x"))
	require.True(t, ok)
	assert.Equal(t, e.t.Name(), req.Tab)
}
