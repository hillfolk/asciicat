package kit

import (
	"fmt"
	"strings"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Row is one list entry. Mark is the right-aligned status glyph. Text stays
// plain (the filter matches it); Dim renders the row faint.
type Row struct {
	ID, Text, Mark string
	Dim            bool
	// Styled, when set, is drawn instead of Text on a row that is neither
	// selected nor dim. It must have the same display width as Text; filtering
	// and selection always use Text.
	Styled string
}

// List is a scrollable, filterable single-column list.
type List struct {
	rows      []Row
	visible   []Row
	cursor    int
	offset    int
	filter    string
	filtering bool

	// Markable turns on multi-select: space toggles the current row, ctrl+a
	// marks every visible row and u clears all marks. Off by default.
	Markable bool
	marks    map[string]bool
}

// markPrefix is shown before marked rows; unmarked rows get blanks of equal width.
const (
	markPrefix   = "◉ "
	unmarkPrefix = "  "
)

// Marked returns the marked rows in list order, including rows a filter hides.
func (l *List) Marked() []Row {
	var out []Row
	for _, r := range l.rows {
		if l.marks[r.ID] {
			out = append(out, r)
		}
	}
	return out
}

// MarkedVisible returns the marked rows that pass the active filter, in list
// order. Bulk actions apply to these only.
func (l *List) MarkedVisible() []Row {
	var out []Row
	for _, r := range l.visible {
		if l.marks[r.ID] {
			out = append(out, r)
		}
	}
	return out
}

// HiddenMarked counts the marked rows the active filter hides.
func (l *List) HiddenMarked() int { return len(l.marks) - len(l.MarkedVisible()) }

// ClearMarks removes every mark.
func (l *List) ClearMarks() { l.marks = nil }

// Mark marks the rows with the given IDs; IDs without a row are ignored.
func (l *List) Mark(ids ...string) {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	for _, r := range l.rows {
		if want[r.ID] {
			if l.marks == nil {
				l.marks = map[string]bool{}
			}
			l.marks[r.ID] = true
		}
	}
}

// Unmark removes the marks of the given row IDs.
func (l *List) Unmark(ids ...string) {
	for _, id := range ids {
		delete(l.marks, id)
	}
}

func (l *List) toggleMark() {
	r, ok := l.Selected()
	if !ok {
		return
	}
	if l.marks == nil {
		l.marks = map[string]bool{}
	}
	if l.marks[r.ID] {
		delete(l.marks, r.ID)
		return
	}
	l.marks[r.ID] = true
}

func (l *List) markVisible() {
	if l.marks == nil {
		l.marks = map[string]bool{}
	}
	for _, r := range l.visible {
		l.marks[r.ID] = true
	}
}

// dropStaleMarks forgets marks whose rows no longer exist.
func (l *List) dropStaleMarks() {
	if len(l.marks) == 0 {
		return
	}
	present := make(map[string]bool, len(l.rows))
	for _, r := range l.rows {
		present[r.ID] = true
	}
	for id := range l.marks {
		if !present[id] {
			delete(l.marks, id)
		}
	}
}

// SetRows replaces the rows, keeping the cursor on the same ID when it still exists.
func (l *List) SetRows(rows []Row) {
	var id string
	if r, ok := l.Selected(); ok {
		id = r.ID
	}
	l.rows = rows
	l.dropStaleMarks()
	l.refilter()
	l.cursor = 0
	for i, r := range l.visible {
		if r.ID == id && id != "" {
			l.cursor = i
			break
		}
	}
	l.offset = 0
}

func (l *List) refilter() {
	if l.filter == "" {
		l.visible = l.rows
		return
	}
	needle := strings.ToLower(l.filter)
	l.visible = l.visible[:0:0]
	for _, r := range l.rows {
		if strings.Contains(strings.ToLower(r.Text), needle) {
			l.visible = append(l.visible, r)
		}
	}
}

// Selected returns the row under the cursor.
func (l *List) Selected() (Row, bool) {
	if l.cursor < 0 || l.cursor >= len(l.visible) {
		return Row{}, false
	}
	return l.visible[l.cursor], true
}

// FilterApplied reports whether a filter text is set (typed or applied).
func (l *List) FilterApplied() bool { return l.filter != "" }

// ClearFilter removes the filter, keeping the selected row.
func (l *List) ClearFilter() { l.setFilter("") }

// Filtering reports whether the user is typing a filter.
func (l *List) Filtering() bool { return l.filtering }

// Update handles j/k/up/down/g/G, "/" to filter and esc to clear it.
func (l *List) Update(msg tea.KeyMsg) (handled bool) {
	if l.filtering {
		return l.updateFilter(msg)
	}
	switch msg.String() {
	case "j", "down":
		l.move(1)
	case "k", "up":
		l.move(-1)
	case "g":
		l.cursor = 0
	case "G":
		l.cursor = max(len(l.visible)-1, 0)
	case "/":
		l.filtering = true
	case " ", "space":
		if !l.Markable {
			return false
		}
		l.toggleMark()
	case "ctrl+a":
		if !l.Markable {
			return false
		}
		l.markVisible()
	case "u":
		if !l.Markable {
			return false
		}
		l.ClearMarks()
	case "esc":
		if l.filter == "" {
			return false
		}
		l.setFilter("")
	default:
		return false
	}
	return true
}

func (l *List) updateFilter(msg tea.KeyMsg) bool {
	switch msg.Type {
	case tea.KeyEsc:
		l.filtering = false
		l.setFilter("")
	case tea.KeyEnter:
		l.filtering = false
	case tea.KeyBackspace:
		if r := []rune(l.filter); len(r) > 0 {
			l.setFilter(string(r[:len(r)-1]))
		}
	case tea.KeySpace:
		l.setFilter(l.filter + " ")
	case tea.KeyRunes:
		l.setFilter(l.filter + string(msg.Runes))
	}
	return true
}

// setFilter changes the filter, keeping the cursor on the selected row when
// it is still visible and moving it to the first row otherwise.
func (l *List) setFilter(f string) {
	var id string
	if r, ok := l.Selected(); ok {
		id = r.ID
	}
	l.filter = f
	l.refilter()
	l.cursor, l.offset = 0, 0
	for i, r := range l.visible {
		if r.ID == id && id != "" {
			l.cursor = i
			break
		}
	}
}

// Scroll moves the cursor by d rows (mouse wheel).
func (l *List) Scroll(d int) { l.move(d) }

// ClickRow selects the row drawn on line y of the last View, where line 0 is
// the title. It reports whether a row was there.
func (l *List) ClickRow(y int) bool {
	i := l.offset + y - 1
	if y < 1 || i < 0 || i >= len(l.visible) {
		return false
	}
	l.cursor = i
	return true
}

func (l *List) move(d int) {
	l.cursor = min(max(l.cursor+d, 0), max(len(l.visible)-1, 0))
}

// View renders exactly h lines, each at most w columns. Zero size gives "".
func (l *List) View(title string, w, h int, focused bool, empty string) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	if n := len(l.marks); n > 0 {
		if hidden := l.HiddenMarked(); hidden > 0 {
			title += fmt.Sprintf(i18n.T(" 선택 %d/%d"), n-hidden, n)
		} else {
			title += fmt.Sprintf(i18n.T(" 선택 %d"), n)
		}
	}
	head := StyleTitle.Render(title)
	if l.filtering || l.filter != "" {
		f := " /" + l.filter
		if l.filtering {
			f += "_"
		}
		head += StyleFilter.Render(f)
	}
	lines := []string{head}
	body := h - 1
	if len(l.visible) == 0 {
		lines = append(lines, StyleDim.Render(empty))
	} else if body > 0 {
		l.offset = min(max(l.offset, l.cursor-body+1), l.cursor)
		for i := l.offset; i < len(l.visible) && i < l.offset+body; i++ {
			lines = append(lines, l.renderRow(l.visible[i], w, i == l.cursor, focused))
		}
	}
	out := make([]string, h)
	for i := range out {
		if i < len(lines) {
			out[i] = Truncate(lines[i], w)
		}
	}
	return strings.Join(out, "\n")
}

