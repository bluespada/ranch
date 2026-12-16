package renderer

import (
	"io"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/bluespada/ranch/pkg/style"
)

// Control sequences the writer emits.
const (
	resetStyle = "\x1b[0m"
	eraseLine  = "\x1b[K"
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
	row    int
	frame  []byte
	sgr    map[style.Style]string
}

// NewWriter returns a writer that draws into out.
//
// In inline mode it assumes the cursor starts on the first row of the frame and
// leaves it there, because those rows are lines of the normal screen buffer. In
// absolute mode it moves the cursor to every run it writes.
func NewWriter(out io.Writer, inline bool) *Writer {
	return &Writer{out: out, inline: inline, row: -1, frame: make([]byte, 0, 4096)}
}

// Write paints the cells that differ between previous and next.
func (w *Writer) Write(previous, next *Buffer) error {
	return w.WriteWindow(previous, next, 0)
}

// WriteWindow paints the cells that differ between previous and next, skipping the rows
// above offset and addressing the rest as if offset were the first row of the screen.
// offset is how many rows of the buffer the terminal has already scrolled away, so a
// frame that holds the whole content writes only the part that is on screen.
func (w *Writer) WriteWindow(previous, next *Buffer, offset int) error {
	w.startFrame()
	written := 0
	if previous.Size() != next.Size() {
		for y := max(offset, 0); y < next.height; y++ {
			start := y * next.width
			span := Span{Y: y, Cells: next.cells[start : start+next.width]}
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
		for y := max(offset, 0); y < next.height; y++ {
			first, last := rowDiffBounds(previous, next, y)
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
	first, last := -1, -1
	if previous.markCount == 0 && next.markCount == 0 {
		if slices.Equal(previousRow, nextRow) {
			return -1, -1
		}
		for x := range nextRow {
			if previousRow[x] == nextRow[x] {
				continue
			}
			if first < 0 {
				first = x
			}
			last = x
		}
		return first, last
	}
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
	w.startFrame()
	size := next.Size()
	for y := 0; y < size.Height; y++ {
		if y > 0 {
			w.frame = append(w.frame, '\r', '\n')
		}
		for x, extent := 0, next.RowExtent(y); x < extent; x++ {
			cell := next.Cell(x, y)
			if cell.Wide {
				continue
			}
			if err := w.writeCell(cell, next.MarksAt(x, y)); err != nil {
				return err
			}
		}
	}
	w.resetLinkIfNeeded()
	w.resetStyleIfNeeded()
	w.frame = appendPosition(w.frame, max(park, 0))
	return w.flush()
}

// WriteRows paints rows of next as full screen rows, from buffer row from for rows rows,
// addressing each row absolutely and erasing whatever the terminal still holds to the right
// of it. It repaints a window that moved inside the frame, where the cells of the screen
// change although the buffer did not.
func (w *Writer) WriteRows(next *Buffer, from, rows int) error {
	w.startFrame()
	for i := 0; i < rows; i++ {
		w.frame = appendPosition(w.frame, i)
		for x, extent := 0, next.RowExtent(from+i); x < extent; x++ {
			cell := next.Cell(x, from+i)
			if cell.Wide {
				continue
			}
			if err := w.writeCell(cell, next.MarksAt(x, from+i)); err != nil {
				return err
			}
		}
		w.resetLinkIfNeeded()
		w.resetStyleIfNeeded()
		w.frame = append(w.frame, eraseLine...)
	}
	if w.inline {
		if rows > 1 {
			w.frame = appendCSI(w.frame, rows-1, 'A')
		}
		w.frame = append(w.frame, '\r')
		w.row = 0
	}
	return w.endFrame()
}

// writeSpan encodes one run of changed cells. span.Y is a buffer row, and offset is the
// buffer row the screen starts at.
func (w *Writer) writeSpan(previous, next *Buffer, span Span, offset int) error {
	cells, erase := trimSpan(previous, next, span)
	if err := w.move(span.Y-offset, span.X); err != nil {
		return err
	}
	for i, cell := range cells {
		if cell.Wide {
			continue
		}
		if err := w.writeCell(cell, next.MarksAt(span.X+i, span.Y)); err != nil {
			return err
		}
	}
	if erase {
		w.resetLinkIfNeeded()
		w.resetStyleIfNeeded()
		w.frame = append(w.frame, eraseLine...)
	}
	return nil
}

// move puts the cursor on the first cell of a span, at screen row and column.
func (w *Writer) move(row, x int) error {
	var buf [32]byte
	sequence := buf[:0]
	if !w.inline {
		sequence = append(sequence, 0x1b, '[')
		sequence = strconv.AppendInt(sequence, int64(row+1), 10)
		sequence = append(sequence, ';')
		sequence = strconv.AppendInt(sequence, int64(x+1), 10)
		sequence = append(sequence, 'H')
		w.frame = append(w.frame, sequence...)
		return nil
	}
	switch {
	case w.row < 0 && row > 0:
		sequence = appendCSI(sequence, row, 'B')
	case w.row >= 0 && row > w.row:
		sequence = appendCSI(sequence, row-w.row, 'B')
	case w.row >= 0 && row < w.row:
		sequence = appendCSI(sequence, w.row-row, 'A')
	}
	w.row = row
	sequence = append(sequence, '\r')
	if x > 0 {
		sequence = appendCSI(sequence, x, 'C')
	}
	w.frame = append(w.frame, sequence...)
	return nil
}

func appendCSI(dst []byte, n int, code byte) []byte {
	dst = append(dst, 0x1b, '[')
	dst = strconv.AppendInt(dst, int64(n), 10)
	return append(dst, code)
}

func appendPosition(dst []byte, row int) []byte {
	dst = append(dst, 0x1b, '[')
	dst = strconv.AppendInt(dst, int64(row+1), 10)
	return append(dst, ';', '1', 'H')
}

// writeCell appends one cell, emitting the style and hyperlink sequences it needs
// first and any zero-width marks stored for the cell after its rune.
func (w *Writer) writeCell(cell Cell, marks string) error {
	if cell.Style.Link != w.link {
		w.setLink(cell.Style.Link)
	}
	st := cell.Style
	st.Link = ""
	if st != w.style {
		w.style = st
		w.frame = append(w.frame, w.sgrSequence(st)...)
	}
	if uint32(cell.Rune) < utf8.RuneSelf {
		w.frame = append(w.frame, byte(cell.Rune))
	} else {
		w.frame = utf8.AppendRune(w.frame, cell.Rune)
	}
	if marks != "" {
		w.frame = append(w.frame, marks...)
	}
	return nil
}

// setLink emits an OSC 8 hyperlink sequence opening link, or closing the active
// link when link is empty. Control characters are dropped from the target so a
// URL cannot inject terminal sequences.
func (w *Writer) setLink(link string) {
	w.link = link
	clean := make([]rune, 0, len(link))
	for _, r := range link {
		if r < 0x20 || r == 0x7f {
			continue
		}
		clean = append(clean, r)
	}
	w.frame = append(w.frame, "\x1b]8;;"...)
	w.frame = append(w.frame, string(clean)...)
	w.frame = append(w.frame, "\x1b\\"...)
}

// resetLinkIfNeeded closes the active hyperlink sequence.
func (w *Writer) resetLinkIfNeeded() {
	if w.link == "" {
		return
	}
	w.setLink("")
}

// sgrSequence returns the escape sequence for st, reusing earlier sequences for
// the same style.
func (w *Writer) sgrSequence(st style.Style) string {
	if st.IsDefault() {
		return resetStyle
	}
	if w.sgr == nil {
		w.sgr = make(map[style.Style]string)
	}
	if sequence, ok := w.sgr[st]; ok {
		return sequence
	}
	sequence := st.SGR()
	if sequence == "" {
		sequence = resetStyle
	}
	w.sgr[st] = sequence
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
	return nil
}

// startFrame resets the bytes of the frame that is about to be encoded.
func (w *Writer) startFrame() {
	w.row = -1
	w.frame = w.frame[:0]
}

// endFrame leaves the terminal with no active hyperlink or style and writes the
// encoded frame.
func (w *Writer) endFrame() error {
	w.resetLinkIfNeeded()
	w.resetStyleIfNeeded()
	return w.flush()
}

// resetStyleIfNeeded appends the reset sequence when the frame left a style on.
func (w *Writer) resetStyleIfNeeded() {
	if w.style.IsDefault() {
		return
	}
	w.style = style.Style{}
	w.frame = append(w.frame, resetStyle...)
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
func trimSpan(previous, next *Buffer, span Span) ([]Cell, bool) {
	kept := len(span.Cells)
	for kept > 0 {
		if span.Cells[kept-1] != blank {
			break
		}
		if next.markCount != 0 && next.MarksAt(span.X+kept-1, span.Y) != "" {
			break
		}
		kept--
	}
	if filled := next.RowExtent(span.Y) - span.X; filled > kept {
		kept = min(filled, len(span.Cells))
	}
	erase := span.X+kept >= next.RowExtent(span.Y) && previous.RowExtent(span.Y) > span.X+kept
	return span.Cells[:kept], erase
}
