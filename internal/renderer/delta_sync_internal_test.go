package renderer

import (
	"testing"

	"github.com/bluespada/ranch/pkg/style"
)

func TestBufferShouldFullCopyWhenTheBackBufferWasResized(t *testing.T) {
	front := NewBuffer(4, 2)
	back := NewBuffer(4, 2)
	front.Prepare(nil, 4, 2)
	back.Prepare(front, 4, 2)
	back.Set(1, 0, 'a', style.Style{})
	back.FinishFrame(front)
	front, back = back, front

	// Simulate the previous frame shrinking to one visible row while its
	// delta base stays attached to the old back buffer.
	front.height = 1
	front.cells = front.cells[:front.width]
	front.extents = front.extents[:1]
	back.Prepare(front, 4, 1)

	if got := back.Cell(0, 0).Rune; got != ' ' {
		t.Fatalf("back cell (0,0) = %q, want a blank space after the full copy", got)
	}
	if got := back.Cell(1, 0).Rune; got != 'a' {
		t.Fatalf("back cell (1,0) = %q, want the previous frame's glyph", got)
	}
}

func TestBufferShouldSyncSwappedFramesByTheirChangedCells(t *testing.T) {
	front := NewBuffer(4, 2)
	back := NewBuffer(4, 2)
	front.Prepare(nil, 4, 2)
	back.Prepare(front, 4, 2)
	back.Set(1, 0, 'a', style.Style{})
	back.Set(3, 1, 'z', style.Style{})
	back.FinishFrame(front)
	front, back = back, front

	back.Prepare(front, 4, 2)

	if got := back.Cell(1, 0).Rune; got != 'a' {
		t.Fatalf("back cell (1,0) = %q, want 'a'", got)
	}
	if got := back.Cell(3, 1).Rune; got != 'z' {
		t.Fatalf("back cell (3,1) = %q, want 'z'", got)
	}
	if got := back.Cell(0, 0).Rune; got != ' ' {
		t.Fatalf("back cell (0,0) = %q, want blank", got)
	}
}

func TestBufferShouldNotAllocateWhenSteadyFramesSwapThroughDeltaSync(t *testing.T) {
	front := NewBuffer(4, 2)
	back := NewBuffer(4, 2)
	front.Prepare(nil, 4, 2)
	back.Prepare(front, 4, 2)
	back.Set(1, 0, 'a', style.Style{})
	back.FinishFrame(front)
	front, back = back, front

	allocs := testing.AllocsPerRun(100, func() {
		back.Prepare(front, 4, 2)
		back.setTrackedCell(1, 0, 'a')
		back.FinishFrame(front)
		front, back = back, front
	})

	if allocs != 0 {
		t.Fatalf("steady delta frame allocated %v times, want 0", allocs)
	}
}

func (b *Buffer) setTrackedCell(x, y int, r rune) {
	b.Set(x, y, r, style.Style{})
}

func TestBufferShouldFallBackToAFullCopyWhenTheChangedBaseDoesNotMatch(t *testing.T) {
	previous := NewBuffer(4, 1)
	previous.Set(0, 0, 'a', style.Style{})
	previous.Set(2, 0, 'b', style.Style{})
	next := NewBuffer(4, 1)

	next.Prepare(previous, 4, 1)

	if got := next.Cell(0, 0).Rune; got != 'a' {
		t.Fatalf("next cell (0,0) = %q, want 'a'", got)
	}
	if got := next.Cell(2, 0).Rune; got != 'b' {
		t.Fatalf("next cell (2,0) = %q, want 'b'", got)
	}
}

func TestBufferShouldUseFullySyncedCellsAfterGrowingAClearedDeltaBase(t *testing.T) {
	front := NewBuffer(4, 1)
	back := NewBuffer(4, 1)
	front.Prepare(nil, 4, 1)
	back.Prepare(front, 4, 1)
	back.Set(1, 0, 'q', style.Style{})
	back.FinishFrame(front)
	front, back = back, front
	back.Grow(2)
	back.Prepare(front, 4, 2)

	if got := back.Cell(1, 0).Rune; got != 'q' {
		t.Fatalf("back cell (1,0) = %q, want 'q'", got)
	}
}
