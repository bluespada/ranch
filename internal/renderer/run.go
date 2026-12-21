package renderer

import (
	"github.com/bluespada/ranch/internal/sheep"
	"github.com/bluespada/ranch/pkg/style"
)

func lowBits(n int) uint64 {
	if n <= 0 {
		return 0
	}
	if n >= 64 {
		return ^uint64(0)
	}
	return uint64(1)<<uint(n) - 1
}

func bitRange(from, to int) uint64 {
	return lowBits(to) &^ lowBits(from)
}

func orRangeBits(bits []uint64, index, count int) {
	if index < 0 || count <= 0 || len(bits) == 0 {
		return
	}
	end := index + count
	first := index >> 6
	last := (end - 1) >> 6
	if first == last {
		if first < len(bits) {
			bits[first] |= bitRange(index&63, index&63+count)
		}
		return
	}
	if first < len(bits) {
		bits[first] |= ^uint64(0) << uint(index&63)
	}
	for w := first + 1; w < last && w < len(bits); w++ {
		bits[w] = ^uint64(0)
	}
	if last < len(bits) {
		if tail := end & 63; tail == 0 {
			bits[last] = ^uint64(0)
		} else {
			bits[last] |= lowBits(tail)
		}
	}
}

func orBits(bits []uint64, index int, mask uint64) {
	if mask == 0 || index < 0 {
		return
	}
	word := index >> 6
	shift := uint(index & 63)
	if word < len(bits) {
		bits[word] |= mask << shift
	}
	if shift != 0 && word+1 < len(bits) {
		bits[word+1] |= mask >> (64 - shift)
	}
}

// plainRunRange reports whether every old cell in the run can be overwritten
// by a single-width printable run without resetting a wide neighbor.
func (b *Buffer) plainRunRange(base, count int) bool {
	for i := 0; i < count; i++ {
		old := b.cells[base+i]
		if old.Wide || old.Rune < 0x20 || old.Rune >= 0x7F {
			return false
		}
	}
	return true
}

func printableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] >= 0x7F {
			return false
		}
	}
	return true
}

// fillRun writes count identical printable ASCII cells and keeps the damage
// bits and row extent identical to the per-cell writeWidth1 path.
func (b *Buffer) fillRun(y, base, count int, r rune, st style.Style) {
	next := rawFrom(r, st, false)
	value := rawTriple(next)
	if !b.tracked {
		sheep.FillRun(asTriples(b.cells[base:base+count]), value)
		return
	}
	run := asTriples(b.cells[base : base+count])
	changed := false
	for off := 0; off < count; off += 64 {
		chunk := min(64, count-off)
		mask := sheep.MaskNotEqual(run[off:off+chunk], value)
		if mask == 0 {
			continue
		}
		changed = true
		orBits(b.changed, base+off, mask)
	}
	if changed {
		sheep.FillRun(run, value)
		if y < len(b.extents) {
			b.extents[y] = -1
		}
	}
	orRangeBits(b.painted, base, count)
}

// fillText writes a printable ASCII string with one style and keeps the same
// damage state as the per-cell writeWidth1 path.
func (b *Buffer) fillText(y, base int, s string, st style.Style) {
	template := rawCell{Fg: st.Fg, Bg: st.Bg, Attrs: st.Attrs, Link: internLink(st.Link)}
	count := len(s)
	if !b.tracked {
		for i := 0; i < count; i++ {
			cell := template
			cell.Rune = rune(s[i])
			b.cells[base+i] = cell
		}
		return
	}
	changed := false
	for off := 0; off < count; off += 64 {
		chunk := min(64, count-off)
		var mask uint64
		for i := 0; i < chunk; i++ {
			index := base + off + i
			cell := template
			cell.Rune = rune(s[off+i])
			if b.cells[index] == cell {
				continue
			}
			mask |= 1 << uint(i)
			b.cells[index] = cell
		}
		if mask != 0 {
			changed = true
			orBits(b.changed, base+off, mask)
		}
	}
	if changed && y < len(b.extents) {
		b.extents[y] = -1
	}
	orRangeBits(b.painted, base, count)
}
