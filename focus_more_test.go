package ranch

import "testing"

func TestFocusCoverage(t *testing.T) {
	t.Run("should_return_empty_values_from_nil_receivers", func(t *testing.T) {
		var f *Focus
		if f.Store() != nil {
			t.Fatal("nil Store() != nil")
		}
		if f.Use() != "" {
			t.Fatalf("nil Use() = %q, want empty", f.Use())
		}
		f.SetOrder("a")
		f.SetDisabled("a", true)
		f.SetWrap(false)
		if f.Active() != "" {
			t.Fatalf("nil Active() = %q, want empty", f.Active())
		}
		if f.Set("a") {
			t.Fatal("nil Set() = true, want false")
		}
		if f.Next() != "" || f.Prev() != "" {
			t.Fatal("nil Next/Prev should return empty")
		}
		if f.HandleKey(Key{Code: KeyTab}) {
			t.Fatal("nil HandleKey() = true, want false")
		}
	})

	t.Run("should_read_the_active_id_through_use", func(t *testing.T) {
		f := NewFocus("a", "b")
		session := beginFrame(Env{})
		defer endFrame()
		_ = session
		if got := f.Use(); got != "a" {
			t.Fatalf("Use() = %q, want a", got)
		}
	})

	t.Run("should_enable_a_disabled_id_again", func(t *testing.T) {
		f := NewFocus("a", "b")
		f.SetDisabled("b", true)
		f.SetDisabled("b", false)
		if got := f.Next(); got != "b" {
			t.Fatalf("Next() after enabling b = %q, want b", got)
		}
	})

	t.Run("should_ignore_non_tab_keys", func(t *testing.T) {
		f := NewFocus("a", "b")
		if f.HandleKey(Key{Code: KeyDown}) {
			t.Fatal("HandleKey(Down) = true, want false")
		}
	})

	t.Run("should_select_the_first_enabled_id_when_none_is_active", func(t *testing.T) {
		f := NewFocus("a", "b")
		f.active.Set("")
		if got := f.Next(); got != "a" {
			t.Fatalf("Next() with no active = %q, want a", got)
		}
	})

	t.Run("should_leave_active_empty_when_every_id_is_disabled", func(t *testing.T) {
		f := NewFocus("a", "b")
		f.SetDisabled("a", true)
		f.SetDisabled("b", true)
		if got := f.Active(); got != "" {
			t.Fatalf("Active() = %q, want empty when all are disabled", got)
		}
	})

	t.Run("should_report_no_change_when_setting_the_active_id", func(t *testing.T) {
		f := NewFocus("a", "b")
		if f.Set("a") {
			t.Fatal("Set(a) = true, want false when a is already active")
		}
	})
}
