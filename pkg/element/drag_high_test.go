package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

type dragFrame struct {
	width, height int
	styles        map[[2]int]style.Style
	runes         map[[2]int]rune
}

func newDragFrame(width, height int) *dragFrame {
	return &dragFrame{width: width, height: height, styles: make(map[[2]int]style.Style), runes: make(map[[2]int]rune)}
}

func (f *dragFrame) Set(x, y int, r rune, st style.Style) {
	f.styles[[2]int{x, y}] = st
	f.runes[[2]int{x, y}] = r
}

func (f *dragFrame) Size() element.Size { return element.Size{Width: f.width, Height: f.height} }

func TestDragWrappersForwardFlex(t *testing.T) {
	child := element.Box{Style: element.BoxStyle{Grow: 1, Shrink: 1}}
	wrappers := []element.Element{
		element.DropZone{Child: child},
		element.Draggable{Child: child},
		element.DragRegion{Child: child},
	}
	for _, wrapper := range wrappers {
		box := element.Box{
			Style:    element.BoxStyle{Flex: element.StyleFlexCol, Height: 8},
			Children: []element.Element{wrapper},
		}
		if got := box.Measure(element.Constraints{MaxWidth: 10, MaxHeight: 8}); got.Height != 8 {
			t.Fatalf("Measure() height = %d, want the wrapper to forward the child's grow", got.Height)
		}
	}
}

func TestDraggableElement(t *testing.T) {
	t.Run("should_expose_the_item_and_click_through_the_drag_handle", func(t *testing.T) {
		clicked := false
		drag := element.Draggable{
			Child:   element.Text{Child: "card"},
			Item:    element.DragItem{Kind: "card", ID: "c1"},
			OnClick: func() { clicked = true },
		}
		callbacks := drag.DragHandle()
		if !callbacks.HasItem || callbacks.Item != (element.DragItem{Kind: "card", ID: "c1"}) {
			t.Fatalf("DragHandle() = %+v, want the card item", callbacks)
		}
		if callbacks.Click == nil {
			t.Fatal("DragHandle().Click = nil, want the click callback")
		}
		callbacks.Click()
		if !clicked {
			t.Fatal("Click() did not run OnClick")
		}
	})

	t.Run("should_measure_and_paint_empty_children_safely", func(t *testing.T) {
		if got := (element.Draggable{}).Measure(element.Constraints{MaxWidth: 10}); got != (element.Size{}) {
			t.Fatalf("Measure() without child = %v, want zero", got)
		}
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		(element.Draggable{}).Paint(painter)
		drag := element.Draggable{Child: element.Text{Child: "card"}}
		if got := drag.Measure(element.Constraints{MaxWidth: 10}); got != (element.Size{Width: 4, Height: 1}) {
			t.Fatalf("Measure() = %v, want 4x1", got)
		}
		drag.Paint(painter)
		if got := frame.row(0); got != "card" {
			t.Fatalf("row = %q, want card", got)
		}
	})
}

