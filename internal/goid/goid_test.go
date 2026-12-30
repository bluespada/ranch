package goid

import "testing"

// Contract for Current: one opaque identity per goroutine, equal on every call
// from the same goroutine and different across goroutines. Its users shard
// per-goroutine state on it, so equal identities across goroutines would race.
func TestCurrent(t *testing.T) {
	t.Run("should_return_the_same_identity_on_every_call", func(t *testing.T) {
		first := Current()

		second := Current()

		if first != second {
			t.Fatalf("Current() = %x then %x, want the same goroutine identity", first, second)
		}
	})

	t.Run("should_return_different_identities_for_two_goroutines", func(t *testing.T) {
		other := make(chan uintptr)
		go func() { other <- Current() }()

		mine := Current()
		theirs := <-other

		if mine == theirs {
			t.Fatalf("Current() = %x on both goroutines, want distinct identities", mine)
		}
	})
}
