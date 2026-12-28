package ranch

import (
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluespada/ranch/pkg/input"
)

// zeroOptionsRuntime proves the zero-Options defaults behaviorally: with an
// empty reader the loop must still start, and Ctrl-C (on by default) quits it.
func TestOptionsDefaults(t *testing.T) {
	t.Run("zero options construct a runtime", func(t *testing.T) {
		runtime, err := New(Options{})
		if err != nil {
			t.Fatalf("New(Options{}) error = %v, want nil", err)
		}
		if runtime == nil {
			t.Fatal("New(Options{}) = nil runtime")
		}
	})

	t.Run("invalid screen mode is rejected", func(t *testing.T) {
		_, err := New(Options{ScreenMode: ScreenMode(128)})
		if !errors.Is(err, ErrScreenMode) {
			t.Fatalf("New() error = %v, want ErrScreenMode", err)
		}
	})

	t.Run("valid screen modes construct", func(t *testing.T) {
		for _, mode := range []ScreenMode{0, InlineRenderer, AltRenderer, InlineRenderer | AltRenderer} {
			if _, err := New(Options{ScreenMode: mode}); err != nil {
				t.Fatalf("New(mode=%d) error = %v, want nil", mode, err)
			}
		}
	})

	t.Run("ctrl-C quits by default and not when disabled", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			disable  bool
			wantQuit bool
		}{
			{"default quits on ctrl-C", false, true},
			{"disabled ignores ctrl-C", true, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				in, writeIn := io.Pipe()
				runtime, err := New(Options{In: in, Out: io.Discard, DisableCtrlCExit: tc.disable})
				if err != nil {
					t.Fatal(err)
				}
				done := make(chan error, 1)
				go func() { done <- runtime.Render(Text{Child: "x"}) }()
				deadline := time.Now().Add(2 * time.Second)
				for runtime.Frames() == 0 && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
				if runtime.Frames() == 0 {
					t.Fatal("runtime never drew a frame")
				}
				go func() { _, _ = writeIn.Write([]byte{3}) }() // Ctrl-C
				select {
				case err := <-done:
					if !tc.wantQuit {
						t.Fatalf("loop exited on ctrl-C despite DisableCtrlCExit: %v", err)
					}
				case <-time.After(500 * time.Millisecond):
					if tc.wantQuit {
						t.Fatal("loop did not exit on ctrl-C by default")
					}
					runtime.Quit()
					if err := <-done; err != nil {
						t.Fatalf("Render() error = %v", err)
					}
				}
				_ = writeIn.Close()
			})
		}
	})

	t.Run("mouse is on by default so clicks dispatch", func(t *testing.T) {
		var clicks atomic.Int32
		app := componentFunc(func() Element {
			return Text{Child: "hit", OnClick: func() { clicks.Add(1) }}
		})
		in, writeIn := io.Pipe()
		defer func() { _ = writeIn.Close() }()
		runtime, err := New(Options{In: in, Out: io.Discard})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- runtime.Render(app) }()
		deadline := time.Now().Add(2 * time.Second)
		for runtime.Frames() == 0 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		// SGR mouse press+release at (0,0).
		go func() {
			_, _ = writeIn.Write([]byte("\x1b[<0;1;1M"))
			_, _ = writeIn.Write([]byte("\x1b[<0;1;1m"))
		}()
		clickDeadline := time.Now().Add(2 * time.Second)
		for clicks.Load() == 0 && time.Now().Before(clickDeadline) {
			time.Sleep(time.Millisecond)
		}
		runtime.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
		if got := clicks.Load(); got != 1 {
			t.Fatalf("clicks = %d, want 1 with mouse on by default", got)
		}
	})

	t.Run("nil runtime methods are safe", func(t *testing.T) {
		var runtime *Runtime
		runtime.Quit()
		if runtime.Frames() != 0 {
			t.Fatal("nil Frames() != 0")
		}
		runtime.Wake()
		runtime.NotifyResize()
		runtime.ScrollBy(1)
		if got := runtime.SelectedText(); got != "" {
			t.Fatalf("nil SelectedText() = %q, want empty", got)
		}
	})

	t.Run("Quit with no running loop is a no-op", func(t *testing.T) {
		previous := activeRuntime.Load()
		activeRuntime.Store(nil)
		defer activeRuntime.Store(previous)
		Quit() // must not panic
	})

	_ = input.KeyPress // key kinds are exercised through real input in engine tests
}
