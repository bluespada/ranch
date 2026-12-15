package element_test

import (
	"fmt"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// twentyRows returns a column box of twenty one-line rows.
func twentyRows() element.Element {
	rows := make([]string, 20)
	for i := range rows {
		rows[i] = fmt.Sprintf("r%d", i)
	}
	return columnOf(rows...)
}

// columnOf returns a column box of one-line text rows.
func columnOf(rows ...string) element.Element {
	children := make([]element.Element, len(rows))
	for i, row := range rows {
		children[i] = element.Text{Child: row}
	}
	return element.Box{Children: children}
}

func TestScrollViewMeasure(t *testing.T) {
	t.Run("should_fill_the_parent_height_by_default", func(t *testing.T) {
		view := element.ScrollView{Child: columnOf("a", "b", "c")}
		got := view.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 4})
		want := element.Size{Width: 10, Height: 4}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_shrink_wrap_the_child_height", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{ShrinkWrap: true},
			Child: columnOf("a", "b", "c"),
		}
		got := view.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 10})
		want := element.Size{Width: 10, Height: 3}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_cap_shrink_wrap_at_the_parent_height", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{ShrinkWrap: true},
			Child: columnOf("a", "b", "c", "d", "e"),
		}
		got := view.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 3})
		want := element.Size{Width: 10, Height: 3}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_honor_a_fixed_height", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{Height: 2},
			Child: columnOf("a", "b", "c", "d"),
		}
		got := view.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 10})
		want := element.Size{Width: 10, Height: 2}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})
}

func TestScrollViewPaint(t *testing.T) {
	t.Run("should_clip_the_child_to_the_viewport_at_the_offset", func(t *testing.T) {
		frame := newFrameRecorder(6, 3)
		view := element.ScrollView{
			Style:  element.ScrollStyle{Height: 3},
			Offset: 1,
			Child:  columnOf("a", "b", "c", "d", "e"),
		}
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 3}, element.Env{Terminal: element.Size{Width: 6, Height: 3}})
		view.Paint(painter)

		for y, want := range []string{"b", "c", "d"} {
			if got := frame.row(y)[:1]; got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
		if frame.drew(0, 0) && frame.row(0)[:1] == "a" {
			t.Fatalf("row 0 = %q, want the row above the window clipped", frame.row(0))
		}
		if frame.count() != 3 {
			t.Fatalf("drew %d cells, want only the three visible rows", frame.count())
		}
	})

	t.Run("should_clamp_the_offset_to_the_content", func(t *testing.T) {
		frame := newFrameRecorder(6, 2)
		view := element.ScrollView{
			Style:  element.ScrollStyle{Height: 2},
			Offset: 99,
			Child:  columnOf("a", "b", "c", "d"),
		}
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 2}, element.Env{Terminal: element.Size{Width: 6, Height: 2}})
		view.Paint(painter)

		if got := frame.row(0)[:1]; got != "c" {
			t.Fatalf("row 0 = %q, want c at the clamped end", got)
		}
		if got := frame.row(1)[:1]; got != "d" {
			t.Fatalf("row 1 = %q, want d at the clamped end", got)
		}
	})

	t.Run("should_ignore_the_offset_when_scrolling_is_disabled", func(t *testing.T) {
		frame := newFrameRecorder(6, 2)
		view := element.ScrollView{
			Style:  element.ScrollStyle{Height: 2, Physics: element.ScrollNever},
			Offset: 2,
			Child:  columnOf("a", "b", "c", "d"),
		}
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 2}, element.Env{Terminal: element.Size{Width: 6, Height: 2}})
		view.Paint(painter)

		if got := frame.row(0)[:1]; got != "a" {
			t.Fatalf("row 0 = %q, want a when scrolling is never", got)
		}
	})

	t.Run("should_show_blank_space_for_a_bounce_overscroll", func(t *testing.T) {
		frame := newFrameRecorder(6, 2)
		view := element.ScrollView{
			Style:  element.ScrollStyle{Height: 2, Physics: element.ScrollBounce},
			Offset: -1,
			Child:  columnOf("a", "b"),
		}
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 2}, element.Env{Terminal: element.Size{Width: 6, Height: 2}})
		view.Paint(painter)

		if frame.drew(0, 0) {
			t.Fatalf("row 0 = %q, want blank space above the bounced content", frame.row(0))
		}
		if got := frame.row(1)[:1]; got != "a" {
			t.Fatalf("row 1 = %q, want a", got)
		}
	})
}

