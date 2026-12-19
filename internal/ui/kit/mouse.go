package kit

import "github.com/charmbracelet/lipgloss"

// MouseKind is what the mouse did.
type MouseKind int

const (
	MouseClick MouseKind = iota // left button pressed
	MouseWheelUp
	MouseWheelDown
)

// MouseMsg is a mouse event inside the active tab's body. X and Y are relative
// to the body's top-left corner; W and H are the body size the tab was drawn at.
type MouseMsg struct {
	X, Y, W, H int
	Kind       MouseKind
}

// Pane is the part of a split view under the mouse.
type Pane int

const (
	PaneNone Pane = iota
	PaneList
	PaneDetail
)

// WheelStep is how many lines one wheel notch scrolls a pager.
const WheelStep = 3

// HitSplit maps a mouse event onto the layout RenderSplit draws. It returns the
// pane and the position inside it: x counts columns inside the border, y counts
// the pane's lines, with line 0 the title on the top border, exactly as the
// pane's own line slice is indexed. inside is false on a border.
func HitSplit(m MouseMsg, focusDetail bool) (p Pane, x, y int, inside bool) {
	if m.X < 0 || m.Y < 0 || m.X >= m.W || m.Y >= m.H {
		return PaneNone, 0, 0, false
	}
	sp := ComputeSplit(m.W, m.H)
	p, left, pw := PaneList, 0, m.W
	switch {
	case !sp.Wide && focusDetail:
		p = PaneDetail
	case sp.Wide && m.X >= sp.ListW:
		p, left, pw = PaneDetail, sp.ListW, sp.DetailW
	case sp.Wide:
		pw = sp.ListW
	}
	if pw < 4 || m.H < 3 { // drawn without a border
		return p, m.X - left, m.Y, true
	}
	x, y = m.X-left-1, m.Y
	inside = x >= 0 && x < pw-2 && y < m.H-1
	return p, x, y, inside
}

// LabelAt returns the index of the label under column x when the labels are
// laid out left to right with gap columns between them, or -1.
func LabelAt(x int, labels []string, gap int) int {
	at := 0
	for i, l := range labels {
		w := lipgloss.Width(l)
		if x >= at && x < at+w {
			return i
		}
		at += w + gap
	}
	return -1
}
