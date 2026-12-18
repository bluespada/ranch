package ranch

import (
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluespada/ranch/internal/engine"
)

type skipTask struct {
	Label string
	Done  bool
}

func TestSessionNeedsFrame(t *testing.T) {
	t.Run("should_skip_when_a_read_value_is_unchanged", func(t *testing.T) {
		count := 3
		session := beginFrame(Env{})
		UseState(&count)
		endFrame()

		if session.needsFrame() {
			t.Fatalf("needsFrame() = true, want false for an unchanged read")
		}
	})

	t.Run("should_draw_when_a_read_value_changes", func(t *testing.T) {
		count := 3
		session := beginFrame(Env{})
		UseState(&count)
		endFrame()

		count = 4

		if !session.needsFrame() {
			t.Fatalf("needsFrame() = false, want true after the field changed")
		}
	})

	t.Run("should_draw_when_one_of_several_reads_changes", func(t *testing.T) {
		first, second := 1, 2
		session := beginFrame(Env{})
		UseState(&first)
		UseState(&second)
		endFrame()

		second = 3

		if !session.needsFrame() {
			t.Fatalf("needsFrame() = false, want true when one read changed")
		}
	})

	t.Run("should_draw_when_no_dependency_was_recorded", func(t *testing.T) {
		session := beginFrame(Env{})
		endFrame()

		if !session.needsFrame() {
			t.Fatalf("needsFrame() = false, want true without recorded reads")
		}
	})

	t.Run("should_draw_when_a_slice_is_mutated_in_place", func(t *testing.T) {
		tasks := []skipTask{{Label: "read", Done: false}}
		session := beginFrame(Env{})
		UseState(&tasks)
		endFrame()

		tasks[0].Done = true

		if !session.needsFrame() {
			t.Fatalf("needsFrame() = false, want true after an in-place slice mutation")
		}
	})

	t.Run("should_draw_when_a_map_is_mutated_in_place", func(t *testing.T) {
		counts := map[string]int{"a": 1}
		session := beginFrame(Env{})
		UseState(&counts)
		endFrame()

		counts["b"] = 2

		if !session.needsFrame() {
			t.Fatalf("needsFrame() = false, want true after a map mutation")
		}
	})

	t.Run("should_draw_when_a_value_cannot_be_snapshotted", func(t *testing.T) {
		type opaque struct {
			hidden int
		}
		value := opaque{hidden: 1}
		session := beginFrame(Env{})
		UseState(&value)
		endFrame()

		if !session.needsFrame() {
			t.Fatalf("needsFrame() = false, want true for an unsupported snapshot")
		}
	})
}

type prepareState struct {
	State
	Count int
	Other int
}

type prepareComponent struct {
	StateSet
	State   prepareState
	renders int
}

func (c *prepareComponent) ApplyStateUpdates() {
	c.State.Apply()
}

func (c *prepareComponent) Render() Element {
	c.renders++
	count := UseState(&c.State.Count)
	return Text{Child: string(rune('0' + count%10))}
}

func testFrame() engine.Frame {
	return engine.Frame{
		Viewport: Size{Width: 80, Height: 24},
		Rect:     Rect{Width: 80, Height: 24},
		Number:   1,
	}
}