func TestNodeScrollAt(t *testing.T) {
	t.Run("should_report_the_deepest_scroll_handler", func(t *testing.T) {
		var outer, inner int
		child := element.Node{
			Rect:    element.Rect{X: 1, Y: 1, Width: 3, Height: 2},
			Element: element.ScrollView{OnScroll: func(delta int) { inner += delta }},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Element:  element.ScrollView{OnScroll: func(delta int) { outer += delta }},
			Children: []element.Node{child},
		}

		handler, ok := root.ScrollAt(element.Point{X: 2, Y: 2})
		if !ok {
			t.Fatalf("ScrollAt() = false, want the inner handler")
		}
		handler(3)
		if inner != 3 || outer != 0 {
			t.Fatalf("inner = %d outer = %d, want the inner handler only", inner, outer)
		}
	})

	t.Run("should_report_no_handler_outside_every_view", func(t *testing.T) {
		root := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Element: element.ScrollView{OnScroll: func(int) {}},
		}
		if _, ok := root.ScrollAt(element.Point{X: 9, Y: 9}); ok {
			t.Fatalf("ScrollAt() = true, want false outside the view")
		}
	})

	t.Run("should_report_no_handler_without_a_callback", func(t *testing.T) {
		root := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 4, Height: 2},
			Element: element.ScrollView{},
		}
		if _, ok := root.ScrollAt(element.Point{X: 1, Y: 1}); ok {
			t.Fatalf("ScrollAt() = true, want false without OnScroll")
		}
	})
}

