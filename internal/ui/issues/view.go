package issues

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

var filterNames = [...]string{"열림", "내게 할당", "닫힘"}

func isClosed(is gh.Issue) bool { return strings.EqualFold(string(is.State), "closed") }

func rowText(is gh.Issue) string { return fmt.Sprintf("#%d %s", is.Number, is.Title) }

func stateMark(is gh.Issue) string {
	if isClosed(is) {
		return "✓"
	}
	return "●"
}

// refreshPager loads the pager with what the current sub-view of the selected issue shows.
func (t *tab) refreshPager() {
	is, ok := t.detail[t.sel]
	switch {
	case t.sel == 0:
		t.pager.SetText("")
	case ok && t.sub == subBody:
		body := strings.TrimSpace(is.Body.String())
		if body == "" {
			body = "(본문 없음)"
		}
		t.pager.SetText(body)
	case ok:
		t.pager.SetText(commentsText(is))
	case t.failed[t.sel]:
		t.pager.SetText("불러오지 못했습니다. r 로 다시 시도합니다.")
	default:
		t.pager.SetText("불러오는 중…")
	}
}

func commentsText(is gh.Issue) string {
	if len(is.Comments) == 0 {
		return "(코멘트 없음)"
	}
	var b strings.Builder
	for i, c := range is.Comments {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "── %s · %s\n%s\n", c.Author, c.CreatedAt.Format("2006-01-02 15:04"), strings.TrimSpace(c.Body.String()))
	}
	return b.String()
}

// View renders exactly h lines of at most w columns.
func (t *tab) View(w, h int) string {
	if h <= 0 {
		return ""
	}
	if w <= 0 {
		return strings.Repeat("\n", h-1) // h empty lines
	}
	sp := kit.ComputeSplit(w, h)
	if !sp.Wide {
		if t.focusDetail {
			return strings.Join(fit(t.detailLines(w, h), w, h), "\n")
		}
		return strings.Join(fit(t.listLines(w, h), w, h), "\n")
	}
	lw := sp.ListW - 1 // one column for the divider
	left := fit(t.listLines(lw, h), lw, h)
	right := fit(t.detailLines(sp.DetailW, h), sp.DetailW, h)
	out := make([]string, h)
	for i := range out {
		out[i] = kit.PadRight(left[i], lw) + kit.StyleDim.Render("│") + right[i]
	}
	return strings.Join(out, "\n")
}

func (t *tab) listLines(w, h int) []string {
	title := "이슈 · " + filterNames[t.filter]
	if t.Loading() {
		title += " …"
	}
	empty := "이슈 없음"
	if t.cancelList != nil {
		empty = "불러오는 중…"
	}
	return strings.Split(t.list.View(title, w, h, !t.focusDetail, empty), "\n")
}

func (t *tab) detailLines(w, h int) []string {
	if t.sel == 0 {
		return []string{kit.StyleDim.Render("선택된 이슈 없음")}
	}
	is, ok := t.detail[t.sel]
	if !ok {
		is = t.summary[t.sel]
	}
	meta := stateMark(is) + " " + map[bool]string{false: "열림", true: "닫힘"}[isClosed(is)] + " · " + string(is.Author)
	if len(is.Labels) > 0 {
		names := make([]string, len(is.Labels))
		for i, l := range is.Labels {
			names[i] = string(l)
		}
		meta += " · " + strings.Join(names, ", ")
	}
	body, comments := " 본문 ", " 코멘트"+countSuffix(is, ok)+" "
	if t.sub == subBody {
		body = kit.StyleSelected.Render(body)
	} else {
		comments = kit.StyleSelected.Render(comments)
	}
	lines := []string{
		kit.StyleTitle.Render("#" + strconv.Itoa(is.Number) + " " + string(is.Title)),
		kit.StyleDim.Render(meta),
		body + " " + comments,
	}
	return append(lines, strings.Split(t.pager.View(w, h-len(lines)), "\n")...)
}

func countSuffix(is gh.Issue, loaded bool) string {
	if !loaded {
		return ""
	}
	return fmt.Sprintf(" (%d)", len(is.Comments))
}

// fit pads or cuts lines to exactly h entries of at most w columns.
func fit(lines []string, w, h int) []string {
	out := make([]string, h)
	for i := range out {
		if i < len(lines) {
			out[i] = kit.Truncate(lines[i], w)
		}
		if lipgloss.Width(out[i]) > w {
			out[i] = ""
		}
	}
	return out
}
