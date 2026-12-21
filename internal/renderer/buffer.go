// Package renderer turns painted cells into terminal output.
//
// The engine keeps two buffers. It paints a frame into the back buffer and asks
// Diff what changed since the front buffer. A frame that changes one cell costs
// one cursor move and one character instead of a full repaint. That diff is the
// cell differ rendering the sheep render engine is named for.
package renderer

import (
	"math/bits"
	"runtime"
	"strings"
	"unsafe"

	"github.com/bluespada/ranch/internal/sheep"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// Cell is one character cell of a frame.
//
// Marks after the base rune live in the Buffer instead of the Cell: only rare
// cells carry them, so keeping them out of every cell halves the size of a
// frame buffer. Use Buffer.MarksAt to read the marks drawn after a cell.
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
	cells  []rawCell
	// cellSlab backs cells with spare rows so growing the frame keeps the slab.
	cellSlab []rawCell
	// rowCap is how many rows cellSlab and the tracking arrays can hold.
	rowCap int
	// cellMem owns the pointer-free cell grid outside the Go heap.
	cellMem *sheep.Slab
	// tracked reports that the buffer collects damage while it is painted.
	tracked bool
	// painted marks the cells written during the current frame.
	painted []uint64
	// changed marks cells whose final value differs from the previous frame.
	// Intermediate writes can set and clear a bit; FinishFrame turns it into
	// exact per-row ranges.
	changed []uint64
	// dirtyRows, dirtyMin, and dirtyMax hold the changed-cell bounds computed
	// by FinishFrame. Writer consults them, so painting never marks ranges.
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
	// preparePrevious is the buffer Prepare was called for. FinishFrame uses it
	// to restore cells the current frame did not paint.
	preparePrevious *Buffer
	// prevExtents caches the previous frame's row extents for delta erase decisions.
	prevExtents []int
	// deltaRects backs the rects FrameDelta reports for this buffer, so a damaged
	// frame does not allocate its region list.
	deltaRects []element.Rect
	// diffSpans backs Diff's span list for this buffer.
	diffSpans []Span
	// extentCache backs cacheExtents across frames so reading this buffer as the
	// previous frame does not allocate per row array.
	extentCache []int
	// slab owns the pointer-free tracking arrays off the Go heap.
	slab      *sheep.Slab
	finalized bool
	// pool runs row-independent buffer passes when the engine owns workers.
	pool       *sheep.Pool
	extentTask func(int)
	// changedBase is the buffer whose cells the changed bitset is relative to.
	changedBase *Buffer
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
	clear(b.diffSpans)
	b.diffSpans = b.diffSpans[:0]
	b.rowCap = b.height
	oldCells := b.cellMem
	b.cellSlab = b.allocCells(b.rowCap * b.width)
	b.cells = b.cellSlab[:b.width*b.height]
	if oldCells != nil {
		oldCells.Close()
	}
	b.releaseTracking()
	b.extents = make([]int, b.height)
	b.tracked = false
	b.preparePrevious = nil
	b.prevExtents = nil
	b.changedBase = nil
	b.Clear()
}

// Clear resets every cell to blank.
func (b *Buffer) Clear() {
	b.clearCells()
	b.clearMarks()
	b.resetTracking()
}

func (b *Buffer) allocCells(n int) []rawCell {
	if n <= 0 {
		b.cellMem = nil
		return nil
	}
	if !b.finalized {
		b.finalized = true
		runtime.SetFinalizer(b, func(buffer *Buffer) {
			buffer.releaseTracking()
			if buffer.cellMem != nil {
				buffer.cellMem.Close()
				buffer.cellMem = nil
			}
		})
	}
	size := n * int(unsafe.Sizeof(rawCell{}))
	slab, err := sheep.NewSlab(size)
	if err != nil {
		b.cellMem = nil
		return make([]rawCell, n)
	}
	mem, _ := slab.Alloc(size)
	b.cellMem = slab
	return unsafe.Slice((*rawCell)(unsafe.Pointer(&mem[0])), n)
}

func (b *Buffer) clearCells() {
	if b.width == 0 || b.height == 0 {
		return
	}
	row := b.cells[:b.width]
	for i := range row {
		row[i] = blankRaw
	}
	for y := 1; y < b.height; y++ {
		copy(b.cells[y*b.width:(y+1)*b.width], row)
	}
	if len(b.extents) == b.height {
		clear(b.extents)
	}
}

