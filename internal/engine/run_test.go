package engine

import (
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluespada/ranch/pkg/element"
)

type loopHarness struct {
	engine  *Engine
	renders atomic.Int64
	done    chan error
}

func startLoop(t *testing.T, config Config, enableWake bool, root func(Frame) element.Element) *loopHarness {
	t.Helper()
	if config.In == nil {
		config.In = strings.NewReader("")
	}
	if config.Out == nil {
		config.Out = io.Discard
	}
	engine, err := New(config)
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	if enableWake {
		engine.EnableWake()
	}
	harness := &loopHarness{engine: engine, done: make(chan error, 1)}
	first := make(chan struct{})
	var once sync.Once
	wrapped := func(frame Frame) element.Element {
		harness.renders.Add(1)
		once.Do(func() { close(first) })
		return root(frame)
	}
	go func() {
		harness.done <- engine.Run(wrapped, Hooks{})
	}()
	select {
	case <-first:
	case <-time.After(time.Second):
		t.Fatalf("Run did not draw the first frame")
	}
	return harness
}

func (h *loopHarness) stop(t *testing.T) {
	t.Helper()
	h.engine.state.RequestQuit()
	h.engine.Wake()
	select {
	case err := <-h.done:
		if err != nil {
			t.Fatalf("Run() error = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatalf("Run did not stop")
	}
}

func waitRenders(t *testing.T, harness *loopHarness, want int64, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for harness.renders.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("renders = %d, want at least %d", harness.renders.Load(), want)
		}
		time.Sleep(time.Millisecond)
	}
}

func staticRoot(Frame) element.Element {
	return element.Text{Child: "x"}
}

func TestRunScheduling(t *testing.T) {
	t.Run("should_skip_idle_ticks_when_wake_is_enabled", func(t *testing.T) {
		harness := startLoop(t, Config{MaxFPS: 1000}, true, staticRoot)
		defer harness.stop(t)

		time.Sleep(25 * time.Millisecond)

		if got := harness.renders.Load(); got != 1 {
			t.Fatalf("renders = %d, want 1", got)
		}
	})

	t.Run("should_not_keep_drawing_without_wake_when_nothing_changed", func(t *testing.T) {
		harness := startLoop(t, Config{MaxFPS: 1000}, false, staticRoot)
		defer harness.stop(t)

		time.Sleep(25 * time.Millisecond)

		if got := harness.renders.Load(); got != 1 {
			t.Fatalf("renders = %d, want 1", got)
		}
	})

	t.Run("should_draw_after_an_idle_wake", func(t *testing.T) {
		harness := startLoop(t, Config{MaxFPS: 100}, true, staticRoot)
		defer harness.stop(t)

		time.Sleep(30 * time.Millisecond)
		harness.engine.Wake()

		waitRenders(t, harness, 2, 200*time.Millisecond)
	})

	t.Run("should_draw_immediately_when_input_arrives", func(t *testing.T) {
		reader, writer := io.Pipe()
		defer reader.Close()
		defer writer.Close()
		harness := startLoop(t, Config{MaxFPS: 1, In: reader}, true, staticRoot)
		defer harness.stop(t)

		go func() {
			_, _ = writer.Write([]byte("a"))
		}()

		waitRenders(t, harness, 2, 200*time.Millisecond)
	})

	t.Run("should_draw_once_for_a_burst_of_wakes", func(t *testing.T) {
		harness := startLoop(t, Config{MaxFPS: 1000}, true, staticRoot)
		defer harness.stop(t)

		time.Sleep(20 * time.Millisecond)
		for range 5 {
			harness.engine.Wake()
		}

		waitRenders(t, harness, 2, 200*time.Millisecond)
		time.Sleep(10 * time.Millisecond)
		if got := harness.renders.Load(); got != 2 {
			t.Fatalf("renders = %d, want 2", got)
		}
	})
}
