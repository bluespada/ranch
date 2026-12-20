package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
)

func TestInputSelectionDragUpdatesFocus(t *testing.T) {
	t.Run("should_move_the_selection_focus_when_the_drag_moves_again", func(t *testing.T) {
		var out strings.Builder
		var selected string
		engine := selectionEngine(&out, Config{})
		if err := engine.draw(selectRoot(&selected)); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.dispatch(press(0, 0), Hooks{})
		engine.dispatch(motion(1, 0), Hooks{})
		engine.dispatch(motion(2, 0), Hooks{})
		engine.dispatch(release(2, 0), Hooks{})

		if selected != "hit" {
			t.Fatalf("selected = %q, want hit", selected)
		}
	})
}

func TestAskCursorRowWithoutReaderAndWriteFailure(t *testing.T) {
	t.Run("should_report_unknown_when_no_reader_exists", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{term: renderer.OpenTerminal(nil, &out), reports: make(chan int, 1)}

		row, err := engine.askCursorRow(5 * time.Millisecond)

		if err != nil || row != -1 {
			t.Fatalf("askCursorRow() = %d, %v, want -1, nil", row, err)
		}
	})

	t.Run("should_return_the_write_error_when_the_cursor_query_fails", func(t *testing.T) {
		engine := &Engine{term: renderer.OpenTerminal(nil, failingVirtual{})}

		_, err := engine.askCursorRow(time.Millisecond)

		if err == nil {
			t.Fatal("askCursorRow() error = nil, want the stream error")
		}
	})
}

func TestPrintableKeyAndDeleteEdges(t *testing.T) {
	t.Run("should_use_the_code_as_text_when_the_key_has_no_text", func(t *testing.T) {
		text, ok := printableKey(input.Key{Code: 'a'})

		if !ok || text != "a" {
			t.Fatalf("printableKey() = %q, %v, want a, true", text, ok)
		}
	})

	t.Run("should_reject_a_control_code_without_text", func(t *testing.T) {
		if _, ok := printableKey(input.Key{Code: 0x01}); ok {
			t.Fatal("printableKey(ctrl-a) ok = true, want false")
		}
	})

	t.Run("should_leave_the_value_when_deleting_before_the_start", func(t *testing.T) {
		if got := inputDeleteBefore("abc", 0); got != "abc" {
			t.Fatalf("inputDeleteBefore(0) = %q, want abc", got)
		}
	})

	t.Run("should_leave_the_value_when_deleting_past_the_end", func(t *testing.T) {
		if got := inputDeleteAt("abc", 9); got != "abc" {
			t.Fatalf("inputDeleteAt(9) = %q, want abc", got)
		}
	})
}

func TestFocusedInputLookupArms(t *testing.T) {
	t.Run("should_return_a_focused_pointer_input", func(t *testing.T) {
		field, ok := builtinInput(&element.Input{Value: "x"})

		if !ok || field.Value != "x" {
			t.Fatalf("builtinInput(pointer) = %+v, %v, want x, true", field, ok)
		}
	})

	t.Run("should_find_a_focused_input_inside_a_child", func(t *testing.T) {
		root := element.Node{Children: []element.Node{{Children: []element.Node{{Element: element.Input{Focused: true, Value: "v"}}}}}}

		field, ok := focusedInput(root)

		if !ok || field.Value != "v" {
			t.Fatalf("focusedInput() = %+v, %v, want v, true", field, ok)
		}
	})
}

func TestResizePressedNodeAndSizeClamps(t *testing.T) {
	t.Run("should_report_no_node_when_a_blocker_covers_the_point", func(t *testing.T) {
		root := element.Node{Children: []element.Node{{Element: blockingLayer{}, Rect: element.Rect{Width: 10, Height: 3}}}}

		if _, ok := resizePressedNode(root, element.Point{X: 1, Y: 1}); ok {
			t.Fatal("resizePressedNode() ok = true, want false under a blocker")
		}
	})

	t.Run("should_clamp_width_and_height_to_the_limits", func(t *testing.T) {
		limits := fixedResizeLimits{min: element.Size{Width: 4, Height: 2}, max: element.Size{Width: 8, Height: 6}}
		start := element.Size{Width: 10, Height: 1}

		got := resolvedResizeSize(start, element.ResizeLeft|element.ResizeTop, element.Point{X: -20, Y: -20}, element.Point{}, limits)

		want := element.Size{Width: 8, Height: 6}
		if got != want {
			t.Fatalf("resolvedResizeSize() = %v, want %v", got, want)
		}
		got = resolvedResizeSize(start, element.ResizeRight|element.ResizeBottom, element.Point{X: -10, Y: -10}, element.Point{}, limits)
		want = element.Size{Width: 4, Height: 2}
		if got != want {
			t.Fatalf("resolvedResizeSize() = %v, want %v", got, want)
		}
	})
}

type fixedResizeLimits struct {
	min, max element.Size
}

func (f fixedResizeLimits) ResizeLimits() (element.Size, element.Size) { return f.min, f.max }
func (f fixedResizeLimits) Measure(element.Constraints) element.Size   { return element.Size{} }
func (f fixedResizeLimits) Paint(*element.Painter)                     {}
