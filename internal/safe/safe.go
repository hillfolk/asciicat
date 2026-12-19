// Package safe neutralises terminal control characters in text that comes
// from outside the program (GitHub, git, subprocess stderr) before it is shown.
package safe

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// CleanText keeps '\n' and '\t', turns "\r\n" into "\n", drops a lone '\r',
// and replaces every other C0, DEL and C1 control character and every
// invalid UTF-8 byte with a visible stand-in.
func CleanText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			b.WriteRune(utf8.RuneError)
		case r == '\r':
			// "\r\n" collapses to "\n" (the '\n' is written next); a lone '\r' is dropped.
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f):
			b.WriteString(visible(r))
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

// CleanLine is CleanText with each '\n' and '\t' replaced by a single space.
func CleanLine(s string) string {
	return strings.NewReplacer("\n", " ", "\t", " ").Replace(CleanText(s))
}

// visible returns the text shown in place of a control rune.
// This policy is meant to be customized: the default is caret notation
// (ESC -> "^[", 0x01 -> "^A", DEL -> "^?") and U+FFFD for C1 controls.
func visible(r rune) string {
	switch {
	case r < 0x20:
		return "^" + string(r+0x40)
	case r == 0x7f:
		return "^?"
	default:
		return string(utf8.RuneError)
	}
}

// Text is a string that is cleaned with CleanText when decoded from JSON.
type Text string

// UnmarshalJSON decodes a JSON string and applies CleanText.
func (t *Text) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	*t = Text(CleanText(s))
	return nil
}

func (t Text) String() string { return string(t) }

// Line is a single-line string that is cleaned with CleanLine when decoded from JSON.
type Line string

// UnmarshalJSON decodes a JSON string and applies CleanLine.
func (l *Line) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	*l = Line(CleanLine(s))
	return nil
}

func (l Line) String() string { return string(l) }
