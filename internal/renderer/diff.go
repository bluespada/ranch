package renderer

// Span is a run of changed cells on one row of a frame.
type Span struct {
	// Y is the row of the span.
	Y int
	// X is the column of the first changed cell.
	X int
	// Cells is the new content of the run, starting at X.
	Cells []Cell
}

// Diff reports the spans that turn previous into next. It is the cell differ
// rendering step of the sheep render engine.
//
// A size change cannot be diffed cell by cell, so every row of next is reported
// and the terminal repaints the whole frame.
func Diff(previous, next *Buffer) []Span {
	if previous.Size() != next.Size() {
		spans := make([]Span, 0, next.height)
		for y := 0; y < next.height; y++ {
			spans = append(spans, Span{Y: y, Cells: cloneRow(next, y)})
		}
		return spans
	}
	var spans []Span
	for y := 0; y < next.height; y++ {
		first, last := -1, -1
		for x := 0; x < next.width; x++ {
			index := y*next.width + x
			different := previous.cells[index] != next.cells[index]
			if !different && (previous.markCount != 0 || next.markCount != 0) {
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
		if first < 0 {
			continue
		}
		if next.cells[y*next.width+first].Wide && first > 0 {
			first--
		}
		if next.cells[y*next.width+last].Wide && last < next.width-1 {
			last++
		}
		spans = append(spans, Span{
			Y:     y,
			X:     first,
			Cells: append([]Cell(nil), next.cells[y*next.width+first:y*next.width+last+1]...),
		})
	}
	return spans
}

func cloneRow(buffer *Buffer, y int) []Cell {
	return append([]Cell(nil), buffer.cells[y*buffer.width:(y+1)*buffer.width]...)
}
