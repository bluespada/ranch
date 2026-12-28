package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
)

// tenRowFrame is a column of ten one-line rows on a three row screen, so the window can move
// seven rows in both directions.
func tenRowFrame(Frame) element.Element {
	return column("a", "b", "c", "d", "e", "f", "g", "h", "i", "j")
}

func wheelUp() input.Mouse {
	return input.Mouse{Kind: input.MouseWheel, Button: input.ButtonWheelUp}
}

func wheelDown() input.Mouse {
	return input.Mouse{Kind: input.MouseWheel, Button: input.ButtonWheelDown}
}

func TestAltScroll(t *testing.T) {
	t.Run("should_show_older_rows_when_the_wheel_scrolls_up", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		drawErr := engine.draw(tenRowFrame)

		engine.dispatch(wheelUp(), Hooks{})
		secondErr := engine.draw(tenRowFrame)

		if drawErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", drawErr, secondErr)
		}
		if engine.windowTop != 6 {
			t.Fatalf("windowTop = %d, want 6", engine.windowTop)
		}
	})

	t.Run("should_paint_the_moved_window_from_the_buffer", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		drawErr := engine.draw(tenRowFrame)
		_ = engine.term.Flush()
		before := out.String()

		engine.dispatch(wheelUp(), Hooks{})
		secondErr := engine.draw(tenRowFrame)
		_ = engine.term.Flush()

		if drawErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", drawErr, secondErr)
		}
		delta := out.String()[len(before):]
		const want = "\x1b[1;1Hg\x1b[K\x1b[2;1Hh\x1b[K\x1b[3;1Hi\x1b[K"
		if delta != want {
			t.Fatalf("frame delta = %q, want %q", delta, want)
		}
	})

	t.Run("should_stop_at_the_oldest_row_when_scrolling_up_far", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		drawErr := engine.draw(tenRowFrame)

		for range 8 {
			engine.dispatch(wheelUp(), Hooks{})
		}
		secondErr := engine.draw(tenRowFrame)

		if drawErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", drawErr, secondErr)
		}
		if engine.windowTop != 0 {
			t.Fatalf("windowTop = %d, want the oldest row 0", engine.windowTop)
		}
	})

	t.Run("should_stop_at_the_tail_when_scrolling_down_far", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		drawErr := engine.draw(tenRowFrame)

		engine.dispatch(wheelUp(), Hooks{})
		engine.dispatch(wheelDown(), Hooks{})
		engine.dispatch(wheelDown(), Hooks{})
		secondErr := engine.draw(tenRowFrame)

		if drawErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", drawErr, secondErr)
		}
		if engine.windowTop != 7 {
			t.Fatalf("windowTop = %d, want the tail row 7", engine.windowTop)
		}
	})

	t.Run("should_scroll_a_page_when_the_page_key_is_pressed", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		drawErr := engine.draw(tenRowFrame)

		engine.dispatch(input.Key{Code: input.KeyPgUp, Kind: input.KeyPress}, Hooks{})
		secondErr := engine.draw(tenRowFrame)

		if drawErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", drawErr, secondErr)
		}
		if engine.windowTop != 6 {
			t.Fatalf("windowTop = %d, want a page of one row", engine.windowTop)
		}
	})

	t.Run("should_keep_the_view_when_rows_arrive_while_scrolled_back", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		drawErr := engine.draw(tenRowFrame)
		engine.dispatch(wheelUp(), Hooks{})
		scrolledErr := engine.draw(tenRowFrame)

		grownErr := engine.draw(func(Frame) element.Element {
			return column("a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m")
		})

		if drawErr != nil || scrolledErr != nil || grownErr != nil {
			t.Fatalf("draw errors = %v, %v, %v, want nil", drawErr, scrolledErr, grownErr)
		}
		if engine.windowTop != 6 {
			t.Fatalf("windowTop = %d, want the view to stay on row 6", engine.windowTop)
		}
	})

	t.Run("should_scroll_further_when_the_wheel_spins_fast", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		engine.wheel = wheelScroll{accelerate: true}
		engine.now = func() time.Time { return at(0) }
		drawErr := engine.draw(tenRowFrame)

		engine.dispatch(wheelUp(), Hooks{})
		engine.now = func() time.Time { return at(20) }
		engine.dispatch(wheelUp(), Hooks{})
		secondErr := engine.draw(tenRowFrame)

		if drawErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", drawErr, secondErr)
		}
		if engine.windowTop != 1 {
			t.Fatalf("windowTop = %d, want six rows of travel", engine.windowTop)
		}
	})

	t.Run("should_scroll_the_configured_rows_when_the_line_count_is_fixed", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		engine.wheel = wheelScroll{lines: 4}
		drawErr := engine.draw(tenRowFrame)

		engine.dispatch(wheelUp(), Hooks{})
		secondErr := engine.draw(tenRowFrame)

		if drawErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", drawErr, secondErr)
		}
		if engine.windowTop != 3 {
			t.Fatalf("windowTop = %d, want four rows of travel", engine.windowTop)
		}
	})

	t.Run("should_ignore_the_wheel_when_drawing_inline", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Inline, 10, 3)
		drawErr := engine.draw(tenRowFrame)

		engine.dispatch(wheelUp(), Hooks{})
		secondErr := engine.draw(tenRowFrame)

		if drawErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", drawErr, secondErr)
		}
		if engine.windowTop != 7 {
			t.Fatalf("windowTop = %d, want the tail, because the terminal owns the scrollback", engine.windowTop)
		}
	})
}
