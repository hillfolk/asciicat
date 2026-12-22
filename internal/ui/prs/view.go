package prs

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hillfolk/asciicat/internal/i18n"

	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

var filterNames = [...]string{"열림", "내 PR", "리뷰 요청받음", "닫힘·머지됨"}

// subLabelLine is the detail line that holds the sub-view labels.
const subLabelLine = 3

var subNames = [...]string{"본문", "변경 파일", "체크", "코멘트"}

// checkMark is the glyph for a combined check state; none is blank.
func checkMark(c gh.CheckState) string {
	switch c {
	case gh.ChecksPass:
		return "✓"
	case gh.ChecksFail:
		return "✗"
	case gh.ChecksPending:
		return "●"
	}
	return ""
}

// ciText is checkMark for the detail head, where a blank would read as a typo.
func ciText(c gh.CheckState) string {
	if m := checkMark(c); m != "" {
		return m
	}
	return "-"
}

// reviewText is the Korean review decision; empty is "-".
func reviewText(decision string) string {
	switch decision {
	case "APPROVED":
		return i18n.T("승인")
	case "CHANGES_REQUESTED":
		return i18n.T("변경 요청")
	case "REVIEW_REQUIRED":
		return i18n.T("리뷰 필요")
	case "":
		return "-"
	}
	return decision
}

func rowText(pr gh.PR) string {
	if pr.IsDraft {
		return fmt.Sprintf(i18n.T("#%d [초안] %s"), pr.Number, pr.Title)
	}
	return fmt.Sprintf("#%d %s", pr.Number, pr.Title)
}

// stateText is the Korean state of a PR.
func stateText(pr gh.PR) string {
	switch pr.State {
	case "OPEN":
		return i18n.T("열림")
	case "MERGED":
		return i18n.T("머지됨")
	case "CLOSED":
		return i18n.T("닫힘")
	}
	return string(pr.State)
}

// checkLine renders one status check as "<glyph> <name> (<result>)".
func checkLine(c gh.Check) string {
	glyph, result := "●", string(c.Conclusion)
	switch c.Conclusion {
	case "SUCCESS", "NEUTRAL", "SKIPPED":
		glyph = "✓"
	case "FAILURE", "TIMED_OUT", "CANCELLED", "ERROR", "STARTUP_FAILURE", "ACTION_REQUIRED":
		glyph = "✗"
	case "":
		result = string(c.Status)
	}
	if result == "" {
		return glyph + " " + string(c.Name)
	}
	return fmt.Sprintf("%s %s (%s)", glyph, c.Name, strings.ToLower(result))
}

func checksText(pr gh.PR) string {
	if len(pr.CheckRuns) == 0 {
		return i18n.T("(체크 없음)")
	}
	lines := make([]string, len(pr.CheckRuns))
	for i, c := range pr.CheckRuns {
		lines[i] = kit.ColorGlyph(checkLine(c))
	}
	return strings.Join(lines, "\n")
}

func commentsText(pr gh.PR) string {
	if len(pr.Comments) == 0 {
		return i18n.T("(코멘트 없음)")
	}
	var b strings.Builder
	for i, c := range pr.Comments {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "── %s · %s\n%s\n", c.Author, c.CreatedAt.Format("2006-01-02 15:04"), strings.TrimSpace(c.Body.String()))
	}
	return b.String()
}

// refreshPager loads the pager with what the current sub-view of the selected PR shows.
func (t *tab) refreshPager() {
	pr, ok := t.detail[t.sel]
	switch {
	case t.sel == 0:
		t.pager.SetText("")
	case t.sub == subFiles:
		t.refreshDiff()
	case !ok && t.failed[t.sel]:
		t.pager.SetText(i18n.T("불러오지 못했습니다. r 로 다시 시도합니다."))
	case !ok:
		t.pager.SetText(i18n.T("불러오는 중…"))
	case t.sub == subBody:
		body := strings.TrimSpace(pr.Body.String())
		if body == "" {
			body = i18n.T("(본문 없음)")
		}
		t.pager.SetText(body)
	case t.sub == subChecks:
		t.pager.SetText(checksText(pr))
	default:
		t.pager.SetText(commentsText(pr))
	}
}

func (t *tab) refreshDiff() {
	diff, ok := t.diff[t.sel]
	switch {
	case ok && strings.TrimSpace(string(diff)) == "":
		t.pager.SetText(i18n.T("(변경 없음)"))
	case ok:
		t.pager.SetStyledLines(kit.ColorDiff(string(diff)))
	case t.diffFailed[t.sel]:
		t.pager.SetText(i18n.T("불러오지 못했습니다. r 로 다시 시도합니다."))
	default:
		t.pager.SetText(i18n.T("불러오는 중…"))
	}
}

// View renders exactly h lines of at most w columns.
func (t *tab) View(w, h int) string {
	return kit.RenderSplit(w, h, t.focusDetail, t.listLines, t.detailLines)
}

func (t *tab) listLines(w, h int) []string {
	title := "PR · " + i18n.T(filterNames[t.filter])
	if t.Loading() {
		title += " " + kit.Spinner()
	}
	empty := i18n.T("PR 없음")
	if t.cancelList != nil {
		empty = kit.LoadingText()
	}
	return strings.Split(t.list.View(title, w, h, !t.focusDetail, empty), "\n")
}

func (t *tab) detailLines(w, h int) []string {
	if t.sel == 0 {
		return []string{kit.StyleDim.Render(i18n.T("선택된 PR 없음"))}
	}
	pr, ok := t.detail[t.sel]
	if !ok {
		pr = t.summary[t.sel]
	}
	meta := stateText(pr) + " · " + string(pr.Author)
	if ok {
		meta += fmt.Sprintf(" · +%d −%d", pr.Additions, pr.Deletions)
	}
	head := fmt.Sprintf(i18n.T("%s ← %s   CI %s   리뷰 %s"), pr.Base, pr.Head, ciText(pr.Checks), reviewText(string(pr.ReviewDecision)))
	tabs := make([]string, len(subNames))
	for i, n := range subNames {
		label := " " + i18n.T(n) + " "
		if i == t.sub {
			label = kit.StyleTabActive.Render(label)
		} else {
			label = kit.StyleTab.Render(label)
		}
		tabs[i] = label
	}
	lines := []string{
		kit.StyleTitle.Render("#" + strconv.Itoa(pr.Number) + " " + string(pr.Title)),
		kit.StyleDim.Render(meta),
		head,
		strings.Join(tabs, " "),
	}
	return append(lines, strings.Split(t.pager.View(w, h-len(lines)), "\n")...)
}
