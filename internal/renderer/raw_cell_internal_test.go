package renderer

import (
	"testing"
	"unsafe"

	"github.com/bluespada/ranch/pkg/style"
)

func TestRawCellLayoutIsThreeZeroPaddedWords(t *testing.T) {
	var cell rawCell
	if got := unsafe.Sizeof(cell); got != 24 {
		t.Fatalf("unsafe.Sizeof(rawCell{}) = %d, want 24", got)
	}
	offsets := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"Rune", unsafe.Offsetof(cell.Rune), 0},
		{"Fg", unsafe.Offsetof(cell.Fg), 4},
		{"Bg", unsafe.Offsetof(cell.Bg), 8},
		{"Link", unsafe.Offsetof(cell.Link), 12},
		{"Attrs", unsafe.Offsetof(cell.Attrs), 16},
		{"Wide", unsafe.Offsetof(cell.Wide), 18},
	}
	for _, offset := range offsets {
		if offset.got != offset.want {
			t.Fatalf("unsafe.Offsetof(rawCell.%s) = %d, want %d", offset.name, offset.got, offset.want)
		}
	}

	buffer := NewBuffer(9, 3)
	check := func(stage string) {
		t.Helper()
		for i := range buffer.cells {
			bytes := unsafe.Slice((*byte)(unsafe.Pointer(&buffer.cells[i])), int(unsafe.Sizeof(rawCell{})))
			for pad := 19; pad < 24; pad++ {
				if bytes[pad] != 0 {
					t.Fatalf("%s: cell %d pad byte %d = %d, want 0", stage, i, pad, bytes[pad])
				}
			}
		}
	}
	check("new buffer")
	buffer.Set(1, 0, ' ', style.Style{Fg: style.Red, Bg: style.Blue, Attrs: style.Reverse, Link: "https://example.test"})
	check("styled cell")
	buffer.SetText(0, 1, "hello", style.Style{Attrs: style.Bold})
	check("text run")
	buffer.SetRun(3, 2, 4, ' ', style.Style{Bg: style.Green})
	check("styled run")
	buffer.SetCluster(6, 0, '界', "", style.Style{Fg: style.Cyan})
	check("wide cluster")
	previous := NewBuffer(9, 3)
	previous.Prepare(nil, 9, 3)
	buffer.Prepare(previous, 9, 3)
	check("prepared")
	buffer.Grow(5)
	check("grown")
	buffer.Truncate(2)
	check("truncated")
}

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
