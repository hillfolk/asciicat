package termui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenFileCmd_ReadsContent(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\nthree\n"), 0o644))

	msg := openFileCmd(dir, "a.txt")().(fileLoadedMsg)
	require.NoError(t, msg.err)
	assert.False(t, msg.binary)
	assert.Equal(t, "one", msg.lines[0])
	assert.Equal(t, "two", msg.lines[1])
}

func TestOpenFileCmd_BinaryDetected(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bin"), []byte{0x00, 0x01, 0x02}, 0o644))

	msg := openFileCmd(dir, "bin")().(fileLoadedMsg)
	assert.True(t, msg.binary)
	assert.Nil(t, msg.lines)
}

func TestOpenFileCmd_MissingFile(t *testing.T) {
	msg := openFileCmd(t.TempDir(), "nope.txt")().(fileLoadedMsg)
	assert.Error(t, msg.err)
}

func TestViewerScrollClamp(t *testing.T) {
	v := &fileViewer{path: "x", lines: make([]string, 10)}
	const viewport = 4

	v.scrollBy(100, viewport) // overscroll down
	assert.Equal(t, len(v.lines)-viewport, v.scroll, "clamps to last full page")

	v.scrollBy(-100, viewport) // overscroll up
	assert.Equal(t, 0, v.scroll)

	v.toBottom(viewport)
	assert.Equal(t, len(v.lines)-viewport, v.scroll)
	v.toTop()
	assert.Equal(t, 0, v.scroll)
}

func TestViewerRender(t *testing.T) {
	v := &fileViewer{path: "cmd/run.go", lines: []string{"package main", "func main() {}"}}
	out := v.render(40, 6)
	assert.Contains(t, out, "cmd/run.go")   // title
	assert.Contains(t, out, "package main") // content
	assert.Contains(t, out, "1")            // line number gutter
}

func TestViewerRender_BinaryAndError(t *testing.T) {
	assert.Contains(t, (&fileViewer{path: "x", binary: true}).render(40, 6), "binary")
	assert.Contains(t, (&fileViewer{path: "x", loading: true}).render(40, 6), "loading")
}

func TestViewerRender_ClipsToWidth(t *testing.T) {
	long := strings.Repeat("x", 200)
	v := &fileViewer{path: "x", lines: []string{long}}
	for _, line := range strings.Split(v.render(30, 5), "\n") {
		assert.LessOrEqual(t, lipgloss.Width(line), 30, "no rendered line should blow past the pane width")
	}
}

func TestOpenFileCmd_SanitizesControlBytes(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "e.txt"), []byte("a\x1b[2Jb\n\x1b]0;x\x07c\n"), 0o644))

	msg := openFileCmd(dir, "e.txt")().(fileLoadedMsg)
	require.NoError(t, msg.err)
	for _, l := range msg.lines {
		assert.NotContains(t, l, "\x1b")
	}
}
