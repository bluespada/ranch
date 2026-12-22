package engine

import (
	"math"
	"time"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

// smoothScrollTau is the time constant of the eased wheel scroll. Each frame
// moves the view a fraction of the remaining distance, so the motion starts
// fast and decelerates into the target.
const smoothScrollTau = 50 * time.Millisecond

// smoothScrollSnap is the remaining distance at which the view snaps to its
// target and the animation ends.
const smoothScrollSnap = 0.01

// smoothScrollMaxStep bounds one frame's time step so a wheel event that
// arrives after an idle gap does not finish the ease in a single jump.
const smoothScrollMaxStep = 32 * time.Millisecond

// smoothScroll is one wheel target animating its offset toward target.
type smoothScroll struct {
	viewport  bool
	path      []int
	key       string
	current   float64
	target    float64
	maxOffset int
}

// smoothScrollActive reports whether any wheel target is still easing.
func (e *Engine) smoothScrollActive() bool {
	return e.smooth && len(e.smoothScrolls) > 0
}

// findSmooth reports the index of the animation for a viewport or path key, or
// -1 when there is none.
func (e *Engine) findSmooth(viewport bool, key string) int {
	for i := range e.smoothScrolls {
		entry := &e.smoothScrolls[i]
		if entry.viewport == viewport && (viewport || entry.key == key) {
			return i
		}
	}
	return -1
}

// removeSmooth drops one animation from the active list.
func (e *Engine) removeSmooth(index int) {
	copy(e.smoothScrolls[index:], e.smoothScrolls[index+1:])
	last := len(e.smoothScrolls) - 1
	e.smoothScrolls[last] = smoothScroll{}
	e.smoothScrolls = e.smoothScrolls[:last]
}

// cancelSmoothScroll stops an active wheel animation for a target, so a direct
// scroll, scrollbar drag, or page key is not overwritten by an older ease.
func (e *Engine) cancelSmoothScroll(viewport bool, path []int) {
	if len(e.smoothScrolls) == 0 {
		return
	}
	if viewport {
		if index := e.findSmooth(true, ""); index >= 0 {
			e.removeSmooth(index)
		}
		return
	}
	if index := e.findSmooth(false, pathKey(path)); index >= 0 {
		e.removeSmooth(index)
	}
}

// setSmooth writes or replaces the animation for a target.
func (e *Engine) setSmooth(viewport bool, path []int, key string, current, target float64, maxOffset int) {
	index := e.findSmooth(viewport, key)
	if target == current {
		if index >= 0 {
			e.removeSmooth(index)
		}
		return
	}
	entry := smoothScroll{
		viewport:  viewport,
		path:      append([]int(nil), path...),
		key:       key,
		current:   current,
		target:    target,
		maxOffset: maxOffset,
	}
	if index >= 0 {
		e.smoothScrolls[index] = entry
		return
	}
	e.smoothScrolls = append(e.smoothScrolls, entry)
}

// viewportScrollLimit reports the largest alternate-screen scroll offset.
func (e *Engine) viewportScrollLimit() int {
	if e.state == nil || e.state.Mode() != screen.Alt {
		return 0
	}
	return max(e.treeHeight-e.state.Size().Height, 0)
}

// pathScrollLimit reports the largest offset a painted scroll view allows, or
// -1 when the extent is unknown.
func (e *Engine) pathScrollLimit(path []int) int {
	extent, viewport := e.paintedScrollExtent(path)
	if extent <= 0 && viewport <= 0 {
		return -1
	}
	return max(extent-viewport, 0)
}

// scrollOffsetAt reports the current offset of a painted scroll path.
func (e *Engine) scrollOffsetAt(path []int) int {
	if store, ok := e.paintedOffsetStore(path); ok {
		return store.ScrollOffsetValue()
	}
	return e.scroll.offsetValue(path)
}

// smoothViewportBy adds rows to the alternate-screen wheel target, or scrolls
// it directly when smoothing is off.
func (e *Engine) smoothViewportBy(rows int, now time.Time) {
	if !e.smooth {
		e.scrollOnLoop(rows)
		return
	}
	if rows == 0 || e.state == nil || e.state.Mode() != screen.Alt {
		return
	}
	limit := e.viewportScrollLimit()
	current, target := float64(e.scrollOffset), float64(e.scrollOffset)
	if index := e.findSmooth(true, ""); index >= 0 {
		current = e.smoothScrolls[index].current
		target = e.smoothScrolls[index].target
	}
	target = min(max(target+float64(rows), 0), float64(limit))
	e.setSmooth(true, nil, "", current, target, limit)
	e.forceDraw.Store(true)
}

// smoothPathBy adds delta to a scroll view wheel target, or scrolls it directly
// when smoothing is off.
func (e *Engine) smoothPathBy(path []int, delta int, now time.Time) {
	if !e.smooth {
		e.applyScrollCommand(element.ScrollCommand{Path: path, Delta: delta}, now)
		return
	}
	if delta == 0 {
		return
	}
	key := pathKey(path)
	current := float64(e.scrollOffsetAt(path))
	target := current
	if index := e.findSmooth(false, key); index >= 0 {
		current = e.smoothScrolls[index].current
		target = e.smoothScrolls[index].target
	}
	limit := e.pathScrollLimit(path)
	target += float64(delta)
	if limit >= 0 {
		target = min(max(target, 0), float64(limit))
		if current > float64(limit) {
			current = float64(limit)
		}
	}
	e.scroll.recordActivity(path, now)
	e.setSmooth(false, path, key, current, target, limit)
	e.forceDraw.Store(true)
}

// applySmoothOffset writes one rounded offset of an easing animation to its
// viewport or scroll view.
func (e *Engine) applySmoothOffset(anim *smoothScroll, offset int, now time.Time) {
	if anim.viewport {
		if e.scrollOffset == offset {
			return
		}
		e.scrollOffset = offset
		e.viewRevision++
		return
	}
	if store, ok := e.paintedOffsetStore(anim.path); ok {
		if store.ScrollOffsetValue() != offset {
			store.ScrollOffsetSet(offset)
			e.scroll.recordActivity(anim.path, now)
			e.viewRevision++
		}
		return
	}
	if e.scroll.offsetValue(anim.path) != offset {
		e.SetOffset(anim.path, offset)
		e.scroll.recordActivity(anim.path, now)
		e.viewRevision++
	}
}

// stepSmoothScroll advances every easing wheel target by dt.
func (e *Engine) stepSmoothScroll(dt time.Duration) {
	if !e.smooth || len(e.smoothScrolls) == 0 || dt <= 0 {
		return
	}
	dt = min(dt, smoothScrollMaxStep)
	alpha := 1 - math.Exp(-float64(dt)/float64(smoothScrollTau))
	if alpha <= 0 {
		return
	}
	now := e.nowTime()
	write := 0
	count := len(e.smoothScrolls)
	for i := 0; i < count; i++ {
		anim := e.smoothScrolls[i]
		diff := anim.target - anim.current
		if math.Abs(diff) <= smoothScrollSnap {
			anim.current = anim.target
		} else {
			anim.current += diff * alpha
			if math.Abs(anim.target-anim.current) <= smoothScrollSnap {
				anim.current = anim.target
			}
		}
		offset := int(math.Round(anim.current))
		if anim.maxOffset >= 0 {
			offset = min(max(offset, 0), anim.maxOffset)
		}
		e.applySmoothOffset(&anim, offset, now)
		if anim.current != anim.target {
			e.smoothScrolls[write] = anim
			write++
		}
	}
	for i := write; i < count; i++ {
		e.smoothScrolls[i] = smoothScroll{}
	}
	e.smoothScrolls = e.smoothScrolls[:write]
}
