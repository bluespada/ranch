package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

func TestPhase5SelectionDamageReportsOldAndNewCells(t *testing.T) {
	old := renderer.Selection{Anchor: element.Point{X: 1, Y: 0}, Focus: element.Point{X: 2, Y: 0}}
	next := renderer.Selection{Anchor: element.Point{X: 4, Y: 0}, Focus: element.Point{X: 5, Y: 0}}

	got := selectionDamage(&old, &next)
	want := []element.Rect{
		{X: 1, Y: 0, Width: 2, Height: 1},
		{X: 4, Y: 0, Width: 2, Height: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("damage = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("damage[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestPhase5ViewDamageAddsOldAndNewCaret(t *testing.T) {
	engine := &Engine{}
	old := element.Rect{X: 2, Y: 0, Width: 1, Height: 1}
	next := element.Rect{X: 5, Y: 0, Width: 1, Height: 1}

	engine.addViewDamage(old, next)

	got := engine.consumeViewDamage()
	if len(got) != 2 || got[0] != old || got[1] != next {
		t.Fatalf("view damage = %v, want %v then %v", got, old, next)
	}
	if again := engine.consumeViewDamage(); len(again) != 0 {
		t.Fatalf("consumed damage = %v, want none", again)
	}
}

func TestPhase5DamagePlanRendersCorrectly(t *testing.T) {
	var out strings.Builder
	engine := inputEngine(&out, Config{})
	root := func(Frame) element.Element { return element.Text{Child: "abcdefghij"} }
	if err := engine.drawPlan(root, Plan{Full: true}, true); err != nil {
		t.Fatalf("first draw error = %v", err)
	}
	if err := engine.drawPlan(root, Plan{
		Tree:    engine.root.Element,
		Regions: []element.Rect{{X: 0, Y: 0, Width: 3, Height: 1}},
	}, false); err != nil {
		t.Fatalf("damaged draw error = %v", err)
	}
	if got, want := engine.front.Lines()[0], "abcdefghij  "; got != want {
		t.Fatalf("line = %q, want %q", got, want)
	}
}
