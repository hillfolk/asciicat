package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"

	"github.com/hillfolk/asciicat/internal/ui/kit"
)

func TestSpinnerTicksOnlyWhileLoading(t *testing.T) {
	m, tabs := newModel(t, nil)

	// Nothing loading: an ordinary message schedules no tick.
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = next.(Model)
	assert.False(t, m.spinning)

	// A tab starts loading: the next message starts exactly one tick chain.
	tabs[1].loading = true
	next, cmd := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = next.(Model)
	assert.True(t, m.spinning)
	assert.NotNil(t, cmd)
	next, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = next.(Model)
	assert.True(t, m.spinning, "still one chain")

	// A tick advances the frame and re-arms while loading.
	before := kit.SpinnerFrameText()
	next, cmd = m.Update(spinTickMsg{})
	m = next.(Model)
	assert.NotEqual(t, before, kit.SpinnerFrameText())
	assert.NotNil(t, cmd)

	// Loading ended: the tick stops the chain.
	tabs[1].loading = false
	next, cmd = m.Update(spinTickMsg{})
	m = next.(Model)
	assert.False(t, m.spinning)
	assert.Nil(t, cmd)
}

func TestTabStripShowsSpinnerOnLoadingTab(t *testing.T) {
	m, tabs := newModel(t, nil)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = next.(Model)
	assert.NotContains(t, m.tabStrip(), kit.SpinnerFrameText())
	tabs[0].loading = true
	assert.Contains(t, m.tabStrip(), kit.SpinnerFrameText())
}
