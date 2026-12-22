package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/cmdrun"
)

// dirtyReply is gitReply with three changed files.
func dirtyReply(c []string) ([]byte, error) {
	if gitSub(c) == "status" {
		return []byte(" M a.go\n?? b.txt\nR  old.go -> new.go\n"), nil
	}
	return gitReply(c)
}

func viewLines(m Model) []string { return strings.Split(ansi.Strip(m.View()), "\n") }

func TestWideHeaderShowsLogoInfoAndTabs(t *testing.T) {
	m, _ := newModel(t, &cmdrun.Fake{Reply: dirtyReply}) // 100x30
	m = runInit(t, m)
	l := viewLines(m)
	assert.True(t, strings.HasPrefix(l[0], " "+logo[0]), l[0])
	assert.True(t, strings.HasPrefix(l[1], " "+logo[1]), l[1])
	assert.Contains(t, l[0], "o/r")
	assert.Contains(t, l[1], "feat ↑2 ↓1 · 변경 3")
	assert.Contains(t, l[2], " 1 A ")
	assert.Contains(t, l[2], " 4 D ")
	assert.Contains(t, l[0], `/\_/\`)
	assert.Contains(t, l[2], `> ^ <`)
	assert.NotContains(t, l[0], " asciicat ", "the logo replaces the name badge")
	assert.Len(t, l, 30)
}

func TestHeaderOmitsChangeCountWhenClean(t *testing.T) {
	m, _ := newModel(t, &cmdrun.Fake{Reply: gitReply})
	m = runInit(t, m)
	assert.NotContains(t, ansi.Strip(m.View()), "변경")
}

func TestNarrowHeaderKeepsTheBadge(t *testing.T) {
	for _, size := range [][2]int{{79, 30}, {60, 30}, {40, 30}, {100, 7}} {
		m, _ := newModel(t, &cmdrun.Fake{Reply: dirtyReply})
		m = runInit(t, m)
		m = send(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		l := viewLines(m)
		assert.Contains(t, l[0], " asciicat ", "%v", size)
		assert.NotContains(t, l[0], logo[0], "%v", size)
		assert.Contains(t, l[1], " 1 A ", "%v: tabs stay on the second row", size)
		require.Len(t, l, size[1])
		for _, line := range l {
			assert.LessOrEqual(t, ansi.StringWidth(line), size[0], "%v", size)
		}
	}
}

func TestLogoRowsAreAligned(t *testing.T) {
	assert.Equal(t, ansi.StringWidth(logo[0]), ansi.StringWidth(logo[1]))
}

func TestTabClickFollowsTheTabRow(t *testing.T) {
	m, _ := newModel(t, nil) // wide: tabs on row 2
	m = send(m, click(13, 1))
	assert.Equal(t, 0, m.active, "row 1 is the info row now")
	m = send(m, click(13, 2))
	assert.Equal(t, 2, m.active)

	m = send(m, tea.WindowSizeMsg{Width: 70, Height: 30}) // narrow: tabs on row 1
	m = send(m, click(1, 1))
	assert.Equal(t, 0, m.active)
}

func TestRefreshKeyReloadsTheHeader(t *testing.T) {
	changed := " M a.go\n"
	f := &cmdrun.Fake{Reply: func(c []string) ([]byte, error) {
		if gitSub(c) == "status" {
			return []byte(changed), nil
		}
		return gitReply(c)
	}}
	m, tabs := newModel(t, f)
	m = runInit(t, m)
	assert.Contains(t, ansi.Strip(m.View()), "변경 1")
	ghCalls := len(m.deps.GH.R.(*cmdrun.Fake).Calls())

	changed = " M a.go\n M b.go\n"
	nm, cmd := m.Update(key("r"))
	m = feed(t, nm.(Model), cmd)
	assert.Contains(t, ansi.Strip(m.View()), "변경 2")
	assert.Equal(t, 1, tabs[0].keys(), "the tab still gets r")
	assert.Len(t, m.deps.GH.R.(*cmdrun.Fake).Calls(), ghCalls, "a refresh does not ask GitHub for the CI state again")
}

// feed runs cmd and every command its messages lead to.
func feed(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			m = feed(t, m, c)
		}
	case nil:
	default:
		nm, next := m.Update(msg)
		m = feed(t, nm.(Model), next)
	}
	return m
}
