// Package renderer turns painted cells into terminal output.
//
// The engine keeps two buffers. It paints a frame into the back buffer and asks
// Diff what changed since the front buffer. A frame that changes one cell costs
// one cursor move and one character instead of a full repaint. That diff is the
// cell differ rendering the sheep render engine is named for.
package renderer

import (
	"strings"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// Cell is one character cell of a frame.
type Cell struct {
	// Rune is the character drawn in the cell. A continuation cell has no rune
	// of its own.
	Rune rune
	// Style is the appearance of the cell.
	Style style.Style
	// Wide marks the cell that follows a wide rune. The terminal moves past it
	// when it draws the rune to its left, so writers skip it.
	Wide bool
}

// blank is the content of an empty cell.
var blank = Cell{Rune: ' '}

// Buffer is a grid of cells: the frame the engine paints into. It implements
// element.Frame.
type Buffer struct {
	width  int
	height int
	cells  []Cell
}

// NewBuffer returns a width by height buffer of blank cells.
func NewBuffer(width, height int) *Buffer {
	buffer := &Buffer{}
	buffer.Resize(width, height)
	return buffer
}

// Size reports the buffer dimensions.
func (b *Buffer) Size() element.Size {
	return element.Size{Width: b.width, Height: b.height}
}

// Resize changes the buffer dimensions and blanks every cell.
func (b *Buffer) Resize(width, height int) {
	b.width = max(width, 0)
	b.height = max(height, 0)
	b.cells = make([]Cell, b.width*b.height)
	b.Clear()
}

// Clear resets every cell to blank.
func (b *Buffer) Clear() {
	if b.width == 0 || b.height == 0 {
		return
	}
	row := b.cells[:b.width]
	for i := range row {
		row[i] = blank
	}
	for y := 1; y < b.height; y++ {
		copy(b.cells[y*b.width:(y+1)*b.width], row)
	}
}

// Cell returns the cell at x, y, or a blank cell outside the buffer.
func (b *Buffer) Cell(x, y int) Cell {
	if !b.contains(x, y) {
		return blank
	}
	return b.cells[y*b.width+x]
}

// Set writes one cell at x, y and drops cells outside the buffer. A wide rune
// also writes the continuation cell to its right, and a rune that no longer fits
// is dropped.
func (b *Buffer) Set(x, y int, r rune, st style.Style) {
	if uint(x) >= uint(b.width) || uint(y) >= uint(b.height) {
		return
	}
	width := 1
	if r < 0x20 || r >= 0x7F {
		width = element.RuneWidth(r)
	}
	if width == 0 || (width == 2 && x+1 >= b.width) {
		return
	}
	index := y*b.width + x
	if width == 1 && !b.cells[index].Wide && b.cells[index].Rune < 0x1100 {
		b.cells[index] = Cell{Rune: r, Style: st}
		return
	}
	b.resetCell(x, y)
	if width == 2 {
		b.resetCell(x+1, y)
	}
	b.cells[index] = Cell{Rune: r, Style: st}
	if width == 2 {
		b.cells[index+1] = Cell{Style: st, Wide: true}
	}
}

// Grow changes the buffer height without touching the rows it already holds, so a frame
// that appended rows keeps every earlier row for the diff. Rows are added blank at the
// bottom. A smaller height is ignored, because shrinking a frame is a full repaint.
func (b *Buffer) Grow(height int) {
	if height <= b.height {
		return
	}
	cells := make([]Cell, b.width*height)
	copy(cells, b.cells)
	for i := b.width * b.height; i < len(cells); i++ {
		cells[i] = blank
	}
	b.height = height
	b.cells = cells
}

// Truncate shrinks the buffer height while keeping the rows it already holds. A
// height that is not smaller is ignored.
func (b *Buffer) Truncate(height int) {
	height = max(height, 0)
	if height >= b.height {
		return
	}
	b.height = height
	b.cells = b.cells[:b.width*height]
}

// RowExtent reports how many cells of row y carry anything other than a blank.
func (b *Buffer) RowExtent(y int) int {
	if y < 0 || y >= b.height {
		return 0
	}
	extent := 0
	for x := 0; x < b.width; x++ {
		if b.cells[y*b.width+x] != blank {
			extent = x + 1
		}
	}
	return extent
}

// Lines renders the buffer as one string per row. Continuation cells are
// skipped, because the wide rune to their left already covers them.
func (b *Buffer) Lines() []string {
	lines := make([]string, b.height)
	for y := 0; y < b.height; y++ {
		var line strings.Builder
		for x := 0; x < b.width; x++ {
			cell := b.cells[y*b.width+x]
			switch {
			case cell.Wide:
			case cell.Rune == 0:
				line.WriteByte(' ')
			default:
				line.WriteRune(cell.Rune)
			}
		}
		lines[y] = line.String()
	}
	return lines
}

func (b *Buffer) contains(x, y int) bool {
	return x >= 0 && y >= 0 && x < b.width && y < b.height
}

// resetCell blanks x, y and the other half of a wide rune it belongs to, so an
// overwritten wide rune never leaves a stray cell behind.
func (b *Buffer) resetCell(x, y int) {
	if !b.contains(x, y) {
		return
	}
	index := y*b.width + x
	cell := b.cells[index]
	if cell.Wide {
		if b.contains(x-1, y) {
			b.cells[index-1] = blank
		}
		b.cells[index] = blank
		return
	}
	if cell.Rune >= 0x1100 && element.RuneWidth(cell.Rune) == 2 && b.contains(x+1, y) {
		b.cells[index+1] = blank
	}
	b.cells[index] = blank
}
