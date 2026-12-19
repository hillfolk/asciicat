package gitinfo

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/cmdrun"
)

func TestParseGraph(t *testing.T) {
	out := "* \x1fa1b2c3d\x1fHEAD -> main, origin/main, tag: v1\x1fmerge it\x1f2 hours ago\n" +
		"|\\  \n" +
		"| * \x1fb2c3d4e\x1ffeat/x\x1fadd \x1b[31mx\x1f3 hours ago\n" +
		"|/  \n" +
		"* \x1fc3d4e5f\x1f\x1finit\x1f1 day ago\n"
	ls := parseGraph(out)
	require.Len(t, ls, 5)
	assert.Equal(t, GraphLine{Graph: "*", Hash: "a1b2c3d", Refs: []string{"HEAD -> main", "origin/main", "tag: v1"}, Subject: "merge it", When: "2 hours ago"}, ls[0])
	assert.Equal(t, GraphLine{Graph: "|\\"}, ls[1])
	assert.Equal(t, "| *", ls[2].Graph)
	assert.Equal(t, []string{"feat/x"}, ls[2].Refs)
	assert.NotContains(t, ls[2].Subject, "\x1b", "subject is sanitized")
	assert.Empty(t, ls[4].Refs)
	assert.Empty(t, parseGraph(""))
}

func TestGraphIsHardenedReadOnly(t *testing.T) {
	f := &cmdrun.Fake{Reply: func([]string) ([]byte, error) { return nil, nil }}
	_, err := (&Ops{R: f, Dir: "/repo"}).Graph(context.Background(), 7)
	require.NoError(t, err)
	call := strings.Join(f.Calls()[0], " ")
	assert.True(t, strings.HasPrefix(call, "git -c core.fsmonitor=false --no-optional-locks -C /repo -c log.showSignature=false log --graph --all"), call)
	assert.Contains(t, call, "-n 7")
	assert.Contains(t, call, "--no-color")
}
