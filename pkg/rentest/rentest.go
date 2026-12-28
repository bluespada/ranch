// Package rentest runs a ranch application against an in-memory terminal.
package rentest

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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
		_ = input.Close()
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

// Press sends one key press with modifiers and kind. Use it for Tab,
// Shift+Tab, Ctrl+letter, and modified navigation keys.
func (h *Handle) Press(key ranch.Key) {
	h.write(keyEventBytes(key))
	h.settle()
}

// Wheel sends delta wheel notches at the viewport center. Positive delta
// scrolls down, negative scrolls up.
func (h *Handle) Wheel(delta int) {
	width, height := h.term.TerminalSize()
	h.WheelAt(width/2, height/2, delta)
}

// WheelAt sends delta wheel notches at cell x, y.
func (h *Handle) WheelAt(x, y, delta int) {
	button := 65
	if delta < 0 {
		button = 64
		delta = -delta
	}
	for i := 0; i < delta; i++ {
		h.write(mouseDown(button, x, y))
	}
	h.settle()
}

// Hover moves the pointer without a button at cell x, y.
func (h *Handle) Hover(x, y int) {
	h.write(mouseDown(35, x, y))
	h.settle()
}

// Release sends a left button release at cell x, y.
func (h *Handle) Release(x, y int) {
	h.write(mouseUp(0, x, y))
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

// Lines reports the current screen as one full-width row per line.
func (h *Handle) Lines() []string {
	return h.term.lines()
}

// Cell reports the text in cell x, y, or a single space for an empty cell.
func (h *Handle) Cell(x, y int) string {
	return h.term.cellText(x, y)
}

// Size reports the current viewport size.
func (h *Handle) Size() Size {
	width, height := h.term.TerminalSize()
	return Size{Width: width, Height: height}
}

// Frames reports how many frames completed so far.
func (h *Handle) Frames() uint64 {
	return h.currentFrame()
}

// Wait waits until the screen is stable after a wake request.
func (h *Handle) Wait() {
	h.settle()
}

// WaitFor polls pred until it reports true or a timeout expires. It reports
// whether pred became true.
func (h *Handle) WaitFor(pred func() bool) bool {
	h.tb.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if pred() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(time.Millisecond)
	}
}

// WaitText waits until the screen contains substr. It reports whether the text
// appeared before the timeout.
func (h *Handle) WaitText(substr string) bool {
	h.tb.Helper()
	return h.WaitFor(func() bool { return strings.Contains(h.Text(), substr) })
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
	case ranch.KeyInsert:
		return []byte("\x1b[2~")
	case ranch.KeyDelete:
		return []byte("\x1b[3~")
	}
	if key > 0 && key <= 0x10ffff {
		return []byte(string(rune(key)))
	}
	panic(fmt.Sprintf("rentest: unsupported key %d", key))
}

// keyEventBytes encodes one key with modifiers. Unmodified keys use keyBytes.
func keyEventBytes(key ranch.Key) []byte {
	if key.Mods == 0 {
		return keyBytes(key.Code)
	}
	if key.Code == ranch.KeyTab && key.Mods&ranch.ModShift != 0 {
		return []byte("\x1b[Z")
	}
	modifier := 1
	if key.Mods&ranch.ModShift != 0 {
		modifier += 1
	}
	if key.Mods&ranch.ModAlt != 0 {
		modifier += 2
	}
	if key.Mods&ranch.ModCtrl != 0 {
		modifier += 4
	}
	if key.Mods&ranch.ModSuper != 0 {
		modifier += 8
	}
	letter := byte(0)
	switch key.Code {
	case ranch.KeyUp:
		letter = 'A'
	case ranch.KeyDown:
		letter = 'B'
	case ranch.KeyRight:
		letter = 'C'
	case ranch.KeyLeft:
		letter = 'D'
	case ranch.KeyHome:
		letter = 'H'
	case ranch.KeyEnd:
		letter = 'F'
	}
	if letter != 0 {
		return []byte(fmt.Sprintf("\x1b[1;%d%c", modifier, letter))
	}
	if key.Mods&ranch.ModCtrl != 0 && key.Code >= 'a' && key.Code <= 'z' {
		return []byte{byte(key.Code) - 'a' + 1}
	}
	if key.Mods&ranch.ModCtrl != 0 && key.Code >= 'A' && key.Code <= 'Z' {
		return []byte{byte(key.Code) - 'A' + 1}
	}
	return keyBytes(key.Code)
}

var updateGolden = flag.Bool("update", false, "rewrite golden files")

// AssertGolden compares got with testdata/name.golden. Run the test with
// -update to write the file instead.
func AssertGolden(tb testing.TB, name, got string) {
	tb.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			tb.Fatalf("rentest: create golden dir: %v", err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			tb.Fatalf("rentest: write golden %s: %v", path, err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("rentest: read golden %s: %v", path, err)
	}
	if string(want) != got {
		tb.Fatalf("rentest: golden %s differs\nwant:\n%s\ngot:\n%s", name, string(want), got)
	}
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
