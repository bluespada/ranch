package element_test

import (
	"fmt"
	"testing"
	"time"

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

// scrollViewAt builds a view whose offset lives in store (an application
// IntStore wrapped the way the production constructors wrap it), so tests
// drive Paint through the public Store hook instead of a removed Offset
// field.
func scrollViewAt(store *intStore, style element.ScrollStyle, child element.Element) element.ScrollView {
	view := element.ScrollView{Style: style, Child: child}
	if store != nil {
		view.Store = element.AsScrollOffsetStore(store)
	}
	return view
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

	t.Run("should_honor_a_fixed_width", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{Width: 5, Height: 2},
			Child: columnOf("a", "b"),
		}
		got := view.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 10})
		want := element.Size{Width: 5, Height: 2}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_measure_horizontal_content_along_the_width_axis", func(t *testing.T) {
		row := element.Box{
			Style:    element.BoxStyle{Flex: element.StyleFlexRow},
			Children: []element.Element{element.Text{Child: "aa"}, element.Text{Child: "bb"}, element.Text{Child: "cc"}},
		}
		view := element.ScrollView{
			Style: element.ScrollStyle{Axis: element.AxisHorizontal, ShrinkWrap: true},
			Child: row,
		}
		got := view.Measure(element.Constraints{MaxWidth: 4, MaxHeight: 3})
		if got.Height > 3 {
			t.Fatalf("Measure() = %v, want height within parent 3", got)
		}
		if got.Width != 4 {
			t.Fatalf("Measure().Width = %d, want the parent width 4", got.Width)
		}
		if extent := view.ContentExtent(4, element.Env{}); extent != 6 {
			t.Fatalf("ContentExtent() = %d, want 6", extent)
		}
	})
}

