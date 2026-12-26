package engine

import (
	"testing"
	"time"

	"github.com/bluespada/ranch/pkg/element"
)

func TestAnimateReplayShouldUpdateOnlyTheAnimatedElement(t *testing.T) {
	e := newBenchEngine()
	var tree element.Element = element.Box{
		Style: element.BoxStyle{Flex: element.StyleFlexRow},
		Children: []element.Element{
			element.Text{Child: "s"},
			element.Animate{
				Children:   []element.Element{element.Text{Child: "A"}, element.Text{Child: "B"}},
				DurationMs: 100,
			},
		},
	}
	if err := e.drawPlan(nil, Plan{Tree: tree, Full: true}, false); err != nil {
		t.Fatalf("first drawPlan() error = %v", err)
	}
	if got := e.front.Cell(1, 0).Rune; got != 'A' {
		t.Fatalf("first frame animate cell = %q, want A", got)
	}
	if len(e.animations) == 0 {
		t.Fatal("first frame recorded 0 animations, want > 0")
	}

	e.frameDelta = 50 * time.Millisecond
	if err := e.drawPlan(nil, Plan{Tree: tree, Stable: true}, false); err != nil {
		t.Fatalf("stable drawPlan() error = %v", err)
	}
	if got := e.front.Cell(1, 0).Rune; got != 'B' {
		t.Fatalf("stable frame animate cell = %q, want B", got)
	}
	if got := e.front.Cell(0, 0).Rune; got != 's' {
		t.Fatalf("stable frame static cell = %q, want s", got)
	}
}

func BenchmarkAnimateReplayStableFrame(b *testing.B) {
	e := newBenchEngine()
	var tree element.Element = element.Box{
		Style: element.BoxStyle{Flex: element.StyleFlexRow},
		Children: []element.Element{
			element.Text{Child: "s"},
			element.Animate{
				Children:   []element.Element{element.Text{Child: "A"}, element.Text{Child: "B"}},
				DurationMs: 100,
			},
		},
	}
	if err := e.drawPlan(nil, Plan{Tree: tree, Full: true}, false); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := e.drawPlan(nil, Plan{Tree: tree, Stable: true}, false); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAnimateFullPaint(b *testing.B) {
	e := newBenchEngine()
	var tree element.Element = element.Box{
		Style: element.BoxStyle{Flex: element.StyleFlexRow},
		Children: []element.Element{
			element.Text{Child: "s"},
			element.Animate{
				Children:   []element.Element{element.Text{Child: "A"}, element.Text{Child: "B"}},
				DurationMs: 100,
			},
		},
	}
	if err := e.drawPlan(nil, Plan{Tree: tree, Full: true}, false); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := e.drawPlan(nil, Plan{Tree: tree, Full: true}, false); err != nil {
			b.Fatal(err)
		}
	}
}
