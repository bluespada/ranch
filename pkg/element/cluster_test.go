package element_test

import (
	"reflect"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestGraphemeClusterWidth(t *testing.T) {
	t.Run("should_count_a_zwj_family_as_one_two_cell_cluster", func(t *testing.T) {
		if got := element.StringWidth("👨‍👩‍👧‍👦"); got != 2 {
			t.Fatalf("StringWidth(family) = %d, want 2", got)
		}
	})

	t.Run("should_count_an_emoji_modifier_as_zero_cells", func(t *testing.T) {
		if got := element.RuneWidth('🏽'); got != 0 {
			t.Fatalf("RuneWidth(🏽) = %d, want 0", got)
		}
		if got := element.StringWidth("👍🏽"); got != 2 {
			t.Fatalf("StringWidth(👍🏽) = %d, want 2", got)
		}
	})

	t.Run("should_count_a_variation_selector_cluster_at_its_presentation_width", func(t *testing.T) {
		if got := element.StringWidth("❤\uFE0F"); got != 2 {
			t.Fatalf("StringWidth(heart VS16) = %d, want 2", got)
		}
		if got := element.StringWidth("☺\uFE0E"); got != 1 {
			t.Fatalf("StringWidth(smiley VS15) = %d, want 1", got)
		}
		if got := element.ClusterWidth('❤', "\uFE0F"); got != 2 {
			t.Fatalf("ClusterWidth(heart, VS16) = %d, want 2", got)
		}
	})

	t.Run("should_measure_the_benchmark_emoji_row_as_eighteen_cells", func(t *testing.T) {
		const row = "emoji: 👨‍👩‍👧‍👦 👍🏽 🇺🇸 ok"
		if got := element.StringWidth(row); got != 18 {
			t.Fatalf("StringWidth(row) = %d, want 18", got)
		}
	})
}

func TestWrapTextKeepsClusters(t *testing.T) {
	t.Run("should_keep_a_zwj_cluster_on_one_line", func(t *testing.T) {
		got := element.WrapText("👨‍👩‍👧‍👦", 2)
		want := []string{"👨‍👩‍👧‍👦"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("WrapText(family, 2) = %q, want %q", got, want)
		}
	})

	t.Run("should_wrap_between_clusters_when_a_word_is_too_wide", func(t *testing.T) {
		got := element.WrapText("👨‍👩‍👧‍👦 ok", 4)
		want := []string{"👨‍👩‍👧‍👦", "ok"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("WrapText(family ok, 4) = %q, want %q", got, want)
		}
		got = element.WrapText("👍🏽👍🏽", 2)
		want = []string{"👍🏽", "👍🏽"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("WrapText(thumbs, 2) = %q, want %q", got, want)
		}
	})
}

func TestTextKeepsClusters(t *testing.T) {
	t.Run("should_measure_a_cluster_by_its_own_width", func(t *testing.T) {
		text := element.Text{Child: "👨‍👩‍👧‍👦"}
		if got := text.Measure(element.Constraints{MaxWidth: 10}); got != (element.Size{Width: 2, Height: 1}) {
			t.Fatalf("Measure() = %v, want 2x1", got)
		}
	})

	t.Run("should_paint_a_zwj_sequence_into_one_wide_cell", func(t *testing.T) {
		buffer := renderer.NewBuffer(8, 1)
		env := element.Env{Terminal: element.Size{Width: 8, Height: 1}}
		painter := element.NewPainterIn(buffer, element.Rect{Width: 8, Height: 1}, env)
		element.Text{Child: "👨‍👩‍👧‍👦x"}.Paint(painter)
		if cell := buffer.Cell(0, 0); cell.Rune != '👨' || buffer.MarksAt(0, 0) != "\u200d👩\u200d👧\u200d👦" {
			t.Fatalf("cell 0 = %q marks %q, want the whole cluster", cell.Rune, buffer.MarksAt(0, 0))
		}
		if !buffer.Cell(1, 0).Wide {
			t.Fatalf("cell 1 Wide = false, want the continuation of the cluster")
		}
		if got := buffer.Cell(2, 0).Rune; got != 'x' {
			t.Fatalf("cell 2 rune = %q, want 'x' after two cluster cells", got)
		}
	})

	t.Run("should_paint_a_variation_selector_cluster_as_a_wide_cell", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 1}, element.Env{})
		element.Text{Child: "❤\uFE0Fx"}.Paint(painter)
		if got := frame.cells[point{0, 0}]; got.rune != '❤' || got.marks != "\uFE0F" {
			t.Fatalf("cell 0 = %q marks %q, want the heart with VS16", got.rune, got.marks)
		}
		if got := frame.cells[point{2, 0}].rune; got != 'x' {
			t.Fatalf("cell 2 rune = %q, want 'x'", got)
		}
	})

	t.Run("should_keep_clusters_when_clipping_and_fading", func(t *testing.T) {
		clip := element.Text{Child: "👍🏽👍🏽", Style: element.TextStyle{Wrap: element.WrapStyle{Overflow: element.TextOverflowClip}}}
		frame := paintText(t, clip, 2, 1)
		if got := frame.cells[point{0, 0}]; got.rune != '👍' || got.marks != "🏽" {
			t.Fatalf("clip cell = %q marks %q, want the thumbs up cluster", got.rune, got.marks)
		}
		if frame.drew(1, 0) {
			t.Fatalf("clip drew into the continuation cell of the wide cluster")
		}
		fade := element.Text{Child: "ab👍🏽👍🏽", Style: element.TextStyle{Wrap: element.WrapStyle{Overflow: element.TextOverflowFade}}}
		frame = paintText(t, fade, 4, 1)
		if got := frame.cells[point{2, 0}]; got.rune != '👍' || got.marks != "🏽" || got.style.Attrs&style.Dim == 0 {
			t.Fatalf("fade cell = %q marks %q dim %t, want a dim cluster", got.rune, got.marks, got.style.Attrs&style.Dim != 0)
		}
	})
}

func TestInputKeepsClusterColumns(t *testing.T) {
	t.Run("should_measure_an_emoji_value_by_clusters", func(t *testing.T) {
		input := element.Input{Value: "👨‍👩‍👧‍👦"}
		if got := input.Measure(element.Constraints{MaxWidth: 10}); got != (element.Size{Width: 3, Height: 1}) {
			t.Fatalf("Measure() = %v, want 3x1", got)
		}
	})

	t.Run("should_place_the_focused_caret_after_a_wide_cluster", func(t *testing.T) {
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 1}, element.Env{})
		input := element.Input{Value: "👨‍👩‍👧‍👦", Focused: true}
		input.Paint(painter)
		if cell := frame.cells[point{0, 0}]; cell.rune != '👨' || cell.marks != "\u200d👩\u200d👧\u200d👦" {
			t.Fatalf("cell 0 = %q marks %q, want the whole cluster", cell.rune, cell.marks)
		}
		cursor := frame.cells[point{2, 0}]
		if cursor.rune != ' ' || cursor.style.Attrs&style.Reverse == 0 {
			t.Fatalf("cursor cell = %q attrs %v, want a reversed blank at column 2", cursor.rune, cursor.style.Attrs)
		}
	})
}
