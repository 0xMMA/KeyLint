package clipboard

import (
	"testing"
	"unicode/utf16"
)

func TestTextFromBlock(t *testing.T) {
	block := func(s string, tail ...uint16) []uint16 {
		return append(utf16.Encode([]rune(s)), tail...)
	}
	for _, tc := range []struct {
		name  string
		block []uint16
		want  string
	}{
		{"terminated", block("Grüße 👋", 0), "Grüße 👋"},
		// GlobalAlloc rounds up, so what follows the NUL is somebody's leftovers.
		{"bytes after the terminator", block("hello", 0, 'x', 'y'), "hello"},
		{"no terminator", block("hello"), "hello"},
		{"only a terminator", []uint16{0}, ""},
		{"empty block", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := textFromBlock(tc.block); got != tc.want {
				t.Errorf("textFromBlock = %q, want %q", got, tc.want)
			}
		})
	}
}
