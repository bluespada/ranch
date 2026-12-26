package element

import (
	"strconv"
	"testing"
)

func benchmarkFlexMeasure(n int) func(*testing.B) {
	return func(b *testing.B) {
		cache := NewLayoutCache()
		children := make([]Element, n)
		for i := range children {
			children[i] = Box{Style: BoxStyle{Grow: 1, Width: 4}}
		}
		env := WithLayoutCache(Env{}, cache)
		inner := Constraints{MaxWidth: 4096, MaxHeight: 20, Env: env}
		sizes := make([]Size, n)
		measureChildren(children, inner, true, 4096, 1, sizes)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			measureChildren(children, inner, true, 4096, 1, sizes)
		}
	}
}

func BenchmarkFlexDistribute(b *testing.B) {
	for _, n := range []int{8, 128} {
		b.Run("children="+strconv.Itoa(n), benchmarkFlexMeasure(n))
	}
}
