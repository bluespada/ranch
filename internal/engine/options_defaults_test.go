package engine

import (
	"io"
	"strings"
	"testing"
)

// TestEngineDefaults pins the zero-value resolution the root Options rely on:
// MaxFPS falls back to 60 and clamps at 240; Mouse/Hover/CtrlCExit pass
// through untouched until ranch.New maps its Disable* opt-outs.
func TestEngineDefaults(t *testing.T) {
	t.Run("zero MaxFPS resolves to the default", func(t *testing.T) {
		eng, err := New(Config{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatal(err)
		}
		if eng.config.MaxFPS != DefaultMaxFPS {
			t.Fatalf("MaxFPS = %d, want %d", eng.config.MaxFPS, DefaultMaxFPS)
		}
	})

	t.Run("negative MaxFPS resolves to the default", func(t *testing.T) {
		eng, err := New(Config{MaxFPS: -5, In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatal(err)
		}
		if eng.config.MaxFPS != DefaultMaxFPS {
			t.Fatalf("MaxFPS = %d, want %d", eng.config.MaxFPS, DefaultMaxFPS)
		}
	})

	t.Run("oversized MaxFPS clamps to 240", func(t *testing.T) {
		eng, err := New(Config{MaxFPS: 10000, In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatal(err)
		}
		if eng.config.MaxFPS != 240 {
			t.Fatalf("MaxFPS = %d, want 240", eng.config.MaxFPS)
		}
	})

	t.Run("explicit flags pass through", func(t *testing.T) {
		eng, err := New(Config{
			CtrlCExit: true, Mouse: true, Hover: true,
			In: strings.NewReader(""), Out: io.Discard,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !eng.config.CtrlCExit || !eng.config.Mouse || !eng.config.Hover {
			t.Fatalf("config = %+v, want all three on", eng.config)
		}
	})

	t.Run("zero config leaves the booleans off (ranch maps Disable* opt-outs)", func(t *testing.T) {
		eng, err := New(Config{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatal(err)
		}
		if eng.config.CtrlCExit || eng.config.Mouse || eng.config.Hover {
			t.Fatalf("zero config booleans = %v/%v/%v, want all false at engine level",
				eng.config.CtrlCExit, eng.config.Mouse, eng.config.Hover)
		}
	})
}
