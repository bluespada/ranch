package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
	"github.com/bluespada/ranch/pkg/style"
)

// selectionEngine returns an engine drawing onto a 12 by 3 alternate screen, so a test
// can send pointer events and read the selection back.
func selectionEngine(out *strings.Builder, config Config) *Engine {
	engine := &Engine{
		term:   renderer.OpenTerminal(nil, out),
		state:  state.New(screen.Alt, 12, 3),
		front:  renderer.NewBuffer(12, 3),
		back:   renderer.NewBuffer(12, 3),
		config: config,
	}
	engine.writer = renderer.NewWriter(engine.term.Writer(), false)
	return engine
}

// textRoot draws "hit" at the top left corner.
func textRoot(clicks *int) func(Frame) element.Element {
	return func(Frame) element.Element {
		return element.Text{Child: "hit", OnClick: func() { *clicks++ }}
	}
}

// selectRoot draws "hit" at the top left corner and records the text passed to
// OnSelect.
func selectRoot(selected *string) func(Frame) element.Element {
	return func(Frame) element.Element {
		return element.Text{Child: "hit", OnSelect: func(text string) { *selected = text }}
	}
}

// selectClickRoot draws "hit" with both selection and click handlers.
func selectClickRoot(selected *string, clicks *int) func(Frame) element.Element {
	return func(Frame) element.Element {
		return element.Text{
			Child:    "hit",
			OnSelect: func(text string) { *selected = text },
			OnClick:  func() { *clicks++ },
		}
	}
}

func press(x, y int) input.Mouse {
	return input.Mouse{Kind: input.MouseClick, Button: input.ButtonLeft, X: x, Y: y}
}

func motion(x, y int) input.Mouse {
	return input.Mouse{Kind: input.MouseMotion, Button: input.ButtonLeft, X: x, Y: y}
}

func release(x, y int) input.Mouse {
	return input.Mouse{Kind: input.MouseRelease, Button: input.ButtonLeft, X: x, Y: y}
}