func TestDropZoneElement(t *testing.T) {
	t.Run("should_resolve_the_slot_from_the_local_point", func(t *testing.T) {
		zone := element.DropZone{
			ID:      "column",
			Accepts: func(element.DragItem) bool { return true },
			Index: func(p element.Point, size element.Size) int {
				return p.Y
			},
			OnDrop: func(element.DragItem, int) {},
			Child:  element.Text{Child: "zone"},
		}
		node := element.Node{
			Element: zone,
			Rect:    element.Rect{X: 2, Y: 1, Width: 4, Height: 3},
		}
		target, ok := node.DropAt(element.Point{X: 3, Y: 3}, element.DragItem{Kind: "card"})
		if !ok {
			t.Fatal("DropAt() = false, want the zone")
		}
		if target.ID != "column" || target.Index != 2 || target.Rect != node.Rect {
			t.Fatalf("DropAt() = %+v, want column at index 2", target)
		}
	})

	t.Run("should_run_OnDrop_with_the_item_and_index", func(t *testing.T) {
		var gotItem element.DragItem
		gotIndex := -1
		zone := element.DropZone{
			Index: func(element.Point, element.Size) int { return 4 },
			OnDrop: func(item element.DragItem, at int) {
				gotItem = item
				gotIndex = at
			},
			Child: element.Text{Child: "zone"},
		}
		node := element.Node{Element: zone, Rect: element.Rect{Width: 4, Height: 1}}
		target, ok := node.DropAt(element.Point{X: 1}, element.DragItem{Kind: "card", ID: "c1"})
		if !ok {
			t.Fatal("DropAt() = false, want the zone")
		}
		target.Drop(element.DragItem{Kind: "card", ID: "c1"})
		if gotItem != (element.DragItem{Kind: "card", ID: "c1"}) || gotIndex != 4 {
			t.Fatalf("OnDrop = %v at %d, want card c1 at 4", gotItem, gotIndex)
		}
	})

	t.Run("should_reject_an_item_the_zone_does_not_accept", func(t *testing.T) {
		zone := element.DropZone{
			Accepts: func(element.DragItem) bool { return false },
			OnDrop:  func(element.DragItem, int) {},
			Child:   element.Text{Child: "zone"},
		}
		node := element.Node{Element: zone, Rect: element.Rect{Width: 4, Height: 1}}
		if _, ok := node.DropAt(element.Point{X: 1}, element.DragItem{Kind: "card"}); ok {
			t.Fatal("DropAt() = true, want false for a rejected item")
		}
	})

	t.Run("should_pick_the_deepest_zone_and_stop_at_a_blocking_child", func(t *testing.T) {
		outer := element.DropZone{ID: "outer", OnDrop: func(element.DragItem, int) {}, Child: element.Text{Child: "outer"}}
		inner := element.DropZone{ID: "inner", OnDrop: func(element.DragItem, int) {}, Child: element.Text{Child: "inner"}}
		node := element.Node{
			Element: outer,
			Rect:    element.Rect{Width: 8, Height: 2},
			Children: []element.Node{{
				Element: inner,
				Rect:    element.Rect{X: 0, Y: 0, Width: 4, Height: 1},
			}},
		}
		target, ok := node.DropAt(element.Point{X: 1, Y: 0}, element.DragItem{Kind: "card"})
		if !ok || target.ID != "inner" {
			t.Fatalf("DropAt() = %+v, %v, want the inner zone", target, ok)
		}
		blocked := element.Node{
			Element: outer,
			Rect:    element.Rect{Width: 8, Height: 2},
			Children: []element.Node{{
				Element: blockingBox{block: true},
				Rect:    element.Rect{X: 0, Y: 0, Width: 4, Height: 1},
			}},
		}
		if _, ok := blocked.DropAt(element.Point{X: 1, Y: 0}, element.DragItem{Kind: "card"}); ok {
			t.Fatal("DropAt() = true, want false through a blocking child")
		}
	})

	t.Run("should_highlight_only_the_active_zone", func(t *testing.T) {
		state := element.DragState{
			Active:    true,
			HasTarget: true,
			Target:    element.Rect{Width: 4, Height: 1},
			TargetID:  "zone",
		}
		env := element.WithDrag(element.Env{Terminal: element.Size{Width: 4, Height: 1}}, &state)
		frame := newDragFrame(4, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: 4, Height: 1}, env)
		zone := element.DropZone{
			ID:        "zone",
			Highlight: style.Style{Attrs: style.Reverse},
			Child:     element.Text{Child: "hi"},
		}
		zone.Paint(painter)
		if st, ok := frame.styles[[2]int{0, 0}]; !ok || st.Attrs&style.Reverse == 0 {
			t.Fatalf("cell style = %+v, want reverse overlay on the active zone", st)
		}
		state.HasTarget = false
		painter = element.NewPainterIn(frame, element.Rect{Width: 4, Height: 1}, env)
		zone.Paint(painter)
		if st := frame.styles[[2]int{0, 0}]; st.Attrs&style.Reverse != 0 {
			t.Fatalf("cell style = %+v, want no overlay without an active target", st)
		}
	})

	t.Run("should_measure_and_paint_empty_children_safely", func(t *testing.T) {
		if got := (element.DropZone{}).Measure(element.Constraints{MaxWidth: 10}); got != (element.Size{}) {
			t.Fatalf("Measure() without child = %v, want zero", got)
		}
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		(element.DropZone{}).Paint(painter)
		zone := element.DropZone{Child: element.Text{Child: "zone"}}
		if got := zone.Measure(element.Constraints{MaxWidth: 10}); got != (element.Size{Width: 4, Height: 1}) {
			t.Fatalf("Measure() = %v, want 4x1", got)
		}
		zone.Paint(painter)
		if got := frame.row(0); got != "zone" {
			t.Fatalf("row = %q, want zone", got)
		}
	})
}

