package issues

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func issueJSON(n, title string) string {
	return `{"number":` + n + `,"title":"` + title + `","state":"OPEN","author":{"login":"ann"},"labels":[],"assignees":[],"updatedAt":"2026-01-02T03:04:05Z","url":"https://x/` + n + `"}`
}

var escListJSON = "[" + strings.Join([]string{
	issueJSON("1", "bug one"), issueJSON("2", "docs"), issueJSON("3", "bug three"),
	issueJSON("4", "bug four"), issueJSON("5", "bug five"),
}, ",") + "]"

func TestEscFromDetailKeepsFilterAndSelection(t *testing.T) {
	e := newEnv(t)
	prev := e.reply
	e.setReply(func(call string) (string, error) {
		switch {
		case strings.Contains(call, "issue list"):
			return escListJSON, nil
		case strings.Contains(call, "issue view"):
			n := call[strings.Index(call, "issue view ")+len("issue view ")]
			return viewJSON(string(n), "T", "BODY"), nil
		}
		return prev(call)
	})
	e.load(t)
	tb := e.t.(*tab)
	for _, k := range []string{"/", "b", "u", "g", "enter", "j", "j", "enter"} {
		e.press(t, k)
	}
	require.True(t, tb.focusDetail)
	require.Equal(t, 4, tb.sel, "row 3 of the filtered list")

	e.press(t, "esc")
	assert.False(t, tb.focusDetail, "esc returns to the list")
	assert.True(t, tb.list.FilterApplied(), "the filter stays")
	assert.Equal(t, 4, tb.sel, "the same issue stays selected")

	e.press(t, "esc")
	assert.False(t, tb.list.FilterApplied(), "second esc clears the filter")
	assert.Equal(t, 4, tb.sel, "and the same issue stays selected")
	r, ok := tb.list.Selected()
	require.True(t, ok)
	assert.Equal(t, "4", r.ID)
}
