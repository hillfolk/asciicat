package kit

import (
	"sort"
	"strings"

	"github.com/hillfolk/asciicat/internal/i18n"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// MaxPagerLines caps how many lines a Pager keeps.
const MaxPagerLines = 20000

// Pager is a scrollable text view on top of bubbles/viewport. Prose (SetText)
// is wrapped to the width it is drawn at; preformatted text (SetPre,
// SetStyledLines) keeps one row per line and is cut at the edge.
type Pager struct {
	vp        viewport.Model
	lines     []string
	wrap      bool
	truncated bool
	fitW      int   // width the viewport content was last fitted to; -1 = stale
	starts    []int // starts[i] is the first display row of source line i
}

func (p *Pager) set(lines []string, wrap bool) {
	p.truncated = len(lines) > MaxPagerLines
	if p.truncated {
		lines = lines[:MaxPagerLines]
	}
	// A tab counts as 0 columns for width math but the terminal expands it, so
	// make every tab 4 spaces. Tabs are never part of an escape sequence.
	for i, ln := range lines {
		lines[i] = strings.ReplaceAll(ln, "\t", "    ")
	}
	p.lines, p.wrap, p.fitW, p.starts = lines, wrap, -1, nil
	p.vp.GotoTop()
}

// SetText shows already-sanitized prose (bodies, comments, help, errors),
// wrapped on word boundaries to the width it is drawn at. Any escape sequence
// left in it is stripped, never interpreted as styling.
func (p *Pager) SetText(s string) {
	p.set(splitPlain(s), true)
}

// SetPre shows already-sanitized preformatted text (logs) one row per line,
// cut at the pane edge. Escape sequences are stripped.
func (p *Pager) SetPre(s string) {
	p.set(splitPlain(s), false)
}

// SetStyledLines shows preformatted lines the caller styled with lipgloss
// (diffs, file contents), one row per line, cut at the pane edge.
func (p *Pager) SetStyledLines(lines []string) {
	p.set(append([]string(nil), lines...), false)
}

func splitPlain(s string) []string {
	return strings.Split(strings.TrimSuffix(ansi.Strip(s), "\n"), "\n")
}

// srcAt returns the source line shown on display row y.
func (p *Pager) srcAt(y int) int {
	if p.starts == nil {
		return 0
	}
	// the last source line whose first row is at or above y
	i := sort.Search(len(p.starts), func(i int) bool { return p.starts[i] > y })
	return max(i-1, 0)
}

// fit lays the content out for width w, keeping the source line at the top of
// the view on top.
func (p *Pager) fit(w int) {
	top := p.srcAt(p.vp.YOffset)
	var rows []string
	p.starts = make([]int, len(p.lines))
	for i, ln := range p.lines {
		p.starts[i] = len(rows)
		if p.wrap {
			rows = append(rows, Wrap(ln, w)...)
		} else {
			rows = append(rows, ansi.Truncate(ln, w, ""))
		}
	}
	p.vp.SetContent(strings.Join(rows, "\n"))
	p.fitW = w
	if top < len(p.starts) {
		p.vp.SetYOffset(p.starts[top])
	}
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

// Scroll moves the view by d lines (mouse wheel); negative scrolls up.
func (p *Pager) Scroll(d int) {
	if d < 0 {
		p.vp.ScrollUp(-d)
		return
	}
	p.vp.ScrollDown(d)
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
	var out []string
	if body > 0 {
		p.vp.Width, p.vp.Height = w, body
		if p.fitW != w {
			p.fit(w)
		}
		// Pad/cut to exactly body lines ourselves so the result never depends on viewport styling.
		out = strings.Split(p.vp.View(), "\n")
		out = append(out, make([]string, body)...)[:body]
	}
	if p.truncated {
		out = append(out, StyleDim.Render(i18n.T("… 잘림 (최대 20000줄)")))
	}
	for i := range out {
		out[i] = Truncate(out[i], w)
	}
	return strings.Join(out, "\n")
}
