package kit

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// FitLines pads or cuts lines to exactly h entries of at most w display columns.
func FitLines(lines []string, w, h int) []string {
	out := make([]string, max(h, 0))
	for i := range out {
		if i < len(lines) {
			out[i] = Truncate(lines[i], w)
		}
		if lipgloss.Width(out[i]) > w {
			out[i] = ""
		}
	}
	return out
}

// RenderSplit draws a list/detail tab body of exactly h lines of at most w
// columns for any w and h. Narrow screens show one pane (the detail when
// focusDetail), wide screens show both with a divider.
func RenderSplit(w, h int, focusDetail bool, list, detail func(w, h int) []string) string {
	if h <= 0 {
		return ""
	}
	if w <= 0 {
		return strings.Repeat("\n", h-1) // h empty lines
	}
	sp := ComputeSplit(w, h)
	if !sp.Wide {
		if focusDetail {
			return strings.Join(FitLines(detail(w, h), w, h), "\n")
		}
		return strings.Join(FitLines(list(w, h), w, h), "\n")
	}
	lw := sp.ListW - 1 // one column for the divider
	left := FitLines(list(lw, h), lw, h)
	right := FitLines(detail(sp.DetailW, h), sp.DetailW, h)
	out := make([]string, h)
	for i := range out {
		out[i] = PadRight(left[i], lw) + StyleDivider.Render("│") + right[i]
	}
	return strings.Join(out, "\n")
}

// EscStep is what an esc key press should do in a tab.
type EscStep int

// Esc steps, in priority order.
const (
	EscNone         EscStep = iota // nothing to undo
	EscStopTyping                  // the list is taking a typed filter: stop typing
	EscCancelBulk                  // cancel the bulk run (the running item finishes)
	EscFocusList                   // leave the detail pane / deeper level for the list, cancel nothing
	EscCancelList                  // cancel the in-flight list load
	EscCancelDetail                // cancel the selected item's detail load
	EscClearFilter                 // clear the applied list filter, keeping the selected row
)

// EscState is what a tab reports to NextEscStep.
type EscState struct {
	Typing        bool // the list is taking a typed "/" filter
	BulkRunning   bool
	Deeper        bool // the detail pane has focus or a deeper level is shown
	ListLoading   bool
	DetailLoading bool // the selected item's detail is loading
	FilterApplied bool
}

// NextEscStep orders the esc behavior shared by every tab: stop typing, then
// cancel a bulk run, then go back to the list, then cancel an in-flight load
// (the list's before the selected item's), then clear an applied filter.
func NextEscStep(s EscState) EscStep {
	switch {
	case s.Typing:
		return EscStopTyping
	case s.BulkRunning:
		return EscCancelBulk
	case s.Deeper:
		return EscFocusList
	case s.ListLoading:
		return EscCancelList
	case s.DetailLoading:
		return EscCancelDetail
	case s.FilterApplied:
		return EscClearFilter
	}
	return EscNone
}

// RemoveTemp deletes a temp file a tab owns but will not use; "" is ignored.
func RemoveTemp(path string) {
	if path != "" {
		_ = os.Remove(path)
	}
}

// EditorOutcome classifies an EditorDoneMsg for the tab that owns a tag prefix.
type EditorOutcome int

// Editor outcomes.
const (
	EditorForeign   EditorOutcome = iota // not this tab's tag: ignore, file untouched
	EditorDropped                        // tag number unparseable: file removed, nothing to report
	EditorFailed                         // the editor failed: file removed, report m.Err
	EditorCancelled                      // empty comment: nothing to do
	EditorReady                          // post the file at m.Path, then delete it
)

// ClassifyEditorDone parses the item number from a tag "<prefix><number>" and
// removes the temp file in every case where it will not be posted.
func ClassifyEditorDone(m EditorDoneMsg, prefix string) (n int, out EditorOutcome) {
	rest, ok := strings.CutPrefix(m.Tag, prefix)
	if !ok {
		return 0, EditorForeign
	}
	n, err := strconv.Atoi(rest)
	switch {
	case err != nil:
		RemoveTemp(m.Path)
		return 0, EditorDropped
	case m.Err != nil:
		RemoveTemp(m.Path)
		return n, EditorFailed
	case m.Path == "":
		return n, EditorCancelled
	}
	return n, EditorReady
}

// StatusCmd sets the status line.
func StatusCmd(text string) tea.Cmd {
	return func() tea.Msg { return StatusMsg{Text: text} }
}

// StatusErrCmd shows err on the status line.
func StatusErrCmd(err error) tea.Cmd {
	return func() tea.Msg { return StatusMsg{Err: err} }
}

// ConfirmCmd asks the root to show r.
func ConfirmCmd(r ConfirmRequest) tea.Cmd {
	return func() tea.Msg { return r }
}

// RunWithTimeout runs fn under a context that expires after d and is
// cancelled when fn returns. Tabs call it from inside a tea.Cmd.
func RunWithTimeout(d time.Duration, fn func(ctx context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return fn(ctx)
}

// RunAction runs fn inside a tea.Cmd under ActionTimeout and turns its error
// into the tab's result message with done. Every single user-initiated action
// goes through it.
func RunAction(fn func(ctx context.Context) error, done func(err error) tea.Msg) tea.Cmd {
	return func() tea.Msg { return done(RunWithTimeout(ActionTimeout, fn)) }
}

// ErrBulkRunning is reported when an action is started while a bulk run is in flight.
var ErrBulkRunning = errors.New("일괄 작업이 진행 중입니다")

// ErrPreparing is reported when a mutating key is pressed while the tab is
// still preparing a confirm prompt (e.g. reading the current branch).
var ErrPreparing = errors.New("준비 중입니다")

// ErrMarksHidden is reported when marks exist but the filter hides all of them.
var ErrMarksHidden = errors.New("선택한 항목이 필터에 가려져 있습니다")

// BulkState is a tab's handle on its in-flight bulk run: it makes the tab
// report Loading, refuses a second destructive action and lets esc cancel.
type BulkState struct{ cancel context.CancelFunc }

// Running reports whether a bulk run is in flight.
func (b *BulkState) Running() bool { return b.cancel != nil }

// Begin starts a bulk run and returns the context to hand to RunBulk.
func (b *BulkState) Begin() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	return ctx
}

// Cancel aborts the run; the tab still receives its BulkDoneMsg.
func (b *BulkState) Cancel() {
	if b.cancel != nil {
		b.cancel()
	}
}

// End releases the run's context once its BulkDoneMsg arrived.
func (b *BulkState) End() {
	b.Cancel()
	b.cancel = nil
}

// Start wraps run, the cmd builder of a confirmed bulk action: it refuses when
// a run is already in flight, else marks one begun and hands run its context.
func (b *BulkState) Start(run func(ctx context.Context) tea.Cmd) tea.Cmd {
	if b.Running() {
		return StatusErrCmd(ErrBulkRunning)
	}
	return run(b.Begin())
}
