package element_test

import (
	"fmt"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

type paintSpy struct {
	text    string
	painted int
}

func (s *paintSpy) Measure(element.Constraints) element.Size {
	return element.Size{Width: len(s.text), Height: 1}
}

func (s *paintSpy) Paint(p *element.Painter) {
	s.painted++
	p.Text(0, 0, s.text, style.Style{})
}

func TestScrollViewSkipsClippedChildren(t *testing.T) {
	const rows = 100
	const visible = 3
	spies := make([]*paintSpy, rows)
	children := make([]element.Element, rows)
	for i := range children {
		spies[i] = &paintSpy{text: fmt.Sprintf("row %d", i)}
		children[i] = spies[i]
	}
	view := element.ScrollView{
		Style: element.ScrollStyle{Width: 20, Height: visible},
		Store: element.AsScrollOffsetStore(&intStore{value: 50}),
		Child: element.Box{
			Style:    element.BoxStyle{Flex: element.StyleFlexCol},
			Children: children,
		},
	}
	frame := newFrameRecorder(20, visible)
	painter := element.NewPainterIn(frame, element.Rect{Width: 20, Height: visible}, element.Env{Terminal: element.Size{Width: 20, Height: visible}})
	view.Paint(painter)

	painted := 0
	for _, spy := range spies {
		if spy.painted > 0 {
			painted++
			if spy.painted != 1 {
				t.Fatalf("%q painted %d times, want once", spy.text, spy.painted)
			}
		}
	}
	if painted != visible {
		t.Fatalf("painted %d children, want %d visible children", painted, visible)
	}
	nodes := painter.Advanced().Nodes()
	if len(nodes) != 1 || len(nodes[0].Children) != visible {
		t.Fatalf("node tree = %+v, want one scroll node with %d visible children", nodes, visible)
	}
}
