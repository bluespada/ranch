package sheep

import (
	"fmt"
	"testing"
)

func BenchmarkPoolParallelNop(b *testing.B) {
	for _, n := range []int{0, 16, 40, 64, 100, 256, 1000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			p := NewPool(16)
			defer p.Close()
			fn := func(int) {}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				p.Parallel(n, fn)
			}
		})
	}
}

func BenchmarkPoolParallelWork(b *testing.B) {
	p := NewPool(16)
	defer p.Close()
	var sink int
	fn := func(i int) { sink += i }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.Parallel(40, fn)
	}
}

func BenchmarkBounds(b *testing.B) {
	for _, n := range []int{32, 120, 200, 2000, 20000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			a := make([]Triple, n)
			c := make([]Triple, n)
			for i := range a {
				a[i][0] = uint64(i)
				c[i][0] = uint64(i)
			}
			if n > 10 {
				c[n/2][0] ^= 1
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = Bounds(a, c)
			}
		})
	}
}

func BenchmarkExtent(b *testing.B) {
	for _, n := range []int{32, 120, 200, 2000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			a := make([]Triple, n)
			for i := range a {
				a[i][0] = uint64(i + 1)
			}
			blank := Triple{}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = Extent(a, blank)
			}
		})
	}
}

func BenchmarkFillRun(b *testing.B) {
	for _, n := range []int{120, 2000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			a := make([]Triple, n)
			v := Triple{1, 2, 3}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				FillRun(a, v)
			}
		})
	}
}

func BenchmarkSlabAlloc(b *testing.B) {
	sl, err := NewSlab(1 << 20)
	if err != nil {
		b.Fatal(err)
	}
	defer sl.Close()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sl.Reset()
		_, _ = sl.Alloc(4096)
	}
}
