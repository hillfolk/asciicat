package gitinfo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tempRepo makes a local repository with 3 commits, 3 tracked files and 3
// changed entries. It runs only the local git binary.
func tempRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	run("init", "-q")
	for _, f := range []string{"a.txt", "b.txt", "c.txt"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, f), []byte(f+"\n"), 0o644))
		run("add", f)
		run("commit", "-q", "-m", "add "+f)
	}
	for _, f := range []string{"a.txt", "b.txt", "c.txt"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, f), []byte("changed\n"), 0o644))
	}
	return dir
}

func TestGatherWithRecordsTruncation(t *testing.T) {
	dir := tempRepo(t)
	info, err := GatherWith(context.Background(), dir, Options{MaxCommits: 2, MaxStatus: 2, MaxTracked: 2, SkipLangs: true, SkipWorktrees: true})
	require.NoError(t, err)
	assert.Len(t, info.Commits, 2)
	assert.Len(t, info.Status, 2)
	assert.Len(t, info.Tracked, 2)
	assert.True(t, info.CommitsTruncated)
	assert.True(t, info.StatusTruncated)
	assert.True(t, info.TrackedTruncated)
	assert.Nil(t, info.Langs, "language walk skipped")
	assert.Nil(t, info.Worktrees, "worktree list skipped")

	info, err = GatherWith(context.Background(), dir, Options{MaxCommits: 3, MaxStatus: 3, MaxTracked: 3})
	require.NoError(t, err)
	assert.Len(t, info.Commits, 3)
	assert.False(t, info.CommitsTruncated, "exactly the cap")
	assert.False(t, info.StatusTruncated)
	assert.False(t, info.TrackedTruncated)
	assert.NotEmpty(t, info.Langs)
	assert.NotEmpty(t, info.Worktrees)
}

func TestGatherKeepsDefaultLimits(t *testing.T) {
	dir := tempRepo(t)
	info, err := Gather(context.Background(), dir)
	require.NoError(t, err)
	assert.Len(t, info.Commits, 3)
	assert.NotEmpty(t, info.Langs)
	assert.NotEmpty(t, info.Worktrees)
	assert.Equal(t, Options{MaxCommits: 8, MaxStatus: 50, MaxTracked: 2000}, DefaultOptions())
}
