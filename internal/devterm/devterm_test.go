package devterm

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKeyToBytes(t *testing.T) {
	cases := []struct {
		name string
		msg  tea.KeyMsg
		want []byte
	}{
		{"rune", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")}, []byte("a")},
		{"multi-rune paste", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("hi")}, []byte("hi")},
		{"space", tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}, []byte(" ")},
		{"enter", tea.KeyMsg{Type: tea.KeyEnter}, []byte{'\r'}},
		{"tab", tea.KeyMsg{Type: tea.KeyTab}, []byte{'\t'}},
		{"esc", tea.KeyMsg{Type: tea.KeyEsc}, []byte{0x1b}},
		{"backspace", tea.KeyMsg{Type: tea.KeyBackspace}, []byte{0x7f}},
		{"up", tea.KeyMsg{Type: tea.KeyUp}, []byte("\x1b[A")},
		{"down", tea.KeyMsg{Type: tea.KeyDown}, []byte("\x1b[B")},
		{"right", tea.KeyMsg{Type: tea.KeyRight}, []byte("\x1b[C")},
		{"left", tea.KeyMsg{Type: tea.KeyLeft}, []byte("\x1b[D")},
		{"delete", tea.KeyMsg{Type: tea.KeyDelete}, []byte("\x1b[3~")},
		{"shift-tab", tea.KeyMsg{Type: tea.KeyShiftTab}, []byte("\x1b[Z")},
		{"ctrl-c", tea.KeyMsg{Type: tea.KeyCtrlC}, []byte{0x03}},
		{"ctrl-d", tea.KeyMsg{Type: tea.KeyCtrlD}, []byte{0x04}},
		{"alt-rune", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b"), Alt: true}, []byte{0x1b, 'b'}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, keyToBytes(tc.msg))
		})
	}
}

func TestModel_StartsUnsizedNoop(t *testing.T) {
	m := New(Options{Command: []string{"echo", "hi"}})
	// A zero/negative size must not start the process.
	cmd := m.Update(ResizeMsg{Cols: 0, Rows: 0})
	assert.Nil(t, cmd)
	assert.False(t, m.Started())
}

func TestModel_EmptyCommand(t *testing.T) {
	m := New(Options{Command: nil})
	cmd := m.Update(ResizeMsg{Cols: 80, Rows: 24})
	require.NotNil(t, cmd)
	msg := cmd()
	exit, ok := msg.(ExitMsg)
	require.True(t, ok)
	assert.Error(t, exit.Err)
	assert.True(t, m.Exited())
}

// TestModel_LiveEcho runs a real child in a PTY and verifies its output reaches
// the emulator and is rendered.
func TestModel_LiveEcho(t *testing.T) {
	m := New(Options{Command: []string{"printf", "HELLO-PTY\\n"}})
	cmd := m.Update(ResizeMsg{Cols: 40, Rows: 10})
	require.NotNil(t, cmd)
	require.True(t, m.Started())

	// Pump the read loop until the child exits or we hit a deadline. Each cmd
	// performs one PTY read and returns the next read cmd (or an ExitMsg).
	deadline := time.Now().Add(3 * time.Second)
	for cmd != nil && time.Now().Before(deadline) {
		msg := cmd()
		switch msg.(type) {
		case outputMsg:
			cmd = m.Update(msg)
		case ExitMsg:
			cmd = m.Update(msg)
			cmd = nil
		default:
			cmd = nil
		}
	}

	assert.Contains(t, m.View(), "HELLO-PTY")
	m.Close()
}

func TestModel_InputForwardedToChild(t *testing.T) {
	// `cat` echoes its stdin back; with a PTY the terminal echoes input too.
	m := New(Options{Command: []string{"cat"}})
	require.NotNil(t, m.Update(ResizeMsg{Cols: 40, Rows: 10}))
	require.True(t, m.Started())
	m.Focus()

	// Send "ok\n" as key events.
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ok")})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	// Drain output for a short window, feeding it to the emulator.
	got := pumpFor(t, m, 1500*time.Millisecond, func(v string) bool {
		return strings.Contains(v, "ok")
	})
	assert.True(t, got, "expected echoed input in rendered view, got:\n%s", m.View())
	m.Close()
}

// TestModel_QueryingChildDoesNotHang guards the regression where a child that
// emits terminal queries (here an OSC 11 background-colour request) would block
// emu.Write — and therefore the whole update loop — unless the emulator's reply
// stream is drained. The child emits a query, then prints ALIVE; we require
// ALIVE to surface, which can only happen if the loop never stalled.
func TestModel_QueryingChildDoesNotHang(t *testing.T) {
	script := `printf '\033]11;?\033\\'; printf 'ALIVE\n'; sleep 0.3`
	m := New(Options{Command: []string{"sh", "-c", script}})
	require.NotNil(t, m.Update(ResizeMsg{Cols: 40, Rows: 10}))
	require.True(t, m.Started())

	got := pumpFor(t, m, 2*time.Second, func(v string) bool {
		return strings.Contains(v, "ALIVE")
	})
	assert.True(t, got, "loop stalled on a querying child; view:\n%s", m.View())
	m.Close()
}

// pumpFor repeatedly performs PTY reads via the model's read command for up to
// d, returning true as soon as pred(View()) holds.
func pumpFor(t *testing.T, m *Model, d time.Duration, pred func(string) bool) bool {
	t.Helper()
	deadline := time.Now().Add(d)
	cmd := m.readCmd()
	for time.Now().Before(deadline) {
		done := make(chan tea.Msg, 1)
		go func() { done <- cmd() }()
		select {
		case msg := <-done:
			if om, ok := msg.(outputMsg); ok {
				m.Update(om)
				if pred(m.View()) {
					return true
				}
			}
			cmd = m.readCmd()
		case <-time.After(time.Until(deadline)):
			return pred(m.View())
		}
	}
	return pred(m.View())
}
