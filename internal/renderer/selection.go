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
	// Bounds limits the selection to the rect of the element that owns the
	// OnSelect handler. A zero width or height leaves the selection unbounded.
	Bounds element.Rect
	// Style overrides how selected cells are drawn. The zero value reverses each
	// cell's own colors.
	Style SelectionStyle
}

// SelectionStyle overrides the colors of a selection block. The zero value keeps
// each cell's foreground, background, and attributes and adds reverse video.
// When the terminal reports its highlight colors, fill these so the block
// follows the terminal's own selection palette.
type SelectionStyle struct {
	// Foreground is the text color of selected cells. Default keeps the cell's.
	Foreground style.Color
	// Background is the block color behind selected cells. Default keeps the
	// cell's.
	Background style.Color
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
	from, to, ok := s.columns(y, start, end, math.MaxInt, math.MaxInt)
	return ok && x >= from && x < to
}

// Text reports the cells of the selection in b, one line per row, with the trailing
// blanks of every row dropped. Rows outside Bounds are left out. A wide rune is
// reported once, by the cell it starts on.
func (s Selection) Text(b *Buffer) string {
	start, end := s.Range()
	var out strings.Builder
	wrote := false
	for y := start.Y; y <= end.Y; y++ {
		from, to, ok := s.columns(y, start, end, b.Size().Width, b.Size().Height)
		if !ok {
			continue
		}
		if wrote {
			out.WriteByte('\n')
		}
		wrote = true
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

// Damage reports the rows and columns the highlight can change between two
// selections. Passing a previous selection makes the old and new ranges damage
// rects, so a repaint can cover only the affected cells. Clip bounds are applied
// by this method.
func (s Selection) Damage(previous *Selection) []element.Rect {
	var rects []element.Rect
	add := func(selection Selection) {
		start, end := selection.Range()
		for y := start.Y; y <= end.Y; y++ {
			from, to, ok := selection.columns(y, start, end, math.MaxInt, math.MaxInt)
			if !ok || from >= to {
				continue
			}
			rects = append(rects, element.Rect{X: from, Y: y, Width: to - from, Height: 1})
		}
	}
	if previous != nil {
		add(*previous)
	}
	add(s)
	return rects
}

// Highlight marks the cells of the selection in b. Without reported selection
// colors each cell keeps its own palette and gains reverse video, matching a
// terminal with the classic reverse selection. With SelectionStyle colors the
// block uses the terminal highlight foreground and background instead. Both
// halves of a wide rune are marked, because a terminal draws the rune and the
// cell to its right as one.
func (s Selection) Highlight(b *Buffer) {
	start, end := s.Range()
	for y := start.Y; y <= end.Y; y++ {
		from, to, ok := s.columns(y, start, end, b.Size().Width, b.Size().Height)
		if !ok {
			continue
		}
		for x := from; x < to; x++ {
			cell := b.Cell(x, y)
			if cell.Wide {
				base := b.Cell(x-1, y)
				b.SetCluster(x-1, y, base.Rune, b.MarksAt(x-1, y), s.cellStyle(base.Style))
				continue
			}
			b.SetCluster(x, y, cell.Rune, b.MarksAt(x, y), s.cellStyle(cell.Style))
		}
	}
}

// cellStyle returns the appearance of a selected cell.
func (s Selection) cellStyle(st style.Style) style.Style {
	if s.Style.Foreground == style.Default && s.Style.Background == style.Default {
		st.Attrs |= style.Reverse
		return st
	}
	if s.Style.Foreground != style.Default {
		st.Fg = s.Style.Foreground
	}
	if s.Style.Background != style.Default {
		st.Bg = s.Style.Background
	}
	st.Attrs &^= style.Reverse
	return st
}

// columns reports the half-open column range the selection covers on row y,
// clipped to width and height and to Bounds when set. A row inside the range
// but not at either end is covered whole. ok reports whether y is inside the
// bounds.
func (s Selection) columns(y int, start, end element.Point, width, height int) (from, to int, ok bool) {
	bounds := element.Rect{Width: width, Height: height}
	if s.Bounds.Width > 0 && s.Bounds.Height > 0 {
		bounds = bounds.Intersect(s.Bounds)
	}
	if bounds.Width <= 0 || bounds.Height <= 0 || y < bounds.Y || y >= bounds.Y+bounds.Height {
		return 0, 0, false
	}
	from, to = bounds.X, bounds.X+bounds.Width
	if y == start.Y {
		from = max(start.X, bounds.X)
	}
	if y == end.Y {
		to = min(end.X+1, bounds.X+bounds.Width)
	}
	right := bounds.X + bounds.Width
	from = min(max(from, bounds.X), right)
	to = min(max(to, bounds.X), right)
	if to < from {
		to = from
	}
	return from, to, true
}
