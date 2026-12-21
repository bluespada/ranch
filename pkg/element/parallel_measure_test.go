package element

import (
	"testing"
)

type recordingPool struct {
	workers int
	calls   int
}

func (p *recordingPool) Workers() int { return p.workers }

func (p *recordingPool) Parallel(n int, fn func(int)) {
	p.calls++
	for i := 0; i < n; i++ {
		fn(i)
	}
}

type countingElement struct {
	size  Size
	calls int
}

func (e *countingElement) Measure(Constraints) Size {
	e.calls++
	return e.size
}

func (e *countingElement) Paint(*Painter) {}

func TestMeasureChildrenShouldUseThePoolOnlyForPureLeaves(t *testing.T) {
	t.Run("should_measure_pure_text_children_on_the_pool", func(t *testing.T) {
		cache := NewLayoutCache()
		pool := &recordingPool{workers: 4}
		cache.SetWorkerPool(pool)
		children := make([]Element, 64)
		sizes := make([]Size, len(children))
		for i := range children {
			children[i] = Text{Child: "row"}
		}
		env := WithLayoutCache(Env{}, cache)

		measureChildren(children, Constraints{MaxWidth: 40, Env: env}, false, 40, 0, sizes)

		if pool.calls != 1 {
			t.Fatalf("Parallel() calls = %d, want 1 for pure text children", pool.calls)
		}
		if sizes[0].Height != 1 || sizes[0].Width == 0 {
			t.Fatalf("sizes[0] = %v, want a measured text row", sizes[0])
		}
	})

	t.Run("should_keep_custom_children_serial", func(t *testing.T) {
		cache := NewLayoutCache()
		pool := &recordingPool{workers: 4}
		cache.SetWorkerPool(pool)
		children := make([]Element, 64)
		sizes := make([]Size, len(children))
		probes := make([]*countingElement, len(children))
		for i := range children {
			probes[i] = &countingElement{size: Size{Width: 1, Height: 1}}
			children[i] = probes[i]
		}
		env := WithLayoutCache(Env{}, cache)

		measureChildren(children, Constraints{MaxWidth: 40, Env: env}, false, 40, 0, sizes)

		if pool.calls != 0 {
			t.Fatalf("Parallel() calls = %d, want 0 for custom elements", pool.calls)
		}
		for i, probe := range probes {
			if probe.calls != 1 {
				t.Fatalf("probe %d Measure() calls = %d, want 1", i, probe.calls)
			}
		}
	})
}
