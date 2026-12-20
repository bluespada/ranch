package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestSpansLayoutCacheCoverage(t *testing.T) {
	t.Run("should_reuse_cached_lines_when_width_and_content_match", func(t *testing.T) {
		cache := element.NewLayoutCache()
		env := element.WithLayoutCache(element.Env{Terminal: element.Size{Width: 10, Height: 4}}, cache)
		spans := element.Spans{Wrap: true, Lines: [][]element.Span{{{Text: "abcdef"}}}}
		first := spans.Measure(element.Constraints{MaxWidth: 3, Env: env})
		second := spans.Measure(element.Constraints{MaxWidth: 3, Env: env})
		if first != (element.Size{Width: 3, Height: 2}) || second != first {
			t.Fatalf("Measure() = %v then %v, want 3x2 both times", first, second)
		}
	})

	t.Run("should_recompute_when_the_content_changes", func(t *testing.T) {
		cache := element.NewLayoutCache()
		env := element.WithLayoutCache(element.Env{Terminal: element.Size{Width: 10, Height: 4}}, cache)
		first := element.Spans{Wrap: true, Lines: [][]element.Span{{{Text: "abcdef"}}}}.Measure(element.Constraints{MaxWidth: 3, Env: env})
		second := element.Spans{Wrap: true, Lines: [][]element.Span{{{Text: "ab"}}}}.Measure(element.Constraints{MaxWidth: 3, Env: env})
		if first != (element.Size{Width: 3, Height: 2}) || second != (element.Size{Width: 2, Height: 1}) {
			t.Fatalf("Measure() = %v then %v, want 3x2 then 2x1", first, second)
		}
	})

	t.Run("should_clip_non_wrapping_lines_through_the_cache", func(t *testing.T) {
		cache := element.NewLayoutCache()
		env := element.WithLayoutCache(element.Env{Terminal: element.Size{Width: 10, Height: 2}}, cache)
		spans := element.Spans{Lines: [][]element.Span{{{Text: "abcdef"}}}}
		if got := spans.Measure(element.Constraints{MaxWidth: 3, Env: env}); got != (element.Size{Width: 3, Height: 1}) {
			t.Fatalf("Measure() = %v, want 3x1", got)
		}
		frame := newFrameRecorder(3, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 3, Height: 1}, env)
		spans.Paint(painter)
		if got := frame.row(0); got != "abc" {
			t.Fatalf("row = %q, want clipped abc", got)
		}
	})

	t.Run("should_use_a_fresh_cache_when_none_is_given", func(t *testing.T) {
		env := element.WithLayoutCache(element.Env{}, nil)
		spans := element.Spans{Wrap: true, Lines: [][]element.Span{{{Text: "abcd"}}}}
		if got := spans.Measure(element.Constraints{MaxWidth: 2, Env: env}); got != (element.Size{Width: 2, Height: 2}) {
			t.Fatalf("Measure() = %v, want 2x2", got)
		}
	})

	t.Run("should_clip_a_multi_span_line_and_merge_styles", func(t *testing.T) {
		spans := element.Spans{Lines: [][]element.Span{{
			{Text: "abcd", Style: element.TextStyle{Background: style.Blue, Link: "https://example.com"}},
			{Text: "ef", Style: element.TextStyle{Color: style.Green, Bold: true}},
		}}}
		frame := newFrameRecorder(3, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 3, Height: 1}, element.Env{Terminal: element.Size{Width: 3, Height: 1}})
		spans.Paint(painter)
		if got := frame.row(0); got != "abc" {
			t.Fatalf("row = %q, want abc", got)
		}
		if got := frame.cells[point{0, 0}].style.Bg; got != style.Blue {
			t.Fatalf("bg = %v, want Blue", got)
		}
		if got := frame.cells[point{0, 0}].style.Link; got != "https://example.com" {
			t.Fatalf("link = %q, want the span link", got)
		}
	})

	t.Run("should_keep_line_style_across_wrapped_paragraphs", func(t *testing.T) {
		lines := element.WrapSpans([]element.Span{{Text: "ab\ncd", Style: element.TextStyle{Bold: true}}}, 10)
		if len(lines) != 2 || lines[0][0].Text != "ab" || lines[1][0].Text != "cd" {
			t.Fatalf("WrapSpans() = %v, want two bold lines ab and cd", lines)
		}
		if !lines[1][0].Style.Bold {
			t.Fatalf("second line style = %+v, want bold", lines[1][0].Style)
		}
	})

	t.Run("should_wrap_multiple_styled_lines_through_flatten", func(t *testing.T) {
		spans := element.Spans{Wrap: true, Lines: [][]element.Span{
			{{Text: "a", Style: element.TextStyle{Bold: true}}},
			{{Text: "b"}},
		}}
		if got := spans.Measure(element.Constraints{MaxWidth: 4}); got != (element.Size{Width: 1, Height: 2}) {
			t.Fatalf("Measure() = %v, want 1x2", got)
		}
	})

	t.Run("should_hash_styled_and_linked_spans", func(t *testing.T) {
		cache := element.NewLayoutCache()
		env := element.WithLayoutCache(element.Env{Terminal: element.Size{Width: 20, Height: 4}}, cache)
		spans := element.Spans{Lines: [][]element.Span{{
			{Text: "a", Style: element.TextStyle{Bold: true, Underline: true, Link: "https://example.com"}},
			{Text: "b", Style: element.TextStyle{Italic: true, Reverse: true, Strike: true, Hidden: true, Overline: true, Blink: true, Dim: true}},
		}}}
		first := spans.Measure(element.Constraints{MaxWidth: 20, Env: env})
		second := spans.Measure(element.Constraints{MaxWidth: 20, Env: env})
		if first != (element.Size{Width: 2, Height: 1}) || second != first {
			t.Fatalf("Measure() = %v then %v, want 2x1", first, second)
		}
	})
}

