package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

func hoverEngine(out *strings.Builder, config Config) *Engine {
	engine := &Engine{
		term:   renderer.OpenTerminal(nil, out),
		state:  state.New(screen.Alt, 12, 3),
		front:  renderer.NewBuffer(12, 3),
		back:   renderer.NewBuffer(12, 3),
		output: true,
		config: config,
	}
	engine.writer = renderer.NewWriter(engine.term.Writer(), false)
	return engine
}

func hoverRoot(Frame) element.Element {
	return element.Box{
		Style: element.BoxStyle{
			Width:  12,
			Height: 3,
			Border: element.BorderOutline{},
		},
		Resize:   element.ResizeTop | element.ResizeRight | element.ResizeBottom | element.ResizeLeft,
		OnResize: func(element.Size) {},
	}
}

func TestMouseHoverPointer(t *testing.T) {
	t.Run("should_enable_hover_motion_tracking_when_hover_is_set", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})

		if err := engine.enableMouse(); err != nil {
			t.Fatalf("enableMouse() error = %v, want nil", err)
		}
		if err := engine.disableMouse(); err != nil {
			t.Fatalf("disableMouse() error = %v, want nil", err)
		}
		_ = engine.term.Flush()

		got := out.String()
		if !strings.Contains(got, "\x1b[?1003h") {
			t.Fatalf("output = %q, want hover tracking enabled", got)
		}
		if !strings.Contains(got, "\x1b[?1003l") {
			t.Fatalf("output = %q, want hover tracking disabled", got)
		}
	})

	t.Run("should_set_the_resize_pointer_when_hovering_a_vertical_edge", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		if err := engine.draw(hoverRoot); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(motion(11, 1), Hooks{})
		_ = engine.term.Flush()

		if !strings.Contains(out.String(), "\x1b]22;ew-resize\x1b\\") {
			t.Fatalf("output = %q, want the ew-resize pointer", out.String())
		}
	})

	t.Run("should_set_the_resize_pointer_when_hovering_a_horizontal_edge", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		if err := engine.draw(hoverRoot); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(motion(5, 0), Hooks{})
		_ = engine.term.Flush()

		if !strings.Contains(out.String(), "\x1b]22;ns-resize\x1b\\") {
			t.Fatalf("output = %q, want the ns-resize pointer", out.String())
		}
	})

	t.Run("should_set_the_corner_pointer_when_hovering_a_corner", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		if err := engine.draw(hoverRoot); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(motion(11, 0), Hooks{})
		_ = engine.term.Flush()

		if !strings.Contains(out.String(), "\x1b]22;nwse-resize\x1b\\") {
			t.Fatalf("output = %q, want the nwse-resize pointer", out.String())
		}
	})

	t.Run("should_restore_the_default_pointer_away_from_an_edge", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		if err := engine.draw(hoverRoot); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(motion(11, 1), Hooks{})
		before := out.Len()
		engine.dispatch(motion(5, 1), Hooks{})
		_ = engine.term.Flush()

		if !strings.Contains(out.String()[before:], "\x1b]22;default\x1b\\") {
			t.Fatalf("output = %q, want the default pointer restored", out.String()[before:])
		}
	})

	t.Run("should_set_the_pointer_hand_when_hovering_a_clickable_element", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		clickable := func(Frame) element.Element {
			return element.Text{Child: "click me", OnClick: func() {}}
		}
		if err := engine.draw(clickable); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		engine.dispatch(motion(1, 0), Hooks{})
		_ = engine.term.Flush()
		if !strings.Contains(out.String(), "\x1b]22;pointer\x1b\\") {
			t.Fatalf("output = %q, want the pointer hand", out.String())
		}
	})

	t.Run("should_set_the_text_pointer_when_hovering_an_input", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		field := func(Frame) element.Element {
			return element.Input{Value: "abc"}
		}
		if err := engine.draw(field); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		engine.dispatch(motion(1, 0), Hooks{})
		_ = engine.term.Flush()
		if !strings.Contains(out.String(), "\x1b]22;text\x1b\\") {
			t.Fatalf("output = %q, want the text pointer", out.String())
		}
	})

	t.Run("should_restore_the_default_pointer_on_stop", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		if err := engine.draw(hoverRoot); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		engine.dispatch(motion(11, 1), Hooks{})
		_ = engine.term.Flush()
		before := out.Len()

		engine.stop()

		if !strings.Contains(out.String()[before:], "\x1b]22;default\x1b\\") {
			t.Fatalf("output = %q, want the default pointer on stop", out.String()[before:])
		}
	})
}
