package ranch

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// phase5Scenario builds one tree in the same shape for both differential paths.
// The incremental path paints through a scope with retained cells; the full
// path paints a fresh tree into a fresh buffer.
type phase5Scenario struct {
	seed      int64
	count     int
	other     int
	focused   bool
	caret     int
	selection bool
	width     int
	offset    int
	modal     bool
}

// phase5Marked paints one marked cell, the shape a Kitty placeholder uses.
type phase5Marked struct{}

func (phase5Marked) Measure(element.Constraints) element.Size {
	return element.Size{Width: 1, Height: 1}
}

func (phase5Marked) Paint(p *element.Painter) {
	p.SetCluster(0, 0, 'a', "\u0305", style.Style{})
}

func (s phase5Scenario) tree() Element {
	rows := make([]Element, 0, 8)
	rows = append(rows, Text{Child: fmt.Sprintf("count %d wide 日本語", s.count)})
	rows = append(rows, Text{Child: fmt.Sprintf("other %d", s.other), OnSelect: func(string) {}})
	rows = append(rows, Input{Value: "caret", Focused: s.focused})
	rows = append(rows, Box{Style: BoxStyle{Border: BorderOutline{}}, Children: []Element{
		phase5Marked{},
	}})
	scrollRows := make([]Element, 0, 12)
	for i := range 12 {
		scrollRows = append(scrollRows, Text{Child: fmt.Sprintf("row %02d", i)})
	}
	rows = append(rows, ScrollView{
		Style:  ScrollStyle{Height: 3, ScrollBar: ScrollBarThin},
		Offset: s.offset,
		Child:  Box{Children: scrollRows},
	})
	if s.modal {
		rows = append(rows, Box{Children: []Element{Text{Child: "modal"}}})
	}
	return Box{Children: rows}
}

func paintPhase5Tree(tree Element, previous *renderer.Buffer, width, height int) *renderer.Buffer {
	buffer := renderer.NewBuffer(width, height)
	buffer.Prepare(previous, width, height)
	env := Env{Terminal: Size{Width: width, Height: height}, Element: Size{Width: width, Height: height}}
	tree.Measure(element.Constraints{MaxWidth: width, MaxHeight: height, Env: env})
	tree.Paint(element.NewPainterIn(buffer, Rect{Width: width, Height: height}, env))
	buffer.FinishFrame(previous)
	return buffer
}

func TestPhase5RandomDifferentialFrames(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for step := range 60 {
		scenario := phase5Scenario{
			seed:      int64(step),
			count:     rng.Intn(10),
			other:     rng.Intn(10),
			focused:   step%3 == 0,
			caret:     step % 5,
			selection: step%4 == 0,
			width:     48,
			offset:    rng.Intn(6),
			modal:     step%7 == 0,
		}
		tree := scenario.tree()
		full := paintPhase5Tree(tree, nil, scenario.width, 12)
		scope := NewScope(func() Element { return scenario.tree() })
		buildScopeWithSession(scope)
		env := Env{Terminal: Size{Width: scenario.width, Height: 12}}
		scope.Measure(element.Constraints{MaxWidth: scenario.width, MaxHeight: 12, Env: env})
		scope.Paint(element.NewPainterIn(renderer.NewBuffer(scenario.width, 12), Rect{Width: scenario.width, Height: 12}, env))

		incremental := renderer.NewBuffer(scenario.width, 12)
		incremental.Prepare(nil, scenario.width, 12)
		scope.Paint(element.NewPainterIn(incremental, Rect{Width: scenario.width, Height: 12}, env))
		incremental.FinishFrame(nil)
		if got, want := fmt.Sprint(incremental.Lines()), fmt.Sprint(full.Lines()); got != want {
			t.Fatalf("step %d differential mismatch:\n got %s\nwant %s", step, got, want)
		}
		if scenario.selection {
			selection := renderer.Selection{Anchor: Point{X: 1, Y: 0}, Focus: Point{X: 4, Y: 1}}
			selection.Highlight(incremental)
			selection.Highlight(full)
			if got, want := fmt.Sprint(incremental.Lines()), fmt.Sprint(full.Lines()); got != want {
				t.Fatalf("step %d selection mismatch:\n got %s\nwant %s", step, got, want)
			}
		}
	}
}
