package sheep

import "unsafe"

// Triple is one fixed 24-byte frame cell viewed as three little-endian words.
// The kernels in this package compare and fill whole cells without knowing
// which field each word carries, so the renderer can use them for any cell
// layout that is exactly three 64-bit words with no padding.
type Triple [3]uint64

// The block kernels process four cells per call: four cells are 96 bytes,
// which is three 32-byte AVX2 vectors with no over-read and no tail.
// A nil kernel keeps the scalar path, which is also the fallback on non-amd64.
var (
	boundsBlocks func(a, b unsafe.Pointer, blocks int) (first, last int)
	extentBlocks func(cells unsafe.Pointer, blocks int, v0, v1, v2 uint64) int
	fillBlocks   func(dst unsafe.Pointer, blocks int, v0, v1, v2 uint64)
	maskBlocks   func(cells unsafe.Pointer, blocks int, v0, v1, v2 uint64) uint64
	diffBlocks   func(cells unsafe.Pointer, blocks int, v0, v1, v2 uint64) int
)

// Bounds reports the first and last cell that differs between a and b, or -1,
// -1 when every compared cell is equal.
func Bounds(a, b []Triple) (int, int) {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	if n == 0 {
		return -1, -1
	}
	first, last := -1, -1
	base := 0
	if blocks := n >> 2; blocks > 0 && n >= 32 && boundsBlocks != nil {
		first, last = boundsBlocks(unsafe.Pointer(&a[0]), unsafe.Pointer(&b[0]), blocks)
		base = blocks << 2
	}
	for i := base; i < n; i++ {
		if a[i] == b[i] {
			continue
		}
		if first < 0 {
			first = i
		}
		last = i
	}
	return first, last
}

// Extent reports the index after the last cell of cells that differs from
// blank, or 0 when every cell is blank.
func Extent(cells []Triple, blank Triple) int {
	n := len(cells)
	if n == 0 {
		return 0
	}
	blocks := 0
	if n >= 32 {
		blocks = n >> 2
	}
	if blocks > 0 && extentBlocks != nil {
		tail := blocks << 2
		for i := n - 1; i >= tail; i-- {
			if cells[i] != blank {
				return i + 1
			}
		}
		return extentBlocks(unsafe.Pointer(&cells[0]), blocks, blank[0], blank[1], blank[2])
	}
	for i := n - 1; i >= 0; i-- {
		if cells[i] != blank {
			return i + 1
		}
	}
	return 0
}

// AnyDiff reports whether any cell in cells differs from value.
func AnyDiff(cells []Triple, value Triple) bool {
	n := len(cells)
	blocks := 0
	if n >= 32 {
		blocks = n >> 2
	}
	if blocks > 0 && diffBlocks != nil {
		if diffBlocks(unsafe.Pointer(&cells[0]), blocks, value[0], value[1], value[2]) != 0 {
			return true
		}
	}
	for i := blocks << 2; i < n; i++ {
		if cells[i] != value {
			return true
		}
	}
	return false
}

// FillRun writes value to every cell of cells.
func FillRun(cells []Triple, value Triple) {
	n := len(cells)
	base := 0
	if blocks := n >> 2; blocks > 0 && n >= 32 && fillBlocks != nil {
		fillBlocks(unsafe.Pointer(&cells[0]), blocks, value[0], value[1], value[2])
		base = blocks << 2
	}
	for i := base; i < n; i++ {
		cells[i] = value
	}
}

// MaskNotEqual reports which of the first 64 cells differ from value. Bit i
// belongs to cells[i]. Cells past the first 64 are ignored; callers chunk
// longer runs.
func MaskNotEqual(cells []Triple, value Triple) uint64 {
	n := len(cells)
	if n > 64 {
		n = 64
	}
	if n == 0 {
		return 0
	}
	var mask uint64
	base := 0
	if blocks := n >> 2; blocks > 0 && n >= 256 && maskBlocks != nil {
		mask = maskBlocks(unsafe.Pointer(&cells[0]), blocks, value[0], value[1], value[2])
		base = blocks << 2
	}
	for i := base; i < n; i++ {
		if cells[i] != value {
			mask |= 1 << uint(i)
		}
	}
	return mask
}
