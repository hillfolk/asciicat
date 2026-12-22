package kit

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hillfolk/asciicat/internal/i18n"

	tea "github.com/charmbracelet/bubbletea"
)

// BulkItem is one target of a bulk action. ID is the list row ID; Label is
// what the user sees, e.g. "#42".
type BulkItem struct{ ID, Label string }

// BulkResult is the outcome of RunBulk. Done and Failed hold row IDs in list
// order; Labels maps each ID to its display label.
type BulkResult struct {
	Done, Failed []string
	Errs         map[string]error
	Labels       map[string]string
	Skipped      int
}

// BulkDoneMsg is yielded when a bulk run ends. Tag says which action it was.
type BulkDoneMsg struct {
	Tag    string
	Result BulkResult
}

// maxPromptLabels is how many labels BulkPrompt lists before "외 K건".
const maxPromptLabels = 10

// BulkPrompt builds the confirm text "<verb> N건: #1, #2 …"; excluded counts
// marked items the action does not apply to and hidden counts marked items
// the active filter hides.
func BulkPrompt(verb string, items []BulkItem, excluded, hidden int) string {
	labels := make([]string, 0, maxPromptLabels)
	for _, it := range items[:min(len(items), maxPromptLabels)] {
		labels = append(labels, it.Label)
	}
	s := fmt.Sprintf(i18n.T("%s %d건: %s"), verb, len(items), strings.Join(labels, ", "))
	if rest := len(items) - maxPromptLabels; rest > 0 {
		s += fmt.Sprintf(i18n.T(" 외 %d건"), rest)
	}
	if excluded > 0 {
		s += fmt.Sprintf(i18n.T(" (해당 없음 %d건 제외)"), excluded)
	}
	if hidden > 0 {
		s += fmt.Sprintf(i18n.T(" (필터로 가려진 %d건 제외)"), hidden)
	}
	return s
}

// RunBulk runs do for each item in order, each under its own ActionTimeout,
// and keeps going after a failure. Cancelling ctx never interrupts the item
// that is running: ctx is only checked between items, and once it is
// cancelled the items not yet started are counted as skipped.
func RunBulk(ctx context.Context, tag string, items []BulkItem, do func(ctx context.Context, id string) error) tea.Cmd {
	return func() tea.Msg {
		res := BulkResult{Errs: map[string]error{}, Labels: map[string]string{}}
		for i, it := range items {
			if ctx.Err() != nil {
				res.Skipped = len(items) - i
				break
			}
			res.Labels[it.ID] = it.Label
			itemCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), ActionTimeout)
			err := do(itemCtx, it.ID)
			cancel()
			if err != nil {
				res.Failed = append(res.Failed, it.ID)
				res.Errs[it.ID] = err
				continue
			}
			res.Done = append(res.Done, it.ID)
		}
		return BulkDoneMsg{Tag: tag, Result: res}
	}
}

// BulkStatus turns a result into the status message. Err is set when an item
// failed and lists one "label: first line" per failed item, in list order.
func BulkStatus(r BulkResult) StatusMsg {
	text := fmt.Sprintf(i18n.T("%d건 중 성공 %d, 실패 %d"), len(r.Done)+len(r.Failed)+r.Skipped, len(r.Done), len(r.Failed))
	if r.Skipped > 0 {
		text += fmt.Sprintf(i18n.T(", 건너뜀 %d"), r.Skipped)
	}
	if len(r.Failed) == 0 {
		return StatusMsg{Text: text}
	}
	lines := make([]string, len(r.Failed))
	for i, id := range r.Failed {
		label := r.Labels[id]
		if label == "" {
			label = id
		}
		lines[i] = label + ": " + firstLine(r.Errs[id])
	}
	return StatusMsg{Text: text, Err: errors.New(strings.Join(lines, "\n"))}
}

// firstLine is the first non-empty line of err's text.
func firstLine(err error) string {
	if err == nil {
		return ""
	}
	var fl interface{ FirstLine() string }
	if errors.As(err, &fl) {
		return fl.FirstLine()
	}
	s := strings.TrimSpace(err.Error())
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	return s
}
