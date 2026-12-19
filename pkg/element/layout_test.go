package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

// TestPainterNodes pins the geometry a frame records: every element painted
// through the painter is reported with the rect it occupied, so the engine can
// keep a frame tree for hit testing and for element sizes.
func TestPainterNodes(t *testing.T) {
	t.Run("should_record_child_when_box_paints_one", func(t *testing.T) {
		frame := newFrameRecorder(10, 4)
		painter := element.NewPainter(frame, element.Rect{Width: 10, Height: 4})
		text := element.Text{Child: "hi"}
		box := element.Box{
			Style:    element.BoxStyle{Padding: element.Padding{Top: 1, Left: 1}},
			Children: []element.Element{text},
		}

		box.Paint(painter)

		nodes := painter.Advanced().Nodes()
		if len(nodes) != 1 {
			t.Fatalf("Nodes() returned %d nodes, want 1", len(nodes))
		}
		want := element.Rect{X: 1, Y: 1, Width: 9, Height: 1}
		if nodes[0].Rect != want {
			t.Fatalf("node rect = %v, want %v", nodes[0].Rect, want)
		}
		wantInk := element.Rect{X: 1, Y: 1, Width: 2, Height: 1}
		if nodes[0].Ink != wantInk {
			t.Fatalf("node ink = %v, want %v", nodes[0].Ink, wantInk)
		}
	})

	t.Run("should_record_nested_child_when_box_contains_box", func(t *testing.T) {
		frame := newFrameRecorder(20, 10)
		painter := element.NewPainter(frame, element.Rect{Width: 20, Height: 10})
		outer := element.Box{Children: []element.Element{
			element.Box{Children: []element.Element{element.Text{Child: "x"}}},
		}}

		outer.Paint(painter)

		nodes := painter.Advanced().Nodes()
		if len(nodes) != 1 || len(nodes[0].Children) != 1 {
			t.Fatalf("Nodes() = %+v, want one node with one child", nodes)
		}
		want := element.Rect{X: 0, Y: 0, Width: 20, Height: 1}
		if nodes[0].Children[0].Rect != want {
			t.Fatalf("nested node rect = %v, want %v", nodes[0].Children[0].Rect, want)
		}
	})

	t.Run("should_report_no_nodes_when_nothing_is_painted", func(t *testing.T) {
		frame := newFrameRecorder(5, 2)
		painter := element.NewPainter(frame, element.Rect{Width: 5, Height: 2})
		box := element.Box{}

		box.Paint(painter)

		if got := len(painter.Advanced().Nodes()); got != 0 {
			t.Fatalf("Nodes() returned %d nodes, want 0", got)
		}
	})

	t.Run("should_report_child_env_when_child_is_painted", func(t *testing.T) {
		frame := newFrameRecorder(10, 4)
		env := element.Env{Terminal: element.Size{Width: 10, Height: 4}}
		painter := element.NewPainterIn(frame, element.Rect{Width: 10, Height: 4}, env)
		text := element.Text{Child: "hi"}

		painter.Child(text, element.Rect{Width: 5, Height: 1})

		nodes := painter.Advanced().Nodes()
		if len(nodes) != 1 {
			t.Fatalf("Nodes() returned %d nodes, want 1", len(nodes))
		}
		if nodes[0].Env.Element != (element.Size{Width: 5, Height: 1}) {
			t.Fatalf("child env element = %v, want {5 1}", nodes[0].Env.Element)
		}
		if nodes[0].Env.Parent != (element.Size{Width: 10, Height: 4}) {
			t.Fatalf("child env parent = %v, want {10 4}", nodes[0].Env.Parent)
		}
		if nodes[0].Env.Terminal != (element.Size{Width: 10, Height: 4}) {
			t.Fatalf("child env terminal = %v, want {10 4}", nodes[0].Env.Terminal)
		}
	})
}
