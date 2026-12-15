package engine

import (
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluespada/ranch/pkg/element"
)

func TestEngineAnimating(t *testing.T) {
	t.Run("should_keep_drawing_frames_while_animating_and_go_idle_after", func(t *testing.T) {
		engine, err := New(Config{MaxFPS: 200, In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		engine.EnableWake()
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

		time.Sleep(80 * time.Millisecond)
		rendered := renders.Load()
		if rendered < 3 {
			t.Fatalf("renders = %d, want the loop to keep drawing while animating", rendered)
		}
		active.Store(false)
		time.Sleep(60 * time.Millisecond)
		settled := renders.Load()
		time.Sleep(80 * time.Millisecond)
		if got := renders.Load(); got != settled {
			t.Fatalf("renders = %d after settling, want %d and no more frames", got, settled)
		}
		engine.state.RequestQuit()
		engine.Wake()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
		case <-time.After(time.Second):
			t.Fatalf("Run did not stop")
		}
	})
}

func TestEngineElementAnimation(t *testing.T) {
	t.Run("should_keep_drawing_while_an_animate_element_is_painted", func(t *testing.T) {
		engine, err := New(Config{MaxFPS: 200, In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		engine.EnableWake()
		var running atomic.Bool
		running.Store(true)
		var renders atomic.Int64
		done := make(chan error, 1)
		go func() {
			done <- engine.Run(func(Frame) element.Element {
				renders.Add(1)
				if running.Load() {
					return element.Animate{
						Children:   []element.Element{element.Text{Child: "a"}, element.Text{Child: "b"}},
						DurationMs: 100,
					}
				}
				return element.Text{Child: "done"}
			}, Hooks{})
		}()

		time.Sleep(80 * time.Millisecond)
		if got := renders.Load(); got < 3 {
			t.Fatalf("renders = %d, want the loop to keep drawing while Animate is painted", got)
		}
		running.Store(false)
		engine.Wake()
		time.Sleep(60 * time.Millisecond)
		settled := renders.Load()
		time.Sleep(80 * time.Millisecond)
		if got := renders.Load(); got != settled {
			t.Fatalf("renders = %d after Animate left, want %d and no more frames", got, settled)
		}
		engine.state.RequestQuit()
		engine.Wake()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
		case <-time.After(time.Second):
			t.Fatalf("Run did not stop")
		}
	})
}
