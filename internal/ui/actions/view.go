package actions

import (
	"fmt"
	"strings"

	"github.com/hillfolk/asciicat/internal/i18n"

	"github.com/hillfolk/asciicat/internal/gh"
	"github.com/hillfolk/asciicat/internal/safe"
	"github.com/hillfolk/asciicat/internal/ui/kit"
)

var filterNames = [...]string{"전체", "현재 브랜치", "실패"}

// runMark is the list glyph for a status/conclusion pair: ✓ success, ✗ failure,
// ● not completed, - anything else (cancelled, skipped, ...).
func runMark(status, conclusion safe.Line) string {
	switch {
	case status != "completed":
		return "●"
	case conclusion == "success":
		return "✓"
	case conclusion == "failure":
		return "✗"
	}
	return "-"
}

func rowText(r gh.Run) string { return string(r.Workflow) + " · " + string(r.Title) }

// resultText is the Korean state of a run or job.
func resultText(status, conclusion safe.Line) string {
	switch status {
	case "completed":
	case "queued", "waiting", "pending", "requested":
		return i18n.T("대기 중")
	default:
		return i18n.T("진행 중")
	}
	switch conclusion {
	case "success":
		return i18n.T("성공")
	case "failure":
		return i18n.T("실패")
	case "cancelled":
		return i18n.T("취소됨")
	case "skipped":
		return i18n.T("건너뜀")
	}
	return string(conclusion)
}

// logText is what the pager shows for a log. A cut log starts with the notice;
// the oldest line makes room for it so the pager never drops the newest one.
func logText(e logEntry) string {
	body := string(e.text)
	if strings.TrimSpace(body) == "" {
		body = i18n.T("(로그 없음)")
	}
	if !e.truncated {
		return body
	}
	lines := strings.Split(body, "\n")
	if len(lines) >= kit.MaxPagerLines {
		lines = lines[len(lines)-(kit.MaxPagerLines-1):]
	}
	return i18n.T(logNotice) + "\n" + strings.Join(lines, "\n")
}

// refreshPager loads the pager with the current job's log. Logs are
// preformatted: one row per line, cut at the pane edge.
func (t *tab) refreshPager() {
	key, ok := t.curKey()
	if !ok {
		t.pager.SetText("")
		return
	}
	if e, cached := t.logs[key]; cached {
		t.pager.SetPre(logText(e))
		return
	}
	switch {
	case t.live != nil && t.live.key == key:
		t.pager.SetPre(logText(t.live.entry))
	case t.logFailed[key]:
		t.pager.SetText(i18n.T("불러오지 못했습니다. r 로 다시 시도합니다."))
	default:
		t.pager.SetText(i18n.T("불러오는 중…"))
	}
}

// View renders exactly h lines of at most w columns.
func (t *tab) View(w, h int) string {
	return kit.RenderSplit(w, h, t.level != lvlRuns, t.listLines, t.detailLines)
}

func (t *tab) listLines(w, h int) []string {
	title := i18n.T("실행 · ") + i18n.T(filterNames[t.filter])
	if t.Loading() {
		title += " " + kit.Spinner()
	}
	empty := i18n.T("실행 없음")
	if t.cancelList != nil {
		empty = kit.LoadingText()
	}
	return strings.Split(t.list.View(title, w, h, t.level == lvlRuns, empty), "\n")
}

// jobsFirstLine is the detail line of the first job (after the title and meta lines).
const jobsFirstLine = 2

func (t *tab) detailLines(w, h int) []string {
	run, ok := t.runs[t.sel]
	if t.sel == 0 || !ok {
		return []string{kit.StyleDim.Render(i18n.T("선택된 실행 없음"))}
	}
	meta := fmt.Sprintf("%s · %s · %s · %s", run.Workflow, run.Branch, run.Event, resultText(run.Status, run.Conclusion))
	lines := []string{
		kit.StyleTitle.Render(fmt.Sprintf("#%d %s", run.Number, run.Title)),
		kit.StyleDim.Render(meta),
	}
	if t.level == lvlLog {
		name := ""
		if j, ok := t.selectedJob(); ok {
			name = string(j.Name)
		}
		lines = append(lines, kit.StyleDim.Render(i18n.T("잡 · ")+name))
		return append(lines, strings.Split(t.pager.View(w, h-len(lines)), "\n")...)
	}
	return append(lines, t.jobLines(h-len(lines))...)
}

// jobLines lists the selected run's jobs in a window of avail lines that keeps
// the cursor visible.
func (t *tab) jobLines(avail int) []string {
	js, loaded := t.jobs[t.sel]
	switch {
	case !loaded && t.jobsFailed[t.sel]:
		return []string{i18n.T("불러오지 못했습니다. r 로 다시 시도합니다.")}
	case !loaded:
		return []string{kit.LoadingText()}
	case len(js) == 0:
		return []string{i18n.T("(잡 없음)")}
	}
	cur := t.jobIndex()
	start := min(max(cur-max(avail, 1)+1, 0), len(js))
	out := make([]string, 0, len(js)-start)
	for i := start; i < len(js); i++ {
		line := runMark(js[i].Status, js[i].Conclusion) + " " + string(js[i].Name)
		if i == cur && t.level == lvlJobs {
			line = kit.StyleSelected.Render(line)
		} else {
			line = kit.ColorGlyph(line)
		}
		out = append(out, line)
	}
	return out
}
