package main

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/rentest"
)

func TestRentestDemo(t *testing.T) {
	t.Run("should_activate_the_focused_button_with_enter", func(t *testing.T) {
		h := rentest.Render(t, NewApp(), rentest.Size{Width: 44, Height: 12})
		defer h.Close()
		h.Key(ranch.KeyEnter)
		if !h.WaitText("count: 1") {
			t.Fatalf("Text() = %q, want count: 1", h.Text())
		}
		if got := h.Cell(2, 1); got != "c" {
			t.Fatalf("Cell(2,1) = %q, want c", got)
		}
	})

	t.Run("should_move_focus_with_tab_and_shift_tab", func(t *testing.T) {
		h := rentest.Render(t, NewApp(), rentest.Size{Width: 44, Height: 12})
		defer h.Close()
		h.Press(ranch.Key{Code: ranch.KeyTab})
		h.Press(ranch.Key{Code: ranch.KeyEnter})
		if !h.WaitText("count: 0") {
			t.Fatalf("Text() after decrement = %q, want count: 0", h.Text())
		}
		h.Press(ranch.Key{Code: ranch.KeyTab, Mods: ranch.ModShift})
		h.Press(ranch.Key{Code: ranch.KeyEnter})
		if !h.WaitText("count: 1") {
			t.Fatalf("Text() after increment = %q, want count: 1", h.Text())
		}
	})

	t.Run("should_scroll_the_list_with_the_wheel", func(t *testing.T) {
		app := NewApp()
		h := rentest.Render(t, app, rentest.Size{Width: 44, Height: 12})
		defer h.Close()
		h.WheelAt(3, 4, 1)
		if !h.WaitFor(func() bool { return app.Offset.Get() > 0 }) {
			t.Fatalf("Offset() = %d, want a positive offset after the wheel", app.Offset.Get())
		}
	})

	t.Run("should_match_the_initial_golden_screen", func(t *testing.T) {
		h := rentest.Render(t, NewApp(), rentest.Size{Width: 44, Height: 12})
		defer h.Close()
		rentest.AssertGolden(t, "demo", h.Text())
	})

	t.Run("should_show_lines_padded_to_width", func(t *testing.T) {
		h := rentest.Render(t, NewApp(), rentest.Size{Width: 44, Height: 12})
		defer h.Close()
		lines := h.Lines()
		if len(lines) != 12 {
			t.Fatalf("Lines() rows = %d, want 12", len(lines))
		}
		if got := h.Cell(43, 0); got != "┐" {
			t.Fatalf("Cell(43,0) = %q, want the top-right corner", got)
		}
		if !strings.Contains(h.Text(), "row 01") {
			t.Fatalf("Text() = %q, want row 01", h.Text())
		}
	})
}
