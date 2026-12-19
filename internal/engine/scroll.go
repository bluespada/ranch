package engine

import (
	"math"
	"os"
	"runtime"
	"time"

	"github.com/bluespada/ranch/pkg/element"
	pkginput "github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
)

// Wheel acceleration, following pi's wheel accelerator.
const (
	// burstGap is the gap below which events belong to one physical notch, such as the
	// several events a high resolution wheel or trackpad sends for one movement.
	burstGap = 5 * time.Millisecond
	// gestureGap ends a scroll gesture when the wheel rests for longer than this.
	gestureGap = 200 * time.Millisecond
	// referenceGap is the event gap that scrolls one row; faster events scale up.
	referenceGap = 100 * time.Millisecond
	// maxWheelRows caps how far one accelerated event may scroll.
	maxWheelRows = 6
)

// wheelScroll turns wheel events into a row count. An isolated notch scrolls one row, a fast
// spin scrolls up to maxWheelRows per event, and the fraction of a row that does not fit yet
// carries into the next event so a slow spin does not lose distance.
type wheelScroll struct {
	// lines is the fixed row count per event, or zero for the accelerated behaviour.
	lines int
	// accelerate is off on terminals that already accelerate wheel input themselves.
	accelerate bool
	last       time.Time
	dir        int
	average    time.Duration
	carry      float64
}

// next reports how many rows an event in direction, positive towards older rows, scrolls at
// time now.
func (w *wheelScroll) next(direction int, now time.Time) int {
	if w.lines > 0 {
		return w.lines
	}
	if !w.accelerate {
		return 1
	}
	gap := now.Sub(w.last)
	gesture := direction == w.dir && gap <= gestureGap
	w.last = now
	w.dir = direction
	if !gesture {
		w.average = 0
		w.carry = 0
		return 1
	}
	if gap < burstGap {
		return 1
	}
	if w.average == 0 {
		w.average = gap
	} else {
		w.average = (w.average + gap) / 2
	}
	rows := math.Min(maxWheelRows, math.Max(1, float64(referenceGap)/float64(w.average))) + w.carry
	whole := math.Floor(rows)
	w.carry = rows - whole
	return int(whole)
}

// terminalAcceleratesWheel reports whether the terminal already turns one physical notch into
// several events. Local macOS terminals do, because the system accelerates the input first.
func terminalAcceleratesWheel() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	for _, key := range []string{"SSH_CONNECTION", "SSH_CLIENT", "SSH_TTY"} {
		if _, remote := os.LookupEnv(key); remote {
			return false
		}
	}
	return true
}

// ScrollBy moves the viewport of the alternate screen, positive towards older rows and
// negative back towards the tail. Inline drawing ignores it, because there the terminal owns
// the scrollback and the rows above the window are already readable.
//
// It is safe to call from any goroutine. While the loop runs, the request is
// queued and drained on the loop goroutine, which owns scrollOffset and the
// view revision.
func (e *Engine) ScrollBy(rows int) {
	if rows == 0 {
		return
	}
	if e.running.Load() {
		e.pendingScroll.Add(int64(rows))
		e.Wake()
		return
	}
	e.scrollOnLoop(rows)
}

// scrollOnLoop applies a scroll on the goroutine that owns the engine fields.
func (e *Engine) scrollOnLoop(rows int) {
	if e.state == nil || e.state.Mode() != screen.Alt || rows == 0 {
		return
	}
	e.scrollOffset += rows
	e.viewRevision++
}

// applyPendingScroll drains ScrollBy requests queued by other goroutines. It
// runs at the top of the loop, before a frame is prepared or drawn.
func (e *Engine) applyPendingScroll() {
	rows := int(e.pendingScroll.Swap(0))
	if rows != 0 {
		e.scrollOnLoop(rows)
	}
}

// scrollKey moves the viewport for the page keys and reports whether it took the key.
func (e *Engine) scrollKey(key pkginput.Key) bool {
	if e.state == nil || e.state.Mode() != screen.Alt {
		return false
	}
	switch key.Code {
	case pkginput.KeyPgUp:
		e.scrollOnLoop(e.scrollPage())
		return true
	case pkginput.KeyPgDown:
		e.scrollOnLoop(-e.scrollPage())
		return true
	}
	return false
}

// scrollPage reports how far a page key scrolls. It stops short of a full screen so the rows
// the reader just looked at stay in sight.
func (e *Engine) scrollPage() int {
	return max(e.state.Size().Height-2, 1)
}

// scrollWheel moves the viewport for a wheel event and reports whether it took it.
func (e *Engine) scrollWheel(mouse pkginput.Mouse) bool {
	direction := 0
	switch mouse.Button {
	case pkginput.ButtonWheelUp:
		direction = 1
	case pkginput.ButtonWheelDown:
		direction = -1
	}
	if direction == 0 {
		return false
	}
	now := time.Now()
	if e.now != nil {
		now = e.now()
	}
	rows := e.wheel.next(direction, now)
	if point, inside := e.framePoint(mouse); inside {
		// A wheel up moves toward earlier content, which is a negative delta.
		if path, ok := e.root.ScrollAt(point); ok {
			command := element.ScrollCommand{Path: e.scrollPath(path), Delta: -direction * rows}
			e.applyScrollCommand(command, now)
			return true
		}
		// A blocking layer such as a modal owns the wheel even when it contains
		// no scrollable of its own, so the page behind does not move.
		if e.root.InputBlockedAt(point) {
			return true
		}
	}
	e.scrollOnLoop(direction * rows)
	return true
}