func TestMouseSelection(t *testing.T) {
	t.Run("should_run_the_handler_when_the_press_ends_without_moving", func(t *testing.T) {
		var out strings.Builder
		var clicks int
		engine := selectionEngine(&out, Config{})
		drawErr := engine.draw(textRoot(&clicks))

		engine.dispatch(press(1, 0), Hooks{})
		engine.dispatch(release(1, 0), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if clicks != 1 {
			t.Fatalf("clicks = %d, want 1", clicks)
		}
		if got := engine.SelectedText(); got != "" {
			t.Fatalf("SelectedText() = %q, want no selection", got)
		}
	})

	t.Run("should_select_text_instead_of_clicking_when_the_press_moves", func(t *testing.T) {
		var out strings.Builder
		var selected string
		var clicks int
		engine := selectionEngine(&out, Config{})
		drawErr := engine.draw(selectClickRoot(&selected, &clicks))

		engine.dispatch(press(0, 0), Hooks{})
		engine.dispatch(motion(2, 0), Hooks{})
		engine.dispatch(release(2, 0), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if clicks != 0 {
			t.Fatalf("clicks = %d, want 0", clicks)
		}
		if selected != "hit" {
			t.Fatalf("selection = %q, want %q", selected, "hit")
		}
		if got := engine.SelectedText(); got != "" {
			t.Fatalf("SelectedText() = %q, want empty after release", got)
		}
	})

	t.Run("should_not_select_before_the_pointer_moves", func(t *testing.T) {
		var out strings.Builder
		var selected string
		var clicks int
		engine := selectionEngine(&out, Config{})
		root := selectClickRoot(&selected, &clicks)
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(0, 0), Hooks{})
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if got := engine.front.Cell(0, 0).Style.Attrs; got != 0 {
			t.Fatalf("cell(0,0) attrs = %v, want none before the pointer moves", got)
		}
		if got := engine.SelectedText(); got != "" {
			t.Fatalf("SelectedText() = %q, want no selection before the pointer moves", got)
		}
		engine.dispatch(release(0, 0), Hooks{})

		if clicks != 1 {
			t.Fatalf("clicks = %d, want 1", clicks)
		}
		if selected != "" {
			t.Fatalf("selection = %q, want no selection", selected)
		}
	})

	t.Run("should_not_start_a_selection_on_motion_inside_the_pressed_cell", func(t *testing.T) {
		var out strings.Builder
		var selected string
		var clicks int
		engine := selectionEngine(&out, Config{})
		root := selectClickRoot(&selected, &clicks)
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(0, 0), Hooks{})
		engine.dispatch(motion(0, 0), Hooks{})
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if got := engine.front.Cell(0, 0).Style.Attrs; got != 0 {
			t.Fatalf("cell(0,0) attrs = %v, want none while the pointer stays on the cell", got)
		}
		engine.dispatch(release(0, 0), Hooks{})

		if clicks != 1 {
			t.Fatalf("clicks = %d, want 1", clicks)
		}
	})

	t.Run("should_not_select_a_clickable_element_without_a_selection_handler", func(t *testing.T) {
		var out strings.Builder
		var clicks int
		engine := selectionEngine(&out, Config{})
		root := textRoot(&clicks)
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(0, 0), Hooks{})
		engine.dispatch(motion(2, 0), Hooks{})
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if got := engine.front.Cell(0, 0).Style.Attrs; got != 0 {
			t.Fatalf("cell(0,0) attrs = %v, want none without a selection handler", got)
		}
		if got := engine.SelectedText(); got != "" {
			t.Fatalf("SelectedText() = %q, want no selection", got)
		}
		engine.dispatch(release(2, 0), Hooks{})

		if clicks != 0 {
			t.Fatalf("clicks = %d, want 0 after a drag", clicks)
		}
	})

	t.Run("should_not_start_a_selection_on_an_untouched_cell", func(t *testing.T) {
		var out strings.Builder
		var selected string
		engine := selectionEngine(&out, Config{})
		root := selectRoot(&selected)
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(11, 2), Hooks{})
		engine.dispatch(motion(10, 2), Hooks{})
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if got := engine.SelectedText(); got != "" {
			t.Fatalf("SelectedText() = %q, want no selection on an untouched cell", got)
		}
		engine.dispatch(release(10, 2), Hooks{})

		if selected != "" {
			t.Fatalf("selection = %q, want no selection", selected)
		}
	})

	t.Run("should_clear_the_highlight_on_the_frame_after_release", func(t *testing.T) {
		var out strings.Builder
		var selected string
		engine := selectionEngine(&out, Config{})
		root := selectRoot(&selected)
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(0, 0), Hooks{})
		engine.dispatch(motion(1, 0), Hooks{})
		engine.dispatch(release(1, 0), Hooks{})
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		if got := engine.front.Cell(0, 0).Style.Attrs; got != 0 {
			t.Fatalf("cell(0,0) attrs = %v, want none after release", got)
		}
		if got := engine.front.Cell(1, 0).Style.Attrs; got != 0 {
			t.Fatalf("cell(1,0) attrs = %v, want none after release", got)
		}
	})

	t.Run("should_highlight_the_selected_cells_on_the_next_frame", func(t *testing.T) {
		var out strings.Builder
		var selected string
		var clicks int
		engine := selectionEngine(&out, Config{})
		root := selectClickRoot(&selected, &clicks)
		firstErr := engine.draw(root)

		engine.dispatch(press(0, 0), Hooks{})
		engine.dispatch(motion(1, 0), Hooks{})
		secondErr := engine.draw(root)

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		if got := engine.front.Cell(0, 0).Style.Attrs; got != style.Reverse {
			t.Fatalf("cell(0,0) attrs = %v, want reverse", got)
		}
		if got := engine.front.Cell(1, 0).Style.Attrs; got != style.Reverse {
			t.Fatalf("cell(1,0) attrs = %v, want reverse", got)
		}
		if got := engine.front.Cell(2, 0).Style.Attrs; got != 0 {
			t.Fatalf("cell(2,0) attrs = %v, want none", got)
		}
	})

	t.Run("should_ignore_a_drag_when_no_press_started_it", func(t *testing.T) {
		var out strings.Builder
		var clicks int
		engine := selectionEngine(&out, Config{})
		drawErr := engine.draw(textRoot(&clicks))

		engine.dispatch(motion(2, 0), Hooks{})
		engine.dispatch(release(2, 0), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if got := engine.SelectedText(); got != "" {
			t.Fatalf("SelectedText() = %q, want no selection", got)
		}
		if clicks != 0 {
			t.Fatalf("clicks = %d, want 0", clicks)
		}
	})

	t.Run("should_ignore_a_press_outside_the_frame", func(t *testing.T) {
		var out strings.Builder
		var clicks int
		engine := selectionEngine(&out, Config{})
		drawErr := engine.draw(textRoot(&clicks))

		engine.dispatch(press(20, 0), Hooks{})
		engine.dispatch(release(20, 0), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if clicks != 0 {
			t.Fatalf("clicks = %d, want 0", clicks)
		}
		if got := engine.SelectedText(); got != "" {
			t.Fatalf("SelectedText() = %q, want no selection", got)
		}
	})
}

func TestOnSelect(t *testing.T) {
	t.Run("should_pass_the_selected_text_when_the_drag_ends", func(t *testing.T) {
		var out strings.Builder
		var selected string
		engine := selectionEngine(&out, Config{})
		drawErr := engine.draw(selectRoot(&selected))

		engine.dispatch(press(0, 0), Hooks{})
		engine.dispatch(motion(2, 0), Hooks{})
		engine.dispatch(release(2, 0), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if selected != "hit" {
			t.Fatalf("selection = %q, want %q", selected, "hit")
		}
	})

	t.Run("should_not_call_the_handler_when_the_press_ends_without_moving", func(t *testing.T) {
		var out strings.Builder
		var selected string
		engine := selectionEngine(&out, Config{})
		drawErr := engine.draw(selectRoot(&selected))

		engine.dispatch(press(1, 0), Hooks{})
		engine.dispatch(release(1, 0), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if selected != "" {
			t.Fatalf("selection = %q, want no call", selected)
		}
	})

	t.Run("should_bubble_to_the_parent_when_the_child_has_no_handler", func(t *testing.T) {
		var out strings.Builder
		var selected string
		engine := selectionEngine(&out, Config{})
		drawErr := engine.draw(func(Frame) element.Element {
			return element.Box{
				Style:    element.BoxStyle{Background: style.Blue},
				OnSelect: func(text string) { selected = text },
				Children: []element.Element{element.Text{Child: "hit"}},
			}
		})

		engine.dispatch(press(0, 0), Hooks{})
		engine.dispatch(motion(2, 0), Hooks{})
		engine.dispatch(release(2, 0), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if selected != "hit" {
			t.Fatalf("selection = %q, want %q", selected, "hit")
		}
	})

	t.Run("should_select_a_transparent_row_box_from_its_text_child", func(t *testing.T) {
		var out strings.Builder
		var selected string
		engine := selectionEngine(&out, Config{})
		root := func(Frame) element.Element {
			return element.Box{
				Children: []element.Element{
					element.Box{
						OnSelect: func(text string) { selected = text },
						Children: []element.Element{element.Text{Child: "hit"}},
					},
				},
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(0, 0), Hooks{})
		engine.dispatch(motion(2, 0), Hooks{})
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if got := engine.front.Cell(0, 0).Style.Attrs; got != style.Reverse {
			t.Fatalf("cell(0,0) attrs = %v, want reverse during the drag", got)
		}
		engine.dispatch(release(2, 0), Hooks{})

		if selected != "hit" {
			t.Fatalf("selection = %q, want %q", selected, "hit")
		}
	})

	t.Run("should_limit_the_selection_to_the_element_that_owns_on_select", func(t *testing.T) {
		var out strings.Builder
		var selected string
		engine := selectionEngine(&out, Config{})
		root := func(Frame) element.Element {
			return element.Box{
				Style: element.BoxStyle{Flex: element.StyleFlexRow},
				Children: []element.Element{
					element.Box{
						Style:    element.BoxStyle{Width: 3, Height: 1},
						OnSelect: func(text string) { selected = text },
						Children: []element.Element{element.Text{Child: "hit"}},
					},
					element.Text{Child: "other"},
				},
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		engine.dispatch(press(0, 0), Hooks{})
		engine.dispatch(motion(7, 0), Hooks{})
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if got := engine.front.Cell(2, 0).Style.Attrs; got != style.Reverse {
			t.Fatalf("cell(2,0) attrs = %v, want reverse inside the owning element", got)
		}
		if got := engine.front.Cell(3, 0).Style.Attrs; got != 0 {
			t.Fatalf("cell(3,0) attrs = %v, want none outside the owning element", got)
		}
		engine.dispatch(release(7, 0), Hooks{})

		if selected != "hit" {
			t.Fatalf("selection = %q, want %q limited to the owning element", selected, "hit")
		}
	})
}
