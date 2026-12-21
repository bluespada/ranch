package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

type paintPool struct {
	workers int
	calls   int
}

func (p *paintPool) Workers() int { return p.workers }

func (p *paintPool) Parallel(n int, fn func(int)) {
	p.calls++
	for i := 0; i < n; i++ {
		fn(i)
	}
}

func TestBoxPaintShouldPaintPureTextChildrenThroughThePool(t *testing.T) {
	cache := element.NewLayoutCache()
	pool := &paintPool{workers: 4}
	cache.SetWorkerPool(pool)
	children := make([]element.Element, 64)
	for i := range children {
		children[i] = element.Text{Child: "row"}
	}
	box := element.Box{Style: element.BoxStyle{Flex: element.StyleFlexCol}, Children: children}
	env := element.WithLayoutCache(element.Env{
		Terminal: element.Size{Width: 4, Height: 64},
		Element:  element.Size{Width: 4, Height: 64},
	}, cache)
	frame := newFrameRecorder(4, 64)
	painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 64}, env)

	box.Paint(painter)

	if pool.calls == 0 {
		t.Fatal("Parallel() calls = 0, want the pure text children painted through the pool")
	}
	if got := frame.row(0); got != "row " {
		t.Fatalf("row 0 = %q, want %q", got, "row ")
	}
	if got := frame.row(7); got != "row " {
		t.Fatalf("row 7 = %q, want %q", got, "row ")
	}
	if got := frame.row(63); got != "row " {
		t.Fatalf("row 63 = %q, want %q", got, "row ")
	}
}
