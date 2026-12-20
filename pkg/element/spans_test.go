package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestWrapSpans(t *testing.T) {
	t.Run("should_wrap_a_run_that_fills_a_line_onto_the_next_line", func(t *testing.T) {
		lines := element.WrapSpans([]element.Span{{Text: "abcdefgh"}}, 3)
		if len(lines) != 3 {
			t.Fatalf("lines = %v, want 3 lines of width 3", lines)
		}
		for i, want := range []string{"abc", "def", "gh"} {
			if got := lines[i][0].Text; got != want {
				t.Fatalf("line %d = %q, want %q", i, got, want)
			}
		}
	})

	t.Run("should_merge_adjacent_runs_with_the_same_style", func(t *testing.T) {
		bold := element.TextStyle{Bold: true}
		lines := element.WrapSpans([]element.Span{{Text: "ab", Style: bold}, {Text: "cd", Style: bold}}, 10)
		if len(lines) != 1 || len(lines[0]) != 1 || lines[0][0].Text != "abcd" {
			t.Fatalf("lines = %v, want one merged run abcd", lines)
		}
	})

	t.Run("should_keep_differently_styled_runs_apart", func(t *testing.T) {
		lines := element.WrapSpans([]element.Span{
			{Text: "ab", Style: element.TextStyle{Color: style.Red}},
			{Text: "cd", Style: element.TextStyle{Color: style.Blue}},
		}, 10)
		if len(lines) != 1 || len(lines[0]) != 2 {
			t.Fatalf("lines = %v, want two runs", lines)
		}
	})

	t.Run("should_break_at_embedded_newlines", func(t *testing.T) {
		lines := element.WrapSpans([]element.Span{{Text: "ab\ncd\nef"}}, 10)
		if len(lines) != 3 {
			t.Fatalf("lines = %v, want 3 lines", lines)
		}
		for i, want := range []string{"ab", "cd", "ef"} {
			if got := lines[i][0].Text; got != want {
				t.Fatalf("line %d = %q, want %q", i, got, want)
			}
		}
	})

	t.Run("should_keep_grapheme_clusters_whole", func(t *testing.T) {
		lines := element.WrapSpans([]element.Span{{Text: "a👍🏽b"}}, 3)
		if len(lines) != 2 {
			t.Fatalf("lines = %v, want 2 lines", lines)
		}
		if lines[0][0].Text != "a👍🏽" || lines[1][0].Text != "b" {
			t.Fatalf("lines = %v, want a+cluster on line 0 and b on line 1", lines)
		}
		// No line splits the cluster.
		for _, line := range lines {
			for _, span := range line {
				if span.Text == "👍" || span.Text == "🏽" {
					t.Fatalf("a line split the grapheme cluster: %v", lines)
				}
			}
		}
	})

	t.Run("should_return_nil_for_no_spans", func(t *testing.T) {
		if got := element.WrapSpans(nil, 10); got != nil {
			t.Fatalf("WrapSpans(nil) = %v, want nil", got)
		}
	})
}

func TestSpansMeasurePaint(t *testing.T) {
	t.Run("should_measure_the_widest_line_and_line_count", func(t *testing.T) {
		spans := element.Spans{Lines: [][]element.Span{
			{{Text: "hello"}},
			{{Text: "hi"}},
		}}
		got := spans.Measure(element.Constraints{MaxWidth: 20})
		if got != (element.Size{Width: 5, Height: 2}) {
			t.Fatalf("Measure() = %v, want 5x2", got)
		}
	})

	t.Run("should_clip_long_lines_when_wrap_is_off", func(t *testing.T) {
		spans := element.Spans{Lines: [][]element.Span{{{Text: "abcdef"}}}}
		frame := newFrameRecorder(3, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 3, Height: 1}, element.Env{Terminal: element.Size{Width: 3, Height: 1}})
		spans.Paint(painter)
		if got := frame.row(0); got != "abc" {
			t.Fatalf("row = %q, want abc clipped", got)
		}
	})

	t.Run("should_wrap_when_wrap_is_on", func(t *testing.T) {
		spans := element.Spans{Wrap: true, Lines: [][]element.Span{{{Text: "abcdef"}}}}
		frame := newFrameRecorder(3, 2)
		painter := element.NewPainterIn(frame, element.Rect{Width: 3, Height: 2}, element.Env{Terminal: element.Size{Width: 3, Height: 2}})
		spans.Paint(painter)
		if frame.row(0) != "abc" || frame.row(1) != "def" {
			t.Fatalf("rows = %q %q, want abc and def", frame.row(0), frame.row(1))
		}
	})

	t.Run("should_apply_base_and_run_styles", func(t *testing.T) {
		spans := element.Spans{
			Style: element.TextStyle{Color: style.Red},
			Lines: [][]element.Span{{
				{Text: "a"},
				{Text: "b", Style: element.TextStyle{Color: style.Green, Bold: true}},
			}},
		}
		frame := newFrameRecorder(2, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 2, Height: 1}, element.Env{Terminal: element.Size{Width: 2, Height: 1}})
		spans.Paint(painter)
		if got := frame.cells[point{0, 0}].style.Fg; got != style.Red {
			t.Fatalf("base run fg = %v, want Red", got)
		}
		boldCell := frame.cells[point{1, 0}]
		if boldCell.style.Fg != style.Green || boldCell.style.Attrs&style.Bold == 0 {
			t.Fatalf("styled run = %+v, want fg Green with Bold", boldCell.style)
		}
	})

	t.Run("should_not_allocate_when_every_line_fits", func(t *testing.T) {
		spans := element.Spans{Lines: [][]element.Span{{{Text: "hello"}}, {{Text: "hi"}}}}
		frame := newFrameRecorder(10, 2)
		painter := element.NewPainterIn(frame, element.Rect{Width: 10, Height: 2}, element.Env{Terminal: element.Size{Width: 10, Height: 2}})
		allocs := testing.AllocsPerRun(100, func() {
			spans.Measure(element.Constraints{MaxWidth: 10})
			spans.Paint(painter)
		})
		if allocs != 0 {
			t.Fatalf("fitting spans allocated %v times, want 0", allocs)
		}
	})

	t.Run("should_align_lines_with_the_base_style", func(t *testing.T) {
		spans := element.Spans{
			Style: element.TextStyle{Alignment: element.AlignmentRight},
			Lines: [][]element.Span{{{Text: "hi"}}},
		}
		frame := newFrameRecorder(6, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 1}, element.Env{Terminal: element.Size{Width: 6, Height: 1}})
		spans.Paint(painter)
		if got := frame.row(0); got != "    hi" {
			t.Fatalf("row = %q, want right-aligned hi", got)
		}
	})
}