func TestScrollViewPaint(t *testing.T) {
	t.Run("should_clip_the_child_to_the_viewport_at_the_offset", func(t *testing.T) {
		store := &intStore{value: 1}
		frame, _ := paintScrollView(scrollViewAt(store, element.ScrollStyle{Height: 3}, columnOf("a", "b", "c", "d", "e")), nil, 6, 3)

		for y, want := range []string{"b", "c", "d"} {
			if got := frame.row(y)[:1]; got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
		if frame.count() != 3 {
			t.Fatalf("drew %d cells, want only the three visible rows", frame.count())
		}
	})

	t.Run("should_clamp_the_offset_to_the_content_and_write_it_back", func(t *testing.T) {
		store := &intStore{value: 99}
		frame, _ := paintScrollView(scrollViewAt(store, element.ScrollStyle{Height: 2}, columnOf("a", "b", "c", "d")), nil, 6, 2)

		if got := frame.row(0)[:1]; got != "c" {
			t.Fatalf("row 0 = %q, want c at the clamped end", got)
		}
		if got := frame.row(1)[:1]; got != "d" {
			t.Fatalf("row 1 = %q, want d at the clamped end", got)
		}
		if store.get() != 2 {
			t.Fatalf("store = %d, want the clamped offset 2 written back", store.get())
		}
	})

	t.Run("should_ignore_the_offset_when_scrolling_is_never", func(t *testing.T) {
		store := &intStore{value: 2}
		frame, _ := paintScrollView(scrollViewAt(store, element.ScrollStyle{Height: 2, Physics: element.ScrollNever}, columnOf("a", "b", "c", "d")), nil, 6, 2)

		if got := frame.row(0)[:1]; got != "a" {
			t.Fatalf("row 0 = %q, want a when scrolling is never", got)
		}
		if store.get() != 0 {
			t.Fatalf("store = %d, want 0 pinned by ScrollNever", store.get())
		}
	})

	t.Run("should_show_blank_space_for_a_bounce_overscroll", func(t *testing.T) {
		store := &intStore{value: -1}
		frame, _ := paintScrollView(scrollViewAt(store, element.ScrollStyle{Height: 2, Physics: element.ScrollBounce}, columnOf("a", "b")), nil, 6, 2)

		if frame.drew(0, 0) {
			t.Fatalf("row 0 = %q, want blank space above the bounced content", frame.row(0))
		}
		if got := frame.row(1)[:1]; got != "a" {
			t.Fatalf("row 1 = %q, want a", got)
		}
	})

	t.Run("should_clamp_a_negative_offset_under_clamping_physics", func(t *testing.T) {
		store := &intStore{value: -5}
		frame, _ := paintScrollView(scrollViewAt(store, element.ScrollStyle{Height: 2}, columnOf("a", "b", "c")), nil, 6, 2)
		if got := frame.row(0)[:1]; got != "a" {
			t.Fatalf("row 0 = %q, want a clamped to the top", got)
		}
		if store.get() != 0 {
			t.Fatalf("store = %d, want 0", store.get())
		}
	})

	t.Run("should_use_the_engine_owned_offset_without_a_store", func(t *testing.T) {
		pathStore := newFakePathStore()
		pathStore.SetOffset(nil, 2)
		view := element.ScrollView{Style: element.ScrollStyle{Height: 2}, Child: columnOf("a", "b", "c", "d")}
		frame, _ := paintScrollView(view, pathStore, 6, 2)
		if got := frame.row(0)[:1]; got != "c" {
			t.Fatalf("row 0 = %q, want c from the engine offset 2", got)
		}
		if got := pathStore.OffsetAt(nil); got != 2 {
			t.Fatalf("engine offset = %d, want 2 written back", got)
		}
	})

	t.Run("should_paint_nothing_without_a_child", func(t *testing.T) {
		frame, _ := paintScrollView(element.ScrollView{Style: element.ScrollStyle{Height: 2}}, nil, 4, 2)
		if frame.count() != 0 {
			t.Fatalf("drew %d cells, want none without a child", frame.count())
		}
	})
}

func TestNodeScrollAt(t *testing.T) {
	t.Run("should_report_the_deepest_scrollable_path", func(t *testing.T) {
		child := element.Node{
			Rect:    element.Rect{X: 1, Y: 1, Width: 3, Height: 2},
			Element: element.ScrollView{Child: columnOf("x")},
		}
		root := element.Node{
			Rect:     element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Element:  element.ScrollView{Child: columnOf("y")},
			Children: []element.Node{child},
		}

		path, ok := root.ScrollAt(element.Point{X: 2, Y: 2})
		if !ok {
			t.Fatalf("ScrollAt() = false, want the inner view")
		}
		if len(path) != 1 || path[0] != 0 {
			t.Fatalf("path = %v, want [0] addressing the inner view", path)
		}
	})

	t.Run("should_report_the_root_view_path_when_only_the_root_covers", func(t *testing.T) {
		root := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Element: element.ScrollView{Child: columnOf("y")},
		}
		path, ok := root.ScrollAt(element.Point{X: 9, Y: 4})
		if !ok || len(path) != 0 {
			t.Fatalf("ScrollAt() = %v, %v, want the empty root path", path, ok)
		}
	})

	t.Run("should_report_no_path_outside_every_view", func(t *testing.T) {
		root := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Element: element.ScrollView{Child: columnOf("y")},
		}
		if _, ok := root.ScrollAt(element.Point{X: 9, Y: 9}); ok {
			t.Fatalf("ScrollAt() = true, want false outside the view")
		}
	})

	t.Run("should_report_no_path_without_a_scrollable", func(t *testing.T) {
		root := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Element: element.Box{},
		}
		if _, ok := root.ScrollAt(element.Point{X: 1, Y: 1}); ok {
			t.Fatalf("ScrollAt() = true, want false without a scrollable element")
		}
	})

	t.Run("should_match_on_the_layout_rect_not_ink", func(t *testing.T) {
		root := element.Node{
			Rect:    element.Rect{X: 0, Y: 0, Width: 10, Height: 5},
			Ink:     element.Rect{X: 0, Y: 0, Width: 1, Height: 1},
			Element: element.ScrollView{Child: columnOf("y")},
		}
		if _, ok := root.ScrollAt(element.Point{X: 9, Y: 4}); !ok {
			t.Fatalf("ScrollAt() = false, want true on the rect outside the ink")
		}
	})
}

