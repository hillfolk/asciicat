package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/ui/kit"
)

func click(x, y int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
}

func TestClickOnTabStripSwitchesTab(t *testing.T) {
	m, tabs := newModel(t, nil)
	// 100x30 is wide, so the tab strip is on row 2.
	// cells are " 1 A ", " 2 B ", ... one column apart: tab 3 starts at column 12
	m = send(m, click(13, 2))
	assert.Equal(t, 2, m.active)
	assert.Equal(t, 1, tabs[2].activated)
	m = send(m, click(5, 2)) // the gap between cells
	assert.Equal(t, 2, m.active)
	m = send(m, click(1, 2))
	assert.Equal(t, 0, m.active)
}

func TestBodyMouseGoesToActiveTabWithBodyCoordinates(t *testing.T) {
	m, tabs := newModel(t, nil) // 100x30: the cat is shown, the body starts at row 3
	m = send(m, click(10, 7), tea.MouseMsg{X: 10, Y: 7, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	var got []kit.MouseMsg
	for _, msg := range tabs[0].msgs {
		if mm, ok := msg.(kit.MouseMsg); ok {
			got = append(got, mm)
		}
	}
	require.Len(t, got, 2)
	assert.Equal(t, kit.MouseMsg{X: 10, Y: 4, W: 100, H: 25, Kind: kit.MouseClick}, got[0])
	assert.Equal(t, kit.MouseWheelDown, got[1].Kind)
	for _, other := range tabs[1:] {
		for _, msg := range other.msgs {
			_, isMouse := msg.(kit.MouseMsg)
			assert.False(t, isMouse, "only the active tab gets the mouse")
		}
	}
	// header, status and hint rows are not the body
	before := len(tabs[0].msgs)
	send(m, click(10, 0), click(10, 28), click(10, 29))
	assert.Len(t, tabs[0].msgs, before)
}

func TestMouseCannotAnswerOrBypassConfirm(t *testing.T) {
	m, tabs := newModel(t, nil)
	ran := 0
	m = send(m, kit.ConfirmRequest{Prompt: "머지할까요?", Run: func(int, bool) tea.Cmd { ran++; return nil }})
	require.NotNil(t, m.confirm)
	before := len(tabs[0].msgs)
	for y := range 30 {
		for x := 0; x < 100; x += 3 {
			m = send(m, click(x, y))
		}
	}
	assert.NotNil(t, m.confirm, "the dialog stays open")
	assert.Zero(t, ran)
	assert.Equal(t, 0, m.active)
	assert.Len(t, tabs[0].msgs, before)
}