// Prepare starts a frame: the buffer takes the size a frame needs and starts
// from previous cells. FinishFrame clears cells left over from the previous
// frame and computes damage from final cell values.
func (b *Buffer) Prepare(previous *Buffer, width, height int) {
	width = max(width, 0)
	height = max(height, 0)
	sameSize := previous != nil && previous.width == width && previous.height == height
	resized := b.width != width || b.height != height
	if resized {
		oldWidth := b.width
		b.width = width
		b.height = height
		if b.cellSlab != nil && oldWidth == width && height <= b.rowCap {
			b.cells = b.cellSlab[:width*height]
			clear(b.cells)
		} else {
			oldCells := b.cellMem
			b.rowCap = height
			b.cellSlab = b.allocCells(b.rowCap * width)
			b.cells = b.cellSlab[:width*height]
			if oldCells != nil {
				oldCells.Close()
			}
		}
		b.releaseTracking()
		b.extents = make([]int, height)
	}
	delta := false
	if previous != nil && previous != b {
		if !resized && sameSize && previous.tracked && previous.changedBase == b {
			b.copyChangedFrom(previous)
			delta = true
		} else {
			copy(b.cells, previous.cells)
		}
	}
	b.changedBase = previous
	clearMarksOnly(b)
	if previous != nil && previous != b {
		b.copyMarks(previous)
	}
	for i := range b.extents {
		b.extents[i] = -1
	}
	b.tracked = true
	b.preparePrevious = previous
	b.prevExtents = nil
	if previous != nil && previous != b && sameSize {
		b.prevExtents = previous.cacheExtents()
	}
	if !delta && sameSize && previous != nil && previous != b {
		b.copyPainted(previous)
	}
	b.resetTracking()
}

// copyChangedFrom syncs the cells previous changed relative to b. It is used
// when the two buffers already share every cell outside previous.changed, so a
// steady frame copies only the changed cells instead of the whole grid.
func (b *Buffer) copyChangedFrom(previous *Buffer) {
	words := min((len(b.cells)+63)/64, len(previous.changed))
	count := 0
	for i := 0; i < words; i++ {
		count += bits.OnesCount64(previous.changed[i])
	}
	if count*2 >= len(b.cells) {
		copy(b.cells, previous.cells)
		return
	}
	for i := 0; i < words; i++ {
		for changed := previous.changed[i]; changed != 0; changed &= changed - 1 {
			index := i*64 + bits.TrailingZeros64(changed)
			if index >= len(b.cells) {
				continue
			}
			b.cells[index] = previous.cells[index]
		}
	}
}

// copyPainted restores exactly the cells previous painted. Prepare clones them
// so the back buffer is complete from its first frame onward; painting overwrites
// the cells the tree draws this frame and the rest stay as they were.
func (b *Buffer) copyPainted(previous *Buffer) {
	if len(previous.painted) == 0 {
		b.copyMarks(previous)
		return
	}
	words := min((len(b.cells)+63)/64, len(previous.painted))
	for i := 0; i < words; i++ {
		for painted := previous.painted[i]; painted != 0; painted &= painted - 1 {
			index := i*64 + bits.TrailingZeros64(painted)
			if index >= len(b.cells) {
				continue
			}
			b.cells[index] = previous.cells[index]
			if previous.markCount != 0 {
				b.setMark(index, previous.markAt(index))
			}
		}
	}
}

func clearMarksOnly(b *Buffer) {
	b.marks = nil
	b.denseMarks = nil
	b.markCount = 0
}

// FinishFrame removes marks for cells that stopped carrying them and computes
// exact dirty bounds from final cell values. A cell painted with its previous
// value clears its changed bit, so an unchanged background plus child text emits
// nothing.
func (b *Buffer) FinishFrame(previous *Buffer) {
	if !b.tracked {
		return
	}
	if previous != nil && previous != b && b.preparePrevious == previous &&
		len(previous.painted) > 0 && len(b.painted) > 0 {
		words := min((len(b.cells)+63)/64, len(previous.painted), len(b.painted))
		for i := 0; i < words; i++ {
			stale := previous.painted[i] &^ b.painted[i]
			for stale != 0 {
				bit := bits.TrailingZeros64(stale)
				stale &= stale - 1
				index := i*64 + bit
				if index >= len(b.cells) {
					continue
				}
				b.cells[index] = blankRaw
				if b.markCount != 0 {
					b.clearMark(index)
				}
				b.markChanged(index)
				if y := index / b.width; y < len(b.extents) {
					b.extents[y] = -1
				}
			}
		}
	}
	b.computeDirty(previous)
	b.preparePrevious = nil
}

// DamageHint returns the rectangle the next paint has to rewrite when the tree
// is otherwise unchanged. Frame-specific changes such as animations or state
// updates are not known here, so engine callers verify the hint after painting.
func (b *Buffer) DamageHint() element.Rect {
	if !b.tracked || b.width == 0 || b.height == 0 {
		return element.Rect{}
	}
	bottom := b.height - 1
	for y := bottom; y >= 0; y-- {
		first, last := b.dirtyMin[y], b.dirtyMax[y]
		if first < 0 || last < first {
			continue
		}
		return element.Rect{X: first, Y: y, Width: b.width - first, Height: bottom - y + 1}
	}
	return element.Rect{X: b.width - 1, Y: bottom, Width: 1, Height: 1}
}

