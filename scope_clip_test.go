package ranch

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// windowedFrame is a headless test frame that reports a logical height taller
// than the rows it stores, like the engine's inline window frame.
type windowedFrame struct {
	width  int
	height int
	rows   int
	top    int
}

func (f *windowedFrame) Set(x, y int, r rune, st style.Style) {}

func (f *windowedFrame) Size() element.Size {
	return element.Size{Width: f.width, Height: f.height}
}

func (f *windowedFrame) VisibleRect() element.Rect {
	return element.Rect{X: 0, Y: f.top, Width: f.width, Height: f.rows}
}

func (f *windowedFrame) CaptureRaw(rect element.Rect, dst []renderer.RetainedCell, marks []string) bool {
	for i := range dst {
		dst[i] = renderer.RetainedCell{Rune: 'z'}
	}
	return false
}

func TestScopeRetainedCellsClipToVisibleWindow(t *testing.T) {
	t.Run("should_size_retained_cells_to_the_visible_window_when_the_frame_is_taller", func(t *testing.T) {
		scope := &Scope{owner: &Runtime{}, built2: true, tree: textTree("a", "b", "c", "d", "e", "f")}
		scope.dirty = false
		frame := &windowedFrame{width: 4, height: 6, rows: 3, top: 3}
		p := element.NewPainter(frame, element.Rect{Width: 4, Height: 6})

		scope.Paint(p)

		if got := len(scope.cells); got != 4*3 {
			t.Fatalf("retained cells = %d, want the visible window rows {4x3 = 12}", got)
		}
		if got := scope.rect; got != (element.Rect{Y: 3, Width: 4, Height: 3}) {
			t.Fatalf("scope rect = %v, want {0 3 4 3}", got)
		}
	})
}

func textTree(rows ...string) Element {
	children := make([]Element, len(rows))
	for i, row := range rows {
		children[i] = Text{Child: row}
	}
	return Box{Children: children}
}

var _ = strings.Builder{}
var _ = renderer.RetainedCell{}
