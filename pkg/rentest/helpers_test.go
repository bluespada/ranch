package rentest_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/rentest"
)

type hoverApp struct {
	store *ranch.Store[string]
}

func (a *hoverApp) Render() ranch.Element {
	return ranch.PointerRegion{
		Child:   ranch.Text{Child: ranch.Use(a.store, func(v *string) string { return *v })},
		OnHover: func(p ranch.Point) { a.store.Set("hover " + string(rune('0'+p.X))) },
		OnLeave: func() { a.store.Set("left") },
	}
}

func TestRentestHelpers(t *testing.T) {
	t.Run("should_read_lines_cells_size_and_frames", func(t *testing.T) {
		h := rentest.Render(t, ranch.Text{Child: "abc"}, rentest.Size{Width: 5, Height: 2})
		defer h.Close()
		if got := h.Lines()[0]; got != "abc  " {
			t.Fatalf("Lines()[0] = %q, want abc padded to width", got)
		}
		if got := h.Cell(0, 0); got != "a" {
			t.Fatalf("Cell(0,0) = %q, want a", got)
		}
		if got := h.Cell(4, 0); got != " " {
			t.Fatalf("Cell(4,0) = %q, want a space", got)
		}
		if got := h.Size(); got != (rentest.Size{Width: 5, Height: 2}) {
			t.Fatalf("Size() = %v, want 5x2", got)
		}
		if h.Frames() == 0 {
			t.Fatal("Frames() = 0, want at least one frame")
		}
	})

	t.Run("should_wait_for_text_and_predicates", func(t *testing.T) {
		h := rentest.Render(t, ranch.Text{Child: "ready"}, rentest.Size{Width: 8, Height: 2})
		defer h.Close()
		h.Wait()
		if !h.WaitFor(func() bool { return strings.Contains(h.Text(), "ready") }) {
			t.Fatal("WaitFor did not see ready")
		}
		if !h.WaitText("ready") {
			t.Fatal("WaitText did not see ready")
		}
	})

	t.Run("should_press_keys_with_modifiers", func(t *testing.T) {
		app := componentFunc(func() ranch.Element {
			return ranch.Text{Child: "k"}
		})
		h := rentest.Render(t, app, rentest.Size{Width: 8, Height: 2})
		defer h.Close()
		h.Press(ranch.Key{Code: ranch.KeyTab, Mods: ranch.ModShift})
		h.Press(ranch.Key{Code: ranch.KeyA, Mods: ranch.ModCtrl})
	})

	t.Run("should_send_wheel_hover_and_release", func(t *testing.T) {
		h := rentest.Render(t, &hoverApp{store: ranch.NewStore("start")}, rentest.Size{Width: 8, Height: 2})
		defer h.Close()
		h.Hover(2, 0)
		if !h.WaitText("hover 2") {
			t.Fatalf("Text() = %q, want hover 2", h.Text())
		}
		h.Hover(20, 0)
		if !h.WaitText("left") {
			t.Fatalf("Text() = %q, want left after the pointer leaves", h.Text())
		}
		h.Wheel(1)
		h.WheelAt(1, 0, -1)
		h.Release(1, 0)
	})
}
