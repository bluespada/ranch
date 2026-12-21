package ranch

import (
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

type modalPositionProbe struct {
	rect element.Rect
}

func (p *modalPositionProbe) Measure(element.Constraints) element.Size {
	return element.Size{Width: 20, Height: 4}
}

func (p *modalPositionProbe) Paint(painter *element.Painter) {
	p.rect = painter.Rect()
}

func TestModalLayerShouldCenterInsideTheInlineViewport(t *testing.T) {
	probe := &modalPositionProbe{}
	layer := modalLayer{child: probe}
	frame := renderer.NewBuffer(80, 40)
	env := element.Env{
		Terminal: element.Size{Width: 80, Height: 20},
		Element:  element.Size{Width: 80, Height: 40},
	}
	painter := element.NewPainterIn(frame, element.Rect{Width: 80, Height: 40}, env)

	layer.Paint(painter)

	want := element.Rect{X: 30, Y: 28, Width: 20, Height: 4}
	if probe.rect != want {
		t.Fatalf("modal rect = %v, want %v inside the last 20 visible rows", probe.rect, want)
	}
}