func TestScrollViewScrollBar(t *testing.T) {
	paintBar := func(view element.ScrollView, width, height int) *frameRecorder {
		frame, _ := paintScrollView(view, nil, width, height)
		return frame
	}

	t.Run("should_not_draw_a_bar_when_the_content_fits", func(t *testing.T) {
		frame := paintBar(element.ScrollView{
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
		frame := paintBar(element.ScrollView{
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
		store := &intStore{value: 4}
		frame := paintBar(scrollViewAt(store, element.ScrollStyle{Height: 4, ScrollBar: element.ScrollBarThin}, columnOf("a", "b", "c", "d", "e", "f", "g", "h")), 4, 4)
		want := []rune{'│', '│', '┃', '┃'}
		for y, glyph := range want {
			cell := frame.cells[point{3, y}]
			if cell.rune != glyph {
				t.Fatalf("bar cell row %d = %q, want %q", y, cell.rune, glyph)
			}
		}
	})

	t.Run("should_draw_the_box_track_and_thumb_glyphs", func(t *testing.T) {
		store := &intStore{value: 4}
		frame := paintBar(scrollViewAt(store, element.ScrollStyle{Height: 4, ScrollBar: element.ScrollBarBox}, columnOf("a", "b", "c", "d", "e", "f", "g", "h")), 4, 4)
		if got := frame.cells[point{3, 0}].rune; got != '░' {
			t.Fatalf("track glyph = %q, want ░", got)
		}
		if got := frame.cells[point{3, 3}].rune; got != '█' {
			t.Fatalf("thumb glyph = %q, want █", got)
		}
	})

	t.Run("should_draw_the_rail_chevrons_and_ticks_around_the_active_page", func(t *testing.T) {
		frame := paintBar(element.ScrollView{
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
		store := &intStore{value: 15}
		frame := paintBar(scrollViewAt(store, element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarRail}, twentyRows()), 6, 5)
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
		frame := paintBar(element.ScrollView{
			Style: element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarRail},
			Child: twentyRows(),
		}, 6, 5)
		if got := frame.cells[point{5, 3}].rune; got != '─' {
			t.Fatalf("tick before the click = %q, want ─", got)
		}

		store := &intStore{value: 10}
		clicked := paintBar(scrollViewAt(store, element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarRail}, twentyRows()), 6, 5)

		if got := clicked.cells[point{4, 3}].rune; got != '━' {
			t.Fatalf("tick after the click = %q, want the active ━ on the clicked row", got)
		}
	})

	t.Run("should_report_the_clicked_page_fraction_for_the_rail", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarRail},
			Child: twentyRows(),
		}
		node := element.Node{
			Element: view,
			Rect:    element.Rect{Width: 6, Height: 5},
			Ink:     element.Rect{Width: 6, Height: 5},
		}
		if _, _, ok := node.ScrollBarAt(element.Point{X: 1, Y: 2}); ok {
			t.Fatalf("bar drag on the content column was reported, want none")
		}
		_, up, ok := node.ScrollBarAt(element.Point{X: 5, Y: 0})
		if !ok || up.Fraction != 0 || !up.UseFraction {
			t.Fatalf("up chevron command = %+v ok %v, want fraction 0", up, ok)
		}
		_, tick, ok := node.ScrollBarAt(element.Point{X: 5, Y: 3})
		if !ok || tick.Fraction != 10.0/15.0 {
			t.Fatalf("tick command = %+v ok %v, want fraction %v", tick, ok, 10.0/15.0)
		}
	})

	t.Run("should_report_the_clicked_track_fraction_for_a_column_bar", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarThin},
			Child: columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}
		node := element.Node{
			Element: view,
			Rect:    element.Rect{Width: 4, Height: 5},
			Ink:     element.Rect{Width: 4, Height: 5},
		}
		_, top, ok := node.ScrollBarAt(element.Point{X: 3, Y: 0})
		if !ok || top.Fraction != 0 {
			t.Fatalf("top command = %+v ok %v, want fraction 0", top, ok)
		}
		_, bottom, ok := node.ScrollBarAt(element.Point{X: 3, Y: 4})
		if !ok || bottom.Fraction != 1 {
			t.Fatalf("bottom command = %+v ok %v, want fraction 1", bottom, ok)
		}
	})

	t.Run("should_not_report_a_bar_hit_on_the_content_column", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{Height: 5, ScrollBar: element.ScrollBarRail},
			Child: columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}
		node := element.Node{
			Element: view,
			Rect:    element.Rect{Width: 4, Height: 5},
			Ink:     element.Rect{Width: 4, Height: 5},
		}
		if _, _, ok := node.ScrollBarAt(element.Point{X: 0, Y: 1}); ok {
			t.Fatalf("ScrollBarAt on the content column = true, want false")
		}
	})

	t.Run("should_reserve_the_bar_width_from_the_content", func(t *testing.T) {
		frame := paintBar(element.ScrollView{
			Style: element.ScrollStyle{Height: 2, ScrollBar: element.ScrollBarThin},
			Child: columnOf("abcdef", "ghijkl"),
		}, 4, 2)
		if frame.cells[point{3, 0}].rune == 'd' {
			t.Fatalf("content overwrote the bar column")
		}
		if !frame.drew(3, 0) {
			t.Fatalf("bar cell not drawn")
		}
	})
}

