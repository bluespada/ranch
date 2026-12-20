package element

import (
	"math"
	"time"
)

// HasScrollOffsetStore reports whether a scroll wrapper has an application
// store. A wrapper with no store keeps engine-owned path offsets.
type HasScrollOffsetStore interface {
	HasScrollOffsetStore() bool
}

// Virtual is implemented by a ScrollView child that supplies its items on
// demand. A ScrollView detects it automatically and paints only the items near
// the visible window. ItemExtent returns cells along the scroll axis; zero
// means the item has to be measured.
type Virtual interface {
	ItemCount() int
	Item(i int) Element
	ItemExtent(i int) int
}

// ScrollOffsetStore supplies an offset owned outside the element tree. The root
// package wraps Store[int] in one; nil keeps engine-owned per-path offsets.
type ScrollOffsetStore interface {
	ScrollOffsetValue() int
	ScrollOffsetSet(offset int)
}

// IntStore supplies a mutable integer. A *ranch.Store[int] satisfies it.
type IntStore interface {
	Get() int
	Set(int)
}

// intScrollOffset adapts IntStore to ScrollOffsetStore.
type intScrollOffset struct{ store IntStore }

func (o intScrollOffset) ScrollOffsetValue() int {
	if o.store == nil {
		return 0
	}
	return o.store.Get()
}

func (o intScrollOffset) ScrollOffsetSet(offset int) {
	if o.store != nil {
		o.store.Set(offset)
	}
}

// AsScrollOffsetStore wraps store for elements that take a ScrollOffsetStore.
func AsScrollOffsetStore(store IntStore) ScrollOffsetStore {
	if store == nil {
		return nil
	}
	return intScrollOffset{store: store}
}

// PendingPathProgress is an optional PathOffsetStore method for implementations
// that need to report a pending fraction of zero. ProgressAt reports NaN for a
// pending zero; ProgressPending supplies the value and its pending flag directly.
type PendingPathProgress interface {
	ProgressPending(path []int) (float64, bool)
}

// PathOffsetStore supplies offsets for painted paths. The engine owns one when
// no application store is supplied.
type PathOffsetStore interface {
	OffsetAt(path []int) int
	SetOffset(path []int, offset int)
	ActivityAt(path []int) time.Time
	SetProgress(path []int, fraction float64)
	ProgressAt(path []int) float64
	NowAt() time.Time
}

// WithScrollOffset returns env with source attached, which supplies engine-owned
// offsets to scrollable elements that do not carry an application store.
func WithScrollOffset(env Env, source PathOffsetStore) Env {
	if source == nil {
		return env
	}
	env.scrollOffset = source
	return env
}

// ScrollOffsetAt reports the engine-owned offset for p's painted path.
func ScrollOffsetAt(p *Painter) int {
	if p == nil {
		return 0
	}
	if p.scrollStore != nil {
		return p.scrollStore.ScrollOffsetValue()
	}
	if p.env.scrollOffset == nil {
		return 0
	}
	return p.env.scrollOffset.OffsetAt(p.inputPath())
}

// SetScrollOffset writes the engine-owned offset for p's painted path.
func SetScrollOffset(p *Painter, offset int) {
	if p == nil {
		return
	}
	if p.scrollStore != nil {
		p.scrollStore.ScrollOffsetSet(offset)
		return
	}
	if p.env.scrollOffset != nil {
		p.env.scrollOffset.SetOffset(p.inputPath(), offset)
	}
}

// SetScrollOffsetStore attaches an application-owned store to p, so the element
// paints from it and the engine writes clamped offsets back to it. With no
// engine-owned source in the env it installs a store-only source, so a
// store-backed view still resolves its offset on a headless paint.
func SetScrollOffsetStore(p *Painter, store ScrollOffsetStore) {
	if p == nil {
		return
	}
	p.scrollStore = store
}

// nowFor reports the engine clock when present, otherwise time.Now.
func nowFor(p *Painter) time.Time {
	if p != nil && p.env.scrollOffset != nil {
		return p.env.scrollOffset.NowAt()
	}
	return time.Now()
}

// SetScrollProgress records a pending scrollbar fraction for p's painted path.
func SetScrollProgress(p *Painter, fraction float64) {
	if p == nil || p.env.scrollOffset == nil {
		return
	}
	p.env.scrollOffset.SetProgress(p.inputPath(), fraction)
}

// ClearScrollProgress removes the pending scrollbar fraction for p's path.
func ClearScrollProgress(p *Painter) {
	if p == nil || p.env.scrollOffset == nil {
		return
	}
	clear, ok := p.env.scrollOffset.(interface {
		ClearProgress(path []int)
	})
	if !ok {
		return
	}
	clear.ClearProgress(p.inputPath())
}

// ScrollProgressAt reports the pending scrollbar fraction for p's painted path.
func ScrollProgressAt(p *Painter) float64 {
	fraction, _ := ScrollProgressPending(p)
	return fraction
}

// ScrollProgressPending reports the pending fraction and whether one is set,
// so a pending zero still scrolls to the top.
func ScrollProgressPending(p *Painter) (float64, bool) {
	if p == nil || p.env.scrollOffset == nil {
		return 0, false
	}
	progress := p.env.scrollOffset
	path := p.inputPath()
	if pending, ok := progress.(PendingPathProgress); ok {
		return pending.ProgressPending(path)
	}
	fraction := progress.ProgressAt(path)
	if math.IsNaN(fraction) {
		return 0, true
	}
	return fraction, fraction != 0
}

// ScrollActivityAt reports the last scroll activity for p's painted path.
func ScrollActivityAt(p *Painter) time.Time {
	if p == nil || p.env.scrollOffset == nil {
		return time.Time{}
	}
	return p.env.scrollOffset.ActivityAt(p.inputPath())
}

// RequestFrameAt asks the engine to draw a frame at or after at. An auto-hide
// scrollbar uses it so the bar disappears on time without waiting for input.
// Stores that do not implement RequestFrameAt ignore the request.
func RequestFrameAt(p *Painter, at time.Time) {
	if p == nil || p.env.scrollOffset == nil || at.IsZero() {
		return
	}
	source, ok := p.env.scrollOffset.(interface{ RequestFrameAt(time.Time) })
	if !ok {
		return
	}
	source.RequestFrameAt(at)
}
