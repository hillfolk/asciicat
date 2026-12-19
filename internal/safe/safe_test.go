package safe

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCleanText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain 한글 🐱", "plain 한글 🐱"},
		{"a\tb\nc", "a\tb\nc"},
		{"a\r\nb", "a\nb"},
		{"\x1b[31mred\x1b[0m", "^[[31mred^[[0m"},
		{"\x1b]52;c;AAAA\x07", "^[]52;c;AAAA^G"},
		{"x\x7fy", "x^?y"},
		{"x\u009by", "x�y"},
		{"bad\xffbyte", "bad�byte"},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, CleanText(c.in))
	}
}

func TestNoControlBytesSurvive(t *testing.T) {
	var all []byte
	for i := 0; i < 256; i++ {
		all = append(all, byte(i))
	}
	for _, r := range CleanText(string(all)) {
		if r == '\n' || r == '\t' {
			continue
		}
		assert.False(t, r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f), "rune %U", r)
	}
}

func TestLineUnmarshal(t *testing.T) {
	var v struct{ Title Line }
	require.NoError(t, json.Unmarshal([]byte(`{"Title":"a\u001b[2Jb\nc"}`), &v))
	assert.Equal(t, Line("a^[[2Jb c"), v.Title)
}