func TestScrollViewScrollBar(t *testing.T) {
	paintView := func(view element.ScrollView, width, height int) *frameRecorder {
		frame := newFrameRecorder(width, height)
		painter := element.NewPainterIn(frame, element.Rect{Width: width, Height: height}, element.Env{Terminal: element.Size{Width: width, Height: height}})
		view.Paint(painter)
		return frame
	}

	t.Run("should_not_draw_a_bar_when_the_content_fits", func(t *testing.T) {
		frame := paintView(element.ScrollView{
			Style: element.ScrollStyle{Height: 3, ScrollBar: element.ScrollBarThin},
			Child: columnOf("a", "b", "c"),
		}, 4, 3)
		for y := 0; y < 3; y++ {
			if frame.drew(3, y) {
				t.Fatalf("bar cell (%d, %d) drawn, want none", 3, y)
			}
		}
	})

	t.Run("should_draw_the_thin_thumb_at_the_top_when_the_offset_is_zero", func(t *testing.T) {
		frame := paintView(element.ScrollView{
			Style: element.ScrollStyle{Height: 4, ScrollBar: element.ScrollBarThin},
			Child: columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}, 4, 4)
		want := []rune{'┃', '┃', '│', '│'}
		for y, glyph := range want {
			cell := frame.cells[point{3, y}]
			if cell.rune != glyph {
				t.Fatalf("bar cell row %d = %q, want %q", y, cell.rune, glyph)
			}
		}
	})

	t.Run("should_move_the_thumb_to_the_bottom_at_the_last_offset", func(t *testing.T) {
		frame := paintView(element.ScrollView{
			Style:  element.ScrollStyle{Height: 4, ScrollBar: element.ScrollBarThin},
			Offset: 4,
			Child:  columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}, 4, 4)
		want := []rune{'│', '│', '┃', '┃'}
		for y, glyph := range want {
			cell := frame.cells[point{3, y}]
			if cell.rune != glyph {
				t.Fatalf("bar cell row %d = %q, want %q", y, cell.rune, glyph)
			}
		}
	})

	t.Run("should_draw_the_box_track_and_thumb_glyphs", func(t *testing.T) {
		frame := paintView(element.ScrollView{
			Style:  element.ScrollStyle{Height: 4, ScrollBar: element.ScrollBarBox},
			Offset: 4,
			Child:  columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}, 4, 4)
		if got := frame.cells[point{3, 0}].rune; got != '░' {
			t.Fatalf("track glyph = %q, want ░", got)
		}
		if got := frame.cells[point{3, 3}].rune; got != '█' {
			t.Fatalf("thumb glyph = %q, want █", got)
		}
	})

	t.Run("should_draw_the_rail_chevrons_and_ticks_around_the_active_page", func(t *testing.T) {
		frame := paintView(element.ScrollView{
			Style: element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarRail},
			Child: twentyRows(),
		}, 6, 5)
		if got := frame.cells[point{5, 0}].rune; got != '▴' {
			t.Fatalf("up chevron = %q, want ▴", got)
		}
		if got := frame.cells[point{4, 1}].rune; got != '━' {
			t.Fatalf("active tick = %q, want ━", got)
		}
		if got := frame.cells[point{5, 1}].rune; got != '━' {
			t.Fatalf("active tick right cell = %q, want ━", got)
		}
		if got := frame.cells[point{5, 2}].rune; got != '─' {
			t.Fatalf("idle tick = %q, want ─", got)
		}
		if got := frame.cells[point{5, 4}].rune; got != '▾' {
			t.Fatalf("down chevron = %q, want ▾", got)
		}
	})

	t.Run("should_slide_the_rail_window_when_the_active_page_leaves_its_block", func(t *testing.T) {
		frame := paintView(element.ScrollView{
			Style:  element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarRail},
			Offset: 15,
			Child:  twentyRows(),
		}, 6, 5)
		// Pages are 0..3 with blocks of three, so page 3 is alone on the rail.
		if got := frame.cells[point{4, 2}].rune; got != '━' {
			t.Fatalf("active tick = %q, want ━ on the only tick row", got)
		}
		if cell := frame.cells[point{5, 3}]; cell.style.Attrs&style.Dim == 0 {
			t.Fatalf("down chevron style = %+v, want dim at the last page", cell.style)
		}
		if cell := frame.cells[point{5, 1}]; cell.style.Attrs&style.Dim != 0 {
			t.Fatalf("up chevron style = %+v, want it enabled past the first block", cell.style)
		}
	})

	t.Run("should_keep_a_clicked_tick_on_its_row_after_the_jump", func(t *testing.T) {
		frame := paintView(element.ScrollView{
			Style: element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarRail},
			Child: twentyRows(),
		}, 6, 5)
		if got := frame.cells[point{5, 3}].rune; got != '─' {
			t.Fatalf("tick before the click = %q, want ─", got)
		}

		clicked := paintView(element.ScrollView{
			Style:  element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarRail},
			Offset: 10,
			Child:  twentyRows(),
		}, 6, 5)

		if got := clicked.cells[point{4, 3}].rune; got != '━' {
			t.Fatalf("tick after the click = %q, want the active ━ on the clicked row", got)
		}
	})

	t.Run("should_report_the_clicked_page_fraction_to_on_scroll_to", func(t *testing.T) {
		var got []float64
		view := element.ScrollView{
			Style:      element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarRail},
			Child:      twentyRows(),
			OnScrollTo: func(fraction float64) { got = append(got, fraction) },
		}
		paintView(view, 6, 5)
		node := element.Node{
			Element: view,
			Rect:    element.Rect{Width: 6, Height: 5},
			Ink:     element.Rect{Width: 6, Height: 5},
		}
		if node.ClickAt(element.Point{X: 1, Y: 2}) {
			t.Fatalf("click on the content column was handled, want it left to the parent")
		}
		if !node.ClickAt(element.Point{X: 5, Y: 0}) {
			t.Fatalf("click on the up chevron was not handled")
		}
		if !node.ClickAt(element.Point{X: 5, Y: 3}) {
			t.Fatalf("click on a tick was not handled")
		}
		want := []float64{0, 10.0 / 15.0}
		if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Fatalf("fractions = %v, want %v", got, want)
		}
	})

	t.Run("should_report_the_clicked_track_fraction_for_a_column_bar", func(t *testing.T) {
		var got []float64
		view := element.ScrollView{
			Style:      element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarThin},
			Child:      columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
			OnScrollTo: func(fraction float64) { got = append(got, fraction) },
		}
		paintView(view, 4, 5)
		node := element.Node{
			Element: view,
			Rect:    element.Rect{Width: 4, Height: 5},
			Ink:     element.Rect{Width: 4, Height: 5},
		}
		if !node.ClickAt(element.Point{X: 3, Y: 0}) {
			t.Fatalf("click on the bar column was not handled")
		}
		if !node.ClickAt(element.Point{X: 3, Y: 4}) {
			t.Fatalf("click on the bar column was not handled")
		}
		if len(got) != 2 || got[0] != 0 || got[1] != 1 {
			t.Fatalf("fractions = %v, want [0 1]", got)
		}
	})

	t.Run("should_ignore_clicks_when_on_scroll_to_is_nil", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarRail},
			Child: columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}
		node := element.Node{
			Element: view,
			Rect:    element.Rect{Width: 4, Height: 5},
			Ink:     element.Rect{Width: 4, Height: 5},
		}
		if node.ClickAt(element.Point{X: 3, Y: 1}) {
			t.Fatalf("click on the bar was handled without an OnScrollTo handler")
		}
	})
}

