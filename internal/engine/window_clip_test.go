package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestWindowFrameVisibleRect(t *testing.T) {
	t.Run("should_report_only_the_window_rows_when_the_frame_is_taller", func(t *testing.T) {
		buf := renderer.NewBuffer(10, 3)
		frame := newWindowFrame(buf, 7, 20)

		if got := frame.VisibleRect(); got != (element.Rect{X: 0, Y: 7, Width: 10, Height: 3}) {
			t.Fatalf("VisibleRect() = %v, want {0 7 10 3}", got)
		}
	})

	t.Run("should_report_the_full_frame_when_it_fits_the_buffer", func(t *testing.T) {
		buf := renderer.NewBuffer(10, 5)
		frame := newWindowFrame(buf, 0, 5)

		if got := frame.VisibleRect(); got != (element.Rect{Width: 10, Height: 5}) {
			t.Fatalf("VisibleRect() = %v, want {0 0 10 5}", got)
		}
	})
}

func TestWindowFrameCaptureRawShouldNotWriteOutsideTheWindow(t *testing.T) {
	buf := renderer.NewBuffer(4, 2)
	frame := newWindowFrame(buf, 5, 10)
	buf.Set(0, 0, 'x', style.Style{})
	buf.Set(0, 1, 'y', style.Style{})
	dst := make([]renderer.RetainedCell, 8)

	frame.CaptureRaw(element.Rect{X: 0, Y: 5, Width: 4, Height: 2}, dst, nil)
	if dst[0].Rune != 'x' || dst[4].Rune != 'y' {
		t.Fatalf("CaptureRaw() = %q %q, want x and y", dst[0].Rune, dst[4].Rune)
	}
	clear(dst)
	frame.CaptureRaw(element.Rect{X: 0, Y: 0, Width: 4, Height: 2}, dst, nil)
	if dst[0].Rune != 0 {
		t.Fatalf("CaptureRaw() above the window wrote %q, want untouched", dst[0].Rune)
	}
}

func TestInlineWindowClipKeepsRetainedCellsSealedToTheWindowRows(t *testing.T) {
	t.Run("should_keep_a_tall_scope_only_as_wide_and_tall_as_the_window_holds", func(t *testing.T) {
		var out strings.Builder
		engine := inlineEngine(&out, 10, 3)
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		rows := make([]element.Element, 6)
		for i := range rows {
			rows[i] = element.Text{Child: "row"}
		}
		scope := &windowClipScope{tree: element.Box{Children: rows}}
		draw := func(Frame) element.Element { return scope }
		if err := engine.draw(draw); err != nil {
			t.Fatalf("seed draw() error = %v, want nil", err)
		}
		if err := engine.draw(draw); err != nil {
			t.Fatalf("window draw() error = %v, want nil", err)
		}

		if got := len(scope.rect); got != 10*3 {
			t.Fatalf("retained cells = %d, want the window {10x3 = 30}", got)
		}
	})
}

// windowClipScope is an explicit retained scope painted at the full logical frame
// size, the way the runtime paints a windowed inline frame.
type windowClipScope struct {
	tree element.Element
	rect []renderer.RetainedCell
}

func (s *windowClipScope) Measure(c element.Constraints) element.Size { return s.tree.Measure(c) }

func (s *windowClipScope) Paint(p *element.Painter) {
	r := p.Rect()
	p.Child(s.tree, element.Rect{Width: r.Width, Height: r.Height})
	frame := p.Advanced().Frame()
	r = r.Intersect(p.ClipRect())
	if visible, ok := frame.(interface{ VisibleRect() element.Rect }); ok {
		r = r.Intersect(visible.VisibleRect())
	}
	count := r.Width * r.Height
	if cap(s.rect) < count {
		s.rect = make([]renderer.RetainedCell, count)
	} else {
		s.rect = s.rect[:count]
	}
	if source, ok := frame.(interface {
		CaptureRaw(element.Rect, []renderer.RetainedCell, []string) bool
	}); ok {
		source.CaptureRaw(r, s.rect, nil)
	}
}
