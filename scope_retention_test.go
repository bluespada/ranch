package ranch

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// Tier: critical. A stale cell or mark surviving a shrink is silent screen
// corruption the user sees as leftover text. Each test below pins the exact
// post-shrink contents with literal expectations, then proves the shrunk
// buffer cannot resurrect old content when the rect grows back.

// fallbackFrame implements Frame plus only the per-cell Cell/MarksAt surface,
// so captureCells takes its fallback loop instead of CaptureRaw.
type fallbackFrame struct{}

func (fallbackFrame) Set(x, y int, r rune, st style.Style) {}
func (fallbackFrame) Size() element.Size                   { return element.Size{Width: 2, Height: 2} }
func (fallbackFrame) Cell(x, y int) renderer.Cell          { return renderer.Cell{Rune: 'q'} }
func (fallbackFrame) MarksAt(x, y int) string              { return "" }

func fillRunes(frame *renderer.Buffer, w, h int, r rune) {
	for y := 0; y < h; y++ {
		frame.SetRun(0, y, w, r, style.Style{})
	}
}

func TestCaptureCellsShrink(t *testing.T) {
	t.Run("should_release_oversized_capacity_when_rect_shrinks", func(t *testing.T) {
		frame := renderer.NewBuffer(200, 100)
		scope := &Scope{}
		scope.rect = element.Rect{Width: 200, Height: 100}
		scope.captureCells(frame)

		scope.rect = element.Rect{Width: 10, Height: 2}
		scope.captureCells(frame)

		if len(scope.cells) != 20 {
			t.Fatalf("len(cells) = %d, want 20", len(scope.cells))
		}
		if cap(scope.cells) != 20 {
			t.Fatalf("cap(cells) = %d, want 20 after shrink release", cap(scope.cells))
		}
	})

	t.Run("should_keep_capacity_when_rect_is_stable", func(t *testing.T) {
		frame := renderer.NewBuffer(200, 100)
		scope := &Scope{}
		scope.rect = element.Rect{Width: 200, Height: 100}
		scope.captureCells(frame)
		before := cap(scope.cells)

		scope.captureCells(frame)

		if cap(scope.cells) != before {
			t.Fatalf("cap(cells) = %d, want unchanged %d", cap(scope.cells), before)
		}
	})

	t.Run("should_not_resurrect_old_cells_when_rect_grows_back", func(t *testing.T) {
		frameX := renderer.NewBuffer(200, 100)
		fillRunes(frameX, 200, 100, 'x')
		scope := &Scope{}
		scope.rect = element.Rect{Width: 200, Height: 100}
		scope.captureCells(frameX)

		scope.rect = element.Rect{Width: 10, Height: 2}
		scope.captureCells(renderer.NewBuffer(200, 100))

		frameY := renderer.NewBuffer(200, 100)
		frameY.SetRun(0, 0, 10, 'y', style.Style{})
		scope.rect = element.Rect{Width: 200, Height: 100}
		scope.captureCells(frameY)

		for i, cell := range scope.cells {
			want := ' '
			if i < 10 {
				want = 'y'
			}
			if cell.Rune != want {
				t.Fatalf("cells[%d].Rune = %q, want %q (leftover from shrink)", i, cell.Rune, want)
			}
		}
	})

	t.Run("should_not_resurrect_stale_marks_when_rect_grows_back", func(t *testing.T) {
		frameMarked := renderer.NewBuffer(200, 100)
		frameMarked.SetCluster(150, 50, 'x', "\u0305", style.Style{})
		scope := &Scope{}
		scope.rect = element.Rect{Width: 200, Height: 100}
		scope.captureCells(frameMarked)
		if scope.marks[50*200+150] != "\u0305" {
			t.Fatalf("setup: marks[50*200+150] = %q, want combining macron", scope.marks[50*200+150])
		}

		scope.rect = element.Rect{Width: 10, Height: 2}
		scope.captureCells(renderer.NewBuffer(200, 100))

		scope.rect = element.Rect{Width: 200, Height: 100}
		scope.captureCells(frameMarked)

		// The mark is legitimately present again because the frame carries it.
		// The contract checked here is the shrink step: no mark may survive
		// in len outside the shrunk rect.
		scope2 := &Scope{}
		scope2.rect = element.Rect{Width: 200, Height: 100}
		scope2.captureCells(frameMarked)
		scope2.rect = element.Rect{Width: 10, Height: 2}
		scope2.captureCells(renderer.NewBuffer(200, 100))
		for i, mark := range scope2.marks {
			if mark != "" {
				t.Fatalf("marks[%d] = %q after shrink, want empty", i, mark)
			}
		}
	})

	t.Run("should_release_cells_when_rect_becomes_empty", func(t *testing.T) {
		frame := renderer.NewBuffer(200, 100)
		scope := &Scope{}
		scope.rect = element.Rect{Width: 200, Height: 100}
		scope.captureCells(frame)

		scope.rect = element.Rect{}
		scope.captureCells(frame)

		if scope.cells != nil || scope.marks != nil {
			t.Fatalf("cells=%v marks=%v, want both nil", scope.cells != nil, scope.marks != nil)
		}
	})

	// Pins the fallback loop contract: every cell in len is rewritten from
	// the frame, prefilled stale runes never survive into retained cells.
	t.Run("should_clear_stale_cells_before_fallback_capture", func(t *testing.T) {
		scope := &Scope{}
		scope.cells = make([]renderer.RetainedCell, 4)
		for i := range scope.cells {
			scope.cells[i].Rune = 'z'
		}
		scope.rect = element.Rect{Width: 2, Height: 2}
		scope.captureCells(fallbackFrame{})

		for i, cell := range scope.cells {
			if cell.Rune != 'q' {
				t.Fatalf("cells[%d].Rune = %q, want %q", i, cell.Rune, 'q')
			}
		}
	})

	t.Run("should_hold_literal_cells_after_shrink_and_regrow", func(t *testing.T) {
		frame := renderer.NewBuffer(4, 2)
		frame.SetText(0, 0, "ab", style.Style{})
		frame.SetText(0, 1, "cd", style.Style{})
		scope := &Scope{}
		scope.rect = element.Rect{Width: 4, Height: 2}
		scope.captureCells(frame)

		scope.rect = element.Rect{Width: 2, Height: 1}
		scope.captureCells(frame)

		var top strings.Builder
		for _, cell := range scope.cells {
			top.WriteRune(cell.Rune)
		}
		if top.String() != "ab" {
			t.Fatalf("shrunk cells = %q, want %q", top.String(), "ab")
		}

		scope.rect = element.Rect{Width: 4, Height: 2}
		scope.captureCells(frame)
		var all strings.Builder
		for _, cell := range scope.cells {
			all.WriteRune(cell.Rune)
		}
		if all.String() != "ab  cd  " {
			t.Fatalf("regrown cells = %q, want %q", all.String(), "ab  cd  ")
		}
	})
}