func TestScrollViewCustomBar(t *testing.T) {
	paintView := func(view element.ScrollView, width, height int) *frameRecorder {
		frame := newFrameRecorder(width, height)
		painter := element.NewPainterIn(frame, element.Rect{Width: width, Height: height}, element.Env{Terminal: element.Size{Width: width, Height: height}})
		view.Paint(painter)
		return frame
	}

	t.Run("should_hand_the_bar_rect_and_metrics_to_the_callback", func(t *testing.T) {
		var gotRect element.Rect
		var gotMetrics element.ScrollBarMetrics
		view := element.ScrollView{
			Style: element.ScrollStyle{
				Height: 4,
				ScrollBarCustom: element.ScrollBarCustom{
					Width: 2,
					Paint: func(p *element.Painter, rect element.Rect, metrics element.ScrollBarMetrics) {
						gotRect = rect
						gotMetrics = metrics
						p.Fill(rect, '║', style.Style{})
					},
				},
			},
			Offset: 2,
			Child:  columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}

		frame := paintView(view, 6, 4)

		want := element.Rect{X: 4, Y: 0, Width: 2, Height: 4}
		if gotRect != want {
			t.Fatalf("rect = %+v, want %+v", gotRect, want)
		}
		wantMetrics := element.ScrollBarMetrics{ViewportHeight: 4, ContentHeight: 8, Offset: 2, MaxOffset: 4}
		if gotMetrics != wantMetrics {
			t.Fatalf("metrics = %+v, want %+v", gotMetrics, wantMetrics)
		}
		if got := frame.cells[point{4, 0}].rune; got != '║' {
			t.Fatalf("custom bar cell = %q, want ║", got)
		}
	})

	t.Run("should_win_over_the_built_in_style", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{
				Height:    4,
				ScrollBar: element.ScrollBarThin,
				ScrollBarCustom: element.ScrollBarCustom{
					Paint: func(p *element.Painter, rect element.Rect, metrics element.ScrollBarMetrics) {
						p.Fill(rect, '#', style.Style{})
					},
				},
			},
			Child: columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}

		frame := paintView(view, 4, 4)

		if got := frame.cells[point{3, 0}].rune; got != '#' {
			t.Fatalf("bar cell = %q, want the custom #", got)
		}
	})

	t.Run("should_report_the_clicked_fraction_for_the_custom_columns", func(t *testing.T) {
		var got []float64
		view := element.ScrollView{
			Style: element.ScrollStyle{
				Height: 5,
				ScrollBarCustom: element.ScrollBarCustom{
					Width: 2,
					Paint: func(p *element.Painter, rect element.Rect, metrics element.ScrollBarMetrics) {
						p.Fill(rect, '#', style.Style{})
					},
				},
			},
			Child:      columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
			OnScrollTo: func(fraction float64) { got = append(got, fraction) },
		}
		node := element.Node{
			Element: view,
			Rect:    element.Rect{Width: 6, Height: 5},
			Ink:     element.Rect{Width: 6, Height: 5},
		}
		if node.ClickAt(element.Point{X: 3, Y: 2}) {
			t.Fatalf("click on the content column was handled, want it left to the parent")
		}
		if !node.ClickAt(element.Point{X: 4, Y: 0}) {
			t.Fatalf("click on the first custom bar column was not handled")
		}
		if !node.ClickAt(element.Point{X: 5, Y: 4}) {
			t.Fatalf("click on the last custom bar column was not handled")
		}
		if len(got) != 2 || got[0] != 0 || got[1] != 1 {
			t.Fatalf("fractions = %v, want [0 1]", got)
		}
	})
}