// FrameDelta reports the damaged cells and their bounds against previous.
// Untracked buffers, size changes, and large damage fall back to a full repaint.
func (b *Buffer) FrameDelta(previous *Buffer) (FrameDelta, bool) {
	if !b.tracked || previous == nil || previous == b || previous.Size() != b.Size() {
		return FrameDelta{Full: true}, true
	}
	extents := b.prevExtents
	if len(extents) != b.height {
		extents = previous.cacheExtents()
	}
	region := Region{width: b.width, height: b.height, clips: true, rects: b.deltaRects[:0]}
	for y := 0; y < b.height; y++ {
		if !b.rowDirty(y) {
			continue
		}
		first, last := b.dirtyMin[y], b.dirtyMax[y]
		if first < 0 || last < first {
			continue
		}
		if b.cells[y*b.width+first].Wide && first > 0 {
			first--
		}
		if b.cells[y*b.width+last].Wide && last < b.width-1 {
			last++
		}
		region.Add(element.Rect{X: first, Y: y, Width: last - first + 1, Height: 1})
	}
	if len(region.rects) == 0 && !region.full {
		return FrameDelta{}, true
	}
	damageCells := region.count(b.width, b.height)
	if damageCells*2 > 3*b.width*b.height {
		return FrameDelta{Full: true}, true
	}
	b.deltaRects = region.rects
	delta := FrameDelta{Region: region, PrevExtents: extents, Previous: previous}
	return delta, true
}

// FrameDelta describes the cells a writer has to repaint. Full requests a
// whole-frame repaint; Region limits the changed rectangles, and PrevExtents
// holds the extent of each row in the previous frame for erase decisions.
type FrameDelta struct {
	Region      Region
	PrevExtents []int
	Previous    *Buffer
	Full        bool
}

func (b *Buffer) computeDirty(previous *Buffer) {
	b.ensureTracking()
	clear(b.dirtyRows)
	for i := range b.dirtyMin {
		b.dirtyMin[i] = b.width
		b.dirtyMax[i] = -1
	}
	// The common frame has no marks and the same size. Rows with any changed
	// bit are compared with the vector row bounds instead of walking each bit
	// and comparing cells one at a time.
	if previous != nil && previous != b &&
		previous.width == b.width && previous.height == b.height &&
		previous.markCount == 0 && b.markCount == 0 {
		width := b.width
		for y := 0; y < b.height; y++ {
			start := y * width
			end := start + width
			if !anyBitsInRange(b.changed, start, end) {
				continue
			}
			first, last := sheep.Bounds(asTriples(previous.cells[start:end]), asTriples(b.cells[start:end]))
			if first < 0 {
				continue
			}
			b.dirtyRows[y>>6] |= 1 << uint(y&63)
			b.dirtyMin[y] = first
			b.dirtyMax[y] = last
		}
		return
	}
	words := (len(b.cells) + 63) / 64
	limit := min(words, len(b.changed))
	for i := 0; i < limit; i++ {
		for changed := b.changed[i]; changed != 0; changed &= changed - 1 {
			index := i*64 + bits.TrailingZeros64(changed)
			if index >= len(b.cells) {
				continue
			}
			y, x := index/b.width, index%b.width
			if y >= len(b.dirtyMin) {
				break
			}
			if previous != nil && previous != b &&
				y < previous.height && x < previous.width &&
				b.cells[index] == previous.cells[y*previous.width+x] &&
				b.markAt(index) == previous.markAt(y*previous.width+x) {
				continue
			}
			b.dirtyRows[y>>6] |= 1 << (y & 63)
			b.dirtyMin[y] = min(b.dirtyMin[y], x)
			b.dirtyMax[y] = max(b.dirtyMax[y], x)
		}
	}
}

// anyBitsInRange reports whether bits has a set bit in [start, end).
func anyBitsInRange(bits []uint64, start, end int) bool {
	if start >= end || len(bits) == 0 {
		return false
	}
	first := start >> 6
	last := (end - 1) >> 6
	if first >= len(bits) {
		return false
	}
	if first == last {
		return bits[first]&bitRange(start&63, start&63+(end-start)) != 0
	}
	if bits[first]&(^uint64(0)<<uint(start&63)) != 0 {
		return true
	}
	for w := first + 1; w < last && w < len(bits); w++ {
		if bits[w] != 0 {
			return true
		}
	}
	if last < len(bits) {
		if tail := end & 63; tail == 0 {
			if bits[last] != 0 {
				return true
			}
		} else if bits[last]&lowBits(tail) != 0 {
			return true
		}
	}
	return false
}

// resetTracking clears the marks Prepare and FinishFrame use. It keeps the
// allocated slices so the next frame does not allocate them again.
func (b *Buffer) resetTracking() {
	if !b.tracked {
		return
	}
	b.ensureTracking()
	clear(b.painted)
	clear(b.changed)
	clear(b.dirtyRows)
	for i := range b.dirtyMin {
		b.dirtyMin[i] = b.width
		b.dirtyMax[i] = -1
	}
}

func (b *Buffer) ensureTracking() {
	if old := b.allocTracking(); old != nil {
		old.Close()
	}
}

