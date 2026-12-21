package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

type traceElement struct {
	name string
	log  *[]string
}

func (e traceElement) Measure(element.Constraints) element.Size {
	*e.log = append(*e.log, "measure:"+e.name)
	return element.Size{Width: 1, Height: 1}
}

func (e traceElement) Paint(p *element.Painter) {
	*e.log = append(*e.log, "paint:"+e.name)
	p.Set(0, 0, 'x', style.Style{})
}

// TestPipelineCharacterizationShouldKeepElementCallbackOrder pins the order
// custom elements observe Measure and Paint. Parallelism added to the engine
// must never reorder callbacks for opaque elements.
func TestPipelineCharacterizationShouldKeepElementCallbackOrder(t *testing.T) {
	var out strings.Builder
	var log []string
	engine := inlineEngine(&out, 10, 2)
	engine.writer = renderer.NewWriter(engine.term.Writer(), true)
	root := func(Frame) element.Element {
		return element.Box{Children: []element.Element{
			traceElement{name: "a", log: &log},
			traceElement{name: "b", log: &log},
		}}
	}

	err := engine.draw(root)

	if err != nil {
		t.Fatalf("draw() error = %v, want nil", err)
	}
	want := []string{"measure:a", "measure:b", "measure:a", "measure:b", "paint:a", "paint:b"}
	if len(log) != len(want) {
		t.Fatalf("callbacks = %v, want %v", log, want)
	}
	for i := range want {
		if log[i] != want[i] {
			t.Fatalf("callbacks = %v, want %v", log, want)
		}
	}
}
