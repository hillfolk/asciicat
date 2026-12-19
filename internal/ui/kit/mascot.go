package kit

// CatMinWidth is the terminal width below which the root hides the cat.
const CatMinWidth = 60

// MoodInput holds the signals that can decide the cat's face. Several can be true at once.
type MoodInput struct{ Err, Loading, JustSucceeded, CIFailed bool }

// Mood is the cat's face.
type Mood int

const (
	MoodIdle Mood = iota
	MoodLoading
	MoodHappy
	MoodUpset
)

// PickMood chooses the face when several signals are true at once.
// The priority below is a policy meant to be customized: reorder the checks
// (e.g. put CIFailed first to always surface failing CI).
func PickMood(in MoodInput) Mood {
	switch {
	case in.Err:
		return MoodUpset
	case in.Loading:
		return MoodLoading
	case in.JustSucceeded:
		return MoodHappy
	case in.CIFailed:
		return MoodUpset
	}
	return MoodIdle
}

// Cat returns three lines, each 7 columns wide.
func Cat(m Mood) [3]string {
	eyes := map[Mood]string{MoodIdle: "o.o", MoodLoading: "-.-", MoodHappy: "^.^", MoodUpset: ">.<"}[m]
	return [3]string{` /\_/\ `, "( " + eyes + " )", ` > ^ < `}
}
