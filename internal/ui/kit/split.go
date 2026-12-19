package kit

// WideThreshold is the width from which list and detail sit side by side.
const WideThreshold = 100

// Split is the list/detail layout for a given screen size.
type Split struct {
	ListW, DetailW, H int
	Wide              bool
}

// ComputeSplit lays out list and detail panes. All values are >= 0.
func ComputeSplit(width, height int) Split {
	width, height = max(width, 0), max(height, 0)
	if width < WideThreshold {
		return Split{ListW: width, DetailW: width, H: height}
	}
	listW := min(max(width*40/100, 30), 50)
	return Split{ListW: listW, DetailW: width - listW, H: height, Wide: true}
}
