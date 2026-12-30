package ranch

import (
	"io"
	"strings"
	"testing"
)

// Contract for the Mount identity cache on Runtime:
// - a pointer component maps to one identity string "<type>:<pointer hex>", so
//   two different components get different identities;
// - a repeat Mount of the same component formats nothing and allocates nothing;
// - the cache is cleared when a run starts, so identities from a previous run
//   are not reused.
func TestMountIdentityCache(t *testing.T) {
	t.Run("should_give_two_components_different_identities", func(t *testing.T) {
		runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		first := componentFunc(func() Element { return Text{Child: "a"} })
		second := componentFunc(func() Element { return Text{Child: "b"} })

		gotFirst := runtime.mountIdentity(first)
		gotSecond := runtime.mountIdentity(second)

		if gotFirst == gotSecond {
			t.Fatalf("mountIdentity() = %q for both components, want distinct identities", gotFirst)
		}
	})

	t.Run("should_not_allocate_when_the_same_component_mounts_again", func(t *testing.T) {
		runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		component := componentFunc(func() Element { return Text{Child: "x"} })
		runtime.mountIdentity(component)

		allocs := testing.AllocsPerRun(100, func() {
			runtime.mountIdentity(component)
		})

		if allocs != 0 {
			t.Fatalf("repeat mountIdentity() allocated %v times, want 0 from the cache", allocs)
		}
	})

	t.Run("should_drop_cached_identities_when_a_run_starts", func(t *testing.T) {
		runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		runtime.mountIdentities = map[uintptr]string{16: "stale"}
		app := componentFunc(func() Element {
			Quit()
			return Text{Child: "x"}
		})

		if err := runtime.Render(app); err != nil {
			t.Fatalf("Render() error = %v, want nil", err)
		}

		if got, ok := runtime.mountIdentities[uintptr(16)]; ok {
			t.Fatalf("mountIdentities[16] = %q after Render, want the stale entry dropped", got)
		}
	})
}
