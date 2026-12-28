package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestAltFrameShrink(t *testing.T) {
	t.Run("should_erase_stale_rows_below_a_shorter_frame", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 5)
		tall := func(Frame) element.Element { return column("a", "b", "c", "d") }
		short := func(Frame) element.Element { return column("a", "b") }

		if err := engine.draw(tall); err != nil {
			t.Fatalf("draw(tall) error = %v, want nil", err)
		}
		_ = engine.term.Flush()
		before := out.String()
		if err := engine.draw(short); err != nil {
			t.Fatalf("draw(short) error = %v, want nil", err)
		}
		_ = engine.term.Flush()

		delta := out.String()[len(before):]
		const want = "\x1b[3;1H\x1b[J"
		if !strings.HasSuffix(delta, want) {
			t.Fatalf("frame delta = %q, want it to end with %q", delta, want)
		}
	})

	t.Run("should_not_repeat_the_erase_when_the_frame_stays_short", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 5)
		tall := func(Frame) element.Element { return column("a", "b", "c", "d") }
		short := func(Frame) element.Element { return column("a", "b") }

		if err := engine.draw(tall); err != nil {
			t.Fatalf("draw(tall) error = %v, want nil", err)
		}
		if err := engine.draw(short); err != nil {
			t.Fatalf("draw(short) error = %v, want nil", err)
		}
		_ = engine.term.Flush()
		before := out.String()
		if err := engine.draw(short); err != nil {
			t.Fatalf("draw(short again) error = %v, want nil", err)
		}
		_ = engine.term.Flush()

		if delta := out.String()[len(before):]; delta != "" {
			t.Fatalf("frame delta = %q, want nothing when the frame stays short", delta)
		}
	})

	t.Run("should_erase_stale_rows_when_a_scrolled_frame_shrinks_below_the_viewport", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		tall := func(Frame) element.Element { return column("a", "b", "c", "d", "e") }
		short := func(Frame) element.Element { return column("a", "b") }

		if err := engine.draw(tall); err != nil {
			t.Fatalf("draw(tall) error = %v, want nil", err)
		}
		_ = engine.term.Flush()
		before := out.String()
		if err := engine.draw(short); err != nil {
			t.Fatalf("draw(short) error = %v, want nil", err)
		}
		_ = engine.term.Flush()

		delta := out.String()[len(before):]
		const want = "\x1b[3;1H\x1b[J"
		if !strings.Contains(delta, want) {
			t.Fatalf("frame delta = %q, want the stale row below the frame erased with %q", delta, want)
		}
	})
}
