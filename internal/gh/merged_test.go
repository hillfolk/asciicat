package gh

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/cmdrun"
)

func TestMergedPRHeads(t *testing.T) {
	f := &cmdrun.Fake{Reply: func([]string) ([]byte, error) {
		return []byte(`[{"headRefName":"a","headRefOid":"1"},{"headRefName":"a","headRefOid":"2"},{"headRefName":"b","headRefOid":"3"},{"headRefName":"","headRefOid":"4"}]`), nil
	}}
	c := &Client{R: f}
	got, err := c.MergedPRHeads(context.Background())
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"a": {"1", "2"}, "b": {"3"}}, got)
	assert.Contains(t, strings.Join(f.Calls()[0], " "), "pr list --state merged")
}
