package element

import (
	"strings"

	"github.com/bluespada/ranch/pkg/style"
)

// textLayout is the visible lines of a Text and the lines that end in a fade.
type textLayout struct {
	lines []string
	fade  []bool
}

// layoutStyled wraps or clips text according to wrap. The zero WrapStyle keeps
// the normal word wrapping.
func layoutStyled(text string, width int, wrap WrapStyle) textLayout {
	if wrap.Overflow == TextOverflowWrap || wrap.SoftWrap {
		lines := WrapText(text, width)
		fade := make([]bool, len(lines))
		if wrap.MaxLine > 0 && len(lines) > wrap.MaxLine {
			lines = lines[:wrap.MaxLine]
			fade = fade[:wrap.MaxLine]
			if len(lines) > 0 {
				last := len(lines) - 1
				lines[last], fade[last] = markOverflow(lines[last], width, wrap.Overflow)
			}
		}
		return textLayout{lines: lines, fade: fade}
	}

	raw := strings.Split(text, "\n")
	if text == "" {
		raw = nil
	}
	lines := make([]string, len(raw))
	fade := make([]bool, len(raw))
	for i, line := range raw {
		lines[i], fade[i] = clipLine(line, width, wrap.Overflow)
	}
	if wrap.MaxLine > 0 && len(lines) > wrap.MaxLine {
		lines = lines[:wrap.MaxLine]
		fade = fade[:wrap.MaxLine]
		if len(lines) > 0 {
			last := len(lines) - 1
			lines[last], fade[last] = markOverflow(lines[last], width, wrap.Overflow)
		}
	}
	return textLayout{lines: lines, fade: fade}
}

// clipLine applies overflow to one line that is not being wrapped.
func clipLine(line string, width int, overflow TextOverflow) (string, bool) {
	if width <= 0 || StringWidth(line) <= width {
		return line, false
	}
	switch overflow {
	case TextOverflowEllipsis:
		if width == 1 {
			return "…", false
		}
		return truncateWidth(line, width-1) + "…", false
	case TextOverflowFade:
		return truncateWidth(line, width), true
	default:
		return truncateWidth(line, width), false
	}
}

// markOverflow marks the last visible line when MaxLine hides further lines.
func markOverflow(line string, width int, overflow TextOverflow) (string, bool) {
	switch overflow {
	case TextOverflowEllipsis:
		if width <= 0 {
			return line, false
		}
		if width == 1 {
			return "…", false
		}
		return truncateWidth(line, width-1) + "…", false
	case TextOverflowFade:
		return truncateWidth(line, max(width, 0)), true
	default:
		return line, false
	}
}

// truncateWidth returns the longest prefix of s no wider than width cells.
func truncateWidth(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if StringWidth(s) <= width {
		return s
	}
	used := 0
	for i := 0; i < len(s); {
		n, rw := nextCluster(s[i:])
		if n == 0 {
			break
		}
		if rw == 0 {
			i += n
			continue
		}
		if used+rw > width {
			return s[:i]
		}
		used += rw
		i += n
	}
	return s
}

// paintFade draws a line and dims its trailing cells to suggest a fade.
func paintFade(p *Painter, x, y int, line string, st style.Style) {
	total := StringWidth(line)
	fadeCells := min(4, max(total/2, 1))
	threshold := total - fadeCells
	used := 0
	for i := 0; i < len(line); {
		n, rw := nextCluster(line[i:])
		if n == 0 {
			break
		}
		cluster := line[i : i+n]
		i += n
		if rw == 0 {
			continue
		}
		cellStyle := st
		if used >= threshold {
			cellStyle.Attrs |= style.Dim
		}
		r, marks := clusterBase(cluster)
		p.SetCluster(x+used, y, r, marks, cellStyle)
		used += rw
	}
}