func TestScrollViewCustomBar(t *testing.T) {
	t.Run("should_hand_the_bar_rect_and_metrics_to_the_callback", func(t *testing.T) {
		var gotRect element.Rect
		var gotMetrics element.ScrollBarMetrics
		store := &intStore{value: 2}
		view := scrollViewAt(store, element.ScrollStyle{
			Height: 4,
			ScrollBarCustom: element.ScrollBarCustom{
				Width: 2,
				Paint: func(p *element.Painter, rect element.Rect, metrics element.ScrollBarMetrics) {
					gotRect = rect
					gotMetrics = metrics
					p.Fill(rect, '║', style.Style{})
				},
			},
		}, columnOf("a", "b", "c", "d", "e", "f", "g", "h"))

		frame, _ := paintScrollView(view, nil, 6, 4)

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

		frame, _ := paintScrollView(view, nil, 4, 4)

		if got := frame.cells[point{3, 0}].rune; got != '#' {
			t.Fatalf("bar cell = %q, want the custom #", got)
		}
	})

	t.Run("should_report_the_clicked_fraction_for_the_custom_columns", func(t *testing.T) {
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
			Child: columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}
		node := element.Node{
			Element: view,
			Rect:    element.Rect{Width: 6, Height: 5},
			Ink:     element.Rect{Width: 6, Height: 5},
		}
		if _, _, ok := node.ScrollBarAt(element.Point{X: 3, Y: 2}); ok {
			t.Fatalf("bar drag on the content column was reported, want none")
		}
		_, first, ok := node.ScrollBarAt(element.Point{X: 4, Y: 0})
		if !ok || first.Fraction != 0 {
			t.Fatalf("first custom column command = %+v ok %v, want fraction 0", first, ok)
		}
		_, last, ok := node.ScrollBarAt(element.Point{X: 5, Y: 4})
		if !ok || last.Fraction != 1 {
			t.Fatalf("last custom column command = %+v ok %v, want fraction 1", last, ok)
		}
	})

	t.Run("should_reserve_one_column_for_a_zero_width_custom_bar", func(t *testing.T) {
		called := false
		view := element.ScrollView{
			Style: element.ScrollStyle{
				Height: 2,
				ScrollBarCustom: element.ScrollBarCustom{
					Width: 0,
					Paint: func(p *element.Painter, rect element.Rect, metrics element.ScrollBarMetrics) {
						called = true
						if rect.Width != 1 {
							t.Fatalf("custom rect width = %d, want 1 for a zero-width bar", rect.Width)
						}
						p.Fill(rect, '#', style.Style{})
					},
				},
			},
			Child: columnOf("a", "b", "c", "d"),
		}
		paintScrollView(view, nil, 4, 2)
		if !called {
			t.Fatalf("custom bar paint was not called")
		}
	})
}

