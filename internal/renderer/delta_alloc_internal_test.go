package renderer

import (
	"io"
	"testing"

	"github.com/bluespada/ranch/pkg/style"
)

func TestFrameDeltaShouldReportNoDamageBeforeFinishFrame(t *testing.T) {
	previous := NewBuffer(4, 2)
	previous.Prepare(nil, 4, 2)
	previous.FinishFrame(nil)
	next := NewBuffer(4, 2)
	next.Prepare(previous, 4, 2)
	next.Set(0, 0, 'z', style.Style{})

	delta, ok := next.FrameDelta(previous)

	if !ok {
		t.Fatal("FrameDelta() ok = false, want true")
	}
	if delta.Full || len(delta.Region.rects) != 0 {
		t.Fatalf("FrameDelta() = %+v, want an empty delta before FinishFrame", delta)
	}
}

func TestFrameDeltaShouldNotAllocateOnDamagedFrame(t *testing.T) {
	front := NewBuffer(40, 20)
	back := NewBuffer(40, 20)
	front.Prepare(nil, 40, 20)
	front.FinishFrame(nil)
	back.Prepare(front, 40, 20)
	back.Set(3, 4, 'x', style.Style{})
	back.FinishFrame(front)
	front, back = back, front
	partial := false
	glyph := rune('y')

	allocs := testing.AllocsPerRun(100, func() {
		back.Prepare(front, 40, 20)
		back.Set(3, 4, glyph, style.Style{})
		glyph ^= 'x' ^ 'y'
		back.FinishFrame(front)
		delta, ok := back.FrameDelta(front)
		partial = partial || ok && !delta.Full && len(delta.Region.rects) > 0
		front, back = back, front
	})

	if !partial {
		t.Fatal("FrameDelta() = full or empty, want a partial delta for one changed cell")
	}
	if allocs != 0 {
		t.Fatalf("damaged frame delta allocated %v times, want 0", allocs)
	}
}

func TestFrameDeltaAndWriteDeltaShouldNotAllocateOnDamagedFrame(t *testing.T) {
	front := NewBuffer(40, 20)
	back := NewBuffer(40, 20)
	writer := NewWriter(io.Discard, false)
	front.Prepare(nil, 40, 20)
	front.FinishFrame(nil)
	back.Prepare(front, 40, 20)
	back.Set(3, 4, 'x', style.Style{})
	back.FinishFrame(front)
	if delta, ok := back.FrameDelta(front); ok {
		if err := writer.WriteDelta(front, back, delta); err != nil {
			t.Fatalf("warmup WriteDelta() error = %v", err)
		}
	}
	front, back = back, front
	glyph := rune('y')

	allocs := testing.AllocsPerRun(100, func() {
		back.Prepare(front, 40, 20)
		back.Set(3, 4, glyph, style.Style{})
		glyph ^= 'x' ^ 'y'
		back.FinishFrame(front)
		delta, ok := back.FrameDelta(front)
		if !ok {
			t.Fatal("FrameDelta() ok = false, want true")
		}
		if err := writer.WriteDelta(front, back, delta); err != nil {
			t.Fatalf("WriteDelta() error = %v", err)
		}
		front, back = back, front
	})

	if allocs != 0 {
		t.Fatalf("damaged frame delta and encode allocated %v times, want 0", allocs)
	}
}
