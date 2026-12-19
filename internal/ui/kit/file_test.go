package kit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func TestReadFileSanitizes(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "one\x1b[31mred\x1b[0m\n\tindented\r\nthree\n")
	lines, binary, truncated, err := ReadFile(root, "a.txt")
	require.NoError(t, err)
	assert.False(t, binary)
	assert.False(t, truncated)
	require.Len(t, lines, 3)
	for _, l := range lines {
		assert.NotContains(t, l, "\x1b")
	}
	assert.Equal(t, "\tindented", lines[1], "tabs must survive for the pager")
}

func TestReadFileBinary(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "b.bin"), "abc\x00def")
	lines, binary, _, err := ReadFile(root, "b.bin")
	require.NoError(t, err)
	assert.True(t, binary)
	assert.Empty(t, lines)
}

func TestReadFileRejectsEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	writeFile(t, filepath.Join(root, "ok.txt"), "ok")
	writeFile(t, filepath.Join(base, "secret.txt"), "secret")
	require.NoError(t, os.Symlink(filepath.Join(base, "secret.txt"), filepath.Join(root, "link")))
	require.NoError(t, os.Symlink(base, filepath.Join(root, "dirlink")))
	require.NoError(t, os.Symlink("ok.txt", filepath.Join(root, "inside")))

	for _, rel := range []string{"../secret.txt", "a/../../secret.txt", "/etc/hosts", "link", "dirlink/secret.txt", ""} {
		_, _, _, err := ReadFile(root, rel)
		assert.Error(t, err, rel)
	}
	lines, _, _, err := ReadFile(root, "inside")
	require.NoError(t, err)
	assert.Equal(t, []string{"ok"}, lines)
}

func TestReadFileRejectsNonRegular(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, "d"), 0o755))
	_, _, _, err := ReadFile(root, "d")
	assert.Error(t, err)
}

func TestReadFileTruncates(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "big.txt"), strings.Repeat("x\n", MaxPagerLines+5))
	lines, binary, truncated, err := ReadFile(root, "big.txt")
	require.NoError(t, err)
	assert.False(t, binary)
	assert.True(t, truncated)
	assert.Len(t, lines, MaxPagerLines)

	writeFile(t, filepath.Join(root, "wide.txt"), strings.Repeat("y", readFileMaxBytes+10))
	lines, _, truncated, err = ReadFile(root, "wide.txt")
	require.NoError(t, err)
	assert.True(t, truncated)
	assert.Len(t, lines, 1)
}
