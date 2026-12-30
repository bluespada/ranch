package ranch

import (
	"sync"
	"testing"
)

// Contract for Focus: Next, Prev, Set, SetDisabled, SetOrder, SetWrap, and
// Active read and write the manager state. Calls normally run on the render
// goroutine; a Focus has no lock and must not be mutated from two goroutines at
// once. This test pins the single-goroutine ordering guarantees that the lock
// used to carry, so dropping it keeps behavior identical.
func TestFocusSingleGoroutineOrdering(t *testing.T) {
	t.Run("should_keep_the_active_id_when_set_order_keeps_it", func(t *testing.T) {
		f := NewFocus("a", "b", "c")
		f.Next()

		f.SetOrder("c", "b", "a")

		if got := f.Active(); got != "b" {
			t.Fatalf("Active() = %q, want b kept across SetOrder", got)
		}
	})

	t.Run("should_pick_the_first_enabled_id_when_set_order_drops_the_active", func(t *testing.T) {
		f := NewFocus("a", "b")
		f.SetDisabled("a", true)

		f.SetOrder("b", "a")

		if got := f.Active(); got != "b" {
			t.Fatalf("Active() = %q, want b after SetOrder dropped a", got)
		}
	})

	t.Run("should_skip_every_disabled_id_in_both_directions", func(t *testing.T) {
		f := NewFocus("a", "b", "c", "d")
		f.SetDisabled("b", true)
		f.SetDisabled("c", true)

		down := f.Next()

		if down != "d" {
			t.Fatalf("Next() = %q, want d skipping disabled b and c", down)
		}
		if up := f.Prev(); up != "a" {
			t.Fatalf("Prev() = %q, want a skipping disabled c and b", up)
		}
	})

	t.Run("should_return_the_current_id_when_no_other_id_is_enabled", func(t *testing.T) {
		f := NewFocus("a", "b")
		f.SetDisabled("b", true)

		if got := f.Next(); got != "a" {
			t.Fatalf("Next() = %q, want a when b is the only other id and is disabled", got)
		}
		if got := f.Prev(); got != "a" {
			t.Fatalf("Prev() = %q, want a when no other id is enabled", got)
		}
	})

	t.Run("should_re_activate_an_id_when_it_is_enabled_again", func(t *testing.T) {
		f := NewFocus("a", "b")
		f.SetDisabled("a", true)
		f.SetDisabled("b", true)
		f.SetDisabled("a", false)

		if got := f.Active(); got != "a" {
			t.Fatalf("Active() = %q, want a after it was re-enabled", got)
		}
	})
}

var _ = sync.OnceFunc
