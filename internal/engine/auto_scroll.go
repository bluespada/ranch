package engine

import (
	"math"
	"time"

	"github.com/bluespada/ranch/pkg/element"
)

// scrollState owns offsets, activity, and pending fractions keyed by painted
// node path.
type scrollState struct {
	offsets  map[string]int
	activity map[string]time.Time
	progress map[string]float64
}

// OffsetAt implements element.PathOffsetStore.
func (e *Engine) OffsetAt(path []int) int { return e.scroll.offsetValue(path) }

// SetOffset implements element.PathOffsetStore.
func (e *Engine) SetOffset(path []int, offset int) { e.scroll.offsetSet(path, offset) }

// ActivityAt implements element.PathOffsetStore.
func (e *Engine) ActivityAt(path []int) time.Time { return e.scroll.activityAt(path) }

// SetProgress implements element.PathOffsetStore.
func (e *Engine) SetProgress(path []int, fraction float64) {
	if e.scroll.progress == nil {
		e.scroll.progress = make(map[string]float64)
	}
	e.scroll.progress[pathKey(path)] = fraction
}

// NowAt implements element.PathOffsetStore.
func (e *Engine) NowAt() time.Time { return e.nowTime() }

// RequestFrameAt records the earliest time a timed repaint is due. Paint calls
// it through element.RequestFrameAt, so the loop can draw without input.
func (e *Engine) RequestFrameAt(at time.Time) {
	if at.IsZero() {
		return
	}
	if e.hideAt.IsZero() || at.Before(e.hideAt) {
		e.hideAt = at
	}
}

// ClearProgress removes the pending scrollbar fraction for one painted path.
func (e *Engine) ClearProgress(path []int) {
	delete(e.scroll.progress, pathKey(path))
}

// ProgressAt implements element.PathOffsetStore. A pending zero reports NaN so
// implementations without ProgressPending keep treating a plain zero as absent.
func (e *Engine) ProgressAt(path []int) float64 {
	fraction, pending := e.ProgressPending(path)
	if pending && fraction == 0 {
		return math.NaN()
	}
	return fraction
}

// ProgressPending reports a pending fraction and whether one is set, so a
// pending zero still moves the view to the top.
func (e *Engine) ProgressPending(path []int) (float64, bool) {
	if e.scroll.progress == nil {
		return 0, false
	}
	fraction, ok := e.scroll.progress[pathKey(path)]
	return fraction, ok
}

// offsetValue reports the stored offset for one painted path.
func (s *scrollState) offsetValue(path []int) int {
	if s.offsets == nil {
		return 0
	}
	return s.offsets[pathKey(path)]
}

// offsetSet writes an offset for one painted path.
func (s *scrollState) offsetSet(path []int, offset int) {
	if s.offsets == nil {
		s.offsets = make(map[string]int)
	}
	s.offsets[pathKey(path)] = offset
}

// activityAt reports the last scroll activity for one painted path.
func (s *scrollState) activityAt(path []int) time.Time {
	if s.activity == nil {
		return time.Time{}
	}
	return s.activity[pathKey(path)]
}

// recordActivity marks scroll activity at now for one painted path.
func (s *scrollState) recordActivity(path []int, now time.Time) {
	if s.activity == nil {
		s.activity = make(map[string]time.Time)
	}
	s.activity[pathKey(path)] = now
}

// pathKey identifies one painted scroll view across frames.
func pathKey(path []int) string {
	key := make([]byte, 0, len(path)*3)
	for _, index := range path {
		key = append(key, byte(index>>8), byte(index), ',')
	}
	return string(key)
}

// nowTime reports the clock the engine uses for scroll activity.
func (e *Engine) nowTime() time.Time {
	if e.now != nil {
		return e.now()
	}
	return time.Now()
}

// paintedScrollNode finds the painted node at path.
func (e *Engine) paintedScrollNode(path []int) (element.Node, bool) {
	node := e.root
	for _, index := range path {
		if index < 0 || index >= len(node.Children) {
			return element.Node{}, false
		}
		node = node.Children[index]
	}
	return node, true
}