// allocTracking rebuilds the pointer-free tracking arrays when their shape no
// longer matches the buffer and returns the replaced slab for the caller to
// close after copying any values it still needs.
func (b *Buffer) allocTracking() *sheep.Slab {
	cellWords := (len(b.cellSlab) + 63) / 64
	rows := max(b.rowCap, b.height)
	rowWords := (rows + 63) / 64
	if len(b.painted) == cellWords && len(b.changed) == cellWords &&
		len(b.dirtyRows) == rowWords && len(b.dirtyMin) == rows &&
		len(b.dirtyMax) == rows {
		return nil
	}
	old := b.slab
	bytes := cellWords*8*2 + rowWords*8 + rows*8*2
	slab, err := sheep.NewSlab(bytes)
	if err != nil {
		b.slab = nil
		b.painted = make([]uint64, cellWords)
		b.changed = make([]uint64, cellWords)
		b.dirtyRows = make([]uint64, rowWords)
		b.dirtyMin = make([]int, rows)
		b.dirtyMax = make([]int, rows)
	} else {
		b.slab = slab
		takeU64 := func(n int) []uint64 {
			if n == 0 {
				return nil
			}
			mem, _ := slab.Alloc(n * 8)
			return unsafe.Slice((*uint64)(unsafe.Pointer(&mem[0])), n)
		}
		takeInt := func(n int) []int {
			if n == 0 {
				return nil
			}
			mem, _ := slab.Alloc(n * 8)
			return unsafe.Slice((*int)(unsafe.Pointer(&mem[0])), n)
		}
		b.painted = takeU64(cellWords)
		b.changed = takeU64(cellWords)
		b.dirtyRows = takeU64(rowWords)
		b.dirtyMin = takeInt(rows)
		b.dirtyMax = takeInt(rows)
	}
	if !b.finalized {
		b.finalized = true
		runtime.SetFinalizer(b, func(buffer *Buffer) {
			buffer.releaseTracking()
			if buffer.cellMem != nil {
				buffer.cellMem.Close()
				buffer.cellMem = nil
			}
		})
	}
	return old
}

func (b *Buffer) releaseTracking() {
	if b.slab != nil {
		b.slab.Close()
		b.slab = nil
	}
	b.painted = nil
	b.changed = nil
	b.dirtyRows = nil
	b.dirtyMin = nil
	b.dirtyMax = nil
}

// markPainted records that the cell at index was written this frame. Even a
// write of the same value counts, so the cell is kept by FinishFrame.
func (b *Buffer) markPainted(index int) {
	if !b.tracked {
		return
	}
	b.painted[index>>6] |= 1 << (index & 63)
}

// markChanged records a final cell write; the difference from previous is
// computed by FinishFrame after all intermediate writes are done.
func (b *Buffer) markChanged(index int) {
	if !b.tracked {
		return
	}
	b.changed[index>>6] |= 1 << (index & 63)
}

func (b *Buffer) rowDirty(y int) bool {
	return y >= 0 && y < b.height && b.dirtyRows[y>>6]&(1<<(y&63)) != 0
}

// RetainedCell is the pointer-free cell form a scope keeps for retention. It is
// the same 24-byte cell layout the frame buffer stores, so capturing and
// restoring a rect is a row copy instead of a per-cell style conversion.
type RetainedCell = rawCell

// RetainedCellFrom converts a public Cell into the retained form.
func RetainedCellFrom(c Cell) RetainedCell {
	return RetainedCell{
		Rune:  c.Rune,
		Fg:    c.Style.Fg,
		Bg:    c.Style.Bg,
		Attrs: c.Style.Attrs,
		Link:  internLink(c.Style.Link),
		Wide:  c.Wide,
	}
}

// HasMarks reports whether the buffer carries any zero-width marks.
func (b *Buffer) HasMarks() bool { return b.markCount != 0 }

// CaptureRaw copies the raw pointer-free cells of rect into dst and copies
// marks into marksDst when the buffer carries any. Rows are copied flat with
// copy, so capture costs one memmove per row instead of a per-cell conversion.
func (b *Buffer) CaptureRaw(rect element.Rect, dst []RetainedCell, marksDst []string) bool {
	width, height := rect.Width, rect.Height
	if width <= 0 || height <= 0 {
		return false
	}
	hasMarks := b.markCount != 0
	x0, x1 := rect.X, rect.X+width
	if x0 < 0 {
		x0 = 0
	}
	if x1 > b.width {
		x1 = b.width
	}
	if x1 > x0 {
		if x0 == 0 && x1 == b.width && rect.X == 0 && width == b.width &&
			rect.Y == 0 && height == b.height && len(dst) >= width*height {
			copy(dst[:width*height], b.cells[:width*height])
		} else {
			for y := 0; y < height; y++ {
				sy := rect.Y + y
				if sy < 0 || sy >= b.height {
					continue
				}
				src := sy*b.width + x0
				at := y*width + (x0 - rect.X)
				copy(dst[at:at+(x1-x0)], b.cells[src:src+(x1-x0)])
			}
		}
	}
	if hasMarks {
		dense := b.denseMarks
		markMap := b.marks
		for y := 0; y < height; y++ {
			sy := rect.Y + y
			if sy < 0 || sy >= b.height {
				continue
			}
			row := y * width
			for x := 0; x < width; x++ {
				sx := rect.X + x
				if sx < 0 || sx >= b.width {
					marksDst[row+x] = ""
					continue
				}
				index := sy*b.width + sx
				if dense != nil {
					if index < len(dense) {
						marksDst[row+x] = dense[index]
					} else {
						marksDst[row+x] = ""
					}
				} else {
					marksDst[row+x] = markMap[index]
				}
			}
		}
	}
	return hasMarks
}

