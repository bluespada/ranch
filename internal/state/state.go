// Package state holds the mutable state of one running ranch engine: where
// frames are drawn, how large the viewport is, and whether the loop must stop.
package state

import (
	"sync/atomic"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

// Runtime is the mutable state of one engine run.
//
// The engine owns it from the goroutine that runs the frame loop. RequestQuit and
// Quitting are atomic so another goroutine can stop the loop.
type Runtime struct {
	mode   screen.Mode
	size   element.Size
	frames uint64
	quit   atomic.Bool
}

// New returns a runtime that draws with mode into a width by height viewport.
func New(mode screen.Mode, width, height int) *Runtime {
	return &Runtime{mode: mode, size: element.Size{Width: width, Height: height}}
}

// Mode reports the mode the engine draws with.
func (r *Runtime) Mode() screen.Mode {
	return r.mode
}

// SetMode records the screen mode the engine draws with and reports whether it
// changed. Only the loop goroutine calls it.
func (r *Runtime) SetMode(mode screen.Mode) bool {
	if mode == r.mode {
		return false
	}
	r.mode = mode
	return true
}

// Size reports the current viewport size.
func (r *Runtime) Size() element.Size {
	return r.size
}

// Resize records a new viewport size and reports whether it changed.
func (r *Runtime) Resize(width, height int) bool {
	next := element.Size{Width: width, Height: height}
	if next == r.size {
		return false
	}
	r.size = next
	return true
}

// NextFrame counts one frame and reports its number, starting at 1.
func (r *Runtime) NextFrame() uint64 {
	r.frames++
	return r.frames
}

// Frames reports how many frames the engine drew so far.
func (r *Runtime) Frames() uint64 {
	return r.frames
}

// RequestQuit asks the loop to stop after the current frame. It is safe to call
// from another goroutine, which is how a test or an application stops the loop.
func (r *Runtime) RequestQuit() {
	r.quit.Store(true)
}

// Quitting reports whether RequestQuit was called.
func (r *Runtime) Quitting() bool {
	return r.quit.Load()
}
