package renderer_test

import (
	"io"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func bounds(x, y, width, height int) element.Rect {
	return element.Rect{X: x, Y: y, Width: width, Height: height}
}

func BenchmarkWriteDeltaSmallDamage(b *testing.B) {
	previous := renderer.NewBuffer(benchWidth, benchHeight)
	previous.Prepare(nil, benchWidth, benchHeight)
	benchFill(previous, 'a', style.Style{})
	previous.FinishFrame(nil)
	next := renderer.NewBuffer(benchWidth, benchHeight)
	next.Prepare(previous, benchWidth, benchHeight)
	benchFill(next, 'a', style.Style{})
	next.Set(50, 20, 'z', style.Style{Fg: style.Green})
	next.FinishFrame(previous)
	delta, ok := next.FrameDelta(previous)
	if !ok || delta.Full {
		b.Fatalf("FrameDelta() = %+v, want a small delta", delta)
	}
	writer := renderer.NewWriter(io.Discard, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writer.WriteDelta(previous, next, delta); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSmallDamageRepaint(b *testing.B) {
	previous := renderer.NewBuffer(benchWidth, benchHeight)
	benchFill(previous, 'a', style.Style{})
	next := renderer.NewBuffer(benchWidth, benchHeight)
	writer := renderer.NewWriter(io.Discard, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		next.Prepare(previous, benchWidth, benchHeight)
		next.SetRun(40, 10, 12, 'z', style.Style{})
		next.FinishFrame(previous)
		delta, ok := next.FrameDelta(previous)
		if !ok || delta.Full {
			b.Fatalf("FrameDelta() = %+v, want a small delta", delta)
		}
		if err := writer.WriteDelta(previous, next, delta); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRegionMerge(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		region := renderer.NewRegion(benchWidth, benchHeight)
		region.Add(bounds(1, 1, 3, 2))
		region.Add(bounds(10, 5, 4, 2))
		region.Add(bounds(30, 8, 6, 3))
		_ = region.Rects()
	}
}