func TestScrollViewHiddenScrollBar(t *testing.T) {
	paintView := func(view element.ScrollView, width, height int) *frameRecorder {
		frame := newFrameRecorder(width, height)
		painter := element.NewPainterIn(frame, element.Rect{Width: width, Height: height}, element.Env{Terminal: element.Size{Width: width, Height: height}})
		view.Paint(painter)
		return frame
	}

	t.Run("should_hide_the_bar_and_keep_the_reserved_width", func(t *testing.T) {
		view := element.ScrollView{
			Style:         element.ScrollStyle{Height: 4, ScrollBar: element.ScrollBarThin},
			HideScrollBar: true,
			Child:         columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}
		frame := paintView(view, 4, 4)
		for y := 0; y < 4; y++ {
			if frame.drew(3, y) {
				t.Fatalf("hidden bar cell (%d, %d) drawn, want none", 3, y)
			}
			if got := frame.row(y)[:1]; got != string(rune('a'+y)) {
				t.Fatalf("row %d content = %q, want the reserved width kept", y, got)
			}
		}
	})

	t.Run("should_ignore_clicks_and_drags_on_the_hidden_bar", func(t *testing.T) {
		var clicks []float64
		view := element.ScrollView{
			Style:         element.ScrollStyle{Height: 4, ScrollBar: element.ScrollBarThin},
			HideScrollBar: true,
			OnScrollTo:    func(fraction float64) { clicks = append(clicks, fraction) },
			Child:         columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}
		node := element.Node{
			Element: view,
			Rect:    element.Rect{Width: 4, Height: 4},
			Ink:     element.Rect{Width: 4, Height: 4},
		}
		if node.ClickAt(element.Point{X: 3, Y: 1}) {
			t.Fatal("click on the hidden bar was handled, want it ignored")
		}
		if _, ok := node.ScrollBarAt(element.Point{X: 3, Y: 1}); ok {
			t.Fatal("drag on the hidden bar was reported, want it ignored")
		}
		if len(clicks) != 0 {
			t.Fatalf("OnScrollTo calls = %v, want none", clicks)
		}
	})
}

func TestScrollViewScrollBarColors(t *testing.T) {
	view := element.ScrollView{
		Style: element.ScrollStyle{
			Height:              4,
			ScrollBar:           element.ScrollBarThin,
			ScrollBarColor:      style.Yellow,
			ScrollBarTrackColor: style.Blue,
		},
		Child: columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
	}
	frame := newFrameRecorder(4, 4)
	painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 4}, element.Env{Terminal: element.Size{Width: 4, Height: 4}})
	view.Paint(painter)
	if got := frame.cells[point{3, 0}].style.Fg; got != style.Yellow {
		t.Fatalf("thumb color = %v, want %v", got, style.Yellow)
	}
	if got := frame.cells[point{3, 3}].style.Fg; got != style.Blue {
		t.Fatalf("track color = %v, want %v", got, style.Blue)
	}
}
