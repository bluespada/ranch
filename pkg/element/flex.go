package element

import "math"

// flexItem reports the grow and shrink weights an element asks for along its
// parent's main axis. Elements that do not implement it keep their measured size.
type flexItem interface {
	flexGrow() int
	flexShrink() int
	flexMinMax(row bool) (lower, upper int)
}

// FlexItem is how an element outside this package joins flex sizing. A parent
// box reads these methods the same way it reads a Box's Grow, Shrink, and
// MinWidth, MaxWidth, MinHeight, and MaxHeight fields. Box and the elements in
// this package implement flex sizing directly and do not need this interface.
type FlexItem interface {
	// FlexGrow reports the share of free main-axis space the element takes.
	FlexGrow() int
	// FlexShrink reports the share of missing main-axis space the element absorbs.
	FlexShrink() int
	// FlexMinMax bounds the main-axis size the element can take. Zero means
	// unbounded.
	FlexMinMax(row bool) (lower, upper int)
}

// flexWeights reports the grow or shrink weight of child.
func flexWeights(child Element, growing bool) (int, bool) {
	if item, ok := child.(flexItem); ok {
		if growing {
			return item.flexGrow(), item.flexGrow() > 0
		}
		return item.flexShrink(), item.flexShrink() > 0
	}
	if item, ok := child.(FlexItem); ok {
		if growing {
			return item.FlexGrow(), item.FlexGrow() > 0
		}
		return item.FlexShrink(), item.FlexShrink() > 0
	}
	return 0, false
}

// flexBounds reports the main-axis bounds of child.
func flexBounds(row bool, child Element) (lower, upper int) {
	if item, ok := child.(flexItem); ok {
		return item.flexMinMax(row)
	}
	if item, ok := child.(FlexItem); ok {
		return item.FlexMinMax(row)
	}
	return 0, 0
}

// mainSize reports the size of s along the main axis of a row or column box.
func mainSize(row bool, s Size) int {
	if row {
		return s.Width
	}
	return s.Height
}

// setMainSize reports s with its main-axis extent changed to size.
func setMainSize(row bool, s Size, size int) Size {
	if row {
		s.Width = size
	} else {
		s.Height = size
	}
	return s
}

// flexMinMax reports the bounds of a Box; other flex items override it.
func (b Box) flexMinMax(row bool) (lower, upper int) {
	if row {
		return max(b.Style.MinWidth, 0), b.Style.MaxWidth
	}
	return max(b.Style.MinHeight, 0), b.Style.MaxHeight
}

func (b Box) flexGrow() int { return b.Style.Grow }

func (b Box) flexShrink() int { return b.Style.Shrink }

// clampFlex bounds a measured main-axis size for a child.
func clampFlex(row bool, child Element, size int) int {
	minSize, maxSize := flexBounds(row, child)
	if minSize > size {
		size = minSize
	}
	if maxSize > 0 && size > maxSize {
		size = maxSize
	}
	return max(size, 0)
}

// measureChildren measures children and applies flex bounds and distribution.
// Children measure against the full main axis: capping each child at the
// remaining space before distribution would hide overflow from shrink
// weights and starve grow weights of the space they compete for. The
// distribution pass then clamps every result to the child's min/max.
func measureChildren(children []Element, inner Constraints, row bool, main, gap int, sizes []Size) {
	used := gapTotal(len(children), gap)
	if pool := parallelMeasurePool(inner.Env.layout, children); pool != nil {
		parallelChildren := inner
		measureChildrenParallel(pool, children, &parallelChildren, row, sizes)
		for i := range sizes {
			used += mainSize(row, sizes[i])
		}
	} else {
		for i, child := range children {
			size := child.Measure(inner)
			sizes[i] = setMainSize(row, size, clampFlex(row, child, mainSize(row, size)))
			used += mainSize(row, sizes[i])
		}
	}
	free := main - used
	if free == 0 || main <= 0 {
		return
	}
	if free > 0 {
		distributeFlex(children, sizes, row, free, true)
	} else {
		distributeFlex(children, sizes, row, -free, false)
	}
}

