package kit

import (
	"sync/atomic"
	"time"

	"github.com/hillfolk/asciicat/internal/i18n"
)

// SpinnerInterval is how often the root advances the spinner while something loads.
const SpinnerInterval = 90 * time.Millisecond

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// spinnerFrame is the current frame. The root model advances it on a tick;
// every view reads it, so all spinners on screen turn together.
var spinnerFrame atomic.Int64

// AdvanceSpinner moves every spinner to its next frame.
func AdvanceSpinner() { spinnerFrame.Add(1) }

// Spinner returns the current spinner frame: one column wide, colored.
func Spinner() string {
	return StyleSpinner.Render(spinnerFrames[int(spinnerFrame.Load())%len(spinnerFrames)])
}

// SpinnerFrameText returns the current frame without color, for text that gets its own style.
func SpinnerFrameText() string {
	return spinnerFrames[int(spinnerFrame.Load())%len(spinnerFrames)]
}

// LoadingText returns "<spinner> 불러오는 중…", the text shown where data is still on its way.
func LoadingText() string { return Spinner() + i18n.T(" 불러오는 중…") }
