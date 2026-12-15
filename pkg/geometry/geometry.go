// Package geometry holds the cell math a ranch interface is laid out with.
//
// Every coordinate is an integer cell: X counts columns to the right, Y counts
// rows down. A rect covers its first cell and not the column or row just past its
// last one, so a 1x1 rect at (0,0) contains (0,0) and nothing else.
package geometry

// Point is a cell position.
type Point struct {
	// X is the column.
	X int
	// Y is the row.
	Y int
}

// Size is a width and a height measured in terminal cells.
type Size struct {
	// Width is the number of columns.
	Width int
	// Height is the number of rows.
	Height int
}

// Rect is a rectangle in terminal cells. X is the column and Y the row of its top
// left cell.
type Rect struct {
	// X is the column of the left edge.
	X int
	// Y is the row of the top edge.
	Y int
	// Width is the number of columns the rect covers.
	Width int
	// Height is the number of rows the rect covers.
	Height int
}

// Empty reports whether the rect covers no cell.
func (r Rect) Empty() bool {
	return r.Width <= 0 || r.Height <= 0
}

// Size reports the rect dimensions.
func (r Rect) Size() Size {
	return Size{Width: r.Width, Height: r.Height}
}

// Right reports the column just past the last cell of the rect.
func (r Rect) Right() int {
	return r.X + r.Width
}

// Bottom reports the row just past the last cell of the rect.
func (r Rect) Bottom() int {
	return r.Y + r.Height
}

// Contains reports whether p is a cell of the rect.
func (r Rect) Contains(p Point) bool {
	return r.Width > 0 && r.Height > 0 &&
		p.X >= r.X && p.X < r.Right() && p.Y >= r.Y && p.Y < r.Bottom()
}

// Intersect reports the cells both rects cover, or Rect{} when they overlap in
// nothing.
func (r Rect) Intersect(other Rect) Rect {
	x0 := max(r.X, other.X)
	y0 := max(r.Y, other.Y)
	x1 := min(r.Right(), other.Right())
	y1 := min(r.Bottom(), other.Bottom())
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}
}

// Union reports the smallest rect that covers both.
func (r Rect) Union(other Rect) Rect {
	if r.Empty() {
		return other
	}
	if other.Empty() {
		return r
	}
	x0 := min(r.X, other.X)
	y0 := min(r.Y, other.Y)
	return Rect{
		X:      x0,
		Y:      y0,
		Width:  max(r.Right(), other.Right()) - x0,
		Height: max(r.Bottom(), other.Bottom()) - y0,
	}
}

// Inset shrinks the rect by the given cells on each side. A rect never shrinks
// below zero cells.
func (r Rect) Inset(top, right, bottom, left int) Rect {
	return Rect{
		X:      r.X + left,
		Y:      r.Y + top,
		Width:  max(r.Width-left-right, 0),
		Height: max(r.Height-top-bottom, 0),
	}
}

// Offset moves the rect origin.
func (r Rect) Offset(dx, dy int) Rect {
	return Rect{X: r.X + dx, Y: r.Y + dy, Width: r.Width, Height: r.Height}
}

// Contains reports whether inner fits inside s.
func (s Size) Contains(inner Size) bool {
	return inner.Width <= s.Width && inner.Height <= s.Height
}
