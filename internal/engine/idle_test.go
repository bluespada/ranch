package engine

import (
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluespada/ranch/pkg/element"
)

func TestPhase2IdleLoop(t *testing.T) {
	t.Run("should_not_render_again_while_idle_without_bound_state", func(t *testing.T) {
		harness := startLoop(t, Config{MaxFPS: 1000}, false, staticRoot)
		defer harness.stop(t)

		time.Sleep(40 * time.Millisecond)

		if got := harness.renders.Load(); got != 1 {
			t.Fatalf("renders = %d, want 1 with no idle ticker", got)
		}
	})

	t.Run("should_wake_an_idle_loop_on_request_quit", func(t *testing.T) {
		engine, err := New(Config{MaxFPS: 200, In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		var renders atomic.Int64
		done := make(chan error, 1)
		go func() {
			done <- engine.Run(func(Frame) element.Element {
				renders.Add(1)
				return element.Text{Child: "x"}
			}, Hooks{})
		}()
		waitIdleRenders(t, &renders, 1, time.Second)
		time.Sleep(20 * time.Millisecond)
		engine.RequestQuit()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
		case <-time.After(time.Second):
			t.Fatal("RequestQuit did not wake the idle loop")
		}
	})

	t.Run("should_stop_scheduling_after_an_animation_settles", func(t *testing.T) {
		engine, err := New(Config{MaxFPS: 200, In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		var active atomic.Bool
		active.Store(true)
		var renders atomic.Int64
		done := make(chan error, 1)
		go func() {
			done <- engine.Run(func(Frame) element.Element {
				renders.Add(1)
				return element.Text{Child: "x"}
			}, Hooks{Animating: active.Load})
		}()
		defer func() {
			engine.state.RequestQuit()
			engine.Wake()
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("Run() error = %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("Run did not stop")
			}
		}()
		waitIdleRenders(t, &renders, 3, time.Second)
		active.Store(false)
		engine.Wake()
		waitIdleRenders(t, &renders, 4, time.Second)
		settled := renders.Load()
		time.Sleep(60 * time.Millisecond)
		if got := renders.Load(); got != settled {
			t.Fatalf("renders = %d after settling, want %d", got, settled)
		}
	})
}

func waitIdleRenders(t *testing.T, renders *atomic.Int64, want int64, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for renders.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("renders = %d, want at least %d", renders.Load(), want)
		}
		time.Sleep(time.Millisecond)
	}
}
