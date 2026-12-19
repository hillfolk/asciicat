package kit

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Truncate cuts s to at most w display columns, appending "…" when cut.
func Truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}

// PadRight pads s with spaces to w display columns; wider strings are unchanged.
func PadRight(s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// Wrap breaks s into rows of at most w display columns, at spaces where it can
// and inside a word only when the word alone is wider than w. Widths are
// measured per grapheme, so wide (CJK) characters count as two. A row that
// still cannot fit (a wide character at w = 1) is cut. An empty s gives one
// empty row; w <= 0 gives one empty row.
func Wrap(s string, w int) []string {
	if w <= 0 || s == "" {
		return []string{""}
	}
	rows := strings.Split(ansi.Wrap(s, w, ""), "\n")
	for i, r := range rows {
		r = strings.TrimRight(r, " ")
		if lipgloss.Width(r) > w {
			r = Truncate(r, w)
		}
		rows[i] = r
	}
	return rows
}
