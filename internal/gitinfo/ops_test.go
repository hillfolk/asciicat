package gitinfo

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/cmdrun"
)

const us = "\x1f"

func TestParseBranches(t *testing.T) {
	out := "refs/heads/main" + us + "origin/main" + us + "*" + us + "/w/main" + us + "init\n" +
		"refs/heads/feat/x" + us + "" + us + " " + us + "/w/x" + us + "work\n" +
		"refs/remotes/origin/main" + us + "" + us + " " + us + "" + us + "init\n" +
		"refs/remotes/origin/only-remote" + us + "" + us + " " + us + "" + us + "remote work\n" +
		"refs/remotes/origin/HEAD" + us + "" + us + " " + us + "" + us + "init\n"

	got := parseBranches(out, "/w/main")
	require.Len(t, got, 3)
	assert.Equal(t, Branch{Name: "main", Current: true, Upstream: "origin/main", Subject: "init"}, got[0])
	assert.Equal(t, Branch{Name: "feat/x", Worktree: "/w/x", Subject: "work"}, got[1])
	assert.Equal(t, Branch{Name: "origin/only-remote", Remote: true, Subject: "remote work"}, got[2])
}

func TestParseBranchesSanitizes(t *testing.T) {
	out := "refs/heads/main" + us + "" + us + " " + us + "" + us + "a\x1b]0;x\x07b\n"
	got := parseBranches(out, "/r")
	require.Len(t, got, 1)
	assert.NotContains(t, got[0].Subject, "\x1b")
	assert.NotContains(t, got[0].Subject, "\x07")
}

func TestParseBranchesSubjectWithSeparator(t *testing.T) {
	out := "refs/heads/main" + us + "" + us + "*" + us + "" + us + "a" + us + "b\n"
	got := parseBranches(out, "/r")
	require.Len(t, got, 1, "a subject holding the separator keeps its branch")
	assert.Equal(t, "main", got[0].Name)
	assert.Equal(t, "a^_b", got[0].Subject)
}

func TestReadOnlyCallsAreHardened(t *testing.T) {
	f := &cmdrun.Fake{}
	o := &Ops{R: f, Dir: "d"}
	ctx := context.Background()
	_, _ = o.Branches(ctx)
	_, _, _, _, _ = o.Current(ctx)
	_, _ = o.Show(ctx, "abc123")
	_, _ = o.Diff(ctx, "a.go")
	_, _ = o.Log(ctx, "main", 5)

	calls := f.Calls()
	require.GreaterOrEqual(t, len(calls), 5)
	for _, c := range calls {
		assert.Equal(t, []string{"git", "-c", "core.fsmonitor=false", "--no-optional-locks", "-C", "d"}, c[:6], "%v", c)
	}
}

func TestUserActionsAreNotHardened(t *testing.T) {
	f := &cmdrun.Fake{}
	o := &Ops{R: f, Dir: "d"}
	ctx := context.Background()
	require.NoError(t, o.Switch(ctx, Branch{Name: "feat/x"}))
	require.NoError(t, o.Switch(ctx, Branch{Name: "origin/only-remote", Remote: true}))
	require.NoError(t, o.Pull(ctx))
	require.NoError(t, o.Push(ctx, "feat/x", false))
	require.NoError(t, o.Push(ctx, "feat/x", true))

	assert.Equal(t, [][]string{
		{"git", "-C", "d", "switch", "feat/x"},
		{"git", "-C", "d", "switch", "--track", "origin/only-remote"},
		{"git", "-C", "d", "pull", "--ff-only"},
		{"git", "-C", "d", "push"},
		{"git", "-C", "d", "push", "--set-upstream", "origin", "feat/x"},
	}, f.Calls())
}

func TestUserActionsRejectOptionLikeNames(t *testing.T) {
	f := &cmdrun.Fake{}
	o := &Ops{R: f, Dir: "d"}
	assert.Error(t, o.Switch(context.Background(), Branch{Name: "--detach"}))
	assert.Error(t, o.Push(context.Background(), "-f", true))
	assert.Empty(t, f.Calls())
}

func TestCurrentAheadBehind(t *testing.T) {
	f := &cmdrun.Fake{Reply: func(c []string) ([]byte, error) {
		if c[len(c)-1] == "HEAD" && c[len(c)-2] == "--abbrev-ref" {
			return []byte("main\n"), nil
		}
		return []byte("2\t5\n"), nil
	}}
	b, ahead, behind, up, err := (&Ops{R: f, Dir: "d"}).Current(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "main", b)
	assert.Equal(t, 5, ahead)
	assert.Equal(t, 2, behind)
	assert.True(t, up)
}

func TestCurrentNoUpstream(t *testing.T) {
	f := &cmdrun.Fake{Reply: func(c []string) ([]byte, error) {
		for _, a := range c {
			if a == "rev-list" {
				return nil, errors.New("no upstream")
			}
		}
		return []byte("main\n"), nil
	}}
	b, _, _, up, err := (&Ops{R: f, Dir: "d"}).Current(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "main", b)
	assert.False(t, up)
}

func TestCurrentDetached(t *testing.T) {
	f := &cmdrun.Fake{Reply: func([]string) ([]byte, error) { return []byte("HEAD\n"), nil }}
	b, _, _, up, err := (&Ops{R: f, Dir: "d"}).Current(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "HEAD", b)
	assert.False(t, up)
	assert.Len(t, f.Calls(), 1)
}

func TestShowDiffSanitize(t *testing.T) {
	f := &cmdrun.Fake{Reply: func([]string) ([]byte, error) { return []byte("x\x1b[2Jy"), nil }}
	o := &Ops{R: f, Dir: "d"}
	s, err := o.Show(context.Background(), "abc")
	require.NoError(t, err)
	assert.NotContains(t, string(s), "\x1b")
	d, err := o.Diff(context.Background(), "a.go")
	require.NoError(t, err)
	assert.NotContains(t, string(d), "\x1b")
	assert.Equal(t, []string{"git", "-c", "core.fsmonitor=false", "--no-optional-locks", "-C", "d", "show", "--no-color", "--no-ext-diff", "--no-textconv", "--stat", "--patch", "abc"}, f.Calls()[0])
	assert.Equal(t, []string{"git", "-c", "core.fsmonitor=false", "--no-optional-locks", "-C", "d", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "HEAD", "--", "a.go"}, f.Calls()[1])
}

func TestShowDiffDisableExternalPrograms(t *testing.T) {
	f := &cmdrun.Fake{}
	o := &Ops{R: f, Dir: "d"}
	_, _ = o.Show(context.Background(), "abc")
	_, _ = o.Diff(context.Background(), "a.go")
	calls := f.Calls()
	require.Len(t, calls, 2)
	for _, c := range calls {
		assert.Contains(t, c, "--no-ext-diff")
		assert.Contains(t, c, "--no-textconv")
	}
}
