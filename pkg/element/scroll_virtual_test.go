package element_test

import (
	"fmt"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// virtualList is a test Virtual: N one-line items ("i00", "i01", ...) whose
// measurement records which items were built, so tests can prove only the
// visible window is materialized.
type virtualList struct {
	count   int
	extents []int // nil means every item has known extent 1
	built   *[]int
}

func (v virtualList) Measure(element.Constraints) element.Size { return element.Size{} }

func (v virtualList) Paint(*element.Painter) {}

func (v virtualList) ItemCount() int { return v.count }

func (v virtualList) Item(i int) element.Element {
	return virtualItem{index: i, built: v.built}
}

func (v virtualList) ItemExtent(i int) int {
	if v.extents == nil {
		return 1
	}
	return v.extents[i]
}

// fixedVirtualList adds the optional ItemOffset seek hook for fixed extents.
type fixedVirtualList struct{ virtualList }

func (v fixedVirtualList) ItemOffset(i int) int { return i }

type virtualItem struct {
	index int
	built *[]int
}

func (it virtualItem) Measure(element.Constraints) element.Size {
	return element.Size{Width: 3, Height: 1}
}

func (it virtualItem) Paint(p *element.Painter) {
	if it.built != nil {
		*it.built = append(*it.built, it.index)
	}
	p.Text(0, 0, fmt.Sprintf("i%02d", it.index), style.Style{})
}

// wideVirtualItem measures taller than its extent slot, for the
// measure-when-extent-unknown path.
type tallVirtualItem struct{ index int }

func (it tallVirtualItem) Measure(element.Constraints) element.Size {
	return element.Size{Width: 3, Height: 2}
}

func (it tallVirtualItem) Paint(p *element.Painter) {
	p.Text(0, 0, fmt.Sprintf("t%02d", it.index), style.Style{})
}

type unknownExtentList struct{ count int }

func (v unknownExtentList) Measure(element.Constraints) element.Size { return element.Size{} }
func (v unknownExtentList) Paint(*element.Painter)                   {}
func (v unknownExtentList) ItemCount() int                           { return v.count }
func (v unknownExtentList) Item(i int) element.Element               { return tallVirtualItem{index: i} }
func (v unknownExtentList) ItemExtent(i int) int                     { return 0 }

type keyedUnknownExtentList struct {
	count int
	key   uintptr
	calls *int
}

func (v keyedUnknownExtentList) Measure(element.Constraints) element.Size { return element.Size{} }
func (v keyedUnknownExtentList) Paint(*element.Painter)                   {}
func (v keyedUnknownExtentList) ItemCount() int                           { return v.count }
func (v keyedUnknownExtentList) ItemExtent(i int) int                     { return 0 }
func (v keyedUnknownExtentList) VirtualCacheKey() uintptr                 { return v.key }
func (v keyedUnknownExtentList) Item(i int) element.Element {
	*v.calls++
	return tallVirtualItem{index: i}
}

func TestVirtualScrollPaint(t *testing.T) {
	t.Run("should_auto_virtualize_a_virtual_child", func(t *testing.T) {
		var built []int
		store := &intStore{value: 10}
		view := scrollViewAt(store, element.ScrollStyle{Height: 3}, virtualList{count: 100, built: &built})
		frame, _ := paintScrollView(view, nil, 3, 3)
		for y, want := range []string{"i10", "i11", "i12"} {
			if got := frame.row(y); got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
		// Only the visible window (plus overscan) is built.
		if len(built) > 6 {
			t.Fatalf("built %d items %v, want only near-viewport items", len(built), built)
		}
		for _, i := range built {
			if i < 9 || i > 14 {
				t.Fatalf("built item %d far from offset 10", i)
			}
		}
	})

	t.Run("should_report_the_virtual_extent_without_measuring_every_item", func(t *testing.T) {
		view := element.ScrollView{Style: element.ScrollStyle{Height: 3}, Child: virtualList{count: 42}}
		if got := view.ContentExtent(10, element.Env{}); got != 42 {
			t.Fatalf("ContentExtent() = %d, want 42", got)
		}
		if got := view.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 3}); got.Height != 3 {
			t.Fatalf("Measure().Height = %d, want the parent height 3", got.Height)
		}
	})

	t.Run("should_clamp_the_virtual_offset_to_the_extent", func(t *testing.T) {
		store := &intStore{value: 999}
		view := scrollViewAt(store, element.ScrollStyle{Height: 3}, virtualList{count: 10})
		frame, _ := paintScrollView(view, nil, 3, 3)
		if got := frame.row(0); got != "i07" {
			t.Fatalf("row 0 = %q, want i07 at the clamped end", got)
		}
		if store.get() != 7 {
			t.Fatalf("store = %d, want clamped to 7", store.get())
		}
	})

	t.Run("should_measure_items_with_unknown_extent", func(t *testing.T) {
		view := element.ScrollView{Style: element.ScrollStyle{Height: 4}, Child: unknownExtentList{count: 5}}
		if got := view.ContentExtent(10, element.Env{}); got != 10 {
			t.Fatalf("ContentExtent() = %d, want 10 (5 items x measured height 2)", got)
		}
		frame, _ := paintScrollView(view, nil, 3, 4)
		if got := frame.row(0); got != "t00" {
			t.Fatalf("row 0 = %q, want t00", got)
		}
		if got := frame.row(2); got != "t01" {
			t.Fatalf("row 2 = %q, want t01 at its measured offset", got)
		}
	})

	t.Run("should_paint_unknown_extents_with_a_layout_cache", func(t *testing.T) {
		store := &intStore{value: 4}
		view := scrollViewAt(store, element.ScrollStyle{Height: 4}, unknownExtentList{count: 5})
		frame := newFrameRecorder(3, 4)
		env := element.WithLayoutCache(paintEnv(nil, 3, 4), element.NewLayoutCache())
		painter := element.NewPainterIn(frame, element.Rect{Width: 3, Height: 4}, env)
		view.Paint(painter)
		if got := frame.row(0); got != "t02" {
			t.Fatalf("row 0 = %q, want t02 at offset 4", got)
		}
		if got := frame.row(2); got != "t03" {
			t.Fatalf("row 2 = %q, want t03 at its measured offset", got)
		}
	})

	t.Run("should_cache_unknown_extents_across_frames_for_a_keyed_virtual", func(t *testing.T) {
		calls := 0
		virtual := keyedUnknownExtentList{count: 5, key: 42, calls: &calls}
		view := element.ScrollView{Style: element.ScrollStyle{Height: 4}, Child: virtual}
		cache := element.NewLayoutCache()
		env := element.WithLayoutCache(paintEnv(nil, 3, 4), cache)

		first := newFrameRecorder(3, 4)
		view.Paint(element.NewPainterIn(first, element.Rect{Width: 3, Height: 4}, env))
		firstCalls := calls
		if firstCalls <= 5 {
			t.Fatalf("first paint item calls = %d, want all items measured", firstCalls)
		}

		calls = 0
		second := newFrameRecorder(3, 4)
		view.Paint(element.NewPainterIn(second, element.Rect{Width: 3, Height: 4}, env))
		if calls > 3 {
			t.Fatalf("second paint item calls = %d, want only visible items", calls)
		}
		if got := second.row(0); got != "t00" {
			t.Fatalf("second row 0 = %q, want t00", got)
		}
	})

	t.Run("should_honor_variable_item_extents", func(t *testing.T) {
		extents := []int{2, 1, 3, 1, 1, 1}
		var built []int
		store := &intStore{value: 3}
		view := scrollViewAt(store, element.ScrollStyle{Height: 4}, virtualList{count: 6, extents: extents, built: &built})
		frame, _ := paintScrollView(view, nil, 3, 4)
		// Item 2 (extent 3) starts at cursor 3 and fills rows 0..2 visually
		// clipped to its measured height of 1 by virtualItem.Measure; the
		// origin row must show it.
		if got := frame.row(0); got != "i02" {
			t.Fatalf("row 0 = %q, want i02 at offset 3", got)
		}
	})

	t.Run("should_seek_a_huge_fixed_virtual_list_to_a_deep_offset", func(t *testing.T) {
		var built []int
		base := virtualList{count: 1_000_000_000, built: &built}
		store := &intStore{value: 999_999_990}
		view := scrollViewAt(store, element.ScrollStyle{Height: 3}, fixedVirtualList{virtualList: base})
		paintScrollView(view, nil, 3, 3)
		if len(built) == 0 || len(built) > 6 {
			t.Fatalf("built %d items %v, want only near the deep offset", len(built), built)
		}
		for _, i := range built {
			if i < 999_999_989 || i > 999_999_994 {
				t.Fatalf("built item %d far from offset 999999990", i)
			}
		}
	})

	t.Run("should_paint_nothing_for_an_empty_virtual_child", func(t *testing.T) {
		view := element.ScrollView{Style: element.ScrollStyle{Height: 2}, Child: virtualList{count: 0}}
		frame, _ := paintScrollView(view, nil, 3, 2)
		if frame.count() != 0 {
			t.Fatalf("drew %d cells for zero items, want none", frame.count())
		}
	})
}

