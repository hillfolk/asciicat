package kit

import (
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Interactive hands the terminal to a command and yields ExecDoneMsg.
func Interactive(tag, name string, args ...string) tea.Cmd {
	return tea.ExecProcess(exec.Command(name, args...), func(err error) tea.Msg {
		return ExecDoneMsg{Tag: tag, Err: err}
	})
}

// editorCommand picks $VISUAL, then $EDITOR, then "vi", and appends the file.
func editorCommand(path string) *exec.Cmd {
	editor := os.Getenv("VISUAL")
	if strings.TrimSpace(editor) == "" {
		editor = os.Getenv("EDITOR")
	}
	parts := strings.Fields(editor)
	if len(parts) == 0 {
		parts = []string{"vi"}
	}
	return exec.Command(parts[0], append(parts[1:], path)...)
}

// finishEdit turns the editor's result into EditorDoneMsg, deleting the temp
// file on failure or when it was left empty.
func finishEdit(tag, path string, runErr error) EditorDoneMsg {
	if runErr != nil {
		_ = os.Remove(path)
		return EditorDoneMsg{Tag: tag, Err: runErr}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		_ = os.Remove(path)
		return EditorDoneMsg{Tag: tag, Err: err}
	}
	if strings.TrimSpace(string(data)) == "" {
		_ = os.Remove(path)
		return EditorDoneMsg{Tag: tag}
	}
	return EditorDoneMsg{Tag: tag, Path: path}
}

// Edit opens the user's editor on a new "asciicat-*.md" temp file.
func Edit(tag string) tea.Cmd {
	f, err := os.CreateTemp("", "asciicat-*.md")
	if err != nil {
		return func() tea.Msg { return EditorDoneMsg{Tag: tag, Err: err} }
	}
	path := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return func() tea.Msg { return EditorDoneMsg{Tag: tag, Err: err} }
	}
	return tea.ExecProcess(editorCommand(path), func(err error) tea.Msg {
		return finishEdit(tag, path, err)
	})
}

// ColorDiff styles diff lines; the input must already be sanitized.
func ColorDiff(text string) []string {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i, ln := range lines {
		switch {
		case strings.HasPrefix(ln, "diff "):
			lines[i] = StyleDiffHead.Render(ln)
		case strings.HasPrefix(ln, "@@"):
			lines[i] = StyleHunk.Render(ln)
		case strings.HasPrefix(ln, "+"):
			lines[i] = StyleAdd.Render(ln)
		case strings.HasPrefix(ln, "-"):
			lines[i] = StyleDel.Render(ln)
		}
	}
	return lines
}
