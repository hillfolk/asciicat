package kit

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var spaces = regexp.MustCompile(`\s+`)

// squash removes ANSI, box-drawing borders and all whitespace so text can be
// compared regardless of where it was wrapped.
func squash(s string) string {
	s = ansi.Strip(s)
	s = strings.NewReplacer("│", "", "╭", "", "╮", "", "╰", "", "╯", "", "─", "").Replace(s)
	return spaces.ReplaceAllString(s, "")
}

// scrollAll returns every line the pager shows while scrolling from top to bottom.
func scrollAll(t *testing.T, p *Pager, w, h int) []string {
	t.Helper()
	var seen []string
	prev := ""
	for i := 0; i < 1000; i++ {
		v := p.View(w, h)
		ls := strings.Split(v, "\n")
		require.Len(t, ls, h)
		for _, ln := range ls {
			require.LessOrEqual(t, lipgloss.Width(ln), w, "line %q", ln)
		}
		if v == prev {
			// bottom reached: the rest of this page is new
			return append(seen, ls[1:]...)
		}
		seen = append(seen, ls[0])
		prev = v
		p.Update(key("j"))
	}
	t.Fatal("pager never reached the bottom")
	return nil
}

func TestPagerWrapsProse(t *testing.T) {
	korean := strings.Repeat("이 이슈는 긴 한국어 문단으로 줄바꿈이 되어야 합니다. ", 12) + "마지막낱말"
	ascii := strings.Repeat("the quick brown fox jumps over the lazy dog ", 12) + "LASTWORD"
	for _, para := range []string{korean, ascii} {
		var p Pager
		p.SetText(para + "\n둘째 줄")
		got := scrollAll(t, &p, 40, 5)
		assert.Greater(t, len(got), 3, "a long paragraph spans several rows")
		assert.Equal(t, squash(para+"둘째 줄"), squash(strings.Join(got, "")), "every character is reachable")
		for _, ln := range got {
			assert.NotContains(t, ln, "…", "prose is wrapped, not cut")
		}
	}
}

func TestPagerPreModesTruncate(t *testing.T) {
	long := strings.Repeat("abcdefghij", 10)
	var p Pager
	p.SetPre(long + "\nshort")
	ls := strings.Split(p.View(40, 3), "\n")
	require.Len(t, ls, 3)
	assert.Equal(t, long[:40], strings.TrimSpace(ls[0]), "cut at the edge, not wrapped")
	assert.Equal(t, "short", strings.TrimSpace(ls[1]), "one row per line in pre mode")

	p.SetStyledLines([]string{StyleAdd.Render("+" + long), "x"})
	ls = strings.Split(p.View(40, 3), "\n")
	assert.Equal(t, ("+" + long)[:40], strings.TrimSpace(ansi.Strip(ls[0])))
	assert.Equal(t, "x", strings.TrimSpace(ansi.Strip(ls[1])))
}

func TestPagerRewrapKeepsTopLine(t *testing.T) {
	var lines []string
	for i := 0; i < 40; i++ {
		lines = append(lines, fmt.Sprintf("para%02d %s", i, strings.Repeat("word ", 15)))
	}
	var p Pager
	p.SetText(strings.Join(lines, "\n"))
	p.View(80, 10)
	for !strings.HasPrefix(ansi.Strip(p.View(80, 10)), "para20") {
		require.True(t, p.Update(key("j")))
	}
	assert.True(t, strings.HasPrefix(ansi.Strip(p.View(30, 10)), "para20"), "narrower: same paragraph on top")
	assert.True(t, strings.HasPrefix(ansi.Strip(p.View(120, 10)), "para20"), "wider: same paragraph on top")
}

func TestPagerWrapViewExactSize(t *testing.T) {
	var p Pager
	p.SetText(strings.Repeat("한글과 English 가 섞인 아주 긴 문장입니다 ", 8) + "\n\n" + strings.Repeat("x", 50) + "\n끝")
	for w := 0; w <= 12; w++ {
		for h := 0; h <= 6; h++ {
			out := p.View(w, h)
			if w == 0 || h == 0 {
				assert.Equal(t, "", out)
				continue
			}
			ls := strings.Split(out, "\n")
			require.Len(t, ls, h, "w=%d h=%d", w, h)
			for _, ln := range ls {
				assert.LessOrEqual(t, lipgloss.Width(ln), w, "w=%d h=%d %q", w, h, ln)
			}
		}
	}
}

func TestConfirmWrapsLongPrompt(t *testing.T) {
	items := make([]BulkItem, 11)
	for i := range items {
		items[i] = BulkItem{ID: fmt.Sprint(101 + i), Label: fmt.Sprintf("#%d", 101+i)}
	}
	prompt := BulkPrompt("이슈 닫기", items, 2, 3)
	require.Contains(t, prompt, "외 1건")
	c := NewConfirm(ConfirmRequest{Prompt: prompt})
	v := c.View(80, 20)
	for _, ln := range strings.Split(v, "\n") {
		assert.LessOrEqual(t, lipgloss.Width(ln), 80)
	}
	assert.Contains(t, squash(v), squash(prompt), "the whole prompt is shown")
	assert.Contains(t, v, "실행 (y)")
}

func TestConfirmLongChoiceListKeepsSelectionAndButtons(t *testing.T) {
	choices := make([]string, 30)
	for i := range choices {
		choices[i] = fmt.Sprintf("선택지-%02d", i)
	}
	c := NewConfirm(ConfirmRequest{Prompt: "워크플로를 main 에서 실행합니다", Choices: choices})
	for _, cur := range []int{0, 15, 29} {
		cc := c
		for i := 0; i < cur; i++ {
			cc, _, _ = cc.Update(key("j"))
		}
		v := ansi.Strip(cc.View(60, 12))
		ls := strings.Split(v, "\n")
		assert.Len(t, ls, 12)
		assert.Contains(t, v, fmt.Sprintf("(•) 선택지-%02d", cur), "cursor %d", cur)
		assert.Contains(t, v, "[ 실행 (y) ]", "cursor %d", cur)
		assert.Contains(t, v, "[ 취소 (n) ]", "cursor %d", cur)
	}
}

func TestConfirmViewExactSize(t *testing.T) {
	choices := []string{"머지 커밋", "스쿼시", "리베이스", "네번째", "다섯번째"}
	c := NewConfirm(ConfirmRequest{Prompt: strings.Repeat("아주 긴 확인 문구 ", 10), Choices: choices, Toggle: "머지 후 브랜치 삭제"})
	for w := 0; w <= 40; w++ {
		for h := 0; h <= 14; h++ {
			out := c.View(w, h)
			if w == 0 || h == 0 {
				assert.Equal(t, "", out)
				continue
			}
			ls := strings.Split(out, "\n")
			require.Len(t, ls, h, "w=%d h=%d", w, h)
			for _, ln := range ls {
				assert.LessOrEqual(t, lipgloss.Width(ln), w, "w=%d h=%d %q", w, h, ln)
			}
			if w >= 30 {
				assert.Contains(t, out, "실행", "buttons first at w=%d h=%d", w, h)
			}
		}
	}
}
