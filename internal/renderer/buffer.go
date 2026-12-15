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
//
// Zero-width marks live in the Buffer instead of the Cell: only rare cells
// carry them, so keeping them out of every cell halves the size of a frame
// buffer. Use Buffer.MarksAt to read the marks drawn after a cell.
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
	// marks holds zero-width runes for the few cells that carry them. It stays
	// nil for text-only frames and switches to a dense slice once enough cells
	// are marked that a map would cost more than the slice.
	marks      map[int]string
	denseMarks []string
	markCount  int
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
	b.clearMarks()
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
		b.extents = make([]int, height)
		for i := range b.extents {
			b.extents[i] = -1
		}
	}
	if sameSize {
		copy(b.cells, previous.cells)
		b.copyMarks(previous)
		if previous.tracked && len(previous.extents) == height {
			copy(b.extents, previous.extents)
		} else {
			for i := range b.extents {
				b.extents[i] = -1
			}
		}
	} else {
		b.clearCells()
		b.clearMarks()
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
			if b.cells[index] == blank && (b.markCount == 0 || b.markAt(index) == "") {
				continue
			}
			b.cells[index] = blank
			if b.markCount != 0 {
				b.clearMark(index)
			}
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

// Cell returns the cell at x, y, or a blank cell outside the buffer. Zero-width
// marks are not part of Cell; read them with MarksAt.
func (b *Buffer) Cell(x, y int) Cell {
	if !b.contains(x, y) {
		return blank
	}
	return b.cells[y*b.width+x]
}

// MarksAt reports the zero-width marks drawn immediately after the cell at x, y,
// such as the combining diacritics a Kitty placeholder uses for its row and
// column.
func (b *Buffer) MarksAt(x, y int) string {
	if !b.contains(x, y) {
		return ""
	}
	return b.markAt(y*b.width + x)
}

func (b *Buffer) markAt(index int) string {
	if b.denseMarks != nil {
		if uint(index) < uint(len(b.denseMarks)) {
			return b.denseMarks[index]
		}
		return ""
	}
	if b.marks == nil {
		return ""
	}
	return b.marks[index]
}

// setMark replaces the marks at index. It keeps the common empty case free of
// allocations and promotes to a dense slice once enough cells are marked.
func (b *Buffer) setMark(index int, marks string) {
	if index < 0 || index >= len(b.cells) {
		return
	}
	if marks == "" {
		b.clearMark(index)
		return
	}
	if b.denseMarks != nil {
		if b.denseMarks[index] == "" {
			b.markCount++
		}
		b.denseMarks[index] = marks
		return
	}
	if b.marks == nil {
		b.marks = make(map[int]string)
	}
	if b.marks[index] == "" {
		b.markCount++
	}
	b.marks[index] = marks
	if b.markCount*2 > len(b.cells) {
		b.promoteMarks()
	}
}

func (b *Buffer) clearMark(index int) {
	if index < 0 {
		return
	}
	if b.denseMarks != nil {
		if index < len(b.denseMarks) && b.denseMarks[index] != "" {
			b.denseMarks[index] = ""
			b.markCount--
			if b.markCount <= 0 {
				b.dropMarks()
			}
		}
		return
	}
	if b.marks == nil {
		return
	}
	if _, ok := b.marks[index]; !ok {
		return
	}
	delete(b.marks, index)
	b.markCount--
	if b.markCount <= 0 {
		b.dropMarks()
	}
}

func (b *Buffer) clearMarks() {
	b.marks = nil
	b.denseMarks = nil
	b.markCount = 0
}

func (b *Buffer) dropMarks() {
	b.marks = nil
	b.denseMarks = nil
	b.markCount = 0
}

func (b *Buffer) promoteMarks() {
	if b.marks == nil || len(b.cells) == 0 {
		return
	}
	dense := make([]string, len(b.cells))
	count := 0
	for index, marks := range b.marks {
		if index >= 0 && index < len(dense) && marks != "" {
			dense[index] = marks
			count++
		}
	}
	b.denseMarks = dense
	b.marks = nil
	b.markCount = count
}

func (b *Buffer) copyMarks(previous *Buffer) {
	if previous == b {
		return
	}
	b.marks = nil
	if previous == nil || previous.markCount == 0 || len(b.cells) == 0 {
		b.dropMarks()
		return
	}
	if previous.denseMarks != nil {
		if len(b.denseMarks) != len(b.cells) {
			b.denseMarks = make([]string, len(b.cells))
		} else {
			clear(b.denseMarks)
		}
		copy(b.denseMarks, previous.denseMarks)
		if len(previous.denseMarks) == len(b.cells) {
			b.markCount = previous.markCount
			return
		}
		count := 0
		for _, marks := range b.denseMarks {
			if marks != "" {
				count++
			}
		}
		b.markCount = count
		return
	}
	if b.denseMarks != nil {
		b.denseMarks = nil
	}
	if b.marks == nil {
		b.marks = make(map[int]string, len(previous.marks))
	} else {
		clear(b.marks)
	}
	b.markCount = 0
	for index, marks := range previous.marks {
		if index >= 0 && index < len(b.cells) && marks != "" {
			b.marks[index] = marks
			b.markCount++
		}
	}
	if b.markCount == 0 {
		b.marks = nil
	}
}

func (b *Buffer) trimMarks(limit int) {
	limit = max(limit, 0)
	if limit > len(b.cells) {
		limit = len(b.cells)
	}
	if b.denseMarks != nil {
		if limit < len(b.denseMarks) {
			for i := limit; i < len(b.denseMarks); i++ {
				if b.denseMarks[i] != "" {
					b.markCount--
				}
			}
			b.denseMarks = b.denseMarks[:limit]
		}
		if b.markCount <= 0 {
			b.dropMarks()
		}
		return
	}
	if b.marks == nil {
		return
	}
	for index, marks := range b.marks {
		if index < 0 || index >= limit || marks == "" {
			delete(b.marks, index)
			if marks != "" {
				b.markCount--
			}
		}
	}
	if b.markCount <= 0 {
		b.dropMarks()
	}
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
	index := y*b.width + x
	if !b.tracked {
		if width == 1 && !b.cells[index].Wide && b.cells[index].Rune < 0x1100 {
			b.cells[index] = Cell{Rune: r, Style: st}
			if marks != "" || b.markCount != 0 {
				b.setMark(index, marks)
			}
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
		if marks != "" {
			b.setMark(index, marks)
		}
		return
	}
	old := b.cells[index]
	oldMarks := ""
	if b.markCount != 0 {
		oldMarks = b.markAt(index)
	}
	cell := Cell{Rune: r, Style: st}
	if width == 1 && !old.Wide && (old.Rune < 0x1100 || element.RuneWidth(old.Rune) != 2) {
		b.markPainted(index)
		if cell != old || oldMarks != marks {
			b.markDirtyCell(x, y)
		}
		b.cells[index] = cell
		if oldMarks != marks {
			b.setMark(index, marks)
		}
		b.noteExtent(x, y, cell, marks)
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
	b.cells[index] = Cell{Rune: r, Style: st}
	if width == 2 {
		b.cells[index+1] = Cell{Style: st, Wide: true}
	}
	if marks != "" {
		b.setMark(index, marks)
	}
	if b.tracked && y < len(b.extents) {
		b.extents[y] = -1
	}
}

// noteExtent updates the cached row extent after one written cell.
func (b *Buffer) noteExtent(x, y int, cell Cell, marks string) {
	if y < 0 || y >= len(b.extents) {
		return
	}
	extent := b.extents[y]
	if cell != blank || marks != "" {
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
	for i := range extents {
		extents[i] = -1
	}
	copy(extents, b.extents)
	for i := oldHeight; i < height; i++ {
		extents[i] = 0
	}
	b.height = height
	b.cells = cells
	b.extents = extents
	if b.denseMarks != nil {
		dense := make([]string, b.width*height)
		copy(dense, b.denseMarks)
		b.denseMarks = dense
	}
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
	if len(b.extents) > height {
		b.extents = b.extents[:height]
	} else if len(b.extents) < height {
		extents := make([]int, height)
		for i := range extents {
			extents[i] = -1
		}
		copy(extents, b.extents)
		b.extents = extents
	}
	b.trimMarks(len(b.cells))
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
		index := y*b.width + x
		if b.cells[index] != blank || (b.markCount != 0 && b.markAt(index) != "") {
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
			index := y*b.width + x
			cell := b.cells[index]
			switch {
			case cell.Wide:
			case cell.Rune == 0:
				line.WriteByte(' ')
			default:
				line.WriteRune(cell.Rune)
				if b.markCount != 0 {
					line.WriteString(b.markAt(index))
				}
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
			if b.markCount != 0 {
				b.clearMark(index - 1)
			}
			b.markDirtyCell(x-1, y)
		}
		b.cells[index] = blank
		if b.markCount != 0 {
			b.clearMark(index)
		}
		b.markDirtyCell(x, y)
		return
	}
	if cell.Rune >= 0x1100 && element.RuneWidth(cell.Rune) == 2 && b.contains(x+1, y) {
		b.cells[index+1] = blank
		if b.markCount != 0 {
			b.clearMark(index + 1)
		}
		b.markDirtyCell(x+1, y)
	}
	b.cells[index] = blank
	if b.markCount != 0 {
		b.clearMark(index)
	}
	b.markDirtyCell(x, y)
}
