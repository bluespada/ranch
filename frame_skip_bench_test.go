package ranch

import (
	"fmt"
	"testing"

	"github.com/bluespada/ranch/internal/engine"
)

type benchSkipTask struct {
	Label string
	Done  bool
}

type benchSkipState struct {
	State
	Tasks   []benchSkipTask
	Cursor  int
	Seconds int
}

type benchSkipComponent struct {
	StateSet
	State   benchSkipState
	renders int
}

func (c *benchSkipComponent) ApplyStateUpdates() {
	c.State.Apply()
}

func (c *benchSkipComponent) Render() Element {
	c.renders++
	tasks := UseState(&c.State.Tasks)
	cursor := UseState(&c.State.Cursor)
	seconds := UseState(&c.State.Seconds)
	return Text{Child: fmt.Sprintf("%d:%d:%d", len(tasks), cursor, seconds)}
}

func newBenchSkipComponent() *benchSkipComponent {
	component := &benchSkipComponent{
		State: benchSkipState{
			Tasks: []benchSkipTask{
				{Label: "read the README"},
				{Label: "run the demo"},
				{Label: "build something small"},
				{Label: "ship it"},
			},
			Cursor:  2,
			Seconds: 17,
		},
	}
	component.Use(&component.State)
	return component
}

type benchSkipHarness struct {
	component *benchSkipComponent
	build     func(engine.Frame) Element
	prepare   func(engine.Frame) engine.PrepareResult
}

func newBenchSkipHarness(b *testing.B) *benchSkipHarness {
	b.Helper()
	runtime, err := New(Options{})
	if err != nil {
		b.Fatalf("New() error = %v, want nil", err)
	}
	component := newBenchSkipComponent()
	builder := runtime.frameOf(component)
	prepare := runtime.prepareFrame(component.ApplyStateUpdates, nil)
	if !prepare(testFrame()).Frames {
		b.Fatalf("prepare().needsFrame() = false, want true for the first frame")
	}
	builder(testFrame())
	component.renders = 0
	return &benchSkipHarness{component: component, build: builder, prepare: prepare}
}

func BenchmarkFrameSkip(b *testing.B) {
	b.Run("skipped_unchanged", func(b *testing.B) {
		harness := newBenchSkipHarness(b)
		if harness.prepare(testFrame()).Frames {
			b.Fatalf("prepare().needsFrame() = true, want false for unchanged reads")
		}
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			_ = harness.prepare(testFrame()).Frames
		}
		b.StopTimer()
		if harness.component.renders != 0 {
			b.Fatalf("renders = %d, want 0 for skipped frames", harness.component.renders)
		}
	})

	b.Run("rendered_changed", func(b *testing.B) {
		harness := newBenchSkipHarness(b)
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			harness.component.State.Cursor++
			if !harness.prepare(testFrame()).Frames {
				b.Fatalf("prepare().needsFrame() = false, want true after a read changed")
			}
			harness.build(testFrame())
		}
		b.StopTimer()
		if harness.component.renders != b.N {
			b.Fatalf("renders = %d, want %d", harness.component.renders, b.N)
		}
	})
}
