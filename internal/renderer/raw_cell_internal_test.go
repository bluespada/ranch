package renderer

import (
	"testing"
	"unsafe"

	"github.com/bluespada/ranch/pkg/style"
)

func TestBufferShouldStoreCellsPointerFreeOffHeapWithInternedLinks(t *testing.T) {
	buffer := NewBuffer(3, 2)
	st := style.Style{Fg: style.Red, Bg: style.Blue, Attrs: style.Bold, Link: "https://example.test"}
	buffer.Set(1, 1, 'x', st)

	if buffer.cellMem == nil {
		t.Fatal("cellMem = nil, want off-heap cell grid")
	}
	wantBytes := 3 * 2 * int(unsafe.Sizeof(rawCell{}))
	if got := buffer.cellMem.Used(); got != wantBytes {
		t.Fatalf("cellMem.Used() = %d, want %d", got, wantBytes)
	}
	if got := buffer.Cell(1, 1); got.Rune != 'x' || got.Style != st {
		t.Fatalf("Cell(1,1) = %+v, want rune 'x' with style %+v", got, st)
	}
	if got := buffer.Cell(1, 1).Style.Link; got != "https://example.test" {
		t.Fatalf("Cell(1,1).Style.Link = %q, want the interned link", got)
	}
}

func TestBufferShouldPreserveRawCellDataAcrossGrowAndTruncate(t *testing.T) {
	buffer := NewBuffer(2, 1)
	st := style.Style{Fg: style.Green, Link: "u"}
	buffer.Set(1, 0, 'q', st)

	buffer.Grow(2)
	grown := buffer.Cell(1, 0)
	buffer.Truncate(1)
	shrunk := buffer.Cell(1, 0)

	if grown.Rune != 'q' || grown.Style != st {
		t.Fatalf("grown cell = %+v, want rune 'q' with style %+v", grown, st)
	}
	if shrunk.Rune != 'q' || shrunk.Style != st {
		t.Fatalf("shrunk cell = %+v, want rune 'q' with style %+v", shrunk, st)
	}
}
