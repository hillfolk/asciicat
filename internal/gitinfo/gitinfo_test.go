package gitinfo

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseWorktrees(t *testing.T) {
	out := "worktree /repo/main\n" +
		"HEAD 1234567890abcdef\n" +
		"branch refs/heads/main\n" +
		"\n" +
		"worktree /repo/feature\n" +
		"HEAD abcdef1234567890\n" +
		"branch refs/heads/feature/login\n" +
		"\n" +
		"worktree /repo/detached\n" +
		"HEAD 0987654321fedcba\n" +
		"detached\n"

	wts := parseWorktrees(out, "/repo/feature")
	require.Len(t, wts, 3)

	assert.Equal(t, "/repo/main", wts[0].Path)
	assert.Equal(t, "main", wts[0].Branch)
	assert.Equal(t, "12345678", wts[0].Head) // truncated to 8
	assert.False(t, wts[0].IsCurrent)

	assert.Equal(t, "feature/login", wts[1].Branch)
	assert.True(t, wts[1].IsCurrent, "current worktree should be flagged")

	assert.Equal(t, "(detached)", wts[2].Branch)
}

func TestParseWorktrees_Bare(t *testing.T) {
	out := "worktree /repo/bare\nbare\n"
	wts := parseWorktrees(out, "")
	require.Len(t, wts, 1)
	assert.Equal(t, "(bare)", wts[0].Branch)
}

func TestParseStatus(t *testing.T) {
	out := " M cmd/run.go\n?? newfile.go\nA  staged.go\nR  old.go -> new.go\n"
	st := parseStatus(out, 0)
	require.Len(t, st, 4)
	assert.Equal(t, " M", st[0].Code)
	assert.Equal(t, "cmd/run.go", st[0].Path)
	assert.Equal(t, "??", st[1].Code)
	assert.Equal(t, "newfile.go", st[1].Path)
	assert.Equal(t, "old.go -> new.go", st[3].Path)
}

func TestParseStatus_Cap(t *testing.T) {
	out := " M a\n M b\n M c\n M d\n"
	st := parseStatus(out, 2)
	assert.Len(t, st, 2)
}

func TestParseLog(t *testing.T) {
	out := "f29efe5" + logSep + "fix: drop dup emoji" + logSep + "2 hours ago\n" +
		"f83c9fb" + logSep + "feat: render story" + logSep + "3 hours ago\n"
	cs := parseLog(out)
	require.Len(t, cs, 2)
	assert.Equal(t, "f29efe5", cs[0].Hash)
	assert.Equal(t, "fix: drop dup emoji", cs[0].Subject)
	assert.Equal(t, "2 hours ago", cs[0].When)
}

func TestParseLog_SkipsMalformed(t *testing.T) {
	out := "onlyhash\n" + "h" + logSep + "subj" + logSep + "when\n"
	cs := parseLog(out)
	require.Len(t, cs, 1)
	assert.Equal(t, "subj", cs[0].Subject)
}

func TestParseLines(t *testing.T) {
	out := "cmd/run.go\ncmd/term.go\n\ninternal/x.go\r\n"
	got := parseLines(out, 0)
	assert.Equal(t, []string{"cmd/run.go", "cmd/term.go", "internal/x.go"}, got)

	assert.Len(t, parseLines("a\nb\nc\nd\n", 2), 2)
	assert.Empty(t, parseLines("", 0))
}

func TestShortBranch(t *testing.T) {
	assert.Equal(t, "main", shortBranch("refs/heads/main"))
	assert.Equal(t, "feature/x", shortBranch("refs/heads/feature/x"))
	assert.Equal(t, "weird", shortBranch("weird"))
}

func TestSortLangs(t *testing.T) {
	in := []LangStat{
		{Ext: "md", Files: 2, Lines: 10},
		{Ext: "go", Files: 5, Lines: 100},
		{Ext: "yml", Files: 3, Lines: 10},
	}
	out := sortLangs(in)
	assert.Equal(t, "go", out[0].Ext) // most lines first
	// tie on lines (10): more files first -> yml(3) before md(2)
	assert.Equal(t, "yml", out[1].Ext)
	assert.Equal(t, "md", out[2].Ext)
}

func TestWalkLangs(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\nfunc X() {}\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b.go"), []byte("package a\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "readme.md"), []byte("# hi\n"), 0o644))
	// a skipped directory must not be counted
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "node_modules"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "node_modules", "x.go"), []byte("ignored\n"), 0o644))

	langs := walkLangs(context.Background(), dir, defaultMaxFiles, defaultMaxLangs)

	byExt := map[string]LangStat{}
	for _, l := range langs {
		byExt[l.Ext] = l
	}
	require.Contains(t, byExt, "go")
	assert.Equal(t, 2, byExt["go"].Files, "node_modules should be skipped")
	assert.Equal(t, 4, byExt["go"].Lines)
	assert.Equal(t, 1, byExt["md"].Files)
}

func TestGather_NotARepo(t *testing.T) {
	dir := t.TempDir()
	info, err := Gather(context.Background(), dir)
	require.Error(t, err)
	require.NotNil(t, info)
	assert.NotNil(t, info.Err)
}

func TestParseLogSanitizes(t *testing.T) {
	out := "abc1234\x1f" + "evil\x1b]0;x\x07 subject\x1f" + "2 hours ago\n"
	got := parseLog(out)
	require.Len(t, got, 1)
	assert.NotContains(t, got[0].Subject, "\x1b")
	assert.Equal(t, "abc1234", got[0].Hash)
}
