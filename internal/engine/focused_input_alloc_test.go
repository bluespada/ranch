package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

// TestApplyFocusedInputShouldNotAllocateOnSteadyFrames pins the walk's
// allocation contract: a tree without a focused input must not allocate path
// slices per node every frame.
func TestApplyFocusedInputShouldNotAllocateOnSteadyFrames(t *testing.T) {
	var out strings.Builder
	engine := inputEngine(&out, Config{})
	tree := element.Box{Children: []element.Element{
		element.Box{Children: []element.Element{
			element.Text{Child: "alpha"},
			element.Box{Children: []element.Element{element.Text{Child: "beta"}}},
		}},
		element.Text{Child: "gamma"},
	}}
	if err := engine.draw(func(Frame) element.Element { return tree }); err != nil {
		t.Fatal(err)
	}
	engine.applyFocusedInput(Hooks{})

	allocs := testing.AllocsPerRun(50, func() {
		engine.applyFocusedInput(Hooks{})
	})
	if allocs != 0 {
		t.Fatalf("steady applyFocusedInput allocated %v times, want 0", allocs)
	}
}
