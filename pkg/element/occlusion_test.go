package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

type occludedProbe struct {
	paints int
}

func (p *occludedProbe) Measure(element.Constraints) element.Size {
	return element.Size{Width: 4, Height: 1}
}

func (p *occludedProbe) Paint(painter *element.Painter) {
	p.paints++
	painter.Set(0, 0, 'x', style.Style{})
}

func TestStackPaintShouldSkipACoveredLayer(t *testing.T) {
	t.Run("should_skip_the_paint_when_an_opaque_later_layer_covers_it", func(t *testing.T) {
		probe := &occludedProbe{}
		stack := element.Stack{Children: []element.Element{
			probe,
			element.Box{Style: element.BoxStyle{Width: 4, Height: 1, Background: style.Blue}},
		}}
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})

		stack.Paint(painter)

		if probe.paints != 0 {
			t.Fatalf("probe Paint() calls = %d, want 0 for an occluded layer", probe.paints)
		}
		if got := frame.row(0); got != "    " {
			t.Fatalf("row 0 = %q, want the opaque background cells", got)
		}
	})

	t.Run("should_paint_the_layer_when_the_later_box_is_transparent", func(t *testing.T) {
		probe := &occludedProbe{}
		stack := element.Stack{Children: []element.Element{
			probe,
			element.Box{Style: element.BoxStyle{Width: 4, Height: 1}},
		}}
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})

		stack.Paint(painter)

		if probe.paints != 1 {
			t.Fatalf("probe Paint() calls = %d, want 1 for a transparent layer", probe.paints)
		}
	})
}