func TestScrollViewHideAfter(t *testing.T) {
	hideView := func() element.ScrollView {
		return element.ScrollView{
			Style: element.ScrollStyle{Height: 4, ScrollBar: element.ScrollBarThin, HideAfter: 5 * time.Second},
			Child: columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}
	}

	t.Run("should_keep_the_bar_visible_before_any_activity", func(t *testing.T) {
		pathStore := newFakePathStore()
		frame, _ := paintScrollView(hideView(), pathStore, 4, 4)
		for y := 0; y < 4; y++ {
			if !frame.drew(3, y) {
				t.Fatalf("bar cell (%d,%d) not drawn, want the bar visible", 3, y)
			}
		}
	})

	t.Run("should_hide_the_bar_after_the_idle_period_and_keep_the_reserved_width", func(t *testing.T) {
		pathStore := newFakePathStore()
		pathStore.recordActivity(nil, pathStore.now.Add(-10*time.Second))
		frame, _ := paintScrollView(hideView(), pathStore, 4, 4)
		for y := 0; y < 4; y++ {
			if frame.drew(3, y) {
				t.Fatalf("hidden bar cell (%d, %d) drawn, want none", 3, y)
			}
			if got := frame.row(y)[:1]; got != string(rune('a'+y)) {
				t.Fatalf("row %d content = %q, want the reserved width kept", y, got)
			}
		}
	})

	t.Run("should_show_the_bar_again_within_the_idle_period", func(t *testing.T) {
		pathStore := newFakePathStore()
		pathStore.recordActivity(nil, pathStore.now.Add(-time.Second))
		frame, _ := paintScrollView(hideView(), pathStore, 4, 4)
		if !frame.drew(3, 0) {
			t.Fatalf("bar hidden too early, want it visible within HideAfter")
		}
	})

	t.Run("should_keep_the_bar_visible_with_no_hide_after", func(t *testing.T) {
		pathStore := newFakePathStore()
		pathStore.recordActivity(nil, pathStore.now.Add(-100*time.Second))
		view := element.ScrollView{
			Style: element.ScrollStyle{Height: 4, ScrollBar: element.ScrollBarThin},
			Child: columnOf("a", "b", "c", "d", "e", "f", "g", "h"),
		}
		frame, _ := paintScrollView(view, pathStore, 4, 4)
		if !frame.drew(3, 0) {
			t.Fatalf("bar hidden with a zero HideAfter, want it kept visible")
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
	frame, _ := paintScrollView(view, nil, 4, 4)
	if got := frame.cells[point{3, 0}].style.Fg; got != style.Yellow {
		t.Fatalf("thumb color = %v, want %v", got, style.Yellow)
	}
	if got := frame.cells[point{3, 3}].style.Fg; got != style.Blue {
		t.Fatalf("track color = %v, want %v", got, style.Blue)
	}
}

func TestScrollViewHorizontalAxis(t *testing.T) {
	rowOf := func(labels ...string) element.Element {
		children := make([]element.Element, len(labels))
		for i, label := range labels {
			children[i] = element.Text{Child: label}
		}
		return element.Box{Style: element.BoxStyle{Flex: element.StyleFlexRow}, Children: children}
	}

	t.Run("should_paint_the_window_at_the_horizontal_offset", func(t *testing.T) {
		store := &intStore{value: 2}
		view := scrollViewAt(store, element.ScrollStyle{Axis: element.AxisHorizontal, Width: 4, Height: 1}, rowOf("aa", "bb", "cc", "dd"))
		frame, _ := paintScrollView(view, nil, 4, 1)
		if got := frame.row(0); got != "bbcc" {
			t.Fatalf("row = %q, want bbcc at offset 2", got)
		}
	})

	t.Run("should_clamp_the_horizontal_offset", func(t *testing.T) {
		store := &intStore{value: 99}
		view := scrollViewAt(store, element.ScrollStyle{Axis: element.AxisHorizontal, Width: 4, Height: 1}, rowOf("aa", "bb", "cc", "dd"))
		frame, _ := paintScrollView(view, nil, 4, 1)
		if got := frame.row(0); got != "ccdd" {
			t.Fatalf("row = %q, want ccdd at the clamped end", got)
		}
		if store.get() != 4 {
			t.Fatalf("store = %d, want 4 (extent 8 - viewport 4)", store.get())
		}
	})

	t.Run("should_report_the_horizontal_extent", func(t *testing.T) {
		view := element.ScrollView{
			Style: element.ScrollStyle{Axis: element.AxisHorizontal},
			Child: rowOf("aa", "bb", "cc"),
		}
		if got := view.ContentExtent(10, element.Env{}); got != 6 {
			t.Fatalf("ContentExtent() = %d, want 6", got)
		}
	})
}

func TestScrollOffsetStoreContracts(t *testing.T) {
	t.Run("should_return_zero_without_a_store", func(t *testing.T) {
		view := element.ScrollView{}
		if got := view.ScrollOffsetValue(); got != 0 {
			t.Fatalf("ScrollOffsetValue() = %d, want 0", got)
		}
		view.ScrollOffsetSet(5) // must not panic
	})

	t.Run("should_round_trip_through_an_int_store", func(t *testing.T) {
		store := &intStore{value: 3}
		var asStore element.ScrollOffsetStore = element.AsScrollOffsetStore(store)
		if got := asStore.ScrollOffsetValue(); got != 3 {
			t.Fatalf("ScrollOffsetValue() = %d, want 3", got)
		}
		asStore.ScrollOffsetSet(7)
		if store.get() != 7 {
			t.Fatalf("int store = %d, want 7", store.get())
		}
		view := element.ScrollView{Store: asStore}
		if got := view.ScrollOffsetValue(); got != 7 {
			t.Fatalf("view ScrollOffsetValue() = %d, want 7", got)
		}
		view.ScrollOffsetSet(1)
		if store.get() != 1 {
			t.Fatalf("int store after view set = %d, want 1", store.get())
		}
	})

	t.Run("should_adapt_a_nil_int_store_to_nil", func(t *testing.T) {
		if got := element.AsScrollOffsetStore(nil); got != nil {
			t.Fatalf("AsScrollOffsetStore(nil) = %v, want nil", got)
		}
	})
}
