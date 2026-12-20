package ranch

import "testing"

func TestFocus(t *testing.T) {
	t.Run("should_activate_the_first_id_when_created", func(t *testing.T) {
		f := NewFocus("a", "b", "c")
		if got := f.Active(); got != "a" {
			t.Fatalf("Active() = %q, want a", got)
		}
	})

	t.Run("should_wrap_forward_and_backward", func(t *testing.T) {
		f := NewFocus("a", "b", "c")
		f.Next()
		f.Next()
		if got := f.Next(); got != "a" {
			t.Fatalf("Next() at end = %q, want a", got)
		}
		if got := f.Prev(); got != "c" {
			t.Fatalf("Prev() at start = %q, want c", got)
		}
	})

	t.Run("should_skip_disabled_ids", func(t *testing.T) {
		f := NewFocus("a", "b", "c")
		f.SetDisabled("b", true)
		if got := f.Next(); got != "c" {
			t.Fatalf("Next() with b disabled = %q, want c", got)
		}
	})

	t.Run("should_move_off_a_disabled_active_id", func(t *testing.T) {
		f := NewFocus("a", "b")
		f.SetDisabled("a", true)
		if got := f.Active(); got != "b" {
			t.Fatalf("Active() after disabling a = %q, want b", got)
		}
	})

	t.Run("should_reject_an_unknown_id", func(t *testing.T) {
		f := NewFocus("a")
		if f.Set("missing") {
			t.Fatal("Set(missing) = true, want false")
		}
		if got := f.Active(); got != "a" {
			t.Fatalf("Active() = %q, want a", got)
		}
	})

	t.Run("should_consume_tab_and_shift_tab", func(t *testing.T) {
		f := NewFocus("a", "b")
		if !f.HandleKey(Key{Code: KeyTab}) {
			t.Fatal("HandleKey(Tab) = false, want true")
		}
		if got := f.Active(); got != "b" {
			t.Fatalf("Active() after Tab = %q, want b", got)
		}
		if !f.HandleKey(Key{Code: KeyTab, Mods: ModShift}) {
			t.Fatal("HandleKey(Shift+Tab) = false, want true")
		}
		if got := f.Active(); got != "a" {
			t.Fatalf("Active() after Shift+Tab = %q, want a", got)
		}
	})

	t.Run("should_stop_at_the_ends_when_wrap_is_off", func(t *testing.T) {
		f := NewFocus("a", "b")
		f.SetWrap(false)
		f.Next()
		if got := f.Next(); got != "b" {
			t.Fatalf("Next() at end without wrap = %q, want b", got)
		}
	})

	t.Run("should_choose_a_new_active_when_the_order_drops_it", func(t *testing.T) {
		f := NewFocus("a", "b")
		f.SetOrder("b", "c")
		if got := f.Active(); got != "b" {
			t.Fatalf("Active() after SetOrder = %q, want b", got)
		}
	})
}
