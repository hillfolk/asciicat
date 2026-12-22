package kit

import (
	"strings"

	"github.com/hillfolk/asciicat/internal/i18n"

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

// View renders the dialog in exactly h lines of at most w columns ("" when
// either is 0). The prompt wraps to the dialog's inner width and a long choice
// list scrolls with the cursor. When not everything fits, the buttons come
// first, then the selected choice, the checkbox, the prompt, the other
// choices and finally the blank separators.
func (c Confirm) View(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	// The border and its padding take 4 columns and 2 rows.
	if w < 8 || h < 3 {
		return strings.Join(FitLines(c.layout(w, h), w, h), "\n")
	}
	box := StyleBorder.Render(strings.Join(c.layout(w-4, h-2), "\n"))
	return strings.Join(FitLines(strings.Split(box, "\n"), w, h), "\n")
}

// layout returns at most n content rows of at most w columns.
func (c Confirm) layout(w, n int) []string {
	run, cancel := i18n.T("[ 실행 (y) ]"), i18n.T("[ 취소 (n) ]")
	if c.focusRun {
		run = StyleSelected.Render(run)
	} else {
		cancel = StyleSelected.Render(cancel)
	}
	buttons := Truncate(run+"  "+cancel, w)

	var prompt []string
	for _, ln := range strings.Split(c.req.Prompt, "\n") {
		for _, row := range Wrap(ln, w) {
			prompt = append(prompt, StyleTitle.Render(row))
		}
	}
	toggle := ""
	if c.req.Toggle != "" {
		box := "[ ]"
		if c.toggle {
			box = "[x]"
		}
		toggle = Truncate(box+" "+c.req.Toggle, w)
	}

	// Hand out the n rows by priority.
	rem := n - 1 // the buttons
	take := func(want int) int {
		got := min(max(want, 0), max(rem, 0))
		rem -= got
		return got
	}
	nChoices := len(c.req.Choices)
	sel := take(min(nChoices, 1))
	tog := 0
	if toggle != "" {
		tog = take(1)
	}
	np := take(len(prompt))
	k := sel + take(nChoices-sel) // rows for the choice window
	gapA := 0
	if np > 0 && k+tog > 0 {
		gapA = take(1)
	}
	gapB := 0
	if np+k+tog > 0 {
		gapB = take(1)
	}

	rows := append([]string(nil), prompt[:np]...)
	if gapA > 0 {
		rows = append(rows, "")
	}
	if k > 0 {
		start := min(max(c.choice-k/2, 0), nChoices-k)
		for i := start; i < start+k; i++ {
			mark := "( )"
			if i == c.choice {
				mark = "(•)"
			}
			rows = append(rows, Truncate(mark+" "+c.req.Choices[i], w))
		}
	}
	if tog > 0 {
		rows = append(rows, toggle)
	}
	if gapB > 0 {
		rows = append(rows, "")
	}
	return append(rows, buttons)
}
