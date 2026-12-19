package code

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/ui/kit"
)

func TestPushPrepBusyRefusesMutatingKeys(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	e.selectBranch(t, "feat/x")
	_, prep := e.t.Update(key("P"))
	require.NotNil(t, prep)
	assert.True(t, e.t.Loading())
	for _, k := range []string{"s", "p", "P"} {
		msgs := e.press(t, k)
		st, ok := find[kit.StatusMsg](msgs)
		require.True(t, ok, k)
		assert.ErrorIs(t, st.Err, kit.ErrPreparing, k)
	}
	assert.Zero(t, e.count("switch"))
	assert.Zero(t, e.count("pull"))
	req, ok := find[kit.ConfirmRequest](drain(t, e.t, prep))
	require.True(t, ok)
	assert.Equal(t, e.t.Name(), req.Tab)
	assert.False(t, e.t.Loading())
}
