package engine

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestEngineDrawShouldNotAllocateOnSteadyFrames(t *testing.T) {
	engine := newBenchEngine()
	tree := element.Box{Children: []element.Element{
		element.Text{Child: "steady frame"},
		element.Text{Child: "unchanged row"},
	}}
	rootElement := element.Element(tree)
	root := func(Frame) element.Element { return rootElement }
	if err := engine.draw(root); err != nil {
		t.Fatalf("first draw() error = %v, want nil", err)
	}

	allocs := testing.AllocsPerRun(20, func() {
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
	})

	if allocs != 0 {
		t.Fatalf("steady frame allocated %v times, want 0", allocs)
	}
}

func TestEngineDrawShouldNotAllocateOnSmallUpdates(t *testing.T) {
	engine := newBenchEngine()
	first := element.Element(element.Text{Child: "frame 1", Style: element.TextStyle{Color: style.Green}})
	second := element.Element(element.Text{Child: "frame 2", Style: element.TextStyle{Color: style.Green}})
	current := first
	root := func(Frame) element.Element { return current }
	if err := engine.draw(root); err != nil {
		t.Fatalf("first draw() error = %v, want nil", err)
	}
	toggled := false
	allocs := testing.AllocsPerRun(20, func() {
		toggled = !toggled
		if toggled {
			current = second
		} else {
			current = first
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
	})

	if allocs != 0 {
		t.Fatalf("small update allocated %v times, want 0", allocs)
	}
}
