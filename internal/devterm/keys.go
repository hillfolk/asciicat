package devterm

import tea "github.com/charmbracelet/bubbletea"

// keyToBytes translates a Bubble Tea key event into the raw byte sequence a
// terminal application expects on its stdin. It is the inverse of Bubble Tea's
// own input parser: arrow and navigation keys become ANSI escape sequences,
// control keys map to their single control byte (their KeyType value equals the
// byte), and printable runes pass through as UTF-8. An Alt modifier is encoded
// as a leading ESC, matching xterm convention.
func keyToBytes(k tea.KeyMsg) []byte {
	var b []byte
	switch k.Type {
	case tea.KeyRunes, tea.KeySpace:
		b = []byte(string(k.Runes))
	case tea.KeyEnter:
		b = []byte{'\r'}
	case tea.KeyTab:
		b = []byte{'\t'}
	case tea.KeyEsc:
		b = []byte{0x1b}
	case tea.KeyBackspace:
		b = []byte{0x7f}
	case tea.KeyDelete:
		b = []byte("\x1b[3~")
	case tea.KeyUp:
		b = []byte("\x1b[A")
	case tea.KeyDown:
		b = []byte("\x1b[B")
	case tea.KeyRight:
		b = []byte("\x1b[C")
	case tea.KeyLeft:
		b = []byte("\x1b[D")
	case tea.KeyShiftTab:
		b = []byte("\x1b[Z")
	case tea.KeyHome:
		b = []byte("\x1b[H")
	case tea.KeyEnd:
		b = []byte("\x1b[F")
	case tea.KeyPgUp:
		b = []byte("\x1b[5~")
	case tea.KeyPgDown:
		b = []byte("\x1b[6~")
	default:
		switch {
		case k.Type > 0 && k.Type <= 31:
			// Ctrl+A..Ctrl+Z and friends: the KeyType value is the control byte.
			b = []byte{byte(k.Type)}
		case len(k.Runes) > 0:
			b = []byte(string(k.Runes))
		}
	}
	if k.Alt && len(b) > 0 {
		b = append([]byte{0x1b}, b...)
	}
	return b
}