// RestoreRaw writes retained raw cells back into the rect and marks them
// painted, so a skipped scope is not cleared by FinishFrame.
func (b *Buffer) RestoreRaw(rect element.Rect, cells []RetainedCell, marks []string) {
	width, height := rect.Width, rect.Height
	if width <= 0 || height <= 0 || len(cells) < width*height {
		return
	}
	for y := 0; y < height; y++ {
		sy := rect.Y + y
		if sy < 0 || sy >= b.height {
			continue
		}
		for x := 0; x < width; x++ {
			sx := rect.X + x
			if sx < 0 || sx >= b.width {
				continue
			}
			index := sy*b.width + sx
			b.cells[index] = cells[y*width+x]
			if b.markCount != 0 || len(marks) > 0 {
				m := ""
				if len(marks) > 0 {
					m = marks[y*width+x]
				}
				if m != "" {
					b.setMark(index, m)
				} else if b.markCount != 0 {
					b.clearMark(index)
				}
			}
			if b.tracked {
				word := index >> 6
				bit := uint64(1) << uint(index&63)
				b.painted[word] |= bit
				b.changed[word] |= bit
				if sy < len(b.extents) {
					b.extents[sy] = -1
				}
			}
		}
	}
}

// CaptureRect copies the cells of rect into dst and copies marks into marksDst
// when the buffer carries any. It returns true when the frame has marks.
// The caller sizes dst and marksDst to rect.Width*rect.Height.
func (b *Buffer) CaptureRect(rect element.Rect, dst []Cell, marksDst []string) bool {
	width, height := rect.Width, rect.Height
	if width <= 0 || height <= 0 {
		return false
	}
	hasMarks := b.markCount != 0
	dense := b.denseMarks
	markMap := b.marks
	for y := 0; y < height; y++ {
		sy := rect.Y + y
		if sy < 0 || sy >= b.height {
			continue
		}
		row := y * width
		for x := 0; x < width; x++ {
			sx := rect.X + x
			if sx < 0 || sx >= b.width {
				continue
			}
			index := sy*b.width + sx
			source := &b.cells[index]
			var cell Cell
			cell.Rune = source.Rune
			cell.Style.Fg = source.Fg
			cell.Style.Bg = source.Bg
			cell.Style.Attrs = source.Attrs
			if source.Link != 0 {
				cell.Style.Link = linkText(source.Link)
			}
			cell.Wide = source.Wide
			dst[row+x] = cell
			if hasMarks {
				switch {
				case dense != nil:
					if index < len(dense) {
						marksDst[row+x] = dense[index]
					} else {
						marksDst[row+x] = ""
					}
				default:
					marksDst[row+x] = markMap[index]
				}
			}
		}
	}
	return hasMarks
}

// Cell returns the cell at x, y, or a blank cell outside the buffer. Marks are
// not part of Cell; read them with MarksAt.
func (b *Buffer) Cell(x, y int) Cell {
	if !b.contains(x, y) {
		return blank
	}
	return b.cells[y*b.width+x].cell()
}

// MarksAt reports the marks drawn immediately after the cell at x, y, such as
// the combining diacritics a Kitty placeholder uses for its row and column or
// the rest of an emoji cluster.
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

// SetRun writes count identical cells on one row. It is the batched frame path
// painters use for text, fills, and horizontal border runs.
func (b *Buffer) SetRun(x, y int, count int, r rune, st style.Style) {
	if count <= 0 || y < 0 || y >= b.height {
		return
	}
	if x < 0 {
		count += x
		x = 0
	}
	if count <= 0 || x >= b.width {
		return
	}
	if x+count > b.width {
		count = b.width - x
	}
	width := 1
	if r < 0x20 || r >= 0x7F {
		width = element.ClusterWidth(r, "")
	}
	if width == 0 {
		return
	}
	if width != 1 {
		for i := 0; i < count; i++ {
			b.SetCluster(x+i, y, r, "", st)
		}
		return
	}
	base := y*b.width + x
	if b.markCount == 0 && r >= 0x20 && r < 0x7F && b.plainRunRange(base, count) {
		b.fillRun(y, base, count, r, st)
		return
	}
	for i := 0; i < count; i++ {
		b.writeWidth1(x+i, y, base+i, r, st)
	}
}

