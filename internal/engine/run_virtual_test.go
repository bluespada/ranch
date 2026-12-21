package engine

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
	"github.com/bluespada/ranch/pkg/style"
)

func TestInlineWriterFailureBranches(t *testing.T) {
	newFailing := func() *Engine {
		engine := inlineEngine(&strings.Builder{}, 20, 5)
		engine.term = renderer.OpenTerminal(nil, failingVirtual{})
		_, _ = engine.term.Writer().WriteString(strings.Repeat("x", 8192))
		engine.writer = renderer.NewWriter(engine.term.Writer(), true)
		engine.blockTop = 2
		engine.reserved = 1
		return engine
	}

	cases := []struct {
		name string
		call func(*Engine) error
	}{
		{"reanchor", func(e *Engine) error { return e.reanchorInline(2, 5) }},
		{"extend", func(e *Engine) error { return e.extendInline(3, 5) }},
		{"extend with overflow", func(e *Engine) error { return e.extendInline(5, 5) }},
		{"shrink", func(e *Engine) error { return e.shrinkInline(1, 5) }},
		{"scroll", func(e *Engine) error { return e.scrollInline(2, 5) }},
		{"reflow", func(e *Engine) error { return e.reflowInline(renderer.NewBuffer(20, 2)) }},
		{"printStart", func(e *Engine) error {
			return e.printStartInline(renderer.NewBuffer(20, 2), element.Size{Width: 20, Height: 5}, 2)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine := newFailing()
			if err := tc.call(engine); err == nil {
				t.Fatalf("%s error = nil, want the sticky stream error", tc.name)
			}
		})
	}
}

func TestRunWithVirtualTerminalAndPreparePlan(t *testing.T) {
	t.Run("should_draw_a_prepared_tree_with_retained_cells", func(t *testing.T) {
		virtual := &virtualOut{}
		engine, err := New(Config{In: strings.NewReader(""), Out: virtual, Mode: screen.Alt, MaxFPS: 200})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		done := make(chan error, 1)
		var prepared atomic.Bool
		go func() {
			done <- engine.Run(staticRoot, Hooks{
				Prepare: func(Frame) PrepareResult {
					if !prepared.Load() {
						return PrepareResult{}
					}
					return PrepareResult{
						Tree:     element.Text{Child: "cached"},
						Rects:    []element.Rect{{X: 0, Y: 0, Width: 1, Height: 1}},
						Retained: []RetainedCells{{Rect: element.Rect{X: 2, Y: 0, Width: 1, Height: 1}, Width: 1, Cells: []renderer.Cell{{Rune: 'r'}}}},
					}
				},
			})
		}()
		time.Sleep(20 * time.Millisecond)
		prepared.Store(true)
		engine.Wake()
		time.Sleep(40 * time.Millisecond)
		engine.RequestQuit()
		engine.Wake()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Run() error = %v, want nil", err)
			}
		case <-time.After(time.Second):
			t.Fatal("Run did not stop")
		}
	})

	t.Run("should_apply_a_color_report_while_a_selection_is_active", func(t *testing.T) {
		virtual := &virtualOut{}
		engine, err := New(Config{In: strings.NewReader(""), Out: virtual, Mode: screen.Alt, MaxFPS: 200})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		started := make(chan struct{})
		engine.SetCompletion(func(count uint64) {
			if count == 1 {
				close(started)
			}
		})
		var selected atomic.Bool
		done := make(chan error, 1)
		go func() {
			done <- engine.Run(staticRoot, Hooks{
				Prepare: func(Frame) PrepareResult {
					if selected.CompareAndSwap(false, true) {
						engine.setSelection(&renderer.Selection{Anchor: element.Point{X: 0}, Focus: element.Point{X: 1}})
					}
					return PrepareResult{}
				},
			})
		}()
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("Run did not draw the first frame")
		}
		engine.colors <- selectionColorReport{kind: selectionBackgroundColor, color: style.Red}
		time.Sleep(30 * time.Millisecond)
		engine.RequestQuit()
		engine.Wake()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Run() error = %v, want nil", err)
			}
		case <-time.After(time.Second):
			t.Fatal("Run did not stop")
		}
	})

	t.Run("should_report_a_start_error_from_Run", func(t *testing.T) {
		engine, err := New(Config{In: strings.NewReader(""), Out: failingVirtual{}, Mode: screen.Alt})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}

		err = engine.Run(staticRoot, Hooks{})

		if err == nil {
			t.Fatal("Run() error = nil, want the start error")
		}
	})

	t.Run("should_write_the_debug_report_when_an_output_terminal_panics", func(t *testing.T) {
		virtual := &virtualOut{}
		engine, err := New(Config{In: strings.NewReader(""), Out: virtual, Mode: screen.Alt, Debug: true})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}

		err = engine.Run(func(Frame) element.Element { panic("debug terminal boom") }, Hooks{})

		var panicErr *PanicError
		if !errors.As(err, &panicErr) {
			t.Fatalf("Run() error = %v, want a PanicError", err)
		}
		if !strings.Contains(virtual.out.String(), "debug terminal boom") {
			t.Fatalf("output = %q, want the debug report", virtual.out.String())
		}
	})
}

func TestWheelOverEngineOwnedScrollView(t *testing.T) {
	t.Run("should_scroll_an_engine_owned_view_with_the_wheel", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		root := func(Frame) element.Element {
			return element.ScrollView{
				Style: element.ScrollStyle{Width: 10, Height: 3},
				Child: column("a", "b", "c", "d", "e"),
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.dispatch(input.Mouse{Kind: input.MouseWheel, Button: input.ButtonWheelDown, X: 1, Y: 1}, Hooks{})

		moved := false
		for _, path := range [][]int{{}, {0}, {0, 0}} {
			if engine.OffsetAt(path) != 0 {
				moved = true
			}
		}
		if !moved {
			t.Fatalf("OffsetAt() stayed 0 on every path, want the wheel to move the engine-owned offset")
		}
	})
}
