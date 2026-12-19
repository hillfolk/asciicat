package termui

// layout holds the computed geometry for one render: the outer width of each
// pane and the inner cell dimensions handed to the embedded terminal.
type layout struct {
	sidebarW     int // outer width of the sidebar box (incl. border)
	sidebarInner int // content width of the sidebar (excl. border)
	termW        int // outer width of the terminal box (incl. border)
	termCols     int // content columns of the terminal (excl. border)
	innerH       int // content height shared by both panes (excl. border)
}

// Layout tuning constants.
const (
	sidebarFraction = 34 // percent of width given to the sidebar
	sidebarMin      = 24
	sidebarMax      = 48
	termColsMin     = 20 // keep at least this many columns for the terminal
	borderThickness = 2  // left+right or top+bottom border cells
	footerRows      = 1  // reserved for the keybinding hint line
)

// computeLayout derives all pane geometry from the total terminal size. When
// sidebarHidden is true the right pane takes the full width. It is pure so the
// geometry can be unit tested.
func computeLayout(width, height int, sidebarHidden bool) layout {
	innerH := height - footerRows - borderThickness
	if innerH < 1 {
		innerH = 1
	}

	if sidebarHidden {
		return layout{
			sidebarW:     0,
			sidebarInner: 0,
			termW:        width,
			termCols:     clampMin(width-borderThickness, 1),
			innerH:       innerH,
		}
	}

	sw := splitWidths(width)
	tw := width - sw
	return layout{
		sidebarW:     sw,
		sidebarInner: clampMin(sw-borderThickness, 1),
		termW:        tw,
		termCols:     clampMin(tw-borderThickness, 1),
		innerH:       innerH,
	}
}

// splitWidths returns the sidebar width for a given total width, clamped so the
// sidebar stays within sensible bounds and the terminal keeps a usable minimum.
func splitWidths(width int) int {
	if width <= 0 {
		return 0
	}
	sw := width * sidebarFraction / 100
	if sw < sidebarMin {
		sw = sidebarMin
	}
	if sw > sidebarMax {
		sw = sidebarMax
	}
	// Ensure the terminal keeps a minimum number of columns (border included).
	if maxSidebar := width - (termColsMin + borderThickness); sw > maxSidebar {
		sw = maxSidebar
	}
	// On a very narrow screen, fall back to an even split.
	if sw < 1 {
		sw = width / 2
	}
	return sw
}

func clampMin(v, min int) int {
	if v < min {
		return min
	}
	return v
}
