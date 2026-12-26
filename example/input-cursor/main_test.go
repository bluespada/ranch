package main

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/rentest"
)

func TestInputCursorToggle(t *testing.T) {
	t.Run("should_toggle_the_native_cursor_on_ctrl_space", func(t *testing.T) {
		app := NewApp()
		if !app.OnKey(ranch.Key{Code: ranch.KeySpace, Mods: ranch.ModCtrl}) {
			t.Fatal("Ctrl+Space was not handled")
		}
		if !app.Store.Get().Native {
			t.Fatal("Native = false, want true after Ctrl+Space")
		}
		if !app.OnKey(ranch.Key{Code: ranch.KeySpace, Mods: ranch.ModCtrl}) {
			t.Fatal("second Ctrl+Space was not handled")
		}
		if app.Store.Get().Native {
			t.Fatal("Native = true, want false after the second toggle")
		}
	})

	t.Run("should_show_the_cursor_state_and_accept_typing", func(t *testing.T) {
		h := rentest.Render(t, NewApp(), rentest.Size{Width: 52, Height: 10})
		defer h.Close()

		if !strings.Contains(h.Text(), "cursor: painted cell") {
			t.Fatalf("Text() = %q, want the painted cursor state", h.Text())
		}
		h.Type("!")
		if !strings.Contains(h.Text(), "hello!") {
			t.Fatalf("Text() after typing = %q, want hello!", h.Text())
		}
	})
}
