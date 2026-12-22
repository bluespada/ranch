package renderer

import (
	"math/rand"
	"testing"

	"github.com/bluespada/ranch/pkg/style"
)

func TestBitRangeHelpersMatchPerBitLoops(t *testing.T) {
	for words := 1; words <= 4; words++ {
		size := words * 64
		for index := 0; index < size; index++ {
			for count := 0; count <= size-index && count <= 130; count++ {
				want := make([]uint64, words)
				for i := 0; i < count; i++ {
					at := index + i
					want[at>>6] |= 1 << (at & 63)
				}
				got := make([]uint64, words)
				orRangeBits(got, index, count)
				for w := range got {
					if got[w] != want[w] {
						t.Fatalf("orRangeBits(index %d, count %d, words %d) word %d = %#x, want %#x", index, count, words, w, got[w], want[w])
					}
				}
			}
		}
	}
	rng := rand.New(rand.NewSource(21))
	for iter := 0; iter < 5000; iter++ {
		words := 1 + rng.Intn(4)
		size := words * 64
		index := rng.Intn(size)
		mask := rng.Uint64()
		if maxBits := size - index; maxBits < 64 {
			mask &= (uint64(1) << uint(maxBits)) - 1
		}
		want := make([]uint64, words)
		for i := 0; i < 64 && index+i < size; i++ {
			if mask&(1<<uint(i)) != 0 {
				at := index + i
				want[at>>6] |= 1 << (at & 63)
			}
		}
		got := make([]uint64, words)
		orBits(got, index, mask)
		for w := range got {
			if got[w] != want[w] {
				t.Fatalf("orBits(index %d, mask %#x, words %d) word %d = %#x, want %#x", index, mask, words, w, got[w], want[w])
			}
		}
	}
}

func TestRunFastPathMatchesLegacyWrites(t *testing.T) {
	rng := rand.New(rand.NewSource(33))
	fastCases := 0
	for iter := 0; iter < 400; iter++ {
		width := 1 + rng.Intn(140)
		height := 1 + rng.Intn(4)
		y := rng.Intn(height)
		x := rng.Intn(width)
		count := 1 + rng.Intn(width-x)
		st := style.Style{
			Fg:    style.Color(rng.Intn(17)),
			Bg:    style.Color(rng.Intn(17)),
			Attrs: style.Attrs(rng.Intn(1 << 9)),
		}
		if rng.Intn(4) == 0 {
			st.Link = "https://example.test/run"
		}
		useRun := rng.Intn(2) == 0
		var runeValue rune
		var text string
		if useRun {
			runeValue = rune(0x20 + rng.Intn(0x5F))
		} else {
			buf := make([]byte, count)
			for i := range buf {
				buf[i] = byte(0x20 + rng.Intn(0x5F))
			}
			text = string(buf)
		}
		withMarks := rng.Intn(10) == 0
		withWide := rng.Intn(10) == 0

		base := NewBuffer(width, height)
		for i := range base.cells {
			base.cells[i] = rawCell{
				Rune:  rune(0x20 + rng.Intn(0x5F)),
				Fg:    style.Color(rng.Intn(17)),
				Bg:    style.Color(rng.Intn(17)),
				Attrs: style.Attrs(rng.Intn(1 << 9)),
			}
		}
		if withMarks {
			base.setMark(y*width+x, "\u0305")
		}
		if withWide && width > 1 {
			base.cells[y*width+width-1] = rawCell{Wide: true}
			base.plainRows[y] = false
		}
		if base.markCount == 0 && base.plainRunRange(y, y*width+x, count) {
			fastCases++
		}

		tracked := rng.Intn(2) == 0
		var fast, legacy *Buffer
		if tracked {
			fast = NewBuffer(width, height)
			legacy = NewBuffer(width, height)
			fast.Prepare(base, width, height)
			legacy.Prepare(base, width, height)
		} else {
			fast = NewBuffer(width, height)
			legacy = NewBuffer(width, height)
			copy(fast.cells, base.cells)
			copy(fast.plainRows, base.plainRows)
			copy(legacy.cells, base.cells)
			copy(legacy.plainRows, base.plainRows)
		}

		if useRun {
			fast.SetRun(x, y, count, runeValue, st)
			baseIndex := y * width
			for i := 0; i < count; i++ {
				legacy.writeWidth1(x+i, y, baseIndex+x+i, runeValue, st)
			}
		} else {
			fast.SetText(x, y, text, st)
			baseIndex := y * width
			for i := 0; i < len(text); i++ {
				legacy.writeWidth1(x+i, y, baseIndex+x+i, rune(text[i]), st)
			}
		}

		for i := range fast.cells {
			if fast.cells[i] != legacy.cells[i] {
				t.Fatalf("iter %d cell %d = %+v, want %+v (tracked %v run %v marks %v wide %v)", iter, i, fast.cells[i], legacy.cells[i], tracked, useRun, withMarks, withWide)
			}
		}
		if tracked {
			compareWords(t, "painted", fast.painted, legacy.painted)
			compareWords(t, "changed", fast.changed, legacy.changed)
			for i := range fast.extents {
				if fast.RowExtent(i) != legacy.RowExtent(i) {
					t.Fatalf("iter %d RowExtent(%d) = %d, want %d", iter, i, fast.RowExtent(i), legacy.RowExtent(i))
				}
			}
		}
	}
	if fastCases < 100 {
		t.Fatalf("fast path exercised %d times, want at least 100", fastCases)
	}
}

func compareWords(t *testing.T, name string, got, want []uint64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s length = %d, want %d", name, len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s word %d = %#x, want %#x", name, i, got[i], want[i])
		}
	}
}
