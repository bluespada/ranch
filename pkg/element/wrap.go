package element

import (
	"unicode"
	"unicode/utf8"
)

// WrapText breaks s into lines no wider than width cells.
//
// An explicit newline always starts a new line, and a blank line stays blank. A
// word wider than width is split across lines rather than overflowing. The
// spaces a line break replaces are dropped, so a wrapped line has no trailing
// space. A width that is not positive disables wrapping and keeps every
// paragraph on one line.
func WrapText(s string, width int) []string {
	if s == "" {
		return nil
	}
	newlines := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			newlines++
		}
	}
	capacity := newlines + 2
	if width > 0 {
		capacity += len(s) / width
	}
	lines := make([]string, 0, capacity)
	start := 0
	for i := 0; i <= len(s); i++ {
		if i < len(s) && s[i] != '\n' {
			continue
		}
		lines = appendParagraphInto(lines, s[start:i], width)
		start = i + 1
	}
	return lines
}

// isPlainASCII reports whether s holds only printable ASCII and spaces, the
// common case where every rune is one cell wide and only spaces separate words.
func isPlainASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] >= 0x7F {
			return false
		}
	}
	return true
}

// isWrapSpace reports whether r separates words, matching strings.Fields.
func isWrapSpace(r rune) bool {
	if r < utf8.RuneSelf {
		return r == ' ' || (r >= '\t' && r <= '\r')
	}
	return unicode.IsSpace(r)
}
