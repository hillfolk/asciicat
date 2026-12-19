package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnterDir(t *testing.T) {
	orig, err := os.Getwd()
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Chdir(orig) })

	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	assert.ErrorContains(t, enterDir(filepath.Join(dir, "nope")), "경로를 열 수 없습니다")
	assert.ErrorContains(t, enterDir(file), "디렉터리가 아닙니다")

	require.NoError(t, enterDir(dir))
	got, err := os.Getwd()
	require.NoError(t, err)
	want, _ := filepath.EvalSymlinks(dir)
	gotReal, _ := filepath.EvalSymlinks(got)
	assert.Equal(t, want, gotReal)
}

func TestRootTakesAtMostOnePath(t *testing.T) {
	assert.NoError(t, rootCmd.Args(rootCmd, nil))
	assert.NoError(t, rootCmd.Args(rootCmd, []string{"some/dir"}))
	assert.Error(t, rootCmd.Args(rootCmd, []string{"a", "b"}))
}
