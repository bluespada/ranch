package renderer

import "github.com/bluespada/ranch/pkg/element"

// Region is a set of changed rectangles in frame coordinates. Rects returns a
// clipped, merged view; a region with no rects covers nothing. An empty rect
// added with Add makes the region full-frame.
type Region struct {
	rects  []element.Rect
	full   bool
	clips  bool
	width  int
	height int
	// rowsSorted reports that rects are in ascending row order without
	// overlapping rows, so a writer can walk them with a cursor.
	rowsSorted bool
}

// Add includes rect in the region. When a frame size is set, rects are clipped
// to it; a rect outside an unset frame is treated as full-frame damage.
func (r *Region) Add(rect element.Rect) {
	if r.full {
		return
	}
	if r.clips && r.width > 0 && r.height > 0 {
		rect = intersectRect(rect, element.Rect{Width: r.width, Height: r.height})
		if rect.Width <= 0 || rect.Height <= 0 {
			return
		}
	}
	r.rects = append(r.rects, rect)
}

// Full marks the whole frame as damaged.
func (r *Region) Full() {
	r.full = true
	r.rects = nil
}

// Clear removes all damage from the region.
func (r *Region) Clear() {
	r.full = false
	r.rects = nil
}

// Empty reports whether the region covers nothing.
func (r *Region) Empty() bool {
	return !r.full && len(r.rects) == 0
}

// Rects returns the merged, clipped rectangles of the region.
func (r *Region) Rects() []element.Rect {
	if r.full {
		return nil
	}
	return mergeRects(r.rects)
}

// FullRegion returns a region covering width by height.
func FullRegion(width, height int) Region {
	return Region{width: width, height: height, clips: true, full: true}
}

// mergeRects clips, drops, and merges overlapping or adjacent rectangles.
// Neighbouring rectangles sharing a horizontal edge or a vertical edge become
// one rectangle, which keeps the row list small for long runs of damage.
func mergeRects(rects []element.Rect) []element.Rect {
	return mergeRectsInto(make([]element.Rect, 0, len(rects)), rects)
}

// mergeRectsInto appends rects to dst and merges touching ones in place, so a
// caller with scratch storage does not allocate the merged list.
func mergeRectsInto(merged []element.Rect, rects []element.Rect) []element.Rect {
	for _, rect := range rects {
		if rect.Width <= 0 || rect.Height <= 0 {
			continue
		}
		merged = append(merged, rect)
	}
	for changed := true; changed; {
		changed = false
		for i := range merged {
			for j := i + 1; j < len(merged); j++ {
				if union, ok := unionRects(merged[i], merged[j]); ok {
					merged[i] = union
					merged = append(merged[:j], merged[j+1:]...)
					changed = true
				}
			}
		}
	}
	return merged
}

func unionRects(a, b element.Rect) (element.Rect, bool) {
	if !rectsTouch(a, b) {
		return element.Rect{}, false
	}
	left := min(a.X, b.X)
	top := min(a.Y, b.Y)
	right := 0
	if a.Width <= 0 {
		right = b.X + b.Width
	} else if b.Width <= 0 {
		right = a.X + a.Width
	} else {
		right = max(a.X+a.Width, b.X+b.Width)
	}
	bottom := 0
	if a.Height <= 0 {
		bottom = b.Y + b.Height
	} else if b.Height <= 0 {
		bottom = a.Y + a.Height
	} else {
		bottom = max(a.Y+a.Height, b.Y+b.Height)
	}
	return element.Rect{X: left, Y: top, Width: right - left, Height: bottom - top}, true
}

func rectsTouch(a, b element.Rect) bool {
	return a.X <= b.X+b.Width && b.X <= a.X+a.Width &&
		a.Y <= b.Y+b.Height && b.Y <= a.Y+a.Height
}

func (r Region) count(width, height int) int {
	if r.full {
		return width * height
	}
	total := 0
	var scratch [64]element.Rect
	merged := scratch[:0]
	if len(r.rects) > cap(scratch) {
		merged = make([]element.Rect, 0, len(r.rects))
	}
	for _, rect := range mergeRectsInto(merged, r.rects) {
		if rect.Width > 0 && rect.Height > 0 {
			total += rect.Width * rect.Height
		}
	}
	return min(total, max(width*height, 0))
}

func intersectRect(a, b element.Rect) element.Rect {
	left := max(a.X, b.X)
	top := max(a.Y, b.Y)
	right := min(a.X+a.Width, b.X+b.Width)
	bottom := min(a.Y+a.Height, b.Y+b.Height)
	if right <= left || bottom <= top {
		return element.Rect{}
	}
	return element.Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
}
