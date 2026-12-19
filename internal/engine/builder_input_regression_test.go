package engine

import (
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

func TestBuilderInputFocusAndCaret(t *testing.T) {
	builder := element.NewBuilder(8)
	builder.AddInput(element.BuilderInputConfig{Input: element.Input{Focused: true, Value: "hi"}})
	root := builder.Root()
	env := element.Env{
		Terminal: element.Size{Width: 10, Height: 1},
		Element:  element.Size{Width: 10, Height: 1},
	}
	root.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 1, Env: env})
	buffer := renderer.NewBuffer(10, 1)
	buffer.Prepare(nil, 10, 1)
	painter := element.NewPainterIn(buffer, element.Rect{Width: 10, Height: 1}, env)
	root.Paint(painter)
	tree := element.Node{Element: root, Rect: element.Rect{Width: 10, Height: 1}, Children: painter.Advanced().Nodes()}

	field, _, ok := focusedInputPath(tree, nil)
	if !ok || !field.Focused || field.Value != "hi" {
		t.Fatalf("focusedInputPath() = %+v, %v, want focused builder input", field, ok)
	}
	eng := &Engine{root: tree}
	caret, ok := eng.caretRect(nil, element.InputCursor{}, "hi")
	if !ok || caret.X != 2 || caret.Y != 0 {
		t.Fatalf("caretRect() = %+v, %v, want caret at 2,0", caret, ok)
	}
}
