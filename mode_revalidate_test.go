package ranch_test

import (
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

// recordingTerminal reports itself as a terminal and records every byte written.
type recordingTerminal struct {
	mu            sync.Mutex
	width, height int
	out           strings.Builder
}

func (r *recordingTerminal) TerminalSize() (int, int) { return r.width, r.height }

func (r *recordingTerminal) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.out.Write(p)
}

func (r *recordingTerminal) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.out.String()
}

func waitFrames(t *testing.T, rt *ranch.Runtime, base uint64) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for rt.Frames() <= base && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if rt.Frames() <= base {
		t.Fatal("timed out waiting for a frame")
	}
}

func TestRevalidate(t *testing.T) {
	t.Run("should_rebuild_every_scope_on_the_next_frame", func(t *testing.T) {
		builds := 0
		app := func() element.Element {
			return ranch.Box{
				Children: []element.Element{
					ranch.Widget(func() element.Element {
						builds++
						return ranch.Text{Child: "x"}
					}),
				},
			}
		}
		in, write := io.Pipe()
		rt, err := ranch.New(ranch.Options{In: in, Out: &recordingTerminal{width: 40, height: 5}})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- rt.Render(app) }()
		waitFrames(t, rt, 0)
		if builds != 1 {
			t.Fatalf("builds = %d after first frame, want 1", builds)
		}
		base := rt.Frames()
		rt.Revalidate()
		waitFrames(t, rt, base)
		if builds < 2 {
			t.Fatalf("builds = %d, want the retained scope rebuilt after Revalidate", builds)
		}
		rt.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
		_ = write.Close()
	})
}

func TestSetScreenMode(t *testing.T) {
	t.Run("should_reject_unknown_mode_bits", func(t *testing.T) {
		rt, err := ranch.New(ranch.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if err := rt.SetScreenMode(ranch.ScreenMode(128)); !errors.Is(err, ranch.ErrScreenMode) {
			t.Fatalf("SetScreenMode() error = %v, want ErrScreenMode", err)
		}
		var zero *ranch.Runtime
		if err := zero.SetScreenMode(ranch.ScreenMode(128)); !errors.Is(err, ranch.ErrScreenMode) {
			t.Fatalf("nil SetScreenMode() error = %v, want ErrScreenMode", err)
		}
	})

	t.Run("should_switch_inline_to_alt_and_back_at_runtime", func(t *testing.T) {
		term := &recordingTerminal{width: 40, height: 5}
		in, write := io.Pipe()
		rt, err := ranch.New(ranch.Options{In: in, Out: term, ScreenMode: ranch.InlineRenderer})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			done <- rt.Render(func() element.Element { return ranch.Text{Child: "hi"} })
		}()
		waitFrames(t, rt, 0)
		if rt.ScreenMode() != screen.Inline {
			t.Fatalf("ScreenMode() = %v, want inline", rt.ScreenMode())
		}

		base := rt.Frames()
		if err := rt.SetScreenMode(ranch.AltRenderer); err != nil {
			t.Fatal(err)
		}
		waitFrames(t, rt, base)
		if rt.ScreenMode() != screen.Alt {
			t.Fatalf("ScreenMode() = %v, want alt", rt.ScreenMode())
		}
		if !strings.Contains(term.String(), "\x1b[?1049h") {
			t.Fatalf("output missing the alternate screen sequence: %q", term.String())
		}

		base = rt.Frames()
		if err := rt.SetScreenMode(ranch.InlineRenderer); err != nil {
			t.Fatal(err)
		}
		waitFrames(t, rt, base)
		if rt.ScreenMode() != screen.Inline {
			t.Fatalf("ScreenMode() = %v, want inline", rt.ScreenMode())
		}
		if !strings.Contains(term.String(), "\x1b[?1049l") {
			t.Fatalf("output missing the leave alternate sequence: %q", term.String())
		}
		rt.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
		_ = write.Close()
	})

	t.Run("should_force_inline_when_output_is_not_a_terminal", func(t *testing.T) {
		in, write := io.Pipe()
		var out strings.Builder
		rt, err := ranch.New(ranch.Options{In: in, Out: &out, ScreenMode: ranch.InlineRenderer})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			done <- rt.Render(func() element.Element { return ranch.Text{Child: "hi"} })
		}()
		waitFrames(t, rt, 0)
		if err := rt.SetScreenMode(ranch.AltRenderer); err != nil {
			t.Fatal(err)
		}
		waitFrames(t, rt, rt.Frames())
		if got := rt.ScreenMode(); got != 0 && got != screen.Inline {
			t.Fatalf("ScreenMode() = %v, want inline or unresolved default", got)
		}
		if strings.Contains(out.String(), "\x1b[?1049h") {
			t.Fatal("non-terminal output entered the alternate screen")
		}
		rt.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
		_ = write.Close()
	})
}
