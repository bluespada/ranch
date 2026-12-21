package renderer_test

import (
	"io"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/style"
)

const (
	benchWidth  = 120
	benchHeight = 40
)

func benchFill(buffer *renderer.Buffer, r rune, st style.Style) {
	for y := 0; y < buffer.Size().Height; y++ {
		for x := 0; x < buffer.Size().Width; x++ {
			buffer.Set(x, y, r, st)
		}
	}
}

func BenchmarkBufferSet(b *testing.B) {
	buffer := renderer.NewBuffer(benchWidth, benchHeight)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchFill(buffer, 'a', style.Style{})
	}
}

func BenchmarkBufferClear(b *testing.B) {
	buffer := renderer.NewBuffer(benchWidth, benchHeight)
	benchFill(buffer, 'a', style.Style{})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buffer.Clear()
	}
}

func BenchmarkDiffStatic(b *testing.B) {
	previous := renderer.NewBuffer(benchWidth, benchHeight)
	next := renderer.NewBuffer(benchWidth, benchHeight)
	benchFill(previous, 'a', style.Style{})
	benchFill(next, 'a', style.Style{})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if spans := renderer.Diff(previous, next); len(spans) != 0 {
			b.Fatalf("Diff() returned %d spans, want 0", len(spans))
		}
	}
}

func BenchmarkDiffSmallChange(b *testing.B) {
	previous := renderer.NewBuffer(benchWidth, benchHeight)
	next := renderer.NewBuffer(benchWidth, benchHeight)
	benchFill(previous, 'a', style.Style{})
	benchFill(next, 'a', style.Style{})
	next.Set(50, 20, 'z', style.Style{})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if spans := renderer.Diff(previous, next); len(spans) != 1 {
			b.Fatalf("Diff() returned %d spans, want 1", len(spans))
		}
	}
}

func BenchmarkDiffTenPercent(b *testing.B) {
	previous := renderer.NewBuffer(benchWidth, benchHeight)
	next := renderer.NewBuffer(benchWidth, benchHeight)
	benchFill(previous, 'a', style.Style{})
	benchFill(next, 'a', style.Style{})
	for y := 0; y < benchHeight/10; y++ {
		for x := 0; x < benchWidth; x++ {
			next.Set(x, y, 'b', style.Style{})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if spans := renderer.Diff(previous, next); len(spans) != benchHeight/10 {
			b.Fatalf("Diff() returned %d spans, want %d", len(spans), benchHeight/10)
		}
	}
}

func BenchmarkDiffFullChange(b *testing.B) {
	previous := renderer.NewBuffer(benchWidth, benchHeight)
	next := renderer.NewBuffer(benchWidth, benchHeight)
	benchFill(previous, 'a', style.Style{})
	benchFill(next, 'b', style.Style{Fg: style.Green})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if spans := renderer.Diff(previous, next); len(spans) != benchHeight {
			b.Fatalf("Diff() returned %d spans, want %d", len(spans), benchHeight)
		}
	}
}

func BenchmarkWriterSmallUpdate(b *testing.B) {
	previous := renderer.NewBuffer(benchWidth, benchHeight)
	next := renderer.NewBuffer(benchWidth, benchHeight)
	benchFill(previous, 'a', style.Style{})
	benchFill(next, 'a', style.Style{})
	next.Set(50, 20, 'z', style.Style{Fg: style.Green})
	writer := renderer.NewWriter(io.Discard, false)
	if err := writer.WriteWindow(previous, next, 0); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writer.WriteWindow(previous, next, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWriterFullFrame(b *testing.B) {
	previous := renderer.NewBuffer(benchWidth, benchHeight)
	next := renderer.NewBuffer(benchWidth, benchHeight)
	benchFill(previous, 'a', style.Style{})
	benchFill(next, 'b', style.Style{Fg: style.Green, Bg: style.Blue, Attrs: style.Bold})
	writer := renderer.NewWriter(io.Discard, false)
	if err := writer.WriteWindow(previous, next, 0); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := writer.WriteWindow(previous, next, 0); err != nil {
			b.Fatal(err)
		}
	}
}
