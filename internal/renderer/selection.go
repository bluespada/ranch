package renderer

import (
	"math"
	"strings"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// Selection is a range of frame cells, from the cell the user pressed on to the cell
// the pointer is on. The two are kept as they happened, so a selection dragged up or
// to the left covers the same cells as one dragged down or to the right.
type Selection struct {
	// Anchor is the cell the press landed on.
	Anchor element.Point
	// Focus is the cell the pointer is on.
	Focus element.Point
}

// Range reports the first and the last cell of the selection in reading order.
func (s Selection) Range() (element.Point, element.Point) {
	if s.Focus.Y < s.Anchor.Y || (s.Focus.Y == s.Anchor.Y && s.Focus.X < s.Anchor.X) {
		return s.Focus, s.Anchor
	}
	return s.Anchor, s.Focus
}

// Contains reports whether x, y is inside the selection. The first row runs from the
// anchor to the right edge, the rows between are covered whole, and the last row stops
// at the focus, which is how a text selection reads. A buffer caller clips the right
// edge with Text and Highlight.
func (s Selection) Contains(x, y int) bool {
	start, end := s.Range()
	if y < start.Y || y > end.Y {
		return false
	}
	from, to := s.columns(y, start, end, math.MaxInt)
	return x >= from && x < to
}

// Text reports the cells of the selection in b, one line per row, with the trailing
// blanks of every row dropped. A wide rune is reported once, by the cell it starts on.
func (s Selection) Text(b *Buffer) string {
	start, end := s.Range()
	var out strings.Builder
	for y := start.Y; y <= end.Y; y++ {
		if y > start.Y {
			out.WriteByte('\n')
		}
		from, to := s.columns(y, start, end, b.Size().Width)
		var line strings.Builder
		for x := from; x < to; x++ {
			cell := b.Cell(x, y)
			if cell.Wide {
				continue
			}
			if cell.Rune == 0 {
				line.WriteByte(' ')
				continue
			}
			line.WriteRune(cell.Rune)
			line.WriteString(b.MarksAt(x, y))
		}
		out.WriteString(strings.TrimRight(line.String(), " "))
	}
	return out.String()
}

// Highlight marks the cells of the selection in b as reversed, keeping whatever style
// each cell carried. Both halves of a wide rune are marked, because a terminal draws
// the rune and the cell to its right as one.
func (s Selection) Highlight(b *Buffer) {
	start, end := s.Range()
	for y := start.Y; y <= end.Y; y++ {
		from, to := s.columns(y, start, end, b.Size().Width)
		for x := from; x < to; x++ {
			cell := b.Cell(x, y)
			if cell.Wide {
				base := b.Cell(x-1, y)
				reverse := base.Style
				reverse.Attrs |= style.Reverse
				b.SetCluster(x-1, y, base.Rune, b.MarksAt(x-1, y), reverse)
				continue
			}
			reverse := cell.Style
			reverse.Attrs |= style.Reverse
			b.SetCluster(x, y, cell.Rune, b.MarksAt(x, y), reverse)
		}
	}
}

// columns reports the half-open column range the selection covers on row y, clipped to
// width. A row inside the range but not at either end is covered whole.
func (s Selection) columns(y int, start, end element.Point, width int) (from, to int) {
	from, to = 0, width
	if y == start.Y {
		from = start.X
	}
	if y == end.Y {
		to = end.X + 1
	}
	from = max(min(from, width), 0)
	to = max(min(to, width), 0)
	if to < from {
		to = from
	}
	return from, to
}