// SetText writes a run of printable ASCII cells on one row. The painter calls
// it for every contiguous text run so a string costs one call instead of one
// call per character.
func (b *Buffer) SetText(x, y int, s string, st style.Style) {
	if len(s) == 0 || y < 0 || y >= b.height {
		return
	}
	if x < 0 {
		s = s[min(-x, len(s)):]
		x = 0
	}
	if x >= b.width {
		return
	}
	if limit := b.width - x; limit < len(s) {
		s = s[:limit]
	}
	base := y*b.width + x
	if b.markCount == 0 && printableASCII(s) && b.plainRunRange(base, len(s)) {
		b.fillText(y, base, s, st)
		return
	}
	for i := 0; i < len(s); i++ {
		b.writeWidth1(x+i, y, base+i, rune(s[i]), st)
	}
}

// writeWidth1 writes one single-cell rune at x, y and index, keeping the
// damage bits and cached row extent accurate without redoing the width lookup.
func (b *Buffer) writeWidth1(x, y, index int, r rune, st style.Style) {
	var link uint32
	if st.Link != "" {
		link = internLink(st.Link)
	}
	b.writeWidth1Known(x, y, index, r, st, link)
}

// writeWidth1Known writes one single-width cell whose interned link the caller
// already resolved.
// cellMatches reports whether the stored cell has exactly the given single-width
// appearance. The three-word comparison includes Wide and the zero padding, so
// it is equivalent to the field comparison.
func cellMatches(cell *rawCell, r rune, fg, bg style.Color, attrs style.Attrs, link uint32) bool {
	words := (*[3]uint64)(unsafe.Pointer(cell))
	if words[0] != uint64(uint32(r))|uint64(uint32(fg))<<32 {
		return false
	}
	if words[1] != uint64(uint32(bg))|uint64(link)<<32 {
		return false
	}
	return words[2] == uint64(uint16(attrs))
}

func (b *Buffer) writeWidth1Known(x, y, index int, r rune, st style.Style, link uint32) {
	cell := &b.cells[index]
	marks := ""
	if b.markCount != 0 {
		marks = b.markAt(index)
	}
	if marks == "" && cellMatches(cell, r, st.Fg, st.Bg, st.Attrs, link) {
		if b.tracked {
			word := index >> 6
			bit := uint64(1) << uint(index&63)
			if b.painted[word]&bit == 0 {
				b.painted[word] |= bit
			}
		}
		return
	}
	b.writeWidth1Changed(x, y, index, r, st, link, marks, cell)
}

func (b *Buffer) writeWidth1Changed(x, y, index int, r rune, st style.Style, link uint32, marks string, cell *rawCell) {
	oldWide := cell.Wide
	if !oldWide && cell.Rune != 0 && (cell.Rune < 0x20 || cell.Rune >= 0x7F) {
		oldWide = b.cellWidth(index) == 2
	}
	if oldWide {
		b.resetCell(x, y)
	} else {
		if b.markCount != 0 && marks != "" {
			b.clearMark(index)
		}
		if b.tracked && y < len(b.extents) {
			b.extents[y] = -1
		}
	}
	b.cells[index] = rawCell{Rune: r, Fg: st.Fg, Bg: st.Bg, Attrs: st.Attrs, Link: link}
	if b.tracked {
		word := index >> 6
		bit := uint64(1) << uint(index&63)
		b.painted[word] |= bit
		b.changed[word] |= bit
	}
}

// cellMatchesQuick reports whether the stored cell is the given unlinked,
// single-width appearance.
func cellMatchesQuick(cell *rawCell, r rune, fg, bg uint32, attrs uint16) bool {
	words := (*[3]uint64)(unsafe.Pointer(cell))
	return words[0] == uint64(uint32(r))|uint64(fg)<<32 &&
		words[1] == uint64(bg) &&
		words[2] == uint64(attrs)
}

// SetCellQuick writes one unlinked cell whose appearance arrives as fields,
// which is the common painter path for cells without a hyperlink or overlay.
func (b *Buffer) SetCellQuick(x, y int, r rune, width int, fg, bg uint32, attrs uint16) {
	if uint(x) >= uint(b.width) || uint(y) >= uint(b.height) {
		return
	}
	if width == 1 {
		index := y*b.width + x
		cell := &b.cells[index]
		if b.markCount == 0 && r >= 0x20 && r < 0x7F {
			oldWide := cell.Wide
			if !oldWide && cell.Rune != 0 && (cell.Rune < 0x20 || cell.Rune >= 0x7F) {
				oldWide = b.cellWidth(index) == 2
			}
			if oldWide {
				b.resetCell(x, y)
			} else if b.tracked && y < len(b.extents) {
				b.extents[y] = -1
			}
			b.cells[index] = rawCell{Rune: r, Fg: style.Color(fg), Bg: style.Color(bg), Attrs: style.Attrs(attrs)}
			if b.tracked {
				word := index >> 6
				bit := uint64(1) << uint(index&63)
				b.painted[word] |= bit
				b.changed[word] |= bit
			}
			return
		}
		if b.markCount == 0 {
			if cellMatchesQuick(cell, r, fg, bg, attrs) {
				if b.tracked {
					word := index >> 6
					bit := uint64(1) << uint(index&63)
					if b.painted[word]&bit == 0 {
						b.painted[word] |= bit
					}
				}
				return
			}
			b.writeWidth1ChangedQuick(x, y, index, r, fg, bg, attrs, 0, "", cell)
			return
		}
		b.writeWidth1Known(x, y, index, r, style.Style{
			Fg: style.Color(fg), Bg: style.Color(bg), Attrs: style.Attrs(attrs),
		}, 0)
		return
	}
	b.setClusterWidth(x, y, r, width, "", style.Style{
		Fg: style.Color(fg), Bg: style.Color(bg), Attrs: style.Attrs(attrs),
	})
}