func TestPrepareFrameSkipsUnchangedDependencies(t *testing.T) {
	t.Run("should_draw_first_and_skip_when_nothing_changed", func(t *testing.T) {
		runtime, err := New(Options{})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		component := &prepareComponent{}
		component.Use(&component.State)
		builder := runtime.frameOf(component)
		prepare := runtime.prepareFrame(component.ApplyStateUpdates, nil)

		if !prepare(testFrame()).Frames {
			t.Fatalf("prepare().needsFrame() = false, want true for the first frame")
		}
		builder(testFrame())
		if prepare(testFrame()).Frames {
			t.Fatalf("prepare().needsFrame() = true, want false when the read value is unchanged")
		}

		component.State.Update(func() { component.State.Count = 1 })
		if !prepare(testFrame()).Frames {
			t.Fatalf("prepare().needsFrame() = false, want true after a read value changed")
		}
	})

	t.Run("should_skip_when_an_unread_field_changes", func(t *testing.T) {
		runtime, err := New(Options{})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		component := &prepareComponent{}
		component.Use(&component.State)
		builder := runtime.frameOf(component)
		prepare := runtime.prepareFrame(component.ApplyStateUpdates, nil)

		_ = prepare(testFrame()).Frames
		builder(testFrame())

		component.State.Update(func() { component.State.Other = 9 })
		if prepare(testFrame()).Frames {
			t.Fatalf("prepare().needsFrame() = true, want false when only an unread field changed")
		}
	})

	t.Run("should_skip_when_a_read_is_written_the_same_value", func(t *testing.T) {
		runtime, err := New(Options{})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		component := &prepareComponent{}
		component.Use(&component.State)
		builder := runtime.frameOf(component)
		prepare := runtime.prepareFrame(component.ApplyStateUpdates, nil)

		_ = prepare(testFrame()).Frames
		builder(testFrame())

		same := component.State.Count
		component.State.Update(func() { component.State.Count = same })
		if prepare(testFrame()).Frames {
			t.Fatalf("prepare().needsFrame() = true, want false when the value did not change")
		}
	})
}

type storePrepareComponent struct {
	StateSet
	Store   *Store[int]
	renders int
}

func (c *storePrepareComponent) Render() Element {
	c.renders++
	value := UseStore[int]("count")
	return Text{Child: string(rune('0' + value%10))}
}

func TestPrepareFrameAppliesStateOncePerFrame(t *testing.T) {
	runtime, err := New(Options{})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	component := &prepareComponent{}
	component.Use(&component.State)
	applies := 0
	apply := func() {
		applies++
		component.ApplyStateUpdates()
	}
	builder := runtime.frameOf(component)
	prepare := runtime.prepareFrame(apply, nil)

	if !prepare(testFrame()).Frames {
		t.Fatalf("prepare().Frames = false, want true for the first frame")
	}
	builder(testFrame())
	if applies != 1 {
		t.Fatalf("applies = %d after prepare plus builder, want 1", applies)
	}
	_ = prepare(testFrame())
	builder(testFrame())
	if applies != 2 {
		t.Fatalf("applies = %d after two frames, want 2", applies)
	}
}

func TestPrepareFrameStoreVersion(t *testing.T) {
	store, err := NewStore("count", 5)
	if err != nil {
		t.Fatalf("NewStore error = %v, want nil", err)
	}
	runtime, err := New(Options{})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	component := &storePrepareComponent{Store: store}
	component.Use(store)
	builder := runtime.frameOf(component)
	prepare := runtime.prepareFrame(func() { store.Apply() }, nil)

	_ = prepare(testFrame()).Frames
	builder(testFrame())
	if prepare(testFrame()).Frames {
		t.Fatalf("prepare().needsFrame() = true, want false when the store version is unchanged")
	}

	_ = store.Update(func(value *int) { *value = 7 })
	if !prepare(testFrame()).Frames {
		t.Fatalf("prepare().needsFrame() = false, want true after the store version changed")
	}
}

type motionPrepareComponent struct {
	StateSet
	field   float64
	renders int
}

func (c *motionPrepareComponent) Render() Element {
	c.renders++
	value := UseMotion(&c.field, 10, Transition{Type: TransitionTween, Duration: 100 * time.Millisecond})
	return Text{Child: string(rune('0' + int(value)%10))}
}

