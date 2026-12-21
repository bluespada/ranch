package renderer

import (
	"math/rand"
	"testing"

	"github.com/bluespada/ranch/pkg/style"
)

func scalarContentAt(b *Buffer, index int) bool {
	return b.cells[index] != blankRaw || (b.markCount != 0 && b.markAt(index) != "")
}

func scalarRowExtent(b *Buffer, y int) int {
	if b == nil || y < 0 || y >= b.height {
		return 0
	}
	extent := 0
	start := y * b.width
	for x := 0; x < b.width; x++ {
		if scalarContentAt(b, start+x) {
			extent = x + 1
		}
	}
	return extent
}

func scalarRowBounds(previous, next *Buffer, y int) (int, int) {
	start := y * next.width
	first, last := -1, -1
	for x := 0; x < next.width; x++ {
		index := start + x
		if previous.cells[index] == next.cells[index] && previous.markAt(index) == next.markAt(index) {
			continue
		}
		if first < 0 {
			first = x
		}
		last = x
	}
	return first, last
}

func scalarDiff(previous, next *Buffer) []Span {
	if previous.Size() != next.Size() {
		spans := make([]Span, 0, next.height)
		for y := 0; y < next.height; y++ {
			start := y * next.width
			spans = append(spans, Span{Y: y, Cells: next.cells[start : start+next.width]})
		}
		return spans
	}
	var spans []Span
	for y := 0; y < next.height; y++ {
		first, last := scalarRowBounds(previous, next, y)
		if first < 0 {
			continue
		}
		start := y * next.width
		if next.cells[start+first].Wide && first > 0 {
			first--
		}
		if next.cells[start+last].Wide && last < next.width-1 {
			last++
		}
		spans = append(spans, Span{Y: y, X: first, Cells: next.cells[start+first : start+last+1]})
	}
	return spans
}

func fillOracleBuffer(rng *rand.Rand, b *Buffer, marks bool) {
	styles := []style.Style{
		{},
		{Fg: style.Red},
		{Bg: style.Blue, Attrs: style.Bold},
		{Attrs: style.Reverse},
		{Link: "https://example.test/oracle"},
	}
	for y := 0; y < b.height; y++ {
		for x := 0; x < b.width; x++ {
			if rng.Intn(4) == 0 {
				continue
			}
			st := styles[rng.Intn(len(styles))]
			switch rng.Intn(6) {
			case 0:
				b.Set(x, y, ' ', st)
			case 1:
				b.Set(x, y, rune(0x20+rng.Intn(0x5F)), st)
			case 2:
				if x+1 < b.width {
					b.SetCluster(x, y, '界', "", st)
				}
			case 3:
				if marks {
					b.SetCluster(x, y, ' ', "\u0305", st)
				}
			default:
				b.SetText(x, y, "abc", st)
			}
		}
	}
}