func (b *Buffer) writeWidth1ChangedQuick(x, y, index int, r rune, fg, bg uint32, attrs uint16, link uint32, marks string, cell *rawCell) {
	oldWide := cell.Wide
	if !oldWide && cell.Rune != 0 && (cell.Rune < 0x20 || cell.Rune >= 0x7F) {
		oldWide = b.cellWidth(index) == 2
	}
	if oldWide {
		b.resetCell(x, y)
	} else {
		if b.markCount != 0 && marks != "" {
			b.clearMark(index)
		}
		if b.tracked && y < len(b.extents) {
			b.extents[y] = -1
		}
	}
	b.cells[index] = rawCell{Rune: r, Fg: style.Color(fg), Bg: style.Color(bg), Attrs: style.Attrs(attrs), Link: link}
	if b.tracked {
		word := index >> 6
		bit := uint64(1) << uint(index&63)
		b.painted[word] |= bit
		b.changed[word] |= bit
	}
}

// SetCellWidth writes one cluster whose width the caller already computed.
// The painter uses it so a painted cell does not repeat the cluster width
// lookup in the buffer.
func (b *Buffer) SetCellWidth(x, y int, r rune, width int, marks string, st style.Style) {
	if uint(x) >= uint(b.width) || uint(y) >= uint(b.height) {
		return
	}
	if width == 1 && marks == "" {
		index := y*b.width + x
		var link uint32
		if st.Link != "" {
			link = internLink(st.Link)
		}
		if b.markCount == 0 {
			cell := &b.cells[index]
			if cellMatches(cell, r, st.Fg, st.Bg, st.Attrs, link) {
				if b.tracked {
					word := index >> 6
					bit := uint64(1) << uint(index&63)
					if b.painted[word]&bit == 0 {
						b.painted[word] |= bit
					}
				}
				return
			}
			b.writeWidth1Changed(x, y, index, r, st, link, "", cell)
			return
		}
		b.writeWidth1Known(x, y, index, r, st, link)
		return
	}
	b.setClusterWidth(x, y, r, width, marks, st)
}

// SetCluster writes one cell whose base rune is followed by marks, such as a
// Kitty placeholder's row and column diacritics or an emoji's variation
// selector. The cell spans the whole cluster's width.
func (b *Buffer) SetCluster(x, y int, r rune, marks string, st style.Style) {
	if uint(x) >= uint(b.width) || uint(y) >= uint(b.height) {
		return
	}
	width := 1
	if r < 0x20 || r >= 0x7F || marks != "" {
		width = element.ClusterWidth(r, marks)
	}
	b.setClusterWidth(x, y, r, width, marks, st)
}

