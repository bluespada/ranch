package sheep

import (
	"math/rand"
	"testing"
)

func randomTriple(rng *rand.Rand) Triple {
	return Triple{rng.Uint64(), rng.Uint64(), rng.Uint64()}
}

func TestBoundsMatchesScalar(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for n := 0; n <= 80; n++ {
		for iter := 0; iter < 12; iter++ {
			a := make([]Triple, n)
			b := make([]Triple, n)
			for i := range a {
				v := randomTriple(rng)
				a[i] = v
				switch rng.Intn(4) {
				case 0:
					b[i] = v
				case 1:
					b[i] = randomTriple(rng)
				case 2:
					b[i] = Triple{}
				case 3:
					b[i] = v
					b[i][rng.Intn(3)] ^= 1
				}
			}
			wantFirst, wantLast := scalarBounds(a, b)
			gotFirst, gotLast := Bounds(a, b)
			if gotFirst != wantFirst || gotLast != wantLast {
				t.Fatalf("Bounds(len %d, iter %d) = (%d, %d), want (%d, %d)", n, iter, gotFirst, gotLast, wantFirst, wantLast)
			}
		}
	}
	for n := 0; n <= 80; n++ {
		a := make([]Triple, n)
		b := make([]Triple, n)
		for i := range a {
			a[i] = Triple{uint64(i), uint64(i) + 1, uint64(i) + 2}
			b[i] = a[i]
		}
		if n > 0 {
			gotFirst, gotLast := Bounds(a, b)
			if gotFirst != -1 || gotLast != -1 {
				t.Fatalf("Bounds(equal len %d) = (%d, %d), want (-1, -1)", n, gotFirst, gotLast)
			}
		}
		for pos := 0; pos < n; pos++ {
			b[pos][1] ^= 0x8000000000000000
			wantFirst, wantLast := scalarBounds(a, b)
			gotFirst, gotLast := Bounds(a, b)
			if gotFirst != wantFirst || gotLast != wantLast {
				t.Fatalf("Bounds(single diff at %d of %d) = (%d, %d), want (%d, %d)", pos, n, gotFirst, gotLast, wantFirst, wantLast)
			}
			b[pos] = a[pos]
		}
	}
}

func scalarBounds(a, b []Triple) (int, int) {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	first, last := -1, -1
	for i := 0; i < n; i++ {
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

func TestExtentMatchesScalar(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	blank := Triple{32, 0, 0}
	for n := 0; n <= 100; n++ {
		for iter := 0; iter < 10; iter++ {
			cells := make([]Triple, n)
			for i := range cells {
				if rng.Intn(5) == 0 {
					cells[i] = randomTriple(rng)
					if cells[i] == blank {
						cells[i][0]++
					}
				} else {
					cells[i] = blank
				}
			}
			want := scalarExtent(cells, blank)
			if got := Extent(cells, blank); got != want {
				t.Fatalf("Extent(len %d, iter %d) = %d, want %d", n, iter, got, want)
			}
		}
	}
	for n := 1; n <= 70; n++ {
		cells := make([]Triple, n)
		for i := range cells {
			cells[i] = blank
		}
		for pos := 0; pos < n; pos++ {
			cells[pos] = Triple{uint64(pos + 1), 1, 2}
			want := scalarExtent(cells, blank)
			if got := Extent(cells, blank); got != want {
				t.Fatalf("Extent(single non-blank at %d of %d) = %d, want %d", pos, n, got, want)
			}
			cells[pos] = blank
		}
	}
}

func scalarExtent(cells []Triple, blank Triple) int {
	for i := len(cells) - 1; i >= 0; i-- {
		if cells[i] != blank {
			return i + 1
		}
	}
	return 0
}

func TestFillRunMatchesScalar(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for n := 0; n <= 70; n++ {
		cells := make([]Triple, n+3)
		for i := range cells {
			cells[i] = randomTriple(rng)
		}
		original := append([]Triple(nil), cells...)
		value := randomTriple(rng)
		FillRun(cells[:n], value)
		for i := 0; i < n; i++ {
			if cells[i] != value {
				t.Fatalf("FillRun(len %d) cell %d = %v, want %v", n, i, cells[i], value)
			}
		}
		for i := n; i < len(cells); i++ {
			if cells[i] != original[i] {
				t.Fatalf("FillRun(len %d) overwrote cell %d past the run", n, i)
			}
		}
	}
}

func TestMaskNotEqualMatchesScalar(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	for n := 0; n <= 64; n++ {
		for iter := 0; iter < 20; iter++ {
			cells := make([]Triple, n)
			for i := range cells {
				if rng.Intn(3) == 0 {
					cells[i] = randomTriple(rng)
				} else {
					cells[i] = Triple{7, 8, 9}
				}
			}
			value := Triple{7, 8, 9}
			var want uint64
			for i := range cells {
				if cells[i] != value {
					want |= 1 << uint(i)
				}
			}
			if got := MaskNotEqual(cells, value); got != want {
				t.Fatalf("MaskNotEqual(len %d) = %#016x, want %#016x", n, got, want)
			}
		}
	}
}

func TestKernelsShouldMatchScalarWithoutAVX2(t *testing.T) {
	bounds, extent, fill, mask := boundsBlocks, extentBlocks, fillBlocks, maskBlocks
	boundsBlocks, extentBlocks, fillBlocks, maskBlocks = nil, nil, nil, nil
	defer func() {
		boundsBlocks, extentBlocks, fillBlocks, maskBlocks = bounds, extent, fill, mask
	}()
	a := []Triple{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}, {10, 11, 12}, {13, 14, 15}}
	b := []Triple{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}, {10, 11, 12}, {13, 14, 99}}
	if first, last := Bounds(a, b); first != 4 || last != 4 {
		t.Fatalf("scalar Bounds = (%d, %d), want (4, 4)", first, last)
	}
	if got := Extent(a, Triple{}); got != 5 {
		t.Fatalf("scalar Extent = %d, want 5", got)
	}
	FillRun(b[:4], Triple{9, 9, 9})
	if got := MaskNotEqual(b, Triple{9, 9, 9}); got != 1<<4 {
		t.Fatalf("scalar MaskNotEqual = %#x, want %#x", got, uint64(1<<4))
	}
}
