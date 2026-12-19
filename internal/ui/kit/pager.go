package kit

import (
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// MaxPagerLines caps how many lines a Pager keeps.
const MaxPagerLines = 20000

// Pager is a scrollable text view on top of bubbles/viewport.
type Pager struct {
	vp        viewport.Model
	lines     []string
	truncated bool
	fitW      int // width the viewport content was last fitted to; -1 = stale
}

func (p *Pager) set(lines []string) {
	p.truncated = len(lines) > MaxPagerLines
	if p.truncated {
		lines = lines[:MaxPagerLines]
	}
	// A tab counts as 0 columns for width math but the terminal expands it, so
	// make every tab 4 spaces. Tabs are never part of an escape sequence.
	for i, ln := range lines {
		lines[i] = strings.ReplaceAll(ln, "\t", "    ")
	}
	p.lines, p.fitW = lines, -1
	p.vp.GotoTop()
}

// SetText shows already-sanitized plain text. Any escape sequence left in it is stripped,
// never interpreted as styling.
func (p *Pager) SetText(s string) {
	s = ansi.Strip(s)
	p.set(strings.Split(strings.TrimSuffix(s, "\n"), "\n"))
}

// SetStyledLines shows lines the caller styled with lipgloss.
func (p *Pager) SetStyledLines(lines []string) {
	p.set(append([]string(nil), lines...))
}

// Update handles j/k/pgup/pgdn/g/G/space.
func (p *Pager) Update(msg tea.KeyMsg) bool {
	switch msg.String() {
	case "j", "down":
		p.vp.ScrollDown(1)
	case "k", "up":
		p.vp.ScrollUp(1)
	case "pgdown", " ", "space":
		p.vp.PageDown()
	case "pgup":
		p.vp.PageUp()
	case "g":
		p.vp.GotoTop()
	case "G":
		p.vp.GotoBottom()
	default:
		return false
	}
	return true
}

// View renders exactly h lines, each at most w columns. Zero size gives "".
func (p *Pager) View(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	body := h
	if p.truncated {
		body--
	}
	if p.fitW != w {
		fit := make([]string, len(p.lines))
		for i, ln := range p.lines {
			fit[i] = ansi.Truncate(ln, w, "")
		}
		p.vp.SetContent(strings.Join(fit, "\n"))
		p.fitW = w
	}
	var out []string
	if body > 0 {
		p.vp.Width, p.vp.Height = w, body
		// Pad/cut to exactly body lines ourselves so the result never depends on viewport styling.
		out = strings.Split(p.vp.View(), "\n")
		out = append(out, make([]string, body)...)[:body]
	}
	if p.truncated {
		out = append(out, StyleDim.Render("… 잘림 (최대 20000줄)"))
	}
	for i := range out {
		out[i] = Truncate(out[i], w)
	}
	return strings.Join(out, "\n")
}
