package kit

import "github.com/charmbracelet/lipgloss"

// Shared styles. Colors are ANSI 256 so they degrade on small palettes.
var (
	StyleTitle    = lipgloss.NewStyle().Bold(true)
	StyleSelected = lipgloss.NewStyle().Reverse(true)
	StyleDim      = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	StyleErr      = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	StyleOK       = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	StyleAdd      = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	StyleDel      = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	StyleHunk     = lipgloss.NewStyle().Foreground(lipgloss.Color("37"))
	StyleBorder   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
)
