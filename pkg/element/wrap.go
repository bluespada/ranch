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

func appendParagraphInto(lines []string, paragraph string, width int) []string {
	if width <= 0 {
		return append(lines, paragraph)
	}
	if paragraph == "" {
		return append(lines, "")
	}
	if isPlainASCII(paragraph) {
		return appendParagraphASCIIInto(lines, paragraph, width)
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
			n, _ := nextCluster(paragraph[i:])
			if n == 0 {
				break
			}
			if !clusterIsWrapSpace(paragraph[i : i+n]) {
				break
			}
			i += n
		}
		if i >= len(paragraph) {
			break
		}
		wordStart := i
		wordWidth := 0
		for i < len(paragraph) {
			n, w := nextCluster(paragraph[i:])
			if n == 0 {
				break
			}
			if clusterIsWrapSpace(paragraph[i : i+n]) {
				break
			}
			wordWidth += w
			i += n
		}
		if lineWidth > 0 && lineWidth+1+wordWidth > width {
			flush()
		}
		if lineWidth > 0 {
			line = append(line, ' ')
			lineWidth++
		}
		for j := wordStart; j < i; {
			n, w := nextCluster(paragraph[j:])
			if n == 0 {
				break
			}
			cluster := paragraph[j : j+n]
			j += n
			if w == 0 {
				// Keep combining marks and other zero-width clusters attached to
				// the base rune they follow; drop ASCII control characters.
				if cluster[0] >= utf8.RuneSelf {
					line = append(line, cluster...)
				}
				continue
			}
			if lineWidth+w > width {
				flush()
			}
			line = append(line, cluster...)
			lineWidth += w
		}
	}
	if lineWidth > 0 || paragraphLines == 0 {
		flush()
	}
	return lines
}

func appendParagraphASCIIInto(lines []string, paragraph string, width int) []string {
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

// clusterIsWrapSpace reports whether cluster is one word-separating rune.
func clusterIsWrapSpace(cluster string) bool {
	r, size := utf8.DecodeRuneInString(cluster)
	return size == len(cluster) && isWrapSpace(r)
}

// isWrapSpace reports whether r separates words, matching strings.Fields.
func isWrapSpace(r rune) bool {
	if r < utf8.RuneSelf {
		return r == ' ' || (r >= '\t' && r <= '\r')
	}
	return unicode.IsSpace(r)
}
