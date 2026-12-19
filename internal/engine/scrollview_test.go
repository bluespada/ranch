package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
)

// scrollStore is an application-owned offset store for tests.
type scrollStore struct{ offset int }

func (s *scrollStore) ScrollOffsetValue() int { return s.offset }
func (s *scrollStore) ScrollOffsetSet(v int)  { s.offset = v }

func TestScrollViewWheel(t *testing.T) {
	t.Run("routes the wheel to the scroll view under the pointer", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		store := &scrollStore{}
		root := func(Frame) element.Element {
			return element.ScrollView{
				Style: element.ScrollStyle{Width: 10, Height: 3},
				Child: column("a", "b", "c", "d", "e"),
				Store: store,
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		// Wheel-down increases the offset (later rows), wheel-up decreases it.
		// Clamping to the content range happens at paint.
		wheel := func(button input.MouseButton) {
			engine.dispatch(input.Mouse{Kind: input.MouseWheel, Button: button, X: 1, Y: 1}, Hooks{})
		}
		wheel(input.ButtonWheelDown)
		if store.offset != 1 {
			t.Fatalf("offset after wheel-down = %d, want 1", store.offset)
		}
		wheel(input.ButtonWheelDown)
		if store.offset != 2 {
			t.Fatalf("offset after second wheel-down = %d, want 2", store.offset)
		}
		wheel(input.ButtonWheelUp)
		if store.offset != 1 {
			t.Fatalf("offset after wheel-up = %d, want 1", store.offset)
		}
		wheel(input.ButtonWheelUp)
		if store.offset != 0 {
			t.Fatalf("offset after second wheel-up = %d, want 0", store.offset)
		}
		wheel(input.ButtonWheelUp)
		if store.offset != -1 {
			t.Fatalf("offset after wheel-up past the top = %d, want -1 before paint clamp", store.offset)
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("redraw after wheel past top error = %v", err)
		}
		if store.offset != 0 {
			t.Fatalf("offset after paint clamp = %d, want 0", store.offset)
		}
		if engine.scrollOffset != 0 {
			t.Fatalf("scrollOffset = %d, want 0 when the scroll view handled the wheel", engine.scrollOffset)
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("redraw() error = %v", err)
		}
		lines := trimmedLines(engine.front)
		if len(lines) < 3 || lines[0] != "a" {
			t.Fatalf("lines = %v, want first row a after returning to offset 0", lines)
		}
	})

	t.Run("scrolls the alternate screen when no scroll view is under the pointer", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		if err := engine.draw(tenRowFrame); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.dispatch(input.Mouse{Kind: input.MouseWheel, Button: input.ButtonWheelUp, X: 1, Y: 1}, Hooks{})

		if engine.scrollOffset != 1 {
			t.Fatalf("scrollOffset = %d, want 1", engine.scrollOffset)
		}
	})

	t.Run("wheel clamps offset at paint for oversized store values", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		store := &scrollStore{offset: 999}
		root := func(Frame) element.Element {
			return element.ScrollView{
				Style: element.ScrollStyle{Width: 10, Height: 3},
				Child: column("a", "b", "c", "d", "e"),
				Store: store,
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		if store.offset != 2 {
			t.Fatalf("clamped offset = %d, want 2 (5 rows - 3 viewport)", store.offset)
		}
		lines := trimmedLines(engine.front)
		if len(lines) < 3 || lines[0] != "c" {
			t.Fatalf("lines = %v, want first visible row c", lines)
		}
	})
}

func TestScrollViewScrollBarDrag(t *testing.T) {
	scrollRoot := func(store *scrollStore) func(Frame) element.Element {
		return func(Frame) element.Element {
			return element.ScrollView{
				Style: element.ScrollStyle{Width: 10, Height: 3, ScrollBar: element.ScrollBarThin},
				Child: column("a", "b", "c", "d", "e", "f"),
				Store: store,
			}
		}
	}

	t.Run("clicking the scrollbar moves the offset without selecting text", func(t *testing.T) {
		var out strings.Builder
		store := &scrollStore{}
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		root := scrollRoot(store)
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.dispatch(press(9, 1), Hooks{})
		engine.dispatch(release(9, 1), Hooks{})

		if store.offset != 1 {
			t.Fatalf("offset = %d, want 1 (fraction 0.5 of range 3)", store.offset)
		}
		if selected := engine.SelectedText(); selected != "" {
			t.Fatalf("SelectedText() = %q, want no selection", selected)
		}
	})

	t.Run("dragging the scrollbar moves the offset without selecting text", func(t *testing.T) {
		var out strings.Builder
		store := &scrollStore{}
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		root := scrollRoot(store)
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}

		engine.dispatch(press(9, 0), Hooks{})
		engine.dispatch(motion(9, 2), Hooks{})
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		if got := engine.front.Cell(0, 0).Style.Attrs; got != 0 {
			t.Fatalf("cell(0,0) attrs = %v, want none during a scrollbar drag", got)
		}
		engine.dispatch(release(9, 2), Hooks{})

		if store.offset != 3 {
			t.Fatalf("offset = %d, want 3 (fraction 1 of range 3)", store.offset)
		}
		if selected := engine.SelectedText(); selected != "" {
			t.Fatalf("SelectedText() = %q, want no selection", selected)
		}
	})
}