func (b *Buffer) setClusterWidth(x, y int, r rune, width int, marks string, st style.Style) {
	if width == 0 || (width == 2 && x+1 >= b.width) {
		return
	}
	index := y*b.width + x
	if width == 1 && marks == "" {
		b.writeWidth1(x, y, index, r, st)
		return
	}
	if !b.tracked {
		if width == 1 && b.cellWidth(index) == 1 {
			b.cells[index] = rawFrom(r, st, false)
			if marks != "" || b.markCount != 0 {
				b.setMark(index, marks)
			}
			return
		}
		b.resetCell(x, y)
		if width == 2 {
			b.resetCell(x+1, y)
		}
		b.cells[index] = rawFrom(r, st, false)
		if width == 2 {
			b.cells[index+1] = rawFrom(0, st, true)
		}
		if marks != "" {
			b.setMark(index, marks)
		}
		return
	}
	b.markPainted(index)
	if width > 1 {
		b.markPainted(index + 1)
	}
	b.resetCell(x, y)
	if width == 2 {
		b.resetCell(x+1, y)
	}
	b.cells[index] = rawFrom(r, st, false)
	if width == 2 {
		b.cells[index+1] = rawFrom(0, st, true)
	}
	if marks != "" {
		b.setMark(index, marks)
	}
	for i := 0; i < width; i++ {
		b.markChanged(index + i)
	}
	if y < len(b.extents) {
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
	oldArea := b.width * oldHeight
	newArea := b.width * height
	grew := newArea > len(b.cellSlab)
	var oldPainted, oldChanged, oldDirtyRows []uint64
	var oldDirtyMin, oldDirtyMax []int
	if grew {
		oldPainted, oldChanged, oldDirtyRows = b.painted, b.changed, b.dirtyRows
		oldDirtyMin, oldDirtyMax = b.dirtyMin, b.dirtyMax
		oldCellSlab := b.cellMem
		b.rowCap = max(height, b.rowCap*2)
		b.cellSlab = b.allocCells(b.rowCap * b.width)
		copy(b.cellSlab, b.cells)
		if oldCellSlab != nil {
			oldCellSlab.Close()
		}
	}
	b.height = height
	b.cells = b.cellSlab[:newArea]
	for i := oldArea; i < newArea; i++ {
		b.cellSlab[i] = blankRaw
	}
	extents := b.extents
	if cap(extents) < height {
		extents = make([]int, height, max(height, b.rowCap))
		copy(extents, b.extents)
	}
	extents = extents[:height]
	for i := oldHeight; i < height; i++ {
		extents[i] = -1
	}
	b.extents = extents
	b.changedBase = nil
	if b.denseMarks != nil {
		dense := b.denseMarks
		if cap(dense) < newArea {
			dense = make([]string, newArea)
			copy(dense, b.denseMarks)
		} else {
			oldLen := len(dense)
			dense = dense[:newArea]
			clear(dense[oldLen:])
		}
		b.denseMarks = dense
	}
	if !b.tracked {
		return
	}
	if grew {
		oldSlab := b.allocTracking()
		copy(b.painted, oldPainted)
		copy(b.changed, oldChanged)
		copy(b.dirtyRows, oldDirtyRows)
		copy(b.dirtyMin, oldDirtyMin)
		copy(b.dirtyMax, oldDirtyMax)
		if oldSlab != nil {
			oldSlab.Close()
		}
		return
	}
	for i := oldHeight; i < height; i++ {
		b.dirtyMin[i] = 0
		b.dirtyMax[i] = 0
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
	b.changedBase = nil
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

// SetPool attaches the engine-owned worker pool to row-independent buffer
// passes. A nil pool keeps every pass serial.
func (b *Buffer) SetPool(pool *sheep.Pool) {
	b.pool = pool
}

// cacheExtents resolves every row extent once, for writers that print whole
// rows and would otherwise rescan each one.
func (b *Buffer) cacheExtents() []int {
	if cap(b.extentCache) < b.height {
		b.extentCache = make([]int, b.height)
	}
	extents := b.extentCache[:b.height]
	if b.pool != nil && b.pool.Workers() > 1 && b.height >= 64 {
		if b.extentTask == nil {
			b.extentTask = func(y int) {
				b.extentCache[y] = b.RowExtent(y)
			}
		}
		b.pool.Parallel(b.height, b.extentTask)
		return extents
	}
	for y := range extents {
		extents[y] = b.RowExtent(y)
	}
	return extents
}

// cellHasContent reports whether c differs from the blank cell. Marks live in
// the Buffer, so contentAt is the full check for a buffered cell.
func cellHasContent(c rawCell) bool {
	return c != blankRaw
}

// contentAt reports whether the cell at index carries a rune, style, or marks to paint.
func (b *Buffer) contentAt(index int) bool {
	return cellHasContent(b.cells[index]) || (b.markCount != 0 && b.markAt(index) != "")
}

// RowExtent reports how many cells of row y carry anything other than a blank.
func (b *Buffer) RowExtent(y int) int {
	if y < 0 || y >= b.height {
		return 0
	}
	if b.tracked && y < len(b.extents) && b.extents[y] >= 0 {
		return b.extents[y]
	}
	start := y * b.width
	extent := 0
	if b.markCount == 0 {
		extent = sheep.Extent(asTriples(b.cells[start:start+b.width]), blankTriple)
	} else {
		for x := 0; x < b.width; x++ {
			if b.contentAt(start + x) {
				extent = x + 1
			}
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

// cellWidth reports the cell width of the cluster starting at index, or 0 when
// the cell holds no base rune or is the continuation of a wide cluster.
func (b *Buffer) cellWidth(index int) int {
	cell := b.cells[index]
	if cell.Wide || cell.Rune == 0 {
		return 0
	}
	marks := ""
	if b.markCount != 0 {
		marks = b.markAt(index)
	}
	if marks == "" && cell.Rune >= 0x20 && cell.Rune < 0x7F {
		return 1
	}
	return element.ClusterWidth(cell.Rune, marks)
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
	if cell.Wide && b.contains(x-1, y) {
		previous := index - 1
		b.cells[previous] = blankRaw
		if b.markCount != 0 {
			b.clearMark(previous)
		}
		b.markChanged(previous)
	}
	if b.cellWidth(index) == 2 && b.contains(x+1, y) {
		next := index + 1
		b.cells[next] = blankRaw
		if b.markCount != 0 {
			b.clearMark(next)
		}
		b.markChanged(next)
	}
	b.cells[index] = blankRaw
	if b.markCount != 0 {
		b.clearMark(index)
	}
	b.markChanged(index)
}