func (l *List) renderRow(r Row, w int, selected, focused bool) string {
	mark := ""
	if r.Mark != "" {
		mark = " " + r.Mark
	}
	prefix := ""
	if len(l.marks) > 0 {
		prefix = unmarkPrefix
		if l.marks[r.ID] {
			prefix = markPrefix
		}
	}
	room := max(w-lipgloss.Width(prefix), 0)
	text := Truncate(r.Text, max(room-lipgloss.Width(mark), 0))
	line := prefix + PadRight(text, room-lipgloss.Width(mark)) + mark
	line = Truncate(line, w)
	switch {
	case selected && focused:
		return StyleSelected.Render(line)
	case selected:
		return StyleTitle.Render(line)
	case r.Dim:
		return StyleDim.Render(line)
	}
	// Unselected rows carry no background, so the parts can be colored separately.
	body := PadRight(text, room-lipgloss.Width(mark))
	if r.Styled != "" {
		body = PadRight(Truncate(r.Styled, max(room-lipgloss.Width(mark), 0)), room-lipgloss.Width(mark))
	}
	if prefix == markPrefix {
		prefix = StyleMark.Render(prefix)
	}
	if mark != "" {
		mark = " " + ColorGlyph(r.Mark)
	}
	return Truncate(prefix+body+mark, w)
}
