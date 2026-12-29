package ranch

import (
	"io"
	"strings"
	"testing"
)

func TestMountKeysClearOnRenderStart(t *testing.T) {
	t.Run("should_drop_cached_component_identities_when_a_run_starts", func(t *testing.T) {
		runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		runtime.mountKeys.Store(uintptr(16), "stale")
		app := componentFunc(func() Element {
			Quit()
			return Text{Child: "x"}
		})

		if err := runtime.Render(app); err != nil {
			t.Fatalf("Render() error = %v, want nil", err)
		}

		if _, ok := runtime.mountKeys.Load(uintptr(16)); ok {
			t.Fatal("mountKeys still holds the old identity after Render drove a frame, want cleared")
		}
	})
}