// parallelMeasurePool reports the engine pool when every child is a pure leaf
// whose Measure only reads its arguments and the locked layout cache. Any
// custom or stateful element forces the serial path so callback order stays
// observable and deterministic.
func parallelMeasurePool(cache *LayoutCache, children []Element) WorkerPool {
	pool := cache.workerPool()
	if pool == nil || pool.Workers() <= 1 || len(children) < 64 {
		return nil
	}
	for _, child := range children {
		switch child.(type) {
		case Text, Separator:
		default:
			return nil
		}
	}
	return pool
}

// gapTotal reports the space n children spend on gaps of size gap.
func gapTotal(n, gap int) int {
	if n <= 1 || gap <= 0 {
		return 0
	}
	return (n - 1) * gap
}

// distributeFlex shares delta among children weighted by grow or shrink. A
// child that reaches its min or max gives its unused share back, which is
// redistributed among the remaining weighted children.
func distributeFlex(children []Element, sizes []Size, row bool, delta int, growing bool) {
	var buffers [2][64]int
	weighted := buffers[0][:0]
	if len(children) > len(buffers[0]) {
		weighted = make([]int, 0, len(children))
	}
	for i, child := range children {
		if _, ok := flexWeight(child, growing); ok {
			weighted = append(weighted, i)
		}
	}
	slot := 0
	// Give each weighted child its floored share, then hand the leftover cells
	// to the weighted children in order. A child at its bound cannot take its
	// share, so redistribute that share among the remaining weighted children.
	for delta > 0 && len(weighted) > 0 {
		var weightSum int64
		for _, i := range weighted {
			weight, _ := flexWeight(children[i], growing)
			weightSum += int64(weight)
		}
		if weightSum <= 0 {
			return
		}
		slot ^= 1
		active := buffers[slot][:0]
		if len(weighted) > len(buffers[slot]) {
			active = make([]int, 0, len(weighted))
		}
		allocated := 0
		for _, i := range weighted {
			weight, _ := flexWeight(children[i], growing)
			share := int(math.Round(float64(delta) * float64(weight) / float64(weightSum)))
			share = min(max(share, 0), delta)
			current := mainSize(row, sizes[i])
			next := clampFlex(row, children[i], current+sign(growing)*share)
			applied := next - current
			if sign(growing)*applied > 0 {
				active = append(active, i)
				allocated += abs(applied)
			}
			sizes[i] = setMainSize(row, sizes[i], next)
		}
		for allocated < delta && len(active) > 0 {
			progress := false
			for _, i := range active {
				if allocated == delta {
					break
				}
				current := mainSize(row, sizes[i])
				next := clampFlex(row, children[i], current+sign(growing))
				if applied := next - current; sign(growing)*applied > 0 {
					sizes[i] = setMainSize(row, sizes[i], next)
					allocated++
					progress = true
				}
			}
			if !progress {
				break
			}
		}
		if allocated == 0 {
			return
		}
		delta = max(delta-allocated, 0)
		weighted = active
	}
}

// abs reports the magnitude of n.
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// sign reports the direction of a grow or shrink step.
func sign(growing bool) int {
	if growing {
		return 1
	}
	return -1
}

// flexWeight reports the grow or shrink weight of child, and whether it has one.
func flexWeight(child Element, growing bool) (int, bool) {
	return flexWeights(child, growing)
}

// flexSizes returns a stack-backed slice of n sizes, allocating only for large
// child lists.

// measureChildrenParallel measures the children with the worker pool. It is
// separate so the serial path does not capture inner in a closure.
func measureChildrenParallel(pool WorkerPool, children []Element, inner *Constraints, row bool, sizes []Size) {
	pool.Parallel(len(children), func(i int) {
		size := children[i].Measure(*inner)
		sizes[i] = setMainSize(row, size, clampFlex(row, children[i], mainSize(row, size)))
	})
}