func TestSortableList(t *testing.T) {
	t.Run("should_report_the_final_index_when_an_item_moves_down", func(t *testing.T) {
		items := []string{"a", "b", "c"}
		var from, to int = -1, -1
		list := element.SortableList[string]{
			Items:  items,
			Key:    func(s string) string { return s },
			Render: func(s string) element.Element { return element.Text{Child: s} },
			OnMove: func(f, t int) { from, to = f, t },
		}
		frame := newFrameRecorder(4, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 3})
		list.Paint(painter)
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 3 {
			t.Fatalf("Nodes() = %d, want 3 item nodes", len(nodes))
		}
		root := element.Node{Element: list, Rect: element.Rect{Width: 4, Height: 3}, Children: nodes}
		// Drop a onto c: the slot before c resolves to final index 1.
		target, ok := root.DropAt(element.Point{X: 1, Y: 2}, element.DragItem{Kind: element.SortableItemKind, ID: "a"})
		if !ok {
			t.Fatal("DropAt() = false, want the c item zone")
		}
		target.Drop(element.DragItem{Kind: element.SortableItemKind, ID: "a"})
		if from != 0 || to != 1 {
			t.Fatalf("OnMove = %d to %d, want 0 to 1", from, to)
		}
	})

	t.Run("should_report_the_final_index_when_an_item_moves_up", func(t *testing.T) {
		items := []string{"a", "b", "c"}
		var from, to int = -1, -1
		list := element.SortableList[string]{
			Items:  items,
			Key:    func(s string) string { return s },
			Render: func(s string) element.Element { return element.Text{Child: s} },
			OnMove: func(f, t int) { from, to = f, t },
		}
		frame := newFrameRecorder(4, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 3})
		list.Paint(painter)
		nodes := painter.Advanced().Nodes()
		root := element.Node{Element: list, Rect: element.Rect{Width: 4, Height: 3}, Children: nodes}
		// Drop c onto the top half of a: final index 0.
		target, ok := root.DropAt(element.Point{X: 1, Y: 0}, element.DragItem{Kind: element.SortableItemKind, ID: "c"})
		if !ok {
			t.Fatal("DropAt() = false, want the a item zone")
		}
		target.Drop(element.DragItem{Kind: element.SortableItemKind, ID: "c"})
		if from != 2 || to != 0 {
			t.Fatalf("OnMove = %d to %d, want 2 to 0", from, to)
		}
	})

	t.Run("should_not_move_an_item_dropped_onto_itself", func(t *testing.T) {
		items := []string{"a", "b"}
		moved := false
		list := element.SortableList[string]{
			Items:  items,
			Render: func(s string) element.Element { return element.Text{Child: s} },
			OnMove: func(int, int) { moved = true },
		}
		frame := newFrameRecorder(4, 2)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 2})
		list.Paint(painter)
		root := element.Node{Element: list, Rect: element.Rect{Width: 4, Height: 2}, Children: painter.Advanced().Nodes()}
		target, ok := root.DropAt(element.Point{X: 1, Y: 0}, element.DragItem{Kind: element.SortableItemKind, ID: "a"})
		if !ok {
			t.Fatal("DropAt() = false, want the a item zone")
		}
		target.Drop(element.DragItem{Kind: element.SortableItemKind, ID: "a"})
		if moved {
			t.Fatal("OnMove ran for a drop onto the same item")
		}
	})

	t.Run("should_run_OnClick_for_a_clicked_item", func(t *testing.T) {
		clicked := ""
		list := element.SortableList[string]{
			Items:   []string{"a"},
			Key:     func(s string) string { return s },
			Render:  func(s string) element.Element { return element.Text{Child: s} },
			OnClick: func(s string) { clicked = s },
		}
		frame := newFrameRecorder(4, 1)
		painter := element.NewPainter(frame, element.Rect{Width: 4, Height: 1})
		list.Paint(painter)
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 1 {
			t.Fatalf("Nodes() = %d, want 1 item node", len(nodes))
		}
		callbacks, _, ok := nodes[0].DragAt(element.Point{X: 0, Y: 0})
		if !ok || callbacks.Click == nil {
			t.Fatalf("DragAt() = %+v, %v, want the item click callback", callbacks, ok)
		}
		callbacks.Click()
		if clicked != "a" {
			t.Fatalf("OnClick = %q, want a", clicked)
		}
	})
}
