package kit

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Confirm is a modal yes/no dialog with optional radio choices and a checkbox.
type Confirm struct {
	req      ConfirmRequest
	choice   int
	toggle   bool
	focusRun bool // false: the cancel button has focus (the default)
}

// NewConfirm builds a dialog focused on the cancel button.
func NewConfirm(r ConfirmRequest) Confirm { return Confirm{req: r} }

func (c Confirm) run() tea.Cmd {
	if c.req.Run == nil {
		return nil
	}
	return c.req.Run(c.choice, c.toggle)
}

// Update handles one key. done reports that the dialog should close; cmd is
// the request's Run result when the user confirmed.
func (c Confirm) Update(msg tea.KeyMsg) (next Confirm, done bool, cmd tea.Cmd) {
	switch msg.String() {
	case "y":
		return c, true, c.run()
	case "n", "esc":
		return c, true, nil
	case "j", "down":
		c.choice = min(c.choice+1, max(len(c.req.Choices)-1, 0))
	case "k", "up":
		c.choice = max(c.choice-1, 0)
	case " ", "space":
		if c.req.Toggle != "" {
			c.toggle = !c.toggle
		}
	case "tab", "left", "right":
		c.focusRun = !c.focusRun
	case "enter":
		if c.focusRun {
			return c, true, c.run()
		}
		return c, true, nil
	}
	return c, false, nil
}

// View renders the dialog box, each line at most w columns.
func (c Confirm) View(w int) string {
	if w <= 0 {
		return ""
	}
	lines := []string{StyleTitle.Render(c.req.Prompt), ""}
	for i, ch := range c.req.Choices {
		mark := "( )"
		if i == c.choice {
			mark = "(•)"
		}
		lines = append(lines, mark+" "+ch)
	}
	if c.req.Toggle != "" {
		box := "[ ]"
		if c.toggle {
			box = "[x]"
		}
		lines = append(lines, box+" "+c.req.Toggle)
	}
	run, cancel := "[ 실행 (y) ]", "[ 취소 (n) ]"
	if c.focusRun {
		run = StyleSelected.Render(run)
	} else {
		cancel = StyleSelected.Render(cancel)
	}
	lines = append(lines, "", run+"  "+cancel)
	out := StyleBorder.MaxWidth(w).Render(strings.Join(lines, "\n"))
	rows := strings.Split(out, "\n")
	for i := range rows {
		rows[i] = Truncate(rows[i], w)
	}
	return strings.Join(rows, "\n")
}
