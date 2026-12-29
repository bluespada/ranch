package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestPointerDrag(t *testing.T) {
	t.Run("should_show_the_grab_pointer_when_hovering_a_drag_region", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		root := func(Frame) element.Element {
			return element.DragRegion{
				Child:       element.Text{Child: "drag"},
				OnDragStart: func(element.DragEvent) {},
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(motion(1, 0), Hooks{})
		_ = engine.term.Flush()

		if !strings.Contains(out.String(), "\x1b]22;grab\x1b\\") {
			t.Fatalf("output = %q, want the grab pointer", out.String())
		}
	})

	t.Run("should_run_drag_callbacks_and_switch_the_pointer", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		var starts, drags, ends int
		var last element.DragEvent
		root := func(Frame) element.Element {
			return element.DragRegion{
				Child:       element.Text{Child: "drag"},
				OnDragStart: func(event element.DragEvent) { starts++; last = event },
				OnDrag:      func(event element.DragEvent) { drags++; last = event },
				OnDragEnd:   func(event element.DragEvent) { ends++; last = event },
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(1, 0), Hooks{})
		_ = engine.term.Flush()
		if !strings.Contains(out.String(), "\x1b]22;grabbing\x1b\\") {
			t.Fatalf("output = %q, want the grabbing pointer", out.String())
		}
		if starts != 1 || drags != 0 || ends != 0 {
			t.Fatalf("callbacks = %d/%d/%d, want 1/0/0", starts, drags, ends)
		}

		before := out.Len()
		engine.dispatch(motion(3, 0), Hooks{})
		if drags != 1 {
			t.Fatalf("drags = %d, want 1", drags)
		}
		if got := last.Delta(); got != (element.Point{X: 2}) {
			t.Fatalf("Delta() = %v, want {2 0}", got)
		}
		if strings.Contains(out.String()[before:], "\x1b]22;") {
			t.Fatalf("motion output = %q, want no pointer change during the drag", out.String()[before:])
		}

		engine.dispatch(release(5, 0), Hooks{})
		_ = engine.term.Flush()
		if ends != 1 {
			t.Fatalf("ends = %d, want 1", ends)
		}
		if got := last.Point; got != (element.Point{X: 5}) {
			t.Fatalf("end point = %v, want {5 0}", got)
		}
		if !strings.Contains(out.String()[before:], "\x1b]22;default\x1b\\") {
			t.Fatalf("release output = %q, want the default pointer away from the region", out.String()[before:])
		}
	})

	t.Run("should_show_the_grab_pointer_again_after_a_drag_ends_over_the_region", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		root := func(Frame) element.Element {
			return element.DragRegion{
				Child:       element.Text{Child: "drag"},
				OnDragStart: func(element.DragEvent) {},
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(1, 0), Hooks{})
		_ = engine.term.Flush()
		before := out.Len()
		engine.dispatch(release(1, 0), Hooks{})
		_ = engine.term.Flush()

		if !strings.Contains(out.String()[before:], "\x1b]22;grab\x1b\\") {
			t.Fatalf("release output = %q, want the grab pointer", out.String()[before:])
		}
	})

	t.Run("should_suppress_click_on_the_child_under_a_drag", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		clicks := 0
		root := func(Frame) element.Element {
			return element.DragRegion{
				Child:       element.Text{Child: "drag", OnClick: func() { clicks++ }},
				OnDragStart: func(element.DragEvent) {},
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(1, 0), Hooks{})
		engine.dispatch(release(1, 0), Hooks{})

		if clicks != 0 {
			t.Fatalf("clicks = %d, want 0 during a drag", clicks)
		}
	})

	t.Run("should_keep_the_last_point_when_the_release_lands_outside_the_frame", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		var end element.DragEvent
		root := func(Frame) element.Element {
			return element.DragRegion{
				Child:       element.Text{Child: "drag"},
				OnDragStart: func(element.DragEvent) {},
				OnDrag:      func(element.DragEvent) {},
				OnDragEnd:   func(event element.DragEvent) { end = event },
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(1, 0), Hooks{})
		engine.dispatch(motion(4, 0), Hooks{})
		engine.dispatch(release(40, 0), Hooks{})

		if got := end.Point; got != (element.Point{X: 4, Y: 0}) {
			t.Fatalf("end point = %v, want the last point in the frame {4 0}", got)
		}
	})

	t.Run("should_end_the_drag_on_a_resize", func(t *testing.T) {
		var out strings.Builder
		engine := hoverEngine(&out, Config{Mouse: true, Hover: true})
		root := func(Frame) element.Element {
			return element.DragRegion{
				Child:       element.Text{Child: "drag"},
				OnDragStart: func(element.DragEvent) {},
				OnDrag:      func(element.DragEvent) {},
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		engine.dispatch(press(1, 0), Hooks{})
		engine.resizeToMode(element.Size{Width: 10, Height: 3})
		if engine.dragActive {
			t.Fatal("dragActive = true after a resize, want false")
		}
	})
}
