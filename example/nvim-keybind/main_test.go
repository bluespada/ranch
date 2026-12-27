package main

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/rentest"
)

func TestNvimKeybind(t *testing.T) {
	t.Run("should_toggle_the_native_cursor_on_ctrl_space", func(t *testing.T) {
		app := NewApp()
		if !app.OnKey(ranch.Key{Code: ranch.KeySpace, Mods: ranch.ModCtrl}) {
			t.Fatal("Ctrl+Space was not handled")
		}
		if !app.Store.Get().Native {
			t.Fatal("Native = false, want true after Ctrl+Space")
		}
	})

	t.Run("should_move_insert_and_show_line_numbers", func(t *testing.T) {
		app := NewApp()
		h := rentest.Render(t, app, rentest.Size{Width: 70, Height: 18})
		defer h.Close()

		text := h.Text()
		if !strings.Contains(text, "1") || !strings.Contains(text, "NORMAL") {
			t.Fatalf("Text() = %q, want line numbers and normal mode", text)
		}
		h.Type("j")
		if !strings.Contains(h.Text(), "ln 2") {
			t.Fatalf("Text() after j = %q, want the cursor on line 2", h.Text())
		}
		h.Type("l")
		if !strings.Contains(h.Text(), "col 2") {
			t.Fatalf("Text() after l = %q, want the cursor on column 2", h.Text())
		}
		h.Type("i")
		if !strings.Contains(h.Text(), "INSERT") {
			t.Fatalf("Text() after i = %q, want insert mode", h.Text())
		}
		h.Type("X")
		if !strings.Contains(app.Store.Get().Value, "X") {
			t.Fatalf("Value = %q, want the inserted rune", app.Store.Get().Value)
		}
		h.Key(ranch.KeyEsc)
		if !h.WaitText("NORMAL") {
			t.Fatalf("Text() after Esc = %q, want normal mode", h.Text())
		}
	})

	t.Run("should_keep_normal_mode_keys_from_inserting_text", func(t *testing.T) {
		app := NewApp()
		before := app.Store.Get().Value
		h := rentest.Render(t, app, rentest.Size{Width: 70, Height: 18})
		defer h.Close()

		h.Type("jklh0$")
		if got := app.Store.Get().Value; got != before {
			t.Fatalf("Value = %q, want normal mode keys to leave the text unchanged", got)
		}
	})

	t.Run("should_keep_esc_as_a_mode_switch_in_normal_mode", func(t *testing.T) {
		app := NewApp()
		h := rentest.Render(t, app, rentest.Size{Width: 70, Height: 18})
		defer h.Close()

		h.Key(ranch.KeyEsc)
		h.Type("l")
		if !h.WaitText("col 2") {
			t.Fatalf("Text() = %q, want the editor still running after Esc in normal mode", h.Text())
		}
	})
}
