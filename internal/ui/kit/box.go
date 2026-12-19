package kit

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Box draws lines inside a rounded border with the title set into the top
// edge, the way panel-based terminal UIs label their panes. The result is
// exactly h lines of exactly w columns; the caller guarantees w >= 4, h >= 3.
// The focused box gets the highlighted border.
func Box(title string, lines []string, w, h int, focused bool) []string {
	st := StylePanel
	if focused {
		st = StylePanelFocus
	}
	inner := w - 2
	title = Truncate(title, max(inner-2, 0))
	fill := max(inner-1-lipgloss.Width(title), 0)
	out := make([]string, 0, h)
	out = append(out, st.Render("╭─")+title+st.Render(strings.Repeat("─", fill)+"╮"))
	side := st.Render("│")
	for i := 0; i < h-2; i++ {
		ln := ""
		if i < len(lines) {
			ln = lines[i]
		}
		out = append(out, side+PadRight(Truncate(ln, inner), inner)+side)
	}
	return append(out, st.Render("╰"+strings.Repeat("─", inner)+"╯"))
}

// boxed renders one pane: its first line becomes the border title. Panes too
// small for a border are drawn bare.
func boxed(pane func(w, h int) []string, w, h int, focused bool) []string {
	if w < 4 || h < 3 {
		return FitLines(pane(w, h), w, h)
	}
	in := FitLines(pane(w-2, h-1), w-2, h-1)
	return Box(in[0], in[1:], w, h, focused)
}
