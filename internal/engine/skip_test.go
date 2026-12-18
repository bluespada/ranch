package engine

import (
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

// skipHarness runs a loop whose Prepare hook reports needed, so a test can
// control whether a frame has to be drawn.
type skipHarness struct {
	engine  *Engine
	renders atomic.Int64
	needed  atomic.Bool
	done    chan error
}

func startSkipLoop(t *testing.T, config Config, enableWake bool, root func(Frame) element.Element) *skipHarness {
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
	harness := &skipHarness{engine: engine, done: make(chan error, 1)}
	first := make(chan struct{})
	var once sync.Once
	wrapped := func(frame Frame) element.Element {
		harness.renders.Add(1)
		once.Do(func() { close(first) })
		return root(frame)
	}
	hooks := Hooks{
		Prepare: func(Frame) PrepareResult { return PrepareResult{Frames: harness.needed.Load()} },
	}
	go func() {
		harness.done <- engine.Run(wrapped, hooks)
	}()
	select {
	case <-first:
	case <-time.After(time.Second):
		t.Fatalf("Run did not draw the first frame")
	}
	return harness
}

func (h *skipHarness) stop(t *testing.T) {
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

func waitSkipRenders(t *testing.T, harness *skipHarness, want int64, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for harness.renders.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("renders = %d, want at least %d", harness.renders.Load(), want)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestRunFrameSkip(t *testing.T) {
	t.Run("should_skip_when_prepare_reports_no_change", func(t *testing.T) {
		harness := startSkipLoop(t, Config{MaxFPS: 1000}, true, staticRoot)
		defer harness.stop(t)

		harness.engine.WakeState()
		time.Sleep(20 * time.Millisecond)

		if got := harness.renders.Load(); got != 1 {
			t.Fatalf("renders = %d, want 1 when nothing changed", got)
		}
	})

	t.Run("should_draw_when_prepare_reports_a_change", func(t *testing.T) {
		harness := startSkipLoop(t, Config{MaxFPS: 1000}, true, staticRoot)
		defer harness.stop(t)

		harness.needed.Store(true)
		harness.engine.WakeState()
		waitSkipRenders(t, harness, 2, time.Second)
	})

	t.Run("should_not_schedule_a_second_frame_without_bound_state_when_nothing_changed", func(t *testing.T) {
		harness := startSkipLoop(t, Config{MaxFPS: 200}, false, staticRoot)
		defer harness.stop(t)

		time.Sleep(30 * time.Millisecond)

		if got := harness.renders.Load(); got != 1 {
			t.Fatalf("renders = %d, want 1 with no idle ticker", got)
		}
	})

	t.Run("should_draw_on_a_forced_wake_even_when_prepare_reports_no_change", func(t *testing.T) {
		harness := startSkipLoop(t, Config{MaxFPS: 1000}, true, staticRoot)
		defer harness.stop(t)

		harness.engine.Wake()
		waitSkipRenders(t, harness, 2, time.Second)
	})

	t.Run("should_draw_when_input_arrives_even_when_prepare_reports_no_change", func(t *testing.T) {
		harness := startSkipLoop(t, Config{MaxFPS: 1000, In: strings.NewReader("x")}, true, staticRoot)
		defer harness.stop(t)

		waitSkipRenders(t, harness, 2, time.Second)
	})

}

func TestMustDrawTracksViewChanges(t *testing.T) {
	var out strings.Builder
	engine := sizeEngine(&out, screen.Alt, 10, 3)
	engine.drawn = true
	engine.drawnViewRevision = engine.viewRevision

	if engine.mustDraw() {
		t.Fatalf("mustDraw() = true, want false for a drawn unchanged view")
	}

	engine.ScrollBy(1)
	if !engine.mustDraw() {
		t.Fatalf("mustDraw() = false, want true after scrolling")
	}
	engine.drawnViewRevision = engine.viewRevision

	engine.setSelection(&renderer.Selection{Anchor: element.Point{X: 1}, Focus: element.Point{X: 1}})
	if !engine.mustDraw() {
		t.Fatalf("mustDraw() = false, want true after the selection changed")
	}
	engine.drawnViewRevision = engine.viewRevision

	engine.resizeTo(element.Size{Width: 12, Height: 3})
	if !engine.mustDraw() {
		t.Fatalf("mustDraw() = false, want true after a resize")
	}
}

func TestRunFrameSkipAnimation(t *testing.T) {
	engine, err := New(Config{MaxFPS: 200, In: strings.NewReader(""), Out: io.Discard})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	engine.EnableWake()
	var active atomic.Bool
	active.Store(true)
	var renders atomic.Int64
	first := make(chan struct{})
	var once sync.Once
	done := make(chan error, 1)
	go func() {
		done <- engine.Run(func(Frame) element.Element {
			renders.Add(1)
			once.Do(func() { close(first) })
			return element.Text{Child: "x"}
		}, Hooks{
			Prepare:   func(Frame) PrepareResult { return PrepareResult{} },
			Animating: active.Load,
		})
	}()
	select {
	case <-first:
	case <-time.After(time.Second):
		t.Fatalf("Run did not draw the first frame")
	}
	deadline := time.Now().Add(time.Second)
	for renders.Load() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("renders = %d, want the loop to keep drawing while animating", renders.Load())
		}
		time.Sleep(time.Millisecond)
	}
	active.Store(false)
	time.Sleep(30 * time.Millisecond)
	settled := renders.Load()
	time.Sleep(30 * time.Millisecond)
	if got := renders.Load(); got != settled {
		t.Fatalf("renders = %d after settling, want %d and no more frames", got, settled)
	}
	engine.state.RequestQuit()
	engine.Wake()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatalf("Run did not stop")
	}
}
