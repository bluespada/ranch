package ranch

import (
	"io"
	"strings"
	"testing"
	"time"
)

// Contract for wakers on the route queue: a queued Push or Pop from another
// goroutine wakes the idle loop so the frame that shows the change is drawn
// without waiting for the next tick.
func TestNavOpWake(t *testing.T) {
	t.Run("should_wake_the_loop_when_another_goroutine_pushes_a_route", func(t *testing.T) {
		runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		app := &wakeProbeApp{renders: make(chan struct{}, 64)}
		done := make(chan error, 1)
		go func() { done <- runtime.Render(app) }()
		<-app.renders // first frame drawn, loop now idle
		before := runtime.Frames()

		runtime.nav.pushRoute(&navTestPage{label: "page"}, nil, navPage, nil)

		deadline := time.Now().Add(2 * time.Second)
		for runtime.Frames() <= before && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		runtime.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
		if runtime.Frames() <= before {
			t.Fatalf("frames = %d after push, want more than %d: the push did not wake the loop", runtime.Frames(), before)
		}
	})
}

// wakeProbeApp signals on every Render call and draws the pushed route through
// the normal nav view.
type wakeProbeApp struct {
	renders chan struct{}
}

func (a *wakeProbeApp) Render() Element {
	select {
	case a.renders <- struct{}{}:
	default:
	}
	return Text{Child: "base"}
}