func TestPrepareFrameMotion(t *testing.T) {
	runtime, err := New(Options{})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	component := &motionPrepareComponent{}
	builder := runtime.frameOf(component)
	prepare := runtime.prepareFrame(func() {}, nil)

	first := testFrame()
	if !prepare(first).Frames {
		t.Fatalf("prepare().needsFrame() = false, want true for the first frame")
	}
	builder(first)

	half := testFrame()
	half.Delta = 50 * time.Millisecond
	if !prepare(half).Frames {
		t.Fatalf("prepare().needsFrame() = false, want true while the animation is moving")
	}
	builder(half)

	settle := testFrame()
	settle.Delta = 50 * time.Millisecond
	if !prepare(settle).Frames {
		t.Fatalf("prepare().needsFrame() = false, want true for the frame that settles the animation")
	}
	builder(settle)

	idle := testFrame()
	idle.Delta = 50 * time.Millisecond
	if prepare(idle).Frames {
		t.Fatalf("prepare().needsFrame() = true, want false once the animation settled and nothing else changed")
	}
}

type runtimeSkipComponent struct {
	StateSet
	State   prepareState
	renders atomic.Int64
	first   chan struct{}
	once    sync.Once
}

func (c *runtimeSkipComponent) ApplyStateUpdates() {
	c.State.Apply()
}

func (c *runtimeSkipComponent) Render() Element {
	c.renders.Add(1)
	c.once.Do(func() { close(c.first) })
	count := UseState(&c.State.Count)
	return Text{Child: fmt.Sprintf("count %d", count)}
}

func waitRuntimeRenders(t *testing.T, component *runtimeSkipComponent, want int64) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for component.renders.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("renders = %d, want at least %d", component.renders.Load(), want)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestRuntimeFrameSkipping(t *testing.T) {
	t.Run("should_skip_state_updates_that_change_nothing_read", func(t *testing.T) {
		reader, writer := io.Pipe()
		defer reader.Close()
		defer writer.Close()
		runtime, err := New(Options{MaxFPS: 1000, CtrlCExit: true, In: reader, Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		component := &runtimeSkipComponent{first: make(chan struct{})}
		component.Use(&component.State)
		done := make(chan error, 1)
		go func() { done <- runtime.Render(component) }()
		select {
		case <-component.first:
		case <-time.After(time.Second):
			t.Fatalf("Render did not draw the first frame")
		}

		same := component.State.Count
		component.State.Update(func() { component.State.Count = same })
		component.State.Update(func() { component.State.Other++ })
		time.Sleep(30 * time.Millisecond)
		if got := component.renders.Load(); got != 1 {
			t.Fatalf("renders = %d, want 1 when only unread or unchanged fields changed", got)
		}

		component.State.Update(func() { component.State.Count = 2 })
		waitRuntimeRenders(t, component, 2)

		runtime.Wake()
		waitRuntimeRenders(t, component, 3)

		go func() { _, _ = writer.Write([]byte("\x03")) }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Render() error = %v, want nil", err)
			}
		case <-time.After(time.Second):
			t.Fatalf("Render did not stop")
		}
	})

	t.Run("should_not_schedule_idle_frames_for_a_component_that_reads_state_without_binding_it", func(t *testing.T) {
		reader, writer := io.Pipe()
		defer reader.Close()
		defer writer.Close()
		runtime, err := New(Options{MaxFPS: 200, CtrlCExit: true, In: reader, Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		component := &runtimeSkipComponent{first: make(chan struct{})}
		done := make(chan error, 1)
		go func() { done <- runtime.Render(component) }()
		select {
		case <-component.first:
		case <-time.After(time.Second):
			t.Fatalf("Render did not draw the first frame")
		}

		time.Sleep(30 * time.Millisecond)
		if got := component.renders.Load(); got != 1 {
			t.Fatalf("renders = %d, want 1 with no idle ticker", got)
		}

		component.State.Update(func() { component.State.Count = 3 })
		runtime.Wake()
		waitRuntimeRenders(t, component, 2)

		go func() { _, _ = writer.Write([]byte("\x03")) }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Render() error = %v, want nil", err)
			}
		case <-time.After(time.Second):
			t.Fatalf("Render did not stop")
		}
	})
}
