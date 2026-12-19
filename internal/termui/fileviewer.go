package termui

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/hillfolk/asciicat/internal/safe"
)

// Viewer file-size and line caps keep a huge or binary file from blowing up the
// pager.
const (
	viewerMaxBytes = 2 << 20 // 2 MiB read cap
	viewerMaxLines = 20000   // line cap after which content is truncated
)

var (
	viewerTitleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	lineNoStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

// fileViewer is a minimal read-only pager shown in place of the terminal pane.
type fileViewer struct {
	path      string   // repo-relative path, for the title
	lines     []string // file content split into lines
	scroll    int      // index of the first visible line
	err       error    // load error, if any
	binary    bool     // true when the file looks binary
	truncated bool     // true when the file exceeded viewerMaxLines
	loading   bool     // true until the load command completes
}

// fileLoadedMsg delivers the result of reading a file off the Bubble Tea loop.
type fileLoadedMsg struct {
	path      string
	lines     []string
	err       error
	binary    bool
	truncated bool
}

// openFileCmd reads root/path on a background goroutine and reports the result.
// Reading is capped and binary content is detected (NUL byte) so the pager never
// dumps control bytes into the host terminal.
func openFileCmd(root, path string) tea.Cmd {
	full := filepath.Join(root, path)
	return func() tea.Msg {
		f, err := os.Open(full)
		if err != nil {
			return fileLoadedMsg{path: path, err: err}
		}
		defer func() { _ = f.Close() }()

		buf := make([]byte, viewerMaxBytes)
		n, _ := f.Read(buf)
		data := buf[:n]

		if bytes.IndexByte(data, 0) >= 0 {
			return fileLoadedMsg{path: path, binary: true}
		}

		lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		for i := range lines {
			lines[i] = safe.CleanText(lines[i]) // CleanText keeps tabs so render can expand indentation
		}
		truncated := false
		if len(lines) > viewerMaxLines {
			lines = lines[:viewerMaxLines]
			truncated = true
		}
		return fileLoadedMsg{path: path, lines: lines, truncated: truncated}
	}
}

// scrollBy moves the viewport by delta lines, clamped to content, keeping at
// least one line on screen.
func (v *fileViewer) scrollBy(delta, viewportH int) {
	v.scroll += delta
	v.clamp(viewportH)
}

func (v *fileViewer) toTop() { v.scroll = 0 }
func (v *fileViewer) toBottom(viewportH int) {
	v.scroll = len(v.lines)
	v.clamp(viewportH)
}

func (v *fileViewer) clamp(viewportH int) {
	hi := len(v.lines) - viewportH
	if hi < 0 {
		hi = 0
	}
	if v.scroll > hi {
		v.scroll = hi
	}
	if v.scroll < 0 {
		v.scroll = 0
	}
}

// render draws the viewer into a width x height block (excluding the surrounding
// border, which the caller adds). The first row is the file title; the rest is
// content with a gutter of line numbers.
func (v *fileViewer) render(width, height int) string {
	if height < 1 {
		height = 1
	}
	title := viewerTitleStyle.Render("📄 " + v.path)

	var status string
	switch {
	case v.loading:
		status = dimStyle.Render("loading…")
	case v.err != nil:
		status = errStyle.Render("error: " + v.err.Error())
	case v.binary:
		status = dimStyle.Render("[binary file — not shown]")
	}

	header := truncate(title, width)
	bodyH := height - 1 // one row for the title
	if bodyH < 1 {
		return header
	}

	if status != "" {
		return header + "\n" + truncate(status, width)
	}

	// Gutter width sized to the largest visible line number.
	last := v.scroll + bodyH
	if last > len(v.lines) {
		last = len(v.lines)
	}
	gutter := len(fmt.Sprintf("%d", last))
	if gutter < 3 {
		gutter = 3
	}

	var b strings.Builder
	b.WriteString(header)
	for i := 0; i < bodyH; i++ {
		b.WriteByte('\n')
		idx := v.scroll + i
		if idx >= len(v.lines) {
			continue // pad with blank lines
		}
		num := lineNoStyle.Render(fmt.Sprintf("%*d ", gutter, idx+1))
		content := strings.ReplaceAll(v.lines[idx], "\t", "    ")
		b.WriteString(truncate(num+content, width))
	}
	return b.String()
}
