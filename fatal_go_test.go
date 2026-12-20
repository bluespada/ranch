package ranch

import (
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWorkerPanicReturnsFromRender(t *testing.T) {
	t.Run("should_stop_the_loop_and_return_the_worker_panic", func(t *testing.T) {
		runtime, err := New(Options{MaxFPS: 60, In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		first := make(chan struct{})
		var once sync.Once
		runtime.SetFrameCompletion(func(uint64) { once.Do(func() { close(first) }) })
		result := make(chan error, 1)
		go func() {
			result <- runtime.Render(&fatalComponent{})
		}()
		select {
		case <-first:
		case <-time.After(time.Second):
			t.Fatal("Render did not draw the first frame")
		}
		goStarted := make(chan struct{})
		runtime.Go(func() {
			close(goStarted)
			panic("worker boom")
		})
		select {
		case <-goStarted:
		case <-time.After(time.Second):
			t.Fatal("worker did not start")
		}
		select {
		case err := <-result:
			var panicErr *PanicError
			if !errors.As(err, &panicErr) {
				t.Fatalf("Render error = %v, want *PanicError", err)
			}
			if !errors.Is(err, ErrPanic) {
				t.Fatalf("errors.Is(err, ErrPanic) = false, want true for %v", err)
			}
			if panicErr.Value != "worker boom" {
				t.Fatalf("PanicError.Value = %v, want worker boom", panicErr.Value)
			}
			if !strings.Contains(string(panicErr.Stack), "TestWorkerPanicReturnsFromRender") {
				t.Fatalf("PanicError.Stack = %q, want the worker stack", panicErr.Stack)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("Render did not return after the worker panic")
		}
	})
}
