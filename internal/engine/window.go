package engine

import (
	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// windowFrame is the cell grid a windowed inline paint writes into. Painter
// coordinates stay in logical frame rows: a write to logical row y lands on
// buffer row y-top, and a write above the window is dropped, so the rows the
// terminal keeps in scrollback are never painted again.
type windowFrame struct {
	buf    *renderer.Buffer
	top    int
	height int
	rows   int
	native element.Rect
	has    bool
}

func newWindowFrame(buf *renderer.Buffer, top, height int) *windowFrame {
	return &windowFrame{buf: buf, top: top, height: height, rows: buf.Size().Height}
}

// Size reports the logical frame, which is taller than the buffer: the frame
// lays its rows out in full and the window holds the visible ones.
func (f *windowFrame) Size() element.Size {
	return element.Size{Width: f.buf.Size().Width, Height: f.height}
}

// VisibleRect reports the logical rows the window shows, so a cached scope
// clips its retained cells to the rows the screen can paint.
func (f *windowFrame) VisibleRect() element.Rect {
	rows := min(f.rows, max(f.height-f.top, 0))
	return element.Rect{X: 0, Y: f.top, Width: f.buf.Size().Width, Height: rows}
}

// row translates a logical frame row to a buffer row.
func (f *windowFrame) row(y int) (int, bool) {
	y -= f.top
	return y, y >= 0 && y < f.rows
}

func (f *windowFrame) Set(x, y int, r rune, st style.Style) {
	if y, ok := f.row(y); ok {
		f.buf.Set(x, y, r, st)
	}
}

func (f *windowFrame) SetCluster(x, y int, r rune, marks string, st style.Style) {
	if y, ok := f.row(y); ok {
		f.buf.SetCluster(x, y, r, marks, st)
	}
}

func (f *windowFrame) SetCellWidth(x, y int, r rune, width int, marks string, st style.Style) {
	if y, ok := f.row(y); ok {
		f.buf.SetCellWidth(x, y, r, width, marks, st)
	}
}

func (f *windowFrame) SetCellQuick(x, y int, r rune, width int, fg, bg uint32, attrs uint16) {
	if y, ok := f.row(y); ok {
		f.buf.SetCellQuick(x, y, r, width, fg, bg, attrs)
	}
}

func (f *windowFrame) SetCellFast(x, y int, r rune, fg, bg uint32, attrs uint16) {
	if y, ok := f.row(y); ok {
		f.buf.SetCellFast(x, y, r, fg, bg, attrs)
	}
}

func (f *windowFrame) SetRun(x, y, count int, r rune, st style.Style) {
	if y, ok := f.row(y); ok {
		f.buf.SetRun(x, y, count, r, st)
	}
}

func (f *windowFrame) SetText(x, y int, s string, st style.Style) {
	if y, ok := f.row(y); ok {
		f.buf.SetText(x, y, s, st)
	}
}

func (f *windowFrame) SetFlushHook(fn func()) { f.buf.SetFlushHook(fn) }

func (f *windowFrame) SetNativeCursor(rect element.Rect) {
	f.native = rect
	f.has = true
}

func (f *windowFrame) AddAnimation(el element.Element, rect, clip element.Rect, env element.Env, overlay style.Style, hasOverlay bool) {
	f.buf.AddAnimation(el, rect, clip, env, overlay, hasOverlay)
}

func (f *windowFrame) Animations() []renderer.AnimationRecord { return f.buf.Animations() }
func (f *windowFrame) ResetAnimations()                       { f.buf.ResetAnimations() }
func (f *windowFrame) RecordingAnimations() bool              { return f.buf.RecordingAnimations() }
func (f *windowFrame) SetAnimationRecording(on bool)          { f.buf.SetAnimationRecording(on) }

func (f *windowFrame) HasMarks() bool { return f.buf.HasMarks() }

// CaptureRaw copies the cells of a logical rect, which the caller has already
// clipped to the window, into dst.
func (f *windowFrame) CaptureRaw(rect element.Rect, dst []renderer.RetainedCell, marks []string) bool {
	rect.Y, _ = f.row(rect.Y)
	return f.buf.CaptureRaw(rect, dst, marks)
}

func (f *windowFrame) Cell(x, y int) renderer.Cell {
	y, ok := f.row(y)
	if !ok {
		return renderer.Cell{Rune: ' '}
	}
	return f.buf.Cell(x, y)
}

func (f *windowFrame) MarksAt(x, y int) string {
	y, ok := f.row(y)
	if !ok {
		return ""
	}
	return f.buf.MarksAt(x, y)
}

// copyRows copies rows rows from src at srcRow into dst at dstRow. The copied
// cells are marked painted and changed, so the buffer they land in keeps them
// and reports them against its previous frame.
func (e *Engine) copyRows(dst *renderer.Buffer, dstRow int, src *renderer.Buffer, srcRow, rows, width int) {
	if rows <= 0 || width <= 0 {
		return
	}
	count := width * rows
	if cap(e.copyCells) < count {
		e.copyCells = make([]renderer.RetainedCell, count)
	}
	cells := e.copyCells[:count]
	if cap(e.copyMarks) < count {
		e.copyMarks = make([]string, count)
	}
	marks := e.copyMarks[:count]
	hasMarks := src.CaptureRaw(element.Rect{X: 0, Y: srcRow, Width: width, Height: rows}, cells, marks)
	if !hasMarks {
		marks = nil
	}
	dst.RestoreRaw(element.Rect{X: 0, Y: dstRow, Width: width, Height: rows}, cells, marks)
}
