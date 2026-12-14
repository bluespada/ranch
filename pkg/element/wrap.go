package element

import "strings"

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
	var lines []string
	for _, paragraph := range strings.Split(s, "\n") {
		lines = append(lines, wrapParagraph(paragraph, width)...)
	}
	return lines
}

func wrapParagraph(paragraph string, width int) []string {
	if width <= 0 {
		return []string{paragraph}
	}
	var lines []string
	var line []rune
	lineWidth := 0
	flush := func() {
		lines = append(lines, string(line))
		line = line[:0]
		lineWidth = 0
	}
	for _, word := range strings.Fields(paragraph) {
		if lineWidth > 0 && lineWidth+1+StringWidth(word) > width {
			flush()
		}
		if lineWidth > 0 {
			line = append(line, ' ')
			lineWidth++
		}
		for _, r := range word {
			runes := RuneWidth(r)
			if runes == 0 {
				continue
			}
			if lineWidth+runes > width {
				flush()
			}
			line = append(line, r)
			lineWidth += runes
		}
	}
	if lineWidth > 0 || len(lines) == 0 {
		flush()
	}
	return lines
}
