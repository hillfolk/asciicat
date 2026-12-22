package issues

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hillfolk/asciicat/internal/i18n"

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
			body = i18n.T("(본문 없음)")
		}
		t.pager.SetText(body)
	case ok:
		t.pager.SetText(commentsText(is))
	case t.failed[t.sel]:
		t.pager.SetText(i18n.T("불러오지 못했습니다. r 로 다시 시도합니다."))
	default:
		t.pager.SetText(i18n.T("불러오는 중…"))
	}
}

func commentsText(is gh.Issue) string {
	if len(is.Comments) == 0 {
		return i18n.T("(코멘트 없음)")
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
	return kit.RenderSplit(w, h, t.focusDetail, t.listLines, t.detailLines)
}

func (t *tab) listLines(w, h int) []string {
	title := i18n.T("이슈 · ") + i18n.T(filterNames[t.filter])
	if t.Loading() {
		title += " " + kit.Spinner()
	}
	empty := i18n.T("이슈 없음")
	if t.cancelList != nil {
		empty = kit.LoadingText()
	}
	return strings.Split(t.list.View(title, w, h, !t.focusDetail, empty), "\n")
}

func (t *tab) detailLines(w, h int) []string {
	if t.sel == 0 {
		return []string{kit.StyleDim.Render(i18n.T("선택된 이슈 없음"))}
	}
	is, ok := t.detail[t.sel]
	if !ok {
		is = t.summary[t.sel]
	}
	meta := stateMark(is) + " " + map[bool]string{false: i18n.T("열림"), true: i18n.T("닫힘")}[isClosed(is)] + " · " + string(is.Author)
	if len(is.Labels) > 0 {
		names := make([]string, len(is.Labels))
		for i, l := range is.Labels {
			names[i] = string(l)
		}
		meta += " · " + strings.Join(names, ", ")
	}
	labels := t.subLabels()
	body, comments := labels[subBody], labels[subComments]
	if t.sub == subBody {
		body, comments = kit.StyleTabActive.Render(body), kit.StyleTab.Render(comments)
	} else {
		body, comments = kit.StyleTab.Render(body), kit.StyleTabActive.Render(comments)
	}
	lines := []string{
		kit.StyleTitle.Render("#" + strconv.Itoa(is.Number) + " " + string(is.Title)),
		kit.StyleDim.Render(meta),
		body + " " + comments,
	}
	return append(lines, strings.Split(t.pager.View(w, h-len(lines)), "\n")...)
}

// subLabelLine is the detail line that holds the sub-view labels.
const subLabelLine = 2

// subLabels are the sub-view labels of the selected issue, in sub order.
func (t *tab) subLabels() []string {
	is, ok := t.detail[t.sel]
	return []string{i18n.T(" 본문 "), i18n.T(" 코멘트") + countSuffix(is, ok) + " "}
}

func countSuffix(is gh.Issue, loaded bool) string {
	if !loaded {
		return ""
	}
	return fmt.Sprintf(" (%d)", len(is.Comments))
}