func TestRowQueriesMatchScalarOracle(t *testing.T) {
	rng := rand.New(rand.NewSource(77))
	for iter := 0; iter < 120; iter++ {
		width := 1 + rng.Intn(90)
		height := 1 + rng.Intn(4)
		marks := rng.Intn(2) == 0
		previous := NewBuffer(width, height)
		next := NewBuffer(width, height)
		fillOracleBuffer(rng, previous, marks)
		fillOracleBuffer(rng, next, marks)
		if !marks {
			if previous.markCount != 0 || next.markCount != 0 {
				t.Fatal("expected markless buffers")
			}
		}

		for y := 0; y < height; y++ {
			if got, want := next.RowExtent(y), scalarRowExtent(next, y); got != want {
				t.Fatalf("iter %d RowExtent(%d) = %d, want %d (marks %v)", iter, y, got, want, marks)
			}
			if got, want := previousExtentOf(previous, y), scalarRowExtent(previous, y); got != want {
				t.Fatalf("iter %d previousExtentOf(%d) = %d, want %d", iter, y, got, want)
			}
			wantFirst, wantLast := scalarRowBounds(previous, next, y)
			gotFirst, gotLast := rowDiffBounds(previous, next, y)
			if gotFirst != wantFirst || gotLast != wantLast {
				t.Fatalf("iter %d rowDiffBounds(%d) = (%d, %d), want (%d, %d)", iter, y, gotFirst, gotLast, wantFirst, wantLast)
			}
		}

		gotSpans := Diff(previous, next)
		wantSpans := scalarDiff(previous, next)
		if len(gotSpans) != len(wantSpans) {
			t.Fatalf("iter %d Diff returned %d spans, want %d", iter, len(gotSpans), len(wantSpans))
		}
		for i := range gotSpans {
			if gotSpans[i].Y != wantSpans[i].Y || gotSpans[i].X != wantSpans[i].X || len(gotSpans[i].Cells) != len(wantSpans[i].Cells) {
				t.Fatalf("iter %d span %d = {Y:%d X:%d len:%d}, want {Y:%d X:%d len:%d}",
					iter, i, gotSpans[i].Y, gotSpans[i].X, len(gotSpans[i].Cells),
					wantSpans[i].Y, wantSpans[i].X, len(wantSpans[i].Cells))
			}
			for j := range gotSpans[i].Cells {
				if gotSpans[i].Cells[j] != wantSpans[i].Cells[j] {
					t.Fatalf("iter %d span %d cell %d = %+v, want %+v", iter, i, j, gotSpans[i].Cells[j], wantSpans[i].Cells[j])
				}
			}
		}
	}
}

func scalarTrimDeltaSpan(previous, next *Buffer, span Span, prevExtents []int) ([]rawCell, bool) {
	previousExtent := 0
	if prevExtents != nil && span.Y < len(prevExtents) {
		previousExtent = prevExtents[span.Y]
	} else if previous != nil {
		previousExtent = scalarRowExtent(previous, span.Y)
	}
	kept := len(span.Cells)
	hasMarks := next.markCount != 0
	for kept > 0 {
		if cellHasContent(span.Cells[kept-1]) {
			break
		}
		if hasMarks && next.MarksAt(span.X+kept-1, span.Y) != "" {
			break
		}
		kept--
	}
	extent := scalarRowExtent(next, span.Y)
	if span.X >= extent {
		return span.Cells[:0], previousExtent > span.X
	}
	for span.X+kept < extent && kept < len(span.Cells) {
		kept++
	}
	erase := span.X+kept >= extent && previousExtent > span.X+kept
	return span.Cells[:kept], erase
}

func TestTrimDeltaSpanMatchesScalarOracle(t *testing.T) {
	rng := rand.New(rand.NewSource(88))
	for iter := 0; iter < 200; iter++ {
		width := 1 + rng.Intn(70)
		height := 1 + rng.Intn(3)
		marks := rng.Intn(2) == 0
		previous := NewBuffer(width, height)
		next := NewBuffer(width, height)
		fillOracleBuffer(rng, previous, marks)
		fillOracleBuffer(rng, next, marks)
		y := rng.Intn(height)
		x := rng.Intn(width)
		end := x + 1 + rng.Intn(width-x)
		span := Span{Y: y, X: x, Cells: next.cells[y*width+x : y*width+end]}
		var prevExtents []int
		if rng.Intn(2) == 0 {
			prevExtents = make([]int, height)
			for i := range prevExtents {
				prevExtents[i] = scalarRowExtent(previous, i)
			}
		}
		gotCells, gotErase := trimDeltaSpan(previous, next, span, prevExtents)
		wantCells, wantErase := scalarTrimDeltaSpan(previous, next, span, prevExtents)
		if len(gotCells) != len(wantCells) || gotErase != wantErase {
			t.Fatalf("iter %d trimDeltaSpan = %d cells erase %v, want %d cells erase %v", iter, len(gotCells), gotErase, len(wantCells), wantErase)
		}
		for i := range gotCells {
			if gotCells[i] != wantCells[i] {
				t.Fatalf("iter %d trimDeltaSpan cell %d = %+v, want %+v", iter, i, gotCells[i], wantCells[i])
			}
		}
	}
}
