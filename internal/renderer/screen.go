package renderer

import (
	"io"
	"unicode/utf8"

	"github.com/bluespada/ranch/internal/sheep"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// Control sequences the writer emits.
const (
	resetStyle = "\x1b[0m"
	eraseLine  = "\x1b[K"
	eraseBelow = "\x1b[J"
)

// Writer encodes the difference between two buffers as terminal escape
// sequences.
//
// It remembers the style it last sent, so a frame carries an SGR sequence only
// where the appearance changes rather than on every cell.
type Writer struct {
	out    io.Writer
	inline bool
	style  style.Style
	link   string
	// raw* mirror the current style fields in rawCell form so a span of raw
	// cells can compare appearance without materializing a style.Style per cell.
	rawFg    style.Color
	rawBg    style.Color
	rawAttrs style.Attrs
	rawLink  uint32
	row      int
	col      int
	// wrapped reports that the last write filled the row, so the terminal holds
	// its cursor on the last column with a pending wrap.
	wrapped     bool
	persist     bool
	persistCur  bool
	frame       []byte
	sgr         map[sgrKey]string
	sgrCache    [512]sgrCacheEntry
	pool        *sheep.Pool
	rowBase     int
	rowPrev     *Buffer
	rowNext     *Buffer
	rowTask     func(int)
	boundsFirst []int
	boundsLast  []int
}

// sgrKey identifies a style transition cached by the writer.
type sgrKey struct {
	from style.Style
	to   style.Style
}

// sgrRawKey identifies a style transition by its SGR fields, which is what the
// emitted sequence depends on.
type sgrRawKey struct {
	fromFg, fromBg style.Color
	toFg, toBg     style.Color
	fromAttrs      style.Attrs
	toAttrs        style.Attrs
}

type sgrCacheEntry struct {
	key   sgrRawKey
	seq   string
	valid bool
}

// SetPersistStyle keeps the active SGR state across frames, so a frame that
// starts with the style the previous frame left does not restate it. The
// caller resets the terminal style when the run ends.
func (w *Writer) SetPersistStyle(on bool) { w.persist = on }

// SetPersistCursor keeps the writer's cursor model across frames, so a frame
// can start with a relative move from where the previous frame left the cursor.
// Only callers that own every cursor-moving write to the output may enable it.
func (w *Writer) SetPersistCursor(on bool) { w.persistCur = on }

// SetCursor records the terminal cursor after a control write outside the
// writer, so a persistent cursor model stays accurate.
func (w *Writer) SetCursor(row, col int) {
	w.row = row
	w.col = col
	w.wrapped = false
}

// InvalidateCursor drops the recorded cursor position, forcing the next write
// to address the terminal absolutely.
func (w *Writer) InvalidateCursor() {
	w.row = -1
	w.col = -1
	w.wrapped = false
}

// ShowCursorAt moves the terminal cursor to row, col and shows it. row is in
// the writer's frame coordinates: an absolute screen row in absolute mode and
// relative to the first row of the block in inline mode.
func (w *Writer) ShowCursorAt(row, col int) error {
	if err := w.move(row, col); err != nil {
		return err
	}
	w.frame = append(w.frame, showCursor...)
	return w.flush()
}

// HideCursor hides the terminal cursor without moving it.
func (w *Writer) HideCursor() error {
	w.frame = append(w.frame, hideCursor...)
	return w.flush()
}

// ParkCursor moves the cursor back to the first row of the frame and hides it,
// so the next frame's relative moves start from a known row.
func (w *Writer) ParkCursor() error {
	if err := w.move(0, 0); err != nil {
		return err
	}
	w.frame = append(w.frame, hideCursor...)
	return w.flush()
}

// ResetStyle closes any active link and resets the terminal style when a
// persistent writer leaves one set.
func (w *Writer) ResetStyle() {
	if w.style.IsDefault() && w.link == "" && w.rawLink == 0 {
		return
	}
	w.frame = w.closeLink(w.frame)
	if !w.style.IsDefault() {
		w.frame = append(w.frame, resetStyle...)
		w.style = style.Style{}
		w.rawFg, w.rawBg, w.rawAttrs = 0, 0, 0
	}
	_ = w.flush()
}

// IsInline reports whether the writer addresses rows relative to the first row
// of an inline frame.
func (w *Writer) IsInline() bool {
	return w.inline
}

// SetInline switches the writer between inline and absolute addressing. It
// clears the tracked cursor, style, and link, so the next frame starts from an
// unknown terminal state.
func (w *Writer) SetInline(on bool) {
	w.inline = on
	w.style = style.Style{}
	w.link = ""
	w.rawFg, w.rawBg, w.rawAttrs, w.rawLink = 0, 0, 0, 0
	w.row, w.col = -1, -1
	w.wrapped = false
}

// NewWriter returns a writer that draws into out.
//
// In inline mode it assumes the cursor starts on the first row of the frame and
// leaves it there, because those rows are lines of the normal screen buffer. In
// absolute mode it moves the cursor to every run it writes.
func NewWriter(out io.Writer, inline bool) *Writer {
	return &Writer{out: out, inline: inline, row: -1, col: -1, frame: make([]byte, 0, 4096)}
}

// Write paints the cells that differ between previous and next.
func (w *Writer) Write(previous, next *Buffer) error {
	return w.WriteWindow(previous, next, 0)
}

// WriteDelta paints only the damaged cells described by delta. A full delta
// repaints next the way a size change does, using cached row extents.
func (w *Writer) WriteDelta(previous, next *Buffer, delta FrameDelta) error {
	next.flushPending()
	if delta.Previous != nil {
		previous = delta.Previous
	}
	if previous != nil {
		previous.flushPending()
	}
	w.startFrame()
	if previous == nil || delta.Full || previous.Size() != next.Size() {
		written := 0
		for y := 0; y < next.height; y++ {
			extent := next.RowExtent(y)
			start := y * next.width
			span := Span{Y: y, Cells: next.cells[start : start+extent]}
			if err := w.writeDeltaSpan(previous, next, span, delta.PrevExtents); err != nil {
				return err
			}
			if extent > 0 {
				written++
			}
		}
		if written > 0 && w.inline {
			if err := w.returnToFirstRow(); err != nil {
				return err
			}
		}
		return w.endFrame()
	}
	if delta.Region.full {
		delta.Region = FullRegion(next.width, next.height)
	}
	if delta.Region.Empty() {
		return w.endFrame()
	}
	written := 0
	if delta.Region.rowsSorted {
		rects := delta.Region.rects
		cursor := 0
		for y := 0; y < next.height; y++ {
			for cursor < len(rects) && rects[cursor].Y+rects[cursor].Height <= y {
				cursor++
			}
			if cursor >= len(rects) || y < rects[cursor].Y {
				continue
			}
			first := rects[cursor].X
			last := first + rects[cursor].Width - 1
			if last >= next.width {
				last = next.width - 1
			}
			start := y * next.width
			nextRow := next.cells[start : start+next.width]
			if first < next.width && nextRow[first].Wide && first > 0 {
				first--
			}
			if last < next.width && nextRow[last].Wide && last < next.width-1 {
				last++
			}
			span := Span{Y: y, X: first, Cells: nextRow[first : last+1]}
			if err := w.writeDeltaSpan(previous, next, span, delta.PrevExtents); err != nil {
				return err
			}
			written++
		}
	} else {
		for y := 0; y < next.height; y++ {
			if !rowInRegion(delta.Region, y) {
				continue
			}
			first, last := rowBoundsInRegion(delta.Region, y)
			if first < 0 {
				continue
			}
			start := y * next.width
			nextRow := next.cells[start : start+next.width]
			if first < next.width && nextRow[first].Wide && first > 0 {
				first--
			}
			if last < next.width && nextRow[last].Wide && last < next.width-1 {
				last++
			}
			span := Span{Y: y, X: first, Cells: nextRow[first : last+1]}
			if err := w.writeDeltaSpan(previous, next, span, delta.PrevExtents); err != nil {
				return err
			}
			written++
		}
	}
	if written > 0 && w.inline {
		if err := w.returnToFirstRow(); err != nil {
			return err
		}
	}
	return w.endFrame()
}

func rowInRegion(region Region, y int) bool {
	if region.full || region.width == 0 {
		return true
	}
	for _, rect := range region.rects {
		if y >= rect.Y && y < rect.Y+rect.Height {
			return true
		}
	}
	return false
}

func rowBoundsInRegion(region Region, y int) (int, int) {
	first, last := -1, -1
	if region.full || region.width == 0 {
		return 0, region.width - 1
	}
	for _, rect := range region.rects {
		if y < rect.Y || y >= rect.Y+rect.Height {
			continue
		}
		from, to := rect.X, rect.X+rect.Width-1
		if first < 0 || from < first {
			first = from
		}
		if to > last {
			last = to
		}
	}
	return first, last
}

func previousExtentOf(previous *Buffer, y int) int {
	if previous == nil || y >= previous.height {
		return 0
	}
	if previous.markCount == 0 {
		start := y * previous.width
		return sheep.Extent(asTriples(previous.cells[start:start+previous.width]), blankTriple)
	}
	extent := 0
	for x := previous.width - 1; x >= 0; x-- {
		index := y*previous.width + x
		if previous.contentAt(index) {
			extent = x + 1
			break
		}
	}
	return extent
}

func (w *Writer) writeDeltaSpan(previous, next *Buffer, span Span, prevExtents []int) error {
	cells, erase := trimDeltaSpan(previous, next, span, prevExtents)
	if len(cells) == 0 && !erase {
		return nil
	}
	if err := w.move(span.Y, span.X); err != nil {
		return err
	}
	frame := w.frame
	frame, col := w.encodeCells(frame, cells, next, span)
	w.finishSpan(col, next.width)
	if erase {
		frame = w.closeLink(frame)
		frame = w.closeStyle(frame)
		frame = append(frame, eraseLine...)
	}
	w.frame = frame
	return nil
}

// appendByteRun appends count copies of b to frame.
func appendByteRun(frame []byte, b byte, count int) []byte {
	if count <= 0 {
		return frame
	}
	start := len(frame)
	if cap(frame)-start < count {
		frame = append(frame, make([]byte, count)...)
	} else {
		frame = frame[:start+count]
	}
	for i := start; i < start+count; i++ {
		frame[i] = b
	}
	return frame
}

// encodeCells appends the cells of one span to frame and returns the column
// after the last cell. Runs of identical single-width ASCII cells are emitted
// with REP so a uniform row costs one character and one repeat sequence.
func (w *Writer) encodeCells(frame []byte, cells []rawCell, next *Buffer, span Span) ([]byte, int) {
	col := span.X
	hasMarks := next.markCount != 0
	if hasMarks {
		for i, cell := range cells {
			if cell.Wide {
				continue
			}
			marks := next.MarksAt(span.X+i, span.Y)
			if marks == "" && cell.Rune >= 0x20 && cell.Rune < 0x7F &&
				cell.Fg == w.rawFg && cell.Bg == w.rawBg && cell.Attrs == w.rawAttrs && cell.Link == w.rawLink {
				frame = append(frame, byte(cell.Rune))
				col++
				continue
			}
			frame = w.appendRawCell(frame, cell, marks)
			if marks == "" && cell.Rune >= 0x20 && cell.Rune < 0x7F {
				col++
			} else {
				col += element.ClusterWidth(cell.Rune, marks)
			}
		}
		return frame, col
	}
	for i := 0; i < len(cells); {
		cell := cells[i]
		if cell.Wide {
			i++
			continue
		}
		if cell.Rune >= 0x20 && cell.Rune < 0x7F {
			j := i + 1
			for j < len(cells) && cells[j] == cell {
				j++
			}
			count := j - i
			if cell.Fg == w.rawFg && cell.Bg == w.rawBg && cell.Attrs == w.rawAttrs && cell.Link == w.rawLink {
				frame = appendASCIIRun(frame, byte(cell.Rune), count)
			} else {
				frame = w.appendRawCell(frame, cell, "")
				if count > 1 {
					if repSaves(count - 1) {
						frame = appendREP(frame, count-1)
					} else {
						frame = appendByteRun(frame, byte(cell.Rune), count-1)
					}
				}
			}
			col += count
			i = j
			continue
		}
		frame = w.appendRawCell(frame, cell, "")
		if cell.Rune >= 0x20 && cell.Rune < 0x7F {
			col++
		} else {
			col += element.ClusterWidth(cell.Rune, "")
		}
		i++
	}
	return frame, col
}

// appendASCIIRun appends count copies of b, using REP when it is shorter.
func appendASCIIRun(frame []byte, b byte, count int) []byte {
	if count <= 0 {
		return frame
	}
	frame = append(frame, b)
	if count > 1 {
		if repSaves(count - 1) {
			frame = appendREP(frame, count-1)
		} else {
			frame = appendByteRun(frame, b, count-1)
		}
	}
	return frame
}

// repSaves reports whether a REP sequence is shorter than n literal bytes.
func repSaves(n int) bool {
	if n <= 0 {
		return false
	}
	digits := 1
	for v := n; v >= 10; v /= 10 {
		digits++
	}
	return n > 4+digits
}

// appendREP appends a repeat-character sequence for n copies of the preceding
// graphic character.
func appendREP(frame []byte, n int) []byte {
	frame = append(frame, 0x1b, '[')
	frame = appendSmallInt(frame, n)
	return append(frame, 'b')
}

// finishSpan records the cursor column after a span wrote col cells into a row
// width wide. A terminal keeps a full row's cursor on the last column with a
// pending wrap instead of moving past the edge, so relative moves start there.
func (w *Writer) finishSpan(col, width int) {
	if width <= 0 {
		w.col, w.wrapped = 0, false
		return
	}
	w.col = min(col, width-1)
	w.wrapped = col >= width
}

// trimDeltaSpan drops the blank tail of a damaged span. The previous extent comes
// from the frame that was written to the terminal, not from the buffer being
// painted, so a shrink still erases the cells left on screen.
func trimDeltaSpan(previous, next *Buffer, span Span, prevExtents []int) ([]rawCell, bool) {
	previousExtent := 0
	if prevExtents != nil && span.Y < len(prevExtents) {
		previousExtent = prevExtents[span.Y]
	} else if previous != nil {
		previousExtent = previousExtentOf(previous, span.Y)
	}
	kept := len(span.Cells)
	if next.markCount == 0 {
		kept = sheep.Extent(asTriples(span.Cells), blankTriple)
	} else {
		for kept > 0 {
			if cellHasContent(span.Cells[kept-1]) {
				break
			}
			if next.MarksAt(span.X+kept-1, span.Y) != "" {
				break
			}
			kept--
		}
	}
	extent := 0
	if next.markCount == 0 && len(span.Cells) > 0 && span.X+len(span.Cells) >= next.width && cellHasContent(span.Cells[len(span.Cells)-1]) {
		extent = next.width
	} else {
		extent = next.RowExtent(span.Y)
	}
	if span.X >= extent {
		return span.Cells[:0], previousExtent > span.X
	}
	for span.X+kept < extent && kept < len(span.Cells) {
		kept++
	}
	erase := span.X+kept >= extent && previousExtent > span.X+kept
	return span.Cells[:kept], erase
}

// SetPool attaches the engine-owned worker pool to row-independent scans. A
// nil pool keeps every writer pass serial.
func (w *Writer) SetPool(pool *sheep.Pool) {
	w.pool = pool
}

// scanRowBounds fills the changed bounds for rows [base, next.height). A large
// serial-only scan runs on the worker pool when one is attached.
func (w *Writer) scanRowBounds(previous, next *Buffer, base int) {
	count := max(next.height-base, 0)
	if cap(w.boundsFirst) < count {
		w.boundsFirst = make([]int, count)
		w.boundsLast = make([]int, count)
	}
	w.boundsFirst = w.boundsFirst[:count]
	w.boundsLast = w.boundsLast[:count]
	if w.pool == nil || w.pool.Workers() <= 1 || count < 64 {
		for i := 0; i < count; i++ {
			w.boundsFirst[i], w.boundsLast[i] = rowDiffBounds(previous, next, base+i)
		}
		return
	}
	if w.rowTask == nil {
		w.rowTask = func(i int) {
			w.boundsFirst[i], w.boundsLast[i] = rowDiffBounds(w.rowPrev, w.rowNext, w.rowBase+i)
		}
	}
	w.rowBase = base
	w.rowPrev = previous
	w.rowNext = next
	w.pool.Parallel(count, w.rowTask)
}

// WriteWindow paints the cells that differ between previous and next, skipping the rows
// above offset and addressing the rest as if offset were the first row of the screen.
// offset is how many rows of the buffer the terminal has already scrolled away, so a
// frame that holds the whole content writes only the part that is on screen.
func (w *Writer) WriteWindow(previous, next *Buffer, offset int) error {
	next.flushPending()
	if previous != nil {
		previous.flushPending()
	}
	w.startFrame()
	written := 0
	if previous.Size() != next.Size() {
		extents := next.cacheExtents()
		for y := max(offset, 0); y < next.height; y++ {
			start := y * next.width
			end := start + extents[y]
			span := Span{Y: y, Cells: next.cells[start:end]}
			if err := w.writeSpan(previous, next, span, offset); err != nil {
				return err
			}
			written++
		}
	} else if next.tracked {
		for y := max(offset, 0); y < next.height; y++ {
			if !next.rowDirty(y) {
				continue
			}
			first, last := next.dirtyMin[y], next.dirtyMax[y]
			if first < 0 || last < first {
				continue
			}
			start := y * next.width
			nextRow := next.cells[start : start+next.width]
			if nextRow[first].Wide && first > 0 {
				first--
			}
			if nextRow[last].Wide && last < next.width-1 {
				last++
			}
			span := Span{Y: y, X: first, Cells: nextRow[first : last+1]}
			if err := w.writeSpan(previous, next, span, offset); err != nil {
				return err
			}
			written++
		}
	} else {
		base := max(offset, 0)
		w.scanRowBounds(previous, next, base)
		for i := 0; i < len(w.boundsFirst); i++ {
			y := base + i
			first, last := w.boundsFirst[i], w.boundsLast[i]
			if first < 0 {
				continue
			}
			nextRow := next.cells[y*next.width : (y+1)*next.width]
			if nextRow[first].Wide && first > 0 {
				first--
			}
			if nextRow[last].Wide && last < next.width-1 {
				last++
			}
			span := Span{Y: y, X: first, Cells: nextRow[first : last+1]}
			if err := w.writeSpan(previous, next, span, offset); err != nil {
				return err
			}
			written++
		}
	}
	if written == 0 {
		return w.endFrame()
	}
	if w.inline {
		if err := w.returnToFirstRow(); err != nil {
			return err
		}
	}
	return w.endFrame()
}

// rowDiffBounds reports the first and last cells of row y that differ in content
// or marks, or -1, -1 when the row is unchanged.
func rowDiffBounds(previous, next *Buffer, y int) (int, int) {
	start := y * next.width
	end := start + next.width
	previousRow := previous.cells[start:end]
	nextRow := next.cells[start:end]
	if previous.markCount == 0 && next.markCount == 0 {
		return sheep.Bounds(asTriples(previousRow), asTriples(nextRow))
	}
	first, last := -1, -1
	for x := range nextRow {
		index := start + x
		if previousRow[x] == nextRow[x] && previous.markAt(index) == next.markAt(index) {
			continue
		}
		if first < 0 {
			first = x
		}
		last = x
	}
	return first, last
}

// WriteAll prints every row of next from the first, the way a terminal prints a fresh
// screen: rows are separated by newlines, so a frame taller than the screen scrolls and
// leaves the rows above it in the terminal's scrollback. The caller clears the screen
// first. park is the screen row the cursor is left on, the first row of the block.
func (w *Writer) WriteAll(next *Buffer, park int) error {
	next.flushPending()
	w.startFrame()
	w.row = 0
	w.col = 0
	size := next.Size()
	frame := w.frame
	hasMarks := next.markCount != 0
	width := next.width
	for y := 0; y < size.Height; y++ {
		if y > 0 {
			frame = append(frame, '\r', '\n')
			w.row = y
			w.col = 0
		}
		start := y * width
		extent := next.RowExtent(y)
		row := next.cells[start : start+width]
		for x := 0; x < extent; x++ {
			cell := row[x]
			if cell.Wide {
				continue
			}
			marks := ""
			if hasMarks {
				marks = next.MarksAt(x, y)
			}
			if marks == "" && cell.Rune >= 0x20 && cell.Rune < 0x7F &&
				cell.Fg == w.rawFg && cell.Bg == w.rawBg && cell.Attrs == w.rawAttrs && cell.Link == w.rawLink {
				frame = append(frame, byte(cell.Rune))
				continue
			}
			frame = w.appendRawCell(frame, cell, marks)
		}
	}
	frame = w.closeLink(frame)
	frame = w.closeStyle(frame)
	parked := max(park, 0)
	frame = appendPosition(frame, parked)
	w.frame = frame
	// Inline moves address rows relative to the first row of the block, and the
	// parked row is that first row. Only the absolute sequence needs the screen row.
	w.row = parked
	if w.inline {
		w.row = 0
	}
	w.col = 0
	w.wrapped = false
	return w.flush()
}

// WriteRows paints rows of next as full screen rows, from buffer row from for rows rows,
// addressing each row absolutely and erasing whatever the terminal still holds to the right
// of it. It repaints a window that moved inside the frame, where the cells of the screen
// change although the buffer did not.
func (w *Writer) WriteRows(next *Buffer, from, rows int) error {
	next.flushPending()
	return w.WriteRowsAt(next, from, rows, 0)
}

// WriteRowsAt writes rows rows of next starting at buffer row from onto screen
// rows starting at top. Inline blocks use top to keep their first row where the
// terminal placed them instead of overwriting the rows above the block.
func (w *Writer) WriteRowsAt(next *Buffer, from, rows, top int) error {
	next.flushPending()
	w.startFrame()
	hasMarks := next.markCount != 0
	frame := w.frame
	width := next.width
	for i := 0; i < rows; i++ {
		row := top + i
		frame = appendPosition(frame, row)
		w.row = row
		w.col = 0
		bufferRow := from + i
		start := bufferRow * width
		extent := next.RowExtent(bufferRow)
		cells := next.cells[start : start+width]
		for x := 0; x < extent; x++ {
			cell := cells[x]
			if cell.Wide {
				continue
			}
			marks := ""
			if hasMarks {
				marks = next.MarksAt(x, bufferRow)
			}
			if marks == "" && cell.Rune >= 0x20 && cell.Rune < 0x7F &&
				cell.Fg == w.rawFg && cell.Bg == w.rawBg && cell.Attrs == w.rawAttrs && cell.Link == w.rawLink {
				frame = append(frame, byte(cell.Rune))
				continue
			}
			frame = w.appendRawCell(frame, cell, marks)
		}
		frame = w.closeLink(frame)
		frame = w.closeStyle(frame)
		frame = append(frame, eraseLine...)
	}
	if w.inline {
		if rows > 1 {
			frame = appendCSI(frame, rows-1, 'A')
		}
		frame = append(frame, '\r')
		// The terminal is parked on the block's first row, which inline moves
		// count as row zero.
		w.row = 0
		w.col = 0
	}
	w.frame = frame
	w.wrapped = false
	return w.endFrame()
}

// WriteScrolling prints rows of next from buffer row from through the end of
// the buffer as consecutive screen lines starting at screen row top. It erases
// from top down first, so rows the previous frame drew there are not scrolled
// into the scrollback, and rows past the screen bottom scroll into it in order.
// The cursor is left on the last printed line; the caller returns it to the
// block top.
func (w *Writer) WriteScrolling(next *Buffer, from, top int) error {
	next.flushPending()
	w.startFrame()
	hasMarks := next.markCount != 0
	frame := w.frame
	width := next.width
	frame = appendPosition(frame, top)
	frame = append(frame, eraseBelow...)
	height := next.Size().Height
	from = max(from, 0)
	for y := from; y < height; y++ {
		if y > from {
			frame = append(frame, '\r', '\n')
		}
		start := y * width
		extent := next.RowExtent(y)
		row := next.cells[start : start+width]
		for x := 0; x < extent; x++ {
			cell := row[x]
			if cell.Wide {
				continue
			}
			marks := ""
			if hasMarks {
				marks = next.MarksAt(x, y)
			}
			if marks == "" && cell.Rune >= 0x20 && cell.Rune < 0x7F &&
				cell.Fg == w.rawFg && cell.Bg == w.rawBg && cell.Attrs == w.rawAttrs && cell.Link == w.rawLink {
				frame = append(frame, byte(cell.Rune))
				continue
			}
			frame = w.appendRawCell(frame, cell, marks)
		}
		frame = w.closeLink(frame)
		frame = w.closeStyle(frame)
		frame = append(frame, eraseLine...)
	}
	w.frame = frame
	w.row = -1
	w.col = -1
	w.wrapped = false
	return w.endFrame()
}

// writeSpan encodes one run of changed cells. span.Y is a buffer row, and offset is the
// buffer row the screen starts at.
func (w *Writer) writeSpan(previous, next *Buffer, span Span, offset int) error {
	cells, erase := trimSpan(previous, next, span)
	if err := w.move(span.Y-offset, span.X); err != nil {
		return err
	}
	frame := w.frame
	frame, col := w.encodeCells(frame, cells, next, span)
	w.finishSpan(col, next.width)
	if erase {
		frame = w.closeLink(frame)
		frame = w.closeStyle(frame)
		frame = append(frame, eraseLine...)
	}
	w.frame = frame
	return nil
}

// move puts the cursor on the first cell of a span, at screen row and column.
//
// The writer tracks where its last byte left the cursor and emits the shorter
// of a relative move and a cursor-position sequence. Inline writes keep the row
// relative to the first row of the frame, so they never use an absolute row
// address.
//
// The encoding stays inside the cursor controls every ANSI terminal implements:
// CUP (H), CUU/CUD/CUF/CUB (A/B/C/D), carriage return, EL (K), and SGR. It does
// not use VPA, CNL, CPL, CHA, or omitted default parameters.
func (w *Writer) move(row, x int) error {
	if !w.inline && w.row >= 0 && row == w.row+1 {
		frame := w.frame
		if x == 0 {
			frame = append(frame, '\r', '\n')
			w.col = 0
		} else if w.wrapped {
			frame = append(frame, '\r', '\n')
			w.col = 0
			frame = w.appendHorizontal(frame, x)
		} else {
			frame = append(frame, '\n')
			frame = w.appendHorizontal(frame, x)
		}
		w.frame = frame
		w.row = row
		w.col = x
		w.wrapped = false
		return nil
	}
	var bestBuf [48]byte
	best := bestBuf[:0]
	if w.wrapped {
		best = append(best, '\r')
		w.col = 0
	}
	if !w.inline {
		var cup [32]byte
		cupSequence := appendPositionColumn(cup[:0], row, x)
		if w.row >= 0 && w.col >= 0 {
			var candidate [48]byte
			relative := w.appendRelativeMove(candidate[:0], row, x)
			if len(relative) < len(cupSequence) {
				best = append(best, relative...)
			} else {
				best = append(best, cupSequence...)
			}
		} else {
			best = append(best, cupSequence...)
		}
	} else {
		best = w.appendRelativeMove(best, row, x)
	}
	w.frame = append(w.frame, best...)
	w.row = row
	w.col = x
	w.wrapped = false
	return nil
}

// appendRelativeMove writes a vertical or horizontal relative movement to the
// target cell.
func (w *Writer) appendRelativeMove(dst []byte, row, x int) []byte {
	fromRow := w.row
	if fromRow < 0 {
		fromRow = 0
	}
	if delta := row - fromRow; delta != 0 {
		dst = appendVertical(dst, delta)
	}
	return w.appendHorizontal(dst, x)
}

// appendHorizontal writes the shortest move from the tracked column to x.
func (w *Writer) appendHorizontal(dst []byte, x int) []byte {
	if w.col < 0 {
		if x == 0 {
			return append(dst, '\r')
		}
		dst = append(dst, '\r')
		return appendHorizontalRelative(dst, x)
	}
	if w.col == x {
		return dst
	}
	if x == 0 {
		return append(dst, '\r')
	}
	var relative [16]byte
	bestSequence := appendHorizontalRelative(relative[:0], x-w.col)
	var viaHome [24]byte
	homeSequence := append(viaHome[:0], '\r')
	homeSequence = appendHorizontalRelative(homeSequence, x)
	if len(homeSequence) < len(bestSequence) {
		bestSequence = homeSequence
	}
	return append(dst, bestSequence...)
}

func appendVertical(dst []byte, delta int) []byte {
	if delta > 0 {
		return appendCSI(dst, delta, 'B')
	}
	return appendCSI(dst, -delta, 'A')
}

func appendHorizontalRelative(dst []byte, delta int) []byte {
	if delta > 0 {
		return appendCSI(dst, delta, 'C')
	}
	if delta < 0 {
		n := -delta
		if n <= 3 {
			for i := 0; i < n; i++ {
				dst = append(dst, '\b')
			}
			return dst
		}
		return appendCSI(dst, n, 'D')
	}
	return dst
}

func appendCSI(dst []byte, n int, code byte) []byte {
	dst = append(dst, 0x1b, '[')
	dst = appendSmallInt(dst, n)
	return append(dst, code)
}

// appendSmallInt appends a non-negative integer without the strconv buffer.
func appendSmallInt(dst []byte, n int) []byte {
	if n < 10 {
		if n < 0 {
			n = 0
		}
		return append(dst, byte('0'+n))
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return append(dst, buf[i:]...)
}

func appendPosition(dst []byte, row int) []byte {
	return appendPositionColumn(dst, row, 0)
}

func appendPositionColumn(dst []byte, row, x int) []byte {
	dst = append(dst, 0x1b, '[')
	dst = appendSmallInt(dst, row+1)
	dst = append(dst, ';')
	dst = appendSmallInt(dst, x+1)
	return append(dst, 'H')
}

// appendCell appends one cell, emitting the style and hyperlink sequences it
// needs first and any zero-width marks stored for the cell after its rune.
func (w *Writer) appendCell(frame []byte, cell Cell, marks string) []byte {
	if cell.Style.Link != w.link {
		frame = w.appendLink(frame, cell.Style.Link)
	}
	st := cell.Style
	st.Link = ""
	if st.Fg != w.style.Fg || st.Bg != w.style.Bg || st.Attrs != w.style.Attrs {
		frame = append(frame, w.sgrSequence(w.style, st)...)
		w.style = st
	}
	if uint32(cell.Rune) < utf8.RuneSelf {
		frame = append(frame, byte(cell.Rune))
	} else {
		frame = utf8.AppendRune(frame, cell.Rune)
	}
	if marks != "" {
		frame = append(frame, marks...)
	}
	return frame
}

// appendRawCell appends one raw grid cell, updating the writer's raw style
// fields so the next raw cell can compare without a style.Style conversion.
func (w *Writer) appendRawCell(frame []byte, cell rawCell, marks string) []byte {
	if cell.Link != w.rawLink {
		link := ""
		if cell.Link != 0 {
			link = linkText(cell.Link)
		}
		w.rawLink = cell.Link
		frame = w.appendLink(frame, link)
	}
	if cell.Fg != w.rawFg || cell.Bg != w.rawBg || cell.Attrs != w.rawAttrs {
		st := style.Style{Fg: cell.Fg, Bg: cell.Bg, Attrs: cell.Attrs}
		frame = append(frame, w.sgrSequence(w.style, st)...)
		w.style = st
		w.rawFg, w.rawBg, w.rawAttrs = cell.Fg, cell.Bg, cell.Attrs
	}
	if uint32(cell.Rune) < utf8.RuneSelf {
		frame = append(frame, byte(cell.Rune))
	} else {
		frame = utf8.AppendRune(frame, cell.Rune)
	}
	if marks != "" {
		frame = append(frame, marks...)
	}
	return frame
}

// appendLink emits an OSC 8 hyperlink sequence opening link, or closing the active
// link when link is empty. Control characters are dropped from the target so a
// URL cannot inject terminal sequences.
func (w *Writer) appendLink(frame []byte, link string) []byte {
	w.link = link
	frame = append(frame, "\x1b]8;;"...)
	for _, r := range link {
		if r < 0x20 || r == 0x7f {
			continue
		}
		frame = utf8.AppendRune(frame, r)
	}
	return append(frame, "\x1b\\"...)
}

// closeLink closes the active hyperlink sequence.
func (w *Writer) closeLink(frame []byte) []byte {
	if w.link == "" && w.rawLink == 0 {
		return frame
	}
	w.rawLink = 0
	if w.link == "" {
		return frame
	}
	return w.appendLink(frame, "")
}

// sgrSequence returns the escape sequence for the transition from previous to
// st, reusing earlier sequences for the same pair. A default target resets the
// terminal, which is shorter than turning off each attribute in turn.
func (w *Writer) sgrSequence(previous, st style.Style) string {
	if st.IsDefault() {
		return resetStyle
	}
	key := sgrRawKey{
		fromFg: previous.Fg, fromBg: previous.Bg, toFg: st.Fg, toBg: st.Bg,
		fromAttrs: previous.Attrs, toAttrs: st.Attrs,
	}
	h := uint64(key.fromFg)<<32 | uint64(key.fromBg)
	h ^= (uint64(key.toFg)<<32 | uint64(key.toBg)) * 0x9e3779b97f4a7c15
	h ^= uint64(key.fromAttrs)<<16 | uint64(key.toAttrs)
	h ^= h >> 29
	slot := uint32(h) & (uint32(len(w.sgrCache)) - 1)
	if entry := &w.sgrCache[slot]; entry.valid && entry.key == key {
		return entry.seq
	}
	if w.sgr == nil {
		w.sgr = make(map[sgrKey]string)
	}
	mapKey := sgrKey{from: previous, to: st}
	if sequence, ok := w.sgr[mapKey]; ok {
		w.sgrCache[slot] = sgrCacheEntry{key: key, seq: sequence, valid: true}
		return sequence
	}
	sequence := st.SGRFrom(previous)
	if sequence == "" {
		sequence = resetStyle
	}
	w.sgr[mapKey] = sequence
	w.sgrCache[slot] = sgrCacheEntry{key: key, seq: sequence, valid: true}
	return sequence
}

// returnToFirstRow places the cursor on the first row of an inline frame so the
// next frame starts from the same place.
func (w *Writer) returnToFirstRow() error {
	var buf [20]byte
	sequence := buf[:0]
	if w.row > 0 {
		sequence = appendCSI(sequence, w.row, 'A')
	}
	sequence = append(sequence, '\r')
	w.frame = append(w.frame, sequence...)
	w.row = 0
	w.col = 0
	w.wrapped = false
	return nil
}

// startFrame resets the bytes and the terminal-state model of the frame that is
// about to be encoded. The frame encoder is a function of its two buffers and
// its mode: nothing the writer sent earlier can change the bytes of this frame.
func (w *Writer) startFrame() {
	if !w.persistCur {
		w.row = -1
		w.col = -1
		w.wrapped = false
	}
	if !w.persist {
		w.style = style.Style{}
		w.rawFg, w.rawBg, w.rawAttrs = 0, 0, 0
	}
	w.link = ""
	w.rawLink = 0
	w.frame = w.frame[:0]
}

// endFrame leaves the terminal with no active hyperlink or style and writes the
// encoded frame.
func (w *Writer) endFrame() error {
	w.frame = w.closeLink(w.frame)
	if !w.persist {
		w.frame = w.closeStyle(w.frame)
	}
	return w.flush()
}

// closeStyle appends the reset sequence when the frame left a style on.
func (w *Writer) closeStyle(frame []byte) []byte {
	if w.style.IsDefault() {
		return frame
	}
	w.style = style.Style{}
	w.rawFg, w.rawBg, w.rawAttrs = 0, 0, 0
	return append(frame, resetStyle...)
}

func (w *Writer) flush() error {
	if len(w.frame) == 0 {
		return nil
	}
	if _, err := w.out.Write(w.frame); err != nil {
		return err
	}
	w.frame = w.frame[:0]
	return nil
}

// trimSpan drops the blank tail of a span and reports whether the terminal must
// erase the rest of the row instead.
//
// The run may only be shortened past the last cell the new frame fills, and only
// when nothing to its right has to stay: an erase clears everything after the
// cursor, including cells this frame means to keep.
func trimSpan(previous, next *Buffer, span Span) ([]rawCell, bool) {
	kept := len(span.Cells)
	if next.markCount == 0 {
		kept = sheep.Extent(asTriples(span.Cells), blankTriple)
	} else {
		for kept > 0 {
			if cellHasContent(span.Cells[kept-1]) {
				break
			}
			if next.MarksAt(span.X+kept-1, span.Y) != "" {
				break
			}
			kept--
		}
	}
	extent := next.RowExtent(span.Y)
	if filled := extent - span.X; filled > kept {
		kept = min(filled, len(span.Cells))
	}
	erase := span.X+kept >= extent && previous.RowExtent(span.Y) > span.X+kept
	return span.Cells[:kept], erase
}
