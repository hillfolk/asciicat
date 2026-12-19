package actions

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/ui/kit"
)

func TestWorkflowPrepBusyRefusesMutatingKeys(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.press(t, "j")
	e.press(t, "j") // run 11 is in_progress
	_, prep := e.t.Update(key("w"))
	require.NotNil(t, prep)
	assert.True(t, e.t.Loading())
	for _, k := range []string{"x", "R", "w"} {
		msgs := e.press(t, k)
		_, isConfirm := find[kit.ConfirmRequest](msgs)
		assert.False(t, isConfirm, k)
		st, ok := find[kit.StatusMsg](msgs)
		require.True(t, ok, k)
		assert.ErrorIs(t, st.Err, kit.ErrPreparing, k)
	}
	req, ok := find[kit.ConfirmRequest](drain(t, e.t, prep))
	require.True(t, ok)
	assert.Equal(t, e.t.Name(), req.Tab)
	assert.False(t, e.t.Loading())
	assert.Equal(t, e.t.Name(), confirmFor(t, e, "x").Tab)
}
