package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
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

func TestEngineCachedPlanShouldNotAllocateOnSteadyFrames(t *testing.T) {
	engine, err := New(Config{In: strings.NewReader(""), Out: &virtualOut{}, Mode: screen.Alt})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := engine.start(); err != nil {
		t.Fatalf("start() error = %v", err)
	}
	root := func(Frame) element.Element { return element.Text{Child: "hello"} }
	if err := engine.draw(root); err != nil {
		t.Fatalf("first draw() error = %v", err)
	}
	cached := element.Text{Child: "hello"}
	plan := Plan{Tree: cached, Regions: []element.Rect{{X: 0, Y: 0, Width: 1, Height: 1}}}

	allocs := testing.AllocsPerRun(20, func() {
		if err := engine.drawPlan(root, plan, false); err != nil {
			t.Fatalf("cached drawPlan() error = %v", err)
		}
	})

	if allocs != 0 {
		t.Fatalf("cached plan frame allocated %v times, want 0", allocs)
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