func TestStackCoverage(t *testing.T) {
	t.Run("should_measure_a_positioned_child_outside_a_stack", func(t *testing.T) {
		p := element.Positioned{Width: 4, Height: 2, Child: element.Text{Child: "x"}}
		if got := p.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 10}); got != (element.Size{Width: 4, Height: 2}) {
			t.Fatalf("Measure() = %v, want 4x2", got)
		}
		if got := p.Measure(element.Constraints{MaxWidth: 2, MaxHeight: 1}); got != (element.Size{Width: 2, Height: 1}) {
			t.Fatalf("Measure() clamped = %v, want 2x1", got)
		}
	})

	t.Run("should_paint_a_positioned_child_outside_a_stack", func(t *testing.T) {
		p := element.Positioned{Child: element.Text{Child: "hi"}}
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 1}, element.Env{Terminal: element.Size{Width: 4, Height: 1}})
		p.Paint(painter)
		if got := frame.row(0); got != "hi  " {
			t.Fatalf("row = %q, want hi", got)
		}
		empty := element.Positioned{}
		empty.Paint(painter)
	})

	t.Run("should_ignore_nil_children", func(t *testing.T) {
		stack := element.Stack{Children: []element.Element{nil, element.Positioned{Left: 1, Child: nil}}}
		if got := stack.Measure(element.Constraints{MaxWidth: 5}); got != (element.Size{}) {
			t.Fatalf("Measure() = %v, want zero", got)
		}
		frame := newFrameRecorder(3, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 3, Height: 1}, element.Env{Terminal: element.Size{Width: 3, Height: 1}})
		stack.Paint(painter)
		if frame.count() != 0 {
			t.Fatalf("count = %d, want no cells", frame.count())
		}
	})

	t.Run("should_accept_a_pointer_positioned_child", func(t *testing.T) {
		stack := element.Stack{Children: []element.Element{
			&element.Positioned{Left: 1, Child: element.Text{Child: "x"}},
		}}
		if got := stack.Measure(element.Constraints{MaxWidth: 5}); got != (element.Size{Width: 2, Height: 1}) {
			t.Fatalf("Measure() = %v, want 2x1", got)
		}
		frame := newFrameRecorder(3, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 3, Height: 1}, element.Env{Terminal: element.Size{Width: 3, Height: 1}})
		stack.Paint(painter)
		if got := frame.row(0); got != " x " {
			t.Fatalf("row = %q, want a leading space then x", got)
		}
	})

	t.Run("should_clamp_a_fixed_positioned_size_to_the_constraints", func(t *testing.T) {
		stack := element.Stack{Children: []element.Element{
			element.Positioned{Width: 8, Height: 4, Child: element.Text{Child: "x"}},
		}}
		if got := stack.Measure(element.Constraints{MaxWidth: 5, MaxHeight: 2}); got != (element.Size{Width: 5, Height: 2}) {
			t.Fatalf("Measure() = %v, want 5x2", got)
		}
	})
}

