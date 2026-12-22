package kit

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Palette. Colors are ANSI 256 so they degrade on small palettes; lipgloss
// drops them entirely when the output is not a color terminal (or NO_COLOR is set).
const (
	colPink   = lipgloss.Color("212")
	colPurple = lipgloss.Color("99")
	colDeep   = lipgloss.Color("57")
	colCyan   = lipgloss.Color("80")
	colBlue   = lipgloss.Color("111")
	colGreen  = lipgloss.Color("114")
	colYellow = lipgloss.Color("221")
	colOrange = lipgloss.Color("215")
	colRed    = lipgloss.Color("204")
	colGray   = lipgloss.Color("245")
	colLight  = lipgloss.Color("230")
)

// Shared styles.
var (
	StyleTitle    = lipgloss.NewStyle().Bold(true).Foreground(colPink)
	StyleSelected = lipgloss.NewStyle().Bold(true).Foreground(colLight).Background(colDeep)
	StyleDim      = lipgloss.NewStyle().Foreground(colGray)
	StyleErr      = lipgloss.NewStyle().Bold(true).Foreground(colRed)
	StyleOK       = lipgloss.NewStyle().Foreground(colGreen)
	StyleWarn     = lipgloss.NewStyle().Foreground(colYellow)
	StyleInfo     = lipgloss.NewStyle().Foreground(colGreen)
	StyleAdd      = lipgloss.NewStyle().Foreground(colGreen)
	StyleDel      = lipgloss.NewStyle().Foreground(colRed)
	StyleHunk     = lipgloss.NewStyle().Foreground(colCyan)
	StyleDiffHead = lipgloss.NewStyle().Bold(true).Foreground(colYellow)
	StyleBorder   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colPink).Padding(0, 1)

	// Chrome.
	StyleBrand      = lipgloss.NewStyle().Bold(true).Foreground(colLight).Background(colPink)
	StyleLogo       = lipgloss.NewStyle().Foreground(colPink)
	StyleRepo       = lipgloss.NewStyle().Bold(true).Foreground(colBlue)
	StyleBranch     = lipgloss.NewStyle().Foreground(colGreen)
	StyleTab        = lipgloss.NewStyle().Foreground(colBlue)
	StyleTabActive  = lipgloss.NewStyle().Bold(true).Foreground(colLight).Background(colPurple)
	StyleKey        = lipgloss.NewStyle().Bold(true).Foreground(colCyan)
	StyleDivider    = lipgloss.NewStyle().Foreground(colPurple)
	StyleFilter     = lipgloss.NewStyle().Foreground(colYellow)
	StyleMark       = lipgloss.NewStyle().Foreground(colOrange)
	StyleHash       = lipgloss.NewStyle().Foreground(colYellow)
	StyleNumber     = lipgloss.NewStyle().Foreground(colPurple)
	StylePanel      = lipgloss.NewStyle().Foreground(colPurple)
	StylePanelFocus = lipgloss.NewStyle().Bold(true).Foreground(colGreen)
	StyleSpinner    = lipgloss.NewStyle().Bold(true).Foreground(colPink)

	// Branch graph decorations.
	StyleRefHead   = lipgloss.NewStyle().Bold(true).Foreground(colCyan)
	StyleRefLocal  = lipgloss.NewStyle().Bold(true).Foreground(colGreen)
	StyleRefRemote = lipgloss.NewStyle().Foreground(colRed)
	StyleRefTag    = lipgloss.NewStyle().Foreground(colYellow)
)

var graphColors = []lipgloss.Color{colPink, colCyan, colGreen, colYellow, colPurple, colOrange, colBlue, colRed}

// GraphStyle is the color of the nth lane of the branch graph; lanes cycle through the palette.
func GraphStyle(lane int) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(graphColors[lane%len(graphColors)])
}

// ColorGlyph colors a leading or standalone status glyph (✓ ✗ ● -) by meaning.
// Text without a known glyph is returned unchanged. Do not use it on a line that
// will be wrapped in a background style: the inner reset would cut the background.
func ColorGlyph(s string) string {
	for glyph, st := range map[string]lipgloss.Style{"✓": StyleOK, "✗": StyleErr, "●": StyleWarn} {
		if strings.HasPrefix(s, glyph) {
			return st.Render(glyph) + strings.TrimPrefix(s, glyph)
		}
	}
	return s
}

// RenderHint renders a key hint: the key highlighted, the label dim.
func RenderHint(key, label string) string {
	return StyleKey.Render(key) + " " + StyleDim.Render(label)
}

// CatStyle is the cat's color for a mood.
func CatStyle(m Mood) lipgloss.Style {
	switch m {
	case MoodLoading:
		return lipgloss.NewStyle().Foreground(colYellow)
	case MoodHappy:
		return lipgloss.NewStyle().Foreground(colGreen)
	case MoodUpset:
		return lipgloss.NewStyle().Foreground(colRed)
	}
	return lipgloss.NewStyle().Foreground(colOrange)
}
