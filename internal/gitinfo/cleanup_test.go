package gitinfo

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/cmdrun"
)

func fakeOps(reply func(call string) (string, error)) (*Ops, *cmdrun.Fake) {
	f := &cmdrun.Fake{Reply: func(c []string) ([]byte, error) {
		s, err := reply(strings.Join(c, " "))
		return []byte(s), err
	}}
	return &Ops{R: f, Dir: "/repo"}, f
}

func lastCall(f *cmdrun.Fake) string {
	cs := f.Calls()
	return strings.Join(cs[len(cs)-1], " ")
}

func TestParseWorktreesFlags(t *testing.T) {
	out := "worktree /repo\nHEAD 1111111111\nbranch refs/heads/main\n\n" +
		"worktree /w/a\nHEAD 2222222222\nbranch refs/heads/a\nlocked reason\n\n" +
		"worktree /w/gone\nHEAD 3333333333\ndetached\nprunable gitdir file points to non-existent location\n"
	wts := parseWorktrees(out, "/repo")
	require.Len(t, wts, 3)
	assert.True(t, wts[0].Main)
	assert.True(t, wts[0].IsCurrent)
	assert.False(t, wts[1].Main)
	assert.True(t, wts[1].Locked)
	assert.False(t, wts[1].Prunable)
	assert.True(t, wts[2].Prunable)
}

func TestDefaultBase(t *testing.T) {
	o, _ := fakeOps(func(call string) (string, error) {
		if strings.Contains(call, "symbolic-ref") {
			return "origin/trunk\n", nil
		}
		return "", errors.New("unexpected")
	})
	base, err := o.DefaultBase(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "origin/trunk", base)

	o, _ = fakeOps(func(call string) (string, error) {
		if strings.Contains(call, "refs/heads/master") {
			return "abc\n", nil
		}
		return "", errors.New("missing")
	})
	base, err = o.DefaultBase(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "master", base)

	o, _ = fakeOps(func(string) (string, error) { return "", errors.New("missing") })
	_, err = o.DefaultBase(context.Background())
	assert.ErrorIs(t, err, ErrNoBase)
}

func TestMergedBranches(t *testing.T) {
	o, f := fakeOps(func(string) (string, error) { return "main\nfeat/done\n(HEAD detached at abc)\n\n", nil })
	got, err := o.MergedBranches(context.Background(), "origin/main")
	require.NoError(t, err)
	assert.Equal(t, []string{"main", "feat/done"}, got)
	assert.Contains(t, lastCall(f), "branch --merged origin/main")

	_, err = o.MergedBranches(context.Background(), "--evil")
	assert.Error(t, err)
}

func TestDeleteBranch(t *testing.T) {
	o, f := fakeOps(func(string) (string, error) { return "Deleted branch feat/x (was abc1234).\n", nil })
	was, err := o.DeleteBranch(context.Background(), "feat/x", false)
	require.NoError(t, err)
	assert.Equal(t, "abc1234", was)
	assert.Equal(t, "git -C /repo branch -d -- feat/x", lastCall(f))

	_, err = o.DeleteBranch(context.Background(), "feat/x", true)
	require.NoError(t, err)
	assert.Equal(t, "git -C /repo branch -D -- feat/x", lastCall(f))

	before := len(f.Calls())
	_, err = o.DeleteBranch(context.Background(), "-D", false)
	assert.Error(t, err)
	_, err = o.DeleteBranch(context.Background(), "", false)
	assert.Error(t, err)
	assert.Len(t, f.Calls(), before, "an option-like name never reaches git")
}

func TestRemoveAndPruneWorktrees(t *testing.T) {
	o, f := fakeOps(func(string) (string, error) { return "", nil })
	require.NoError(t, o.RemoveWorktree(context.Background(), "/w/a"))
	assert.Equal(t, "git -C /repo worktree remove -- /w/a", lastCall(f), "never forced")
	require.NoError(t, o.PruneWorktrees(context.Background()))
	assert.Equal(t, "git -C /repo worktree prune", lastCall(f))
	assert.Error(t, o.RemoveWorktree(context.Background(), "--force"))
}

func TestBranchTips(t *testing.T) {
	o, _ := fakeOps(func(string) (string, error) {
		return "aaa refs/heads/main\nbbb refs/heads/feat/x\nccc refs/tags/v1\n\n", nil
	})
	tips, err := o.BranchTips(context.Background())
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"main": "aaa", "feat/x": "bbb"}, tips)
}