// paintedOffsetStore finds an application-owned offset at a painted path. A
// wrapper with no offset store falls back to engine-owned path offsets.
func (e *Engine) paintedOffsetStore(path []int) (element.ScrollOffsetStore, bool) {
	node, found := e.paintedScrollNode(path)
	if !found {
		return nil, false
	}
	store, ok := node.Element.(element.ScrollOffsetStore)
	if owner, owns := node.Element.(element.HasScrollOffsetStore); owns && !owner.HasScrollOffsetStore() {
		return nil, false
	}
	return store, ok
}

// paintedScrollExtent reports the measured content extent and viewport of a
// painted scroll view.
func (e *Engine) paintedScrollExtent(path []int) (int, int) {
	node, ok := e.paintedScrollNode(path)
	if !ok {
		return 0, 0
	}
	if scroll, ok := node.Element.(element.ScrollExtentSource); ok {
		return scroll.ScrollExtent(node.Rect.Size(), node.Env)
	}
	return 0, node.Rect.Size().Height
}

// scrollPath redirects a wheel target to a wrapper's inner scroll view when the
// wrapper paints its content as a child.
func (e *Engine) scrollPath(path []int) []int {
	node, ok := e.paintedScrollNode(path)
	if !ok {
		return path
	}
	if target, ok := node.Element.(element.ScrollTargetPath); ok {
		return target.ScrollTargetPath(path)
	}
	return path
}

// applyScrollCommand writes a scroll command to the target view's offset store
// and marks activity. Physics clamping happens when the view paints.
func (e *Engine) applyScrollCommand(command element.ScrollCommand, now time.Time) {
	e.cancelSmoothScroll(false, command.Path)
	if command.UseFraction {
		e.SetProgress(command.Path, command.Fraction)
		e.scroll.recordActivity(command.Path, now)
		e.viewRevision++
		e.forceDraw.Store(true)
		if store, ok := e.paintedOffsetStore(command.Path); ok {
			extent, viewport := e.paintedScrollExtent(command.Path)
			offset := int(float64(max(extent-viewport, 0)) * command.Fraction)
			if store.ScrollOffsetValue() != offset {
				store.ScrollOffsetSet(offset)
			}
			e.ClearProgress(command.Path)
		}
		return
	}
	if command.Delta == 0 {
		return
	}
	if store, ok := e.paintedOffsetStore(command.Path); ok {
		store.ScrollOffsetSet(store.ScrollOffsetValue() + command.Delta)
		e.scroll.recordActivity(command.Path, now)
		e.viewRevision++
		e.forceDraw.Store(true)
		return
	}
	e.SetOffset(command.Path, e.scroll.offsetValue(command.Path)+command.Delta)
	e.scroll.recordActivity(command.Path, now)
	e.viewRevision++
	e.forceDraw.Store(true)
}

// prune drops state for painted paths the current tree no longer holds, so a
// view that unmounts does not keep its offsets, activity, and progress forever.
// The root node's path is the empty key and always stays.
func (s *scrollState) prune(root element.Node) {
	if s == nil {
		return
	}
	for key := range s.offsets {
		if !paintedPathExists(root, key) {
			delete(s.offsets, key)
		}
	}
	for key := range s.activity {
		if !paintedPathExists(root, key) {
			delete(s.activity, key)
		}
	}
	for key := range s.progress {
		if !paintedPathExists(root, key) {
			delete(s.progress, key)
		}
	}
}

// paintedPathExists reports whether root still holds the child path encoded by
// pathKey.
func paintedPathExists(root element.Node, key string) bool {
	if len(key)%3 != 0 {
		return false
	}
	node := root
	for i := 0; i+3 <= len(key); i += 3 {
		index := int(key[i])<<8 | int(key[i+1])
		if index < 0 || index >= len(node.Children) {
			return false
		}
		node = node.Children[index]
	}
	return true
}
