// Package kit holds the shared Bubble Tea components used by every tab and the
// root model: the Tab contract, layout, list, pager, confirm dialog, mascot and
// exec helpers. It is pure UI plumbing and never calls gh or git itself.
package kit

import (
	"time"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/gitinfo"
)

// Tab is one screen of the app. The root sends tea.KeyMsg only to the active
// tab and every other message to all tabs.
// Stamped is implemented by tabs that know when their data was last loaded.
// The zero time means nothing has been loaded yet.
type Stamped interface {
	UpdatedAt() time.Time
}

// UpdatedText formats a load time for the header: the clock time, with the
// date in front when it was not today. The zero time gives "".
func UpdatedText(at, now time.Time) string {
	if at.IsZero() {
		return ""
	}
	if at.Year() == now.Year() && at.YearDay() == now.YearDay() {
		return i18n.T("갱신 ") + at.Format("15:04:05")
	}
	return i18n.T("갱신 ") + at.Format("01-02 15:04")
}

type Tab interface {
	Name() string
	Activate() tea.Cmd // called whenever the tab becomes visible; loads on first call
	Deactivate()
	Update(msg tea.Msg) (Tab, tea.Cmd)
	View(width, height int) string
	Hints() []Hint
	Loading() bool
	CapturesInput() bool // true while typing a "/" filter; root then forwards every key
}

// Hint is one key/label pair for the footer.
type Hint struct{ Key, Label string }

// Deps is what the root hands to each tab.
type Deps struct {
	GH   *gh.Client
	Git  *gitinfo.Ops
	Repo gh.Repo
	Root string
	// Interactive hands the terminal over to a command; yields ExecDoneMsg.
	Interactive func(tag, name string, args ...string) tea.Cmd
	// Edit opens $EDITOR on a temp file; yields EditorDoneMsg.
	Edit func(tag string) tea.Cmd
}

// ConfirmRequest asks the root to show a confirm dialog.
type ConfirmRequest struct {
	// Tab is the Name of the tab that asked; "" means unknown. The root drops
	// a request from a tab that is not the active one.
	Tab     string
	Prompt  string
	Choices []string // optional radio list
	Toggle  string   // optional checkbox label, default off
	Run     func(choice int, toggle bool) tea.Cmd
}

// StatusMsg sets the status line. Err != nil renders red; Text "" with Err
// uses the error's first line.
type StatusMsg struct {
	Text string
	Err  error
}

// BranchChangedMsg tells the root to re-read the header and the code tab to reload.
type BranchChangedMsg struct{}

// ExecDoneMsg is yielded when an Interactive command returns.
type ExecDoneMsg struct {
	Tag string
	Err error
}

// EditorDoneMsg is yielded when Edit returns. Path == "" means the file was
// left empty (cancel) and has been deleted.
type EditorDoneMsg struct {
	Tag, Path string
	Err       error
}

// Timeouts. Queries and logs only read; ActionTimeout bounds a user-initiated
// command that changes something (push, merge, close, rerun, ...), which may
// legitimately run long, e.g. behind a slow pre-push hook.
const (
	QueryTimeout  = 30 * time.Second
	LogTimeout    = 60 * time.Second
	ActionTimeout = 10 * time.Minute
)
