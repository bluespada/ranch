// Package renderer turns painted cells into terminal output.
//
// The engine keeps two buffers. It paints a frame into the back buffer and asks
// Diff what changed since the front buffer. A frame that changes one cell costs
// one cursor move and one character instead of a full repaint. That diff is the
// cell differ rendering the sheep render engine is named for.
package renderer

import (
	"math/bits"
	"strings"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// Cell is one character cell of a frame.
type Cell struct {
	// Rune is the character drawn in the cell. A continuation cell has no rune
	// of its own.
	Rune rune
	// Marks holds zero-width runes drawn immediately after Rune, such as the
	// combining diacritics a Kitty placeholder cell uses for its row and column.
	Marks string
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
	// tracked reports that the buffer collects damage while it is painted.
	tracked bool
	// painted marks the cells written during the current frame.
	painted []uint64
	// dirtyRows, dirtyMin, and dirtyMax describe the rows and column ranges
	// written with a value that differs from the previous frame.
	dirtyRows []uint64
	dirtyMin  []int
	dirtyMax  []int
	// extents caches RowExtent per row. A negative value means the row has to
	// be scanned again.
	extents []int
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
	b.extents = make([]int, b.height)
	b.tracked = false
	b.painted = nil
	b.dirtyRows = nil
	b.dirtyMin = nil
	b.dirtyMax = nil
	b.Clear()
}

// Clear resets every cell to blank.
func (b *Buffer) Clear() {
	b.clearCells()
	b.resetTracking()
}

func (b *Buffer) clearCells() {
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
	if len(b.extents) == b.height {
		clear(b.extents)
	}
}

// Prepare starts a frame: the buffer takes the size a frame needs, copies the
// previous frame into its cells, and resets the damage it records. Painting then
// writes only the cells the tree still draws. Cells painted last frame but not
// this frame are cleared by FinishFrame.
func (b *Buffer) Prepare(previous *Buffer, width, height int) {
	width = max(width, 0)
	height = max(height, 0)
	sameSize := previous != nil && previous.width == width && previous.height == height
	if b.width != width || b.height != height {
		b.width = width
		b.height = height
		b.cells = make([]Cell, width*height)
	}
	if sameSize {
		copy(b.cells, previous.cells)
		if previous.tracked && len(b.extents) == height && len(previous.extents) == height {
			copy(b.extents, previous.extents)
		} else {
			for i := range b.extents {
				b.extents[i] = -1
			}
		}
	} else {
		b.clearCells()
		for i := range b.extents {
			b.extents[i] = 0
		}
	}
	b.tracked = true
	b.resetTracking()
}

// FinishFrame clears cells that the previous frame painted and this frame did
// not. It marks each cleared cell dirty so the writer also erases it from the
// terminal.
func (b *Buffer) FinishFrame(previous *Buffer) {
	if !b.tracked || previous == nil || len(previous.painted) == 0 || len(b.painted) == 0 {
		return
	}
	words := min(len(previous.painted), len(b.painted))
	for i := 0; i < words; i++ {
		stale := previous.painted[i] &^ b.painted[i]
		for stale != 0 {
			bit := bits.TrailingZeros64(stale)
			stale &= stale - 1
			index := i*64 + bit
			if index >= len(b.cells) {
				continue
			}
			if b.cells[index] == blank {
				continue
			}
			b.cells[index] = blank
			y := index / b.width
			if y < len(b.extents) {
				b.extents[y] = -1
			}
			b.markDirtyCell(index%b.width, y)
		}
	}
}

// resetTracking clears the marks Prepare and FinishFrame use. It keeps the
// allocated slices so the next frame does not allocate them again.
func (b *Buffer) resetTracking() {
	if !b.tracked {
		return
	}
	b.ensureTracking()
	clear(b.painted)
	clear(b.dirtyRows)
	for i := range b.dirtyMin {
		b.dirtyMin[i] = b.width
		b.dirtyMax[i] = -1
	}
}

func (b *Buffer) ensureTracking() {
	cellWords := (b.width*b.height + 63) / 64
	if len(b.painted) != cellWords {
		b.painted = make([]uint64, cellWords)
	}
	rowWords := (b.height + 63) / 64
	if len(b.dirtyRows) != rowWords {
		b.dirtyRows = make([]uint64, rowWords)
	}
	if len(b.dirtyMin) != b.height {
		b.dirtyMin = make([]int, b.height)
		b.dirtyMax = make([]int, b.height)
		for i := range b.dirtyMin {
			b.dirtyMin[i] = b.width
			b.dirtyMax[i] = -1
		}
	}
}

// markPainted records that the cell at index was written this frame. Even a
// write of the same value counts, because the cell must not be cleared by
// FinishFrame.
func (b *Buffer) markPainted(index int) {
	if !b.tracked {
		return
	}
	b.painted[index>>6] |= 1 << (index & 63)
}

// markPaintedRange records the cells of one run as written.
func (b *Buffer) markPaintedRange(index, count int) {
	if !b.tracked {
		return
	}
	for i := 0; i < count; i++ {
		at := index + i
		b.painted[at>>6] |= 1 << (at & 63)
	}
}

// markDirty marks a column range on one row as changed.
func (b *Buffer) markDirty(x, y, count int) {
	if !b.tracked || y < 0 || y >= b.height {
		return
	}
	if x < 0 {
		count += x
		x = 0
	}
	if count <= 0 || x >= b.width {
		return
	}
	last := min(x+count-1, b.width-1)
	b.dirtyRows[y>>6] |= 1 << (y & 63)
	if x < b.dirtyMin[y] {
		b.dirtyMin[y] = x
	}
	if last > b.dirtyMax[y] {
		b.dirtyMax[y] = last
	}
}

func (b *Buffer) markDirtyCell(x, y int) {
	b.markDirty(x, y, 1)
}

func (b *Buffer) rowDirty(y int) bool {
	return y >= 0 && y < b.height && b.dirtyRows[y>>6]&(1<<(y&63)) != 0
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
	b.SetCluster(x, y, r, "", st)
}

// SetCluster writes one cell whose base rune is followed by zero-width marks,
// such as a Kitty placeholder with its row and column diacritics. The marks
// occupy no cells of their own.
func (b *Buffer) SetCluster(x, y int, r rune, marks string, st style.Style) {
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
	if !b.tracked {
		index := y*b.width + x
		if width == 1 && !b.cells[index].Wide && b.cells[index].Rune < 0x1100 {
			b.cells[index] = Cell{Rune: r, Marks: marks, Style: st}
			return
		}
		b.resetCell(x, y)
		if width == 2 {
			b.resetCell(x+1, y)
		}
		b.cells[index] = Cell{Rune: r, Marks: marks, Style: st}
		if width == 2 {
			b.cells[index+1] = Cell{Style: st, Wide: true}
		}
		return
	}
	index := y*b.width + x
	old := b.cells[index]
	if width == 1 && !old.Wide && (old.Rune < 0x1100 || element.RuneWidth(old.Rune) != 2) {
		cell := Cell{Rune: r, Marks: marks, Style: st}
		if b.tracked {
			b.markPainted(index)
			if cell != old {
				b.markDirtyCell(x, y)
			}
		}
		b.cells[index] = cell
		if b.tracked {
			b.noteExtent(x, y, cell)
		}
		return
	}
	if b.tracked {
		b.markPaintedRange(index, width)
		from, to := x, x+width-1
		if old.Wide {
			from--
		}
		if old.Rune >= 0x1100 && element.RuneWidth(old.Rune) == 2 {
			to++
		}
		if width == 2 {
			next := b.cells[index+1]
			if next.Rune >= 0x1100 && element.RuneWidth(next.Rune) == 2 {
				to++
			}
		}
		b.markDirty(from, y, to-from+1)
	}
	b.resetCell(x, y)
	if width == 2 {
		b.resetCell(x+1, y)
	}
	b.cells[index] = Cell{Rune: r, Marks: marks, Style: st}
	if width == 2 {
		b.cells[index+1] = Cell{Style: st, Wide: true}
	}
	if b.tracked && y < len(b.extents) {
		b.extents[y] = -1
	}
}

// noteExtent updates the cached row extent after one written cell.
func (b *Buffer) noteExtent(x, y int, cell Cell) {
	if y < 0 || y >= len(b.extents) {
		return
	}
	extent := b.extents[y]
	if cell != blank {
		if extent >= 0 && x+1 > extent {
			b.extents[y] = x + 1
		}
		return
	}
	if extent >= 0 && x+1 >= extent {
		b.extents[y] = -1
	}
}

// Grow changes the buffer height without touching the rows it already holds, so a frame
// that appended rows keeps every earlier row for the diff. Rows are added blank at the
// bottom. A smaller height is ignored, because shrinking a frame is a full repaint.
func (b *Buffer) Grow(height int) {
	if height <= b.height {
		return
	}
	oldHeight := b.height
	oldPainted := b.painted
	oldDirtyRows := b.dirtyRows
	oldDirtyMin := b.dirtyMin
	oldDirtyMax := b.dirtyMax
	cells := make([]Cell, b.width*height)
	copy(cells, b.cells)
	for i := b.width * b.height; i < len(cells); i++ {
		cells[i] = blank
	}
	extents := make([]int, height)
	copy(extents, b.extents)
	b.height = height
	b.cells = cells
	b.extents = extents
	if !b.tracked {
		return
	}
	b.ensureTracking()
	copy(b.painted, oldPainted)
	copy(b.dirtyRows, oldDirtyRows)
	copy(b.dirtyMin, oldDirtyMin)
	copy(b.dirtyMax, oldDirtyMax)
	for i := oldHeight; i < height; i++ {
		b.dirtyMin[i] = b.width
		b.dirtyMax[i] = -1
	}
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
	if b.tracked && y < len(b.extents) && b.extents[y] >= 0 {
		return b.extents[y]
	}
	extent := 0
	for x := 0; x < b.width; x++ {
		if b.cells[y*b.width+x] != blank {
			extent = x + 1
		}
	}
	if b.tracked && y < len(b.extents) {
		b.extents[y] = extent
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
				line.WriteString(cell.Marks)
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
	if b.tracked && y < len(b.extents) {
		b.extents[y] = -1
	}
	if cell.Wide {
		if b.contains(x-1, y) {
			b.cells[index-1] = blank
			b.markDirtyCell(x-1, y)
		}
		b.cells[index] = blank
		b.markDirtyCell(x, y)
		return
	}
	if cell.Rune >= 0x1100 && element.RuneWidth(cell.Rune) == 2 && b.contains(x+1, y) {
		b.cells[index+1] = blank
		b.markDirtyCell(x+1, y)
	}
	b.cells[index] = blank
	b.markDirtyCell(x, y)
}
