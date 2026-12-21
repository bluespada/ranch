package renderer

import (
	"testing"

	"github.com/bluespada/ranch/pkg/style"
)

func TestBufferGrowShouldKeepTheCellSlabWhenCapacityAllows(t *testing.T) {
	buffer := NewBuffer(4, 2)
	buffer.Grow(3)
	slab := buffer.cellMem
	buffer.Set(0, 0, 'a', style.Style{})

	buffer.Grow(4)

	if buffer.cellMem != slab {
		t.Fatal("cellMem changed on Grow, want the existing slab reused")
	}
	if got := buffer.Cell(0, 0).Rune; got != 'a' {
		t.Fatalf("Cell(0,0) = %q, want 'a'", got)
	}
	if got := buffer.Cell(0, 3).Rune; got != ' ' {
		t.Fatalf("Cell(0,3) = %q, want a blank", got)
	}
	if got := buffer.Size(); got.Width != 4 || got.Height != 4 {
		t.Fatalf("Size() = %v, want {4 4}", got)
	}
}
