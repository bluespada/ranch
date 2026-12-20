// Package rentest runs a ranch application against an in-memory terminal.
package rentest

import (
	"fmt"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/element"
)

// Point is a cell position in the frame.
type Point = element.Point

// Size is a viewport in terminal cells.
type Size = element.Size

// Handle drives a running application and reads its screen.
type Handle struct {
	tb      testing.TB
	input   *io.PipeWriter
	term    *fakeTerminal
	runtime *ranch.Runtime
	done    chan struct{}
	clock   *element.AnimationClock
	now     *fakeClock
	mu      sync.Mutex
	frame   uint64
	closed  bool
}

// Render starts app on a goroutine with a viewport of size and waits for its
// first frame. The application must bind a quit key or the caller must use Close.
func Render(tb testing.TB, app any, size Size) *Handle {
	tb.Helper()
	if size.Width <= 0 {
		size.Width = 80
	}
	if size.Height <= 0 {
		size.Height = 24
	}
	in, input := io.Pipe()
	term := newFakeTerminal(size.Width, size.Height)
	clock := element.NewAnimationClock()
	now := &fakeClock{time: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	h := &Handle{
		tb:    tb,
		input: input,
		term:  term,
		clock: clock,
		now:   now,
		done:  make(chan struct{}),
	}
	rt, err := ranch.New(ranch.Options{In: in, Out: term})
	if err != nil {
		input.Close()
		tb.Fatalf("rentest: New: %v", err)
	}
	h.runtime = rt
	rt.SetFrameClock(clock, now.Now)
	rt.SetFrameCompletion(func(count uint64) {
		h.mu.Lock()
		if count > h.frame {
			h.frame = count
		}
		h.mu.Unlock()
	})
	go func() {
		defer close(h.done)
		_ = rt.Render(app)
	}()
	h.waitFrame(0)
	return h
}

// Key sends one key press.
func (h *Handle) Key(key ranch.KeyCode) {
	h.write(keyBytes(key))
	h.settle()
}

// Type sends one key press for each rune of text.
func (h *Handle) Type(text string) {
	for _, r := range text {
		h.write([]byte(string(r)))
	}
	h.settle()
}

// Click sends a left press and release at cell x, y.
func (h *Handle) Click(x, y int) {
	h.write(mouseDown(0, x, y))
	h.write(mouseUp(0, x, y))
	h.settle()
}

// Drag sends a left press, a motion event, and a release between two cells.
func (h *Handle) Drag(from, to Point) {
	h.write(mouseDown(0, from.X, from.Y))
	h.write(mouseDown(32, to.X, to.Y))
	h.write(mouseUp(0, to.X, to.Y))
	h.settle()
}

// Resize changes the viewport to width by height and settles a frame.
func (h *Handle) Resize(width, height int) {
	if width <= 0 || height <= 0 {
		return
	}
	h.term.resize(width, height)
	h.runtime.NotifyResize()
	h.settle()
}

// Tick advances the harness clock and waits for one frame.
func (h *Handle) Tick(d time.Duration) {
	if d <= 0 {
		h.settle()
		return
	}
	base := h.currentFrame()
	h.now.advance(d)
	h.runtime.Wake()
	h.waitFrame(base)
}

// Text reports the current screen as rows joined by newlines.
func (h *Handle) Text() string {
	return h.term.text()
}

// Close stops the runtime and waits for its goroutine to return.
func (h *Handle) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	h.mu.Unlock()
	h.runtime.Quit()
	select {
	case <-h.done:
	case <-time.After(5 * time.Second):
		h.tb.Errorf("rentest: runtime did not exit after Close")
		return
	}
	_ = h.input.Close()
	_ = h.runtime.Close()
}

func (h *Handle) write(data []byte) {
	h.mu.Lock()
	closed := h.closed
	h.mu.Unlock()
	if closed {
		return
	}
	if _, err := h.input.Write(data); err != nil {
		h.tb.Errorf("rentest: write input: %v", err)
	}
}

// currentFrame reports how many frames completed.
func (h *Handle) currentFrame() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.frame
}

func (h *Handle) waitFrame(previous uint64) {
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(time.Millisecond)
	defer poll.Stop()
	for {
		if h.currentFrame() > previous {
			return
		}
		select {
		case <-h.done:
			h.tb.Fatal("rentest: runtime exited before drawing a frame")
		case <-deadline.C:
			h.tb.Fatal("rentest: timed out waiting for a frame")
		case <-poll.C:
		}
	}
}

func (h *Handle) settle() {
	base := h.currentFrame()
	h.runtime.Wake()
	h.waitStable(base)
}

// waitStable drains the wake request and any frames it produces, then waits for
// the tree of state updates to stop producing new frames.
func (h *Handle) waitStable(base uint64) {
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	quiet := 0
	for {
		count := h.currentFrame()
		if count > base {
			quiet = 0
			base = count
		} else {
			quiet++
			if quiet >= 2 {
				return
			}
		}
		timer := time.NewTimer(15 * time.Millisecond)
		select {
		case <-h.done:
			timer.Stop()
			return
		case <-deadline.C:
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func keyBytes(key ranch.KeyCode) []byte {
	switch key {
	case ranch.KeyEsc:
		return []byte("\x1b\x1b")
	case ranch.KeyEnter:
		return []byte("\r")
	case ranch.KeyTab:
		return []byte("\t")
	case ranch.KeyBackspace:
		return []byte("\x7f")
	case ranch.KeyUp:
		return []byte("\x1b[A")
	case ranch.KeyDown:
		return []byte("\x1b[B")
	case ranch.KeyRight:
		return []byte("\x1b[C")
	case ranch.KeyLeft:
		return []byte("\x1b[D")
	case ranch.KeyHome:
		return []byte("\x1b[H")
	case ranch.KeyEnd:
		return []byte("\x1b[F")
	case ranch.KeyPgUp:
		return []byte("\x1b[5~")
	case ranch.KeyPgDown:
		return []byte("\x1b[6~")
	}
	if key > 0 && key <= 0x10ffff {
		return []byte(string(rune(key)))
	}
	panic(fmt.Sprintf("rentest: unsupported key %d", key))
}

func mouseDown(button, x, y int) []byte {
	return []byte(fmt.Sprintf("\x1b[<%d;%d;%dM", button, x+1, y+1))
}

func mouseUp(button, x, y int) []byte {
	return []byte(fmt.Sprintf("\x1b[<%d;%d;%dm", button, x+1, y+1))
}

type fakeClock struct {
	mu   sync.Mutex
	time time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.time
}

func (c *fakeClock) advance(d time.Duration) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.time = c.time.Add(d)
	return c.time
}