func TestTableVirtualization(t *testing.T) {
	tableWithRows := func(n int) element.Table[tableRowData] {
		rows := make([]tableRowData, n)
		for i := range rows {
			rows[i] = tableRowData{Name: fmt.Sprintf("r%02d", i)}
		}
		return element.Table[tableRowData]{
			Columns: []element.Column[tableRowData]{{
				Title: "N",
				Cell: func(row tableRowData, _ int) element.Element {
					return element.Text{Child: row.Name}
				},
			}},
			Rows:     rows,
			Selected: -1,
			Style:    element.TableStyle{Padding: -1},
		}
	}

	t.Run("should_scroll_data_rows_and_keep_the_header_fixed", func(t *testing.T) {
		table := tableWithRows(20)
		offset := &intStore{value: 5}
		table.Offset = offset
		table.Scroll = element.ScrollStyle{Height: 3}
		frame := newFrameRecorder(4, 4)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 4}, paintEnv(newFakePathStore(), 4, 4))
		table.Paint(painter)
		if got := frame.row(0); got != "N   " {
			t.Fatalf("header row = %q, want the fixed header N", got)
		}
		if got := frame.row(1)[:3]; got != "r05" {
			t.Fatalf("first data row = %q, want r05 at offset 5", got)
		}
		if got := frame.row(3)[:3]; got != "r07" {
			t.Fatalf("last visible row = %q, want r07", got)
		}
	})

	t.Run("should_clamp_the_table_offset_and_write_it_back", func(t *testing.T) {
		table := tableWithRows(6)
		offset := &intStore{value: 99}
		table.Offset = offset
		table.Scroll = element.ScrollStyle{Height: 2}
		frame := newFrameRecorder(4, 3)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 3}, paintEnv(newFakePathStore(), 4, 3))
		table.Paint(painter)
		if got := frame.row(1)[:3]; got != "r04" {
			t.Fatalf("first data row = %q, want r04 at the clamped end", got)
		}
		if offset.get() != 4 {
			t.Fatalf("offset = %d, want clamped to 4 (6 rows - viewport 2)", offset.get())
		}
	})

	t.Run("should_keep_the_footer_fixed_below_the_scroll_viewport", func(t *testing.T) {
		table := tableWithRows(10)
		table.Footer = []element.Element{element.Text{Child: "sum"}}
		table.Scroll = element.ScrollStyle{Height: 2}
		frame := newFrameRecorder(4, 4)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 4}, paintEnv(newFakePathStore(), 4, 4))
		table.Paint(painter)
		if got := frame.row(3); got != "sum " {
			t.Fatalf("footer row = %q, want the fixed footer sum", got)
		}
	})

	t.Run("should_click_a_virtualized_row_by_index", func(t *testing.T) {
		var clicks []int
		table := tableWithRows(20)
		table.OnSelect = func(index int) { clicks = append(clicks, index) }
		offset := &intStore{value: 5}
		table.Offset = offset
		table.Scroll = element.ScrollStyle{Height: 3}
		frame := newFrameRecorder(6, 4)
		painter := element.NewPainterIn(frame, element.Rect{Width: 6, Height: 4}, paintEnv(newFakePathStore(), 6, 4))
		table.Paint(painter)
		root := element.Node{Children: painter.Advanced().Nodes()}
		if !root.ClickAt(element.Point{X: 1, Y: 2}) {
			t.Fatalf("ClickAt on the second visible row = false, want the row handler")
		}
		if len(clicks) != 1 || clicks[0] != 6 {
			t.Fatalf("clicks = %v, want [6] (visible row 1 at offset 5)", clicks)
		}
	})
}
