// Package state holds the mutable state of one running ranch engine: where
// frames are drawn, how large the viewport is, and whether the loop must stop.
package state

import (
	"sync/atomic"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

// Terminal and frame bounds. The kernel winsize fields are uint16, but a
// reported 65535x65535 would ask for gigabytes before any paint. These limits
// keep a bogus or unusually large terminal from turning into an allocation
// storm while staying above real displays and emulator caps such as libvterm's
// 1000 columns.
const (
	// MaxColumns is the widest viewport ranch accepts.
	MaxColumns = 4096
	// MaxRows is the tallest viewport ranch accepts.
	MaxRows = 4096
	// MaxCells bounds one frame buffer; two buffers and their tracking stay in
	// the tens of megabytes.
	MaxCells = 1_000_000
	// MaxInlineRows bounds the content rows rendered inline so terminal
	// scrollback keeps the visible window bounded.
	MaxInlineRows = 2000
)

// ClampSize bounds a viewport to the terminal limits and the frame cell budget.
func ClampSize(width, height int) (int, int) {
	if width > MaxColumns {
		width = MaxColumns
	}
	if height > MaxRows {
		height = MaxRows
	}
	if width > 0 && height > 0 && width*height > MaxCells {
		height = max(MaxCells/width, 1)
	}
	return width, height
}

// ClampInlineHeight bounds the rendered height of an inline frame by the inline
// row cap and the frame cell budget at width.
func ClampInlineHeight(width, height int) int {
	limit := MaxInlineRows
	if width > 0 {
		limit = min(limit, max(MaxCells/width, 1))
	}
	if height > limit {
		return limit
	}
	return height
}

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
	width, height = ClampSize(width, height)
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
	width, height = ClampSize(width, height)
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