func TestWrapClipSeparatorCoverage(t *testing.T) {
	t.Run("should_skip_nil_wrap_children_and_use_line_gap", func(t *testing.T) {
		wrap := element.Wrap{LineGap: 1, Children: []element.Element{
			nil, element.Text{Child: "aa"}, element.Text{Child: "bb"},
		}}
		if got := wrap.Measure(element.Constraints{MaxWidth: 2}); got != (element.Size{Width: 2, Height: 3}) {
			t.Fatalf("Measure() = %v, want 2x3", got)
		}
		frame := newFrameRecorder(3, 3)
		painter := element.NewPainterIn(frame, element.Rect{Width: 2, Height: 3}, element.Env{Terminal: element.Size{Width: 3, Height: 3}})
		wrap.Paint(painter)
		if frame.row(0) != "aa " || frame.row(2) != "bb " {
			t.Fatalf("rows = %q / %q, want aa and bb with a line gap", frame.row(0), frame.row(2))
		}
	})

	t.Run("should_clamp_a_clip_measure_to_the_constraints", func(t *testing.T) {
		clip := element.Clip{Child: element.Text{Child: "abcdef"}}
		if got := clip.Measure(element.Constraints{MaxWidth: 3, MaxHeight: 1}); got != (element.Size{Width: 3, Height: 1}) {
			t.Fatalf("Measure() = %v, want 3x1", got)
		}
	})

	t.Run("should_clip_to_the_element_rect_when_rect_is_zero", func(t *testing.T) {
		clip := element.Clip{Child: element.Text{Child: "abcd"}}
		frame := newFrameRecorder(2, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 2, Height: 1}, element.Env{Terminal: element.Size{Width: 2, Height: 1}})
		clip.Paint(painter)
		if got := frame.row(0); got != "ab" {
			t.Fatalf("row = %q, want ab", got)
		}
	})

	t.Run("should_ignore_a_nil_clip_child", func(t *testing.T) {
		clip := element.Clip{}
		if got := clip.Measure(element.Constraints{MaxWidth: 4}); got != (element.Size{}) {
			t.Fatalf("Measure() = %v, want zero", got)
		}
		frame := newFrameRecorder(2, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 2, Height: 1}, element.Env{Terminal: element.Size{Width: 2, Height: 1}})
		clip.Paint(painter)
		if frame.count() != 0 {
			t.Fatalf("count = %d, want no cells", frame.count())
		}
	})

	t.Run("should_measure_a_separator_on_each_axis", func(t *testing.T) {
		if got := (element.Separator{}).Measure(element.Constraints{}); got != (element.Size{Width: 0, Height: 1}) {
			t.Fatalf("horizontal Measure() = %v, want 0x1", got)
		}
		if got := (element.Separator{Vertical: true}).Measure(element.Constraints{}); got != (element.Size{Width: 1, Height: 0}) {
			t.Fatalf("vertical Measure() = %v, want 1x0", got)
		}
	})

	t.Run("should_paint_a_custom_separator_char_and_color", func(t *testing.T) {
		sep := element.Separator{Char: '=', Color: style.Red}
		frame := newFrameRecorder(2, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 2, Height: 1}, element.Env{Terminal: element.Size{Width: 2, Height: 1}})
		sep.Paint(painter)
		if got := frame.row(0); got != "==" {
			t.Fatalf("row = %q, want ==", got)
		}
		if got := frame.cells[point{0, 0}].style.Fg; got != style.Red {
			t.Fatalf("fg = %v, want Red", got)
		}
	})
}

