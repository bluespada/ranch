package renderer

import (
	"fmt"
	"io"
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
	out     io.Writer
	inline  bool
	style   style.Style
	row     int
	scratch []byte
}

// NewWriter returns a writer that draws into out.
//
// In inline mode it assumes the cursor starts on the first row of the frame and
// leaves it there, because those rows are lines of the normal screen buffer. In
// absolute mode it moves the cursor to every run it writes.
func NewWriter(out io.Writer, inline bool) *Writer {
	return &Writer{out: out, inline: inline, row: -1}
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
	spans := Diff(previous, next)
	w.row = -1
	written := 0
	for _, span := range spans {
		if span.Y < offset {
			continue
		}
		if err := w.writeSpan(previous, next, span, offset); err != nil {
			return err
		}
		written++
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

// WriteAll prints every row of next from the first, the way a terminal prints a fresh
// screen: rows are separated by newlines, so a frame taller than the screen scrolls and
// leaves the rows above it in the terminal's scrollback. The caller clears the screen
// first. park is the screen row the cursor is left on, the first row of the block.
func (w *Writer) WriteAll(next *Buffer, park int) error {
	size := next.Size()
	for y := 0; y < size.Height; y++ {
		if y > 0 {
			if _, err := io.WriteString(w.out, "\r\n"); err != nil {
				return err
			}
		}
		for x, extent := 0, next.RowExtent(y); x < extent; x++ {
			cell := next.Cell(x, y)
			if cell.Wide {
				continue
			}
			if err := w.writeCell(cell); err != nil {
				return err
			}
		}
		if err := w.flush(); err != nil {
			return err
		}
	}
	if err := w.endFrame(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w.out, "\x1b[%d;1H", max(park, 0)+1)
	return err
}

// WriteRows paints rows of next as full screen rows, from buffer row from for rows rows,
// addressing each row absolutely and erasing whatever the terminal still holds to the right
// of it. It repaints a window that moved inside the frame, where the cells of the screen
// change although the buffer did not.
func (w *Writer) WriteRows(next *Buffer, from, rows int) error {
	for i := 0; i < rows; i++ {
		if _, err := fmt.Fprintf(w.out, "\x1b[%d;1H", i+1); err != nil {
			return err
		}
		for x, extent := 0, next.RowExtent(from+i); x < extent; x++ {
			cell := next.Cell(x, from+i)
			if cell.Wide {
				continue
			}
			if err := w.writeCell(cell); err != nil {
				return err
			}
		}
		if err := w.flush(); err != nil {
			return err
		}
		if _, err := io.WriteString(w.out, eraseLine); err != nil {
			return err
		}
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
	for _, cell := range cells {
		if cell.Wide {
			continue
		}
		if err := w.writeCell(cell); err != nil {
			return err
		}
	}
	if err := w.flush(); err != nil {
		return err
	}
	if erase {
		if _, err := io.WriteString(w.out, eraseLine); err != nil {
			return err
		}
	}
	return nil
}

// move puts the cursor on the first cell of a span, at screen row and column.
func (w *Writer) move(row, x int) error {
	if !w.inline {
		_, err := fmt.Fprintf(w.out, "\x1b[%d;%dH", row+1, x+1)
		return err
	}
	switch {
	case w.row < 0 && row > 0:
		if _, err := fmt.Fprintf(w.out, "\x1b[%dB", row); err != nil {
			return err
		}
	case w.row >= 0 && row > w.row:
		if _, err := fmt.Fprintf(w.out, "\x1b[%dB", row-w.row); err != nil {
			return err
		}
	case w.row >= 0 && row < w.row:
		if _, err := fmt.Fprintf(w.out, "\x1b[%dA", w.row-row); err != nil {
			return err
		}
	}
	w.row = row
	if _, err := io.WriteString(w.out, "\r"); err != nil {
		return err
	}
	if x > 0 {
		_, err := fmt.Fprintf(w.out, "\x1b[%dC", x)
		return err
	}
	return nil
}

// writeCell appends one cell, emitting the style sequence it needs first.
func (w *Writer) writeCell(cell Cell) error {
	if cell.Style != w.style {
		if err := w.flush(); err != nil {
			return err
		}
		w.style = cell.Style
		sequence := cell.Style.SGR()
		if sequence == "" {
			sequence = resetStyle
		}
		if _, err := io.WriteString(w.out, sequence); err != nil {
			return err
		}
	}
	w.scratch = utf8.AppendRune(w.scratch, cell.Rune)
	return nil
}

// returnToFirstRow places the cursor on the first row of an inline frame so the
// next frame starts from the same place.
func (w *Writer) returnToFirstRow() error {
	if w.row > 0 {
		if _, err := fmt.Fprintf(w.out, "\x1b[%dA", w.row); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(w.out, "\r"); err != nil {
		return err
	}
	w.row = 0
	return nil
}

// endFrame flushes buffered runes and leaves the terminal in the default style.
func (w *Writer) endFrame() error {
	if err := w.flush(); err != nil {
		return err
	}
	if w.style.IsDefault() {
		return nil
	}
	w.style = style.Style{}
	_, err := io.WriteString(w.out, resetStyle)
	return err
}

func (w *Writer) flush() error {
	if len(w.scratch) == 0 {
		return nil
	}
	if _, err := w.out.Write(w.scratch); err != nil {
		return err
	}
	w.scratch = w.scratch[:0]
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
	for kept > 0 && span.Cells[kept-1] == blank {
		kept--
	}
	if filled := next.RowExtent(span.Y) - span.X; filled > kept {
		kept = min(filled, len(span.Cells))
	}
	erase := span.X+kept >= next.RowExtent(span.Y) && previous.RowExtent(span.Y) > span.X+kept
	return span.Cells[:kept], erase
}
