package renderer

import "github.com/bluespada/ranch/internal/sheep"

// Span is a run of changed cells on one row of a frame.
type Span struct {
	// Y is the row of the span.
	Y int
	// X is the column of the first changed cell.
	X int
	// Cells is the new content of the run, starting at X.
	Cells []rawCell
}

// Diff reports the spans that turn previous into next. The cell slices of the
// returned spans alias next's grid and the span list reuses next's storage, so
// both stay valid until next changes or Diff runs on next again.
//
// A size change cannot be diffed cell by cell, so every row of next is reported
// and the terminal repaints the whole frame.
func Diff(previous, next *Buffer) []Span {
	previous.flushPending()
	next.flushPending()
	spans := next.diffSpans[:0]
	if previous.Size() != next.Size() {
		for y := 0; y < next.height; y++ {
			start := y * next.width
			spans = append(spans, Span{Y: y, Cells: next.cells[start : start+next.width]})
		}
		next.diffSpans = spans
		return spans
	}
	markless := previous.markCount == 0 && next.markCount == 0
	for y := 0; y < next.height; y++ {
		start := y * next.width
		first, last := -1, -1
		if markless {
			first, last = sheep.Bounds(
				asTriples(previous.cells[start:start+next.width]),
				asTriples(next.cells[start:start+next.width]),
			)
		} else {
			for x := 0; x < next.width; x++ {
				index := start + x
				different := previous.cells[index] != next.cells[index]
				if !different {
					different = previous.markAt(index) != next.markAt(index)
				}
				if !different {
					continue
				}
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		if first < 0 {
			continue
		}
		if next.cells[start+first].Wide && first > 0 {
			first--
		}
		if next.cells[start+last].Wide && last < next.width-1 {
			last++
		}
		spans = append(spans, Span{
			Y:     y,
			X:     first,
			Cells: next.cells[start+first : start+last+1],
		})
	}
	next.diffSpans = spans
	return spans
}