func TestLayoutBuilderPointerCoverage(t *testing.T) {
	t.Run("should_handle_a_nil_layout_builder", func(t *testing.T) {
		lb := element.LayoutBuilder{}
		if got := lb.Measure(element.Constraints{MaxWidth: 4}); got != (element.Size{}) {
			t.Fatalf("Measure() = %v, want zero", got)
		}
		frame := newFrameRecorder(2, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 2, Height: 1}, element.Env{Terminal: element.Size{Width: 2, Height: 1}})
		lb.Paint(painter)
		if frame.count() != 0 {
			t.Fatalf("count = %d, want no cells", frame.count())
		}
	})

	t.Run("should_skip_painting_when_layout_builder_returns_nil", func(t *testing.T) {
		lb := element.LayoutBuilder{Build: func(element.Constraints) element.Element { return nil }}
		frame := newFrameRecorder(2, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 2, Height: 1}, element.Env{Terminal: element.Size{Width: 2, Height: 1}})
		lb.Paint(painter)
		if frame.count() != 0 {
			t.Fatalf("count = %d, want no cells", frame.count())
		}
	})

	t.Run("should_clamp_a_layout_builder_child", func(t *testing.T) {
		lb := element.LayoutBuilder{Build: func(element.Constraints) element.Element { return element.Text{Child: "abcdef"} }}
		if got := lb.Measure(element.Constraints{MaxWidth: 3, MaxHeight: 1}); got != (element.Size{Width: 3, Height: 1}) {
			t.Fatalf("Measure() = %v, want 3x1", got)
		}
	})

	t.Run("should_paint_a_nil_pointer_region_and_measure_its_child", func(t *testing.T) {
		empty := element.PointerRegion{}
		if got := empty.Measure(element.Constraints{MaxWidth: 4}); got != (element.Size{}) {
			t.Fatalf("Measure() = %v, want zero", got)
		}
		frame := newFrameRecorder(2, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 2, Height: 1}, element.Env{Terminal: element.Size{Width: 2, Height: 1}})
		empty.Paint(painter)
		if frame.count() != 0 {
			t.Fatalf("count = %d, want no cells", frame.count())
		}
		region := element.PointerRegion{Child: element.Text{Child: "abc"}}
		if got := region.Measure(element.Constraints{MaxWidth: 10}); got != (element.Size{Width: 3, Height: 1}) {
			t.Fatalf("Measure() = %v, want 3x1", got)
		}
		region.Paint(painter)
		if got := frame.row(0); got != "ab" {
			t.Fatalf("row = %q, want ab clipped to the painter", got)
		}
	})

	t.Run("should_dispatch_press_and_select_through_a_pointer_region", func(t *testing.T) {
		presses, selected := 0, ""
		region := element.PointerRegion{
			Child:    element.Text{Child: "abc"},
			OnPress:  func() { presses++ },
			OnSelect: func(text string) { selected = text },
		}
		node := element.Node{
			Element: region,
			Rect:    element.Rect{Width: 3, Height: 1},
			Ink:     element.Rect{Width: 3, Height: 1},
		}
		if !node.PressAt(element.Point{X: 1, Y: 0}) {
			t.Fatal("PressAt did not reach the region")
		}
		if presses != 1 {
			t.Fatalf("presses = %d, want 1", presses)
		}
		if !node.SelectAt(element.Point{X: 1, Y: 0}, "abc") || selected != "abc" {
			t.Fatalf("SelectAt selected %q, want abc", selected)
		}
	})

	t.Run("should_report_hover_through_a_parent_and_stop_at_a_blocker", func(t *testing.T) {
		hovered, left := 0, 0
		region := element.PointerRegion{
			Child:   element.Text{Child: "abc"},
			OnHover: func(element.Point) { hovered++ },
			OnLeave: func() { left++ },
		}
		parent := element.Node{
			Rect: element.Rect{Width: 5, Height: 2},
			Ink:  element.Rect{Width: 5, Height: 2},
			Children: []element.Node{{
				Element: region,
				Rect:    element.Rect{X: 1, Y: 0, Width: 3, Height: 1},
				Ink:     element.Rect{X: 1, Y: 0, Width: 3, Height: 1},
			}},
		}
		if !parent.HoverAt(element.Point{X: 2, Y: 0}) {
			t.Fatal("HoverAt missed the child region")
		}
		if hovered != 1 {
			t.Fatalf("hovered = %d, want 1", hovered)
		}
		path, local, handler, leave, ok := parent.HoverTargetAt(element.Point{X: 2, Y: 0})
		if !ok || len(path) != 1 || path[0] != 0 || local != (element.Point{X: 1, Y: 0}) || handler == nil || leave == nil {
			t.Fatalf("HoverTargetAt = path %v local %v ok %v, want child path and leave handler", path, local, ok)
		}
		leave()
		if left != 1 {
			t.Fatalf("left = %d, want 1 after leave", left)
		}
		if parent.HoverAt(element.Point{X: 0, Y: 1}) {
			t.Fatal("HoverAt on a node without a handler = true, want false")
		}
	})
}
