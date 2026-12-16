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
		lines = appendParagraph(lines, s[start:i], width)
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

func appendParagraph(lines []string, paragraph string, width int) []string {
	if width <= 0 {
		return append(lines, paragraph)
	}
	if paragraph == "" {
		return append(lines, "")
	}
	if isPlainASCII(paragraph) {
		return appendParagraphASCII(lines, paragraph, width)
	}
	line := make([]byte, 0, min(width, len(paragraph))+1)
	lineWidth := 0
	paragraphLines := 0
	flush := func() {
		lines = append(lines, string(line))
		line = line[:0]
		lineWidth = 0
		paragraphLines++
	}
	i := 0
	for i < len(paragraph) {
		for i < len(paragraph) {
			r, size := utf8.DecodeRuneInString(paragraph[i:])
			if !isWrapSpace(r) {
				break
			}
			i += size
		}
		if i >= len(paragraph) {
			break
		}
		wordStart := i
		wordWidth := 0
		for i < len(paragraph) {
			r, size := utf8.DecodeRuneInString(paragraph[i:])
			if isWrapSpace(r) {
				break
			}
			wordWidth += runeWidth(r)
			i += size
		}
		if lineWidth > 0 && lineWidth+1+wordWidth > width {
			flush()
		}
		if lineWidth > 0 {
			line = append(line, ' ')
			lineWidth++
		}
		for j := wordStart; j < i; {
			r, size := utf8.DecodeRuneInString(paragraph[j:])
			j += size
			w := runeWidth(r)
			if w == 0 {
				// Keep combining marks and other zero-width runes attached to the
				// base rune they follow; drop ASCII control characters.
				if r >= utf8.RuneSelf {
					line = utf8.AppendRune(line, r)
				}
				continue
			}
			if lineWidth+w > width {
				flush()
			}
			if r < utf8.RuneSelf {
				line = append(line, byte(r))
			} else {
				line = utf8.AppendRune(line, r)
			}
			lineWidth += w
		}
	}
	if lineWidth > 0 || paragraphLines == 0 {
		flush()
	}
	return lines
}

func appendParagraphASCII(lines []string, paragraph string, width int) []string {
	line := make([]byte, 0, min(width, len(paragraph))+1)
	lineWidth := 0
	paragraphLines := 0
	flush := func() {
		lines = append(lines, string(line))
		line = line[:0]
		lineWidth = 0
		paragraphLines++
	}
	i := 0
	for i < len(paragraph) {
		for i < len(paragraph) && paragraph[i] == ' ' {
			i++
		}
		if i >= len(paragraph) {
			break
		}
		wordStart := i
		for i < len(paragraph) && paragraph[i] != ' ' {
			i++
		}
		if lineWidth > 0 && lineWidth+1+(i-wordStart) > width {
			flush()
		}
		if lineWidth > 0 {
			line = append(line, ' ')
			lineWidth++
		}
		for j := wordStart; j < i; j++ {
			if lineWidth+1 > width {
				flush()
			}
			line = append(line, paragraph[j])
			lineWidth++
		}
	}
	if lineWidth > 0 || paragraphLines == 0 {
		flush()
	}
	return lines
}

// isWrapSpace reports whether r separates words, matching strings.Fields.
func isWrapSpace(r rune) bool {
	if r < utf8.RuneSelf {
		return r == ' ' || (r >= '\t' && r <= '\r')
	}
	return unicode.IsSpace(r)
}
