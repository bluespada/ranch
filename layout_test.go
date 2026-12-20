package ranch

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

// paintScrollPathStore is the test PathOffsetStore the engine normally
// supplies, keyed by painted path.
type paintScrollPathStore struct{ offsets map[string]int }

func (s *paintScrollPathStore) key(path []int) string {
	var b strings.Builder
	for _, i := range path {
		fmt.Fprintf(&b, "%d,", i)
	}
	return b.String()
}
func (s *paintScrollPathStore) OffsetAt(path []int) int {
	if s.offsets == nil {
		return 0
	}
	return s.offsets[s.key(path)]
}
func (s *paintScrollPathStore) SetOffset(path []int, offset int) {
	if s.offsets == nil {
		s.offsets = map[string]int{}
	}
	s.offsets[s.key(path)] = offset
}
func (s *paintScrollPathStore) ActivityAt([]int) time.Time { return time.Time{} }
func (s *paintScrollPathStore) SetProgress([]int, float64) {}
func (s *paintScrollPathStore) ProgressAt([]int) float64   { return 0 }
func (s *paintScrollPathStore) NowAt() time.Time           { return time.Now() }

func paintLines(t *testing.T, tree Element, width, height int) []string {
	t.Helper()
	buffer := renderer.NewBuffer(width, height)
	buffer.Prepare(nil, width, height)
	env := element.Env{
		Terminal: element.Size{Width: width, Height: height},
		Element:  element.Size{Width: width, Height: height},
	}
	// Give the tree the scroll env the engine supplies, so store-backed
	// offsets resolve during a headless paint.
	env = element.WithScrollOffset(env, &paintScrollPathStore{})
	tree.Measure(element.Constraints{MaxWidth: width, MaxHeight: height, Env: env})
	tree.Paint(element.NewPainterIn(buffer, element.Rect{Width: width, Height: height}, env))
	return buffer.Lines()
}

func TestConstructors(t *testing.T) {
	t.Run("Column stacks vertically", func(t *testing.T) {
		lines := paintLines(t, Column(Text{Child: "a"}, Text{Child: "b"}), 5, 3)
		if strings.TrimSpace(lines[0]) != "a" || strings.TrimSpace(lines[1]) != "b" {
			t.Fatalf("lines = %v, want [a b]", lines)
		}
	})

	t.Run("Row places children side by side", func(t *testing.T) {
		lines := paintLines(t, Row(Text{Child: "a"}, Text{Child: "b"}), 5, 1)
		if !strings.Contains(lines[0], "a") || !strings.Contains(lines[0], "b") {
			t.Fatalf("line = %q, want both a and b", lines[0])
		}
	})

	t.Run("Label carries its style", func(t *testing.T) {
		lbl := Label("hi", TextStyle{Bold: true})
		text, ok := lbl.(Text)
		if !ok || text.Child != "hi" || !text.Style.Bold {
			t.Fatalf("Label() = %#v, want bold hi Text", lbl)
		}
	})

	t.Run("Button pads a bold label inside a clickable box", func(t *testing.T) {
		pressed := 0
		btn := Button("Go", func() { pressed++ })
		box, ok := btn.(Box)
		if !ok {
			t.Fatalf("Button() = %T, want Box", btn)
		}
		if box.Style.Padding != (Padding{Left: 1, Right: 1}) {
			t.Fatalf("Button padding = %+v, want one cell on each side", box.Style.Padding)
		}
		if len(box.Children) != 1 {
			t.Fatalf("Button children = %d, want 1", len(box.Children))
		}
		text, ok := box.Children[0].(Text)
		if !ok || text.Child != "Go" || !text.Style.Bold {
			t.Fatalf("Button label = %#v, want bold Go Text", box.Children[0])
		}
		node := element.Node{Element: btn, Rect: element.Rect{Width: 4, Height: 1}, Ink: element.Rect{Width: 4, Height: 1}}
		if !node.ClickAt(element.Point{X: 1, Y: 0}) {
			t.Fatal("ClickAt did not reach the button handler")
		}
		if pressed != 1 {
			t.Fatalf("pressed = %d, want 1", pressed)
		}
	})

	t.Run("Spacer measures zero and grows into free space", func(t *testing.T) {
		size := Spacer{}.Measure(Constraints{MaxWidth: 9, MaxHeight: 4})
		if size.Width != 0 || size.Height != 0 {
			t.Fatalf("Spacer.Measure = %v, want zero base size (grow claims the free space)", size)
		}
		var sp Spacer
		sp.Paint(nil) // must not panic
	})
}

func TestFlexGrowShrink(t *testing.T) {
	t.Run("grow distributes free space by weight", func(t *testing.T) {
		tree := Box{Style: BoxStyle{Flex: StyleFlexRow, Width: 10, Height: 1}, Children: []Element{
			Box{Style: BoxStyle{Width: 2, Grow: 1}},
			Box{Style: BoxStyle{Width: 2, Grow: 3}},
		}}
		size := tree.Measure(Constraints{MaxWidth: 10, MaxHeight: 1})
		if size.Width != 10 {
			t.Fatalf("Measure().Width = %d, want the fixed 10", size.Width)
		}
		// Paint and inspect child rects through the painted nodes.
		buffer := renderer.NewBuffer(10, 1)
		buffer.Prepare(nil, 10, 1)
		env := element.Env{Terminal: element.Size{Width: 10, Height: 1}, Element: element.Size{Width: 10, Height: 1}}
		painter := element.NewPainterIn(buffer, element.Rect{Width: 10, Height: 1}, env)
		tree.Paint(painter)
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 2 {
			t.Fatalf("painted children = %d, want 2", len(nodes))
		}
		// Free space is 10 - (2+2) = 6, split 1:3 -> +1 (rem 1 to first) ... widths 4 and 6 total 10.
		w0, w1 := nodes[0].Rect.Width, nodes[1].Rect.Width
		if w0+w1 != 10 {
			t.Fatalf("child widths = %d + %d, want total 10", w0, w1)
		}
		if w0 < 2 || w1 < 2 {
			t.Fatalf("child widths = %d, %d; both must grow past their base 2", w0, w1)
		}
	})

	t.Run("min and max clamp the measured size in a parent", func(t *testing.T) {
		tree := Box{Style: BoxStyle{Flex: StyleFlexRow, Width: 20, Height: 1}, Children: []Element{
			Box{Style: BoxStyle{Width: 30, MaxWidth: 5, Height: 1}},
			Box{Style: BoxStyle{Width: 1, MinWidth: 3, Height: 1}},
		}}
		buffer := renderer.NewBuffer(20, 1)
		buffer.Prepare(nil, 20, 1)
		env := element.Env{Terminal: element.Size{Width: 20, Height: 1}, Element: element.Size{Width: 20, Height: 1}}
		painter := element.NewPainterIn(buffer, element.Rect{Width: 20, Height: 1}, env)
		tree.Paint(painter)
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 2 {
			t.Fatalf("children = %d, want 2", len(nodes))
		}
		if nodes[0].Rect.Width != 5 {
			t.Fatalf("first child width = %d, want clamped to MaxWidth 5", nodes[0].Rect.Width)
		}
		if nodes[1].Rect.Width != 3 {
			t.Fatalf("second child width = %d, want lifted to MinWidth 3", nodes[1].Rect.Width)
		}
	})

	t.Run("shrink absorbs overflow down to the minimum", func(t *testing.T) {
		tree := Box{Style: BoxStyle{Flex: StyleFlexRow, Width: 6, Height: 1}, Children: []Element{
			Box{Style: BoxStyle{Width: 5, Shrink: 1, MinWidth: 2, Height: 1}},
			Box{Style: BoxStyle{Width: 5, Height: 1}},
		}}
		buffer := renderer.NewBuffer(6, 1)
		buffer.Prepare(nil, 6, 1)
		env := element.Env{Terminal: element.Size{Width: 6, Height: 1}, Element: element.Size{Width: 6, Height: 1}}
		painter := element.NewPainterIn(buffer, element.Rect{Width: 6, Height: 1}, env)
		tree.Paint(painter)
		nodes := painter.Advanced().Nodes()
		if len(nodes) != 2 {
			t.Fatalf("children = %d, want 2", len(nodes))
		}
		// Overflow is 4; the shrinkable child gives up 3 (to its min 2), the rest clips.
		if nodes[0].Rect.Width != 2 {
			t.Fatalf("shrunk child width = %d, want 2 (its minimum)", nodes[0].Rect.Width)
		}
	})

	t.Run("spacer pushes the following sibling to the end", func(t *testing.T) {
		tree := Box{Style: BoxStyle{Flex: StyleFlexRow, Width: 10, Height: 1}, Children: []Element{
			Text{Child: "L"},
			Spacer{},
			Text{Child: "R"},
		}}
		lines := paintLines(t, tree, 10, 1)
		if !strings.Contains(lines[0], "L") || !strings.Contains(lines[0], "R") {
			t.Fatalf("line = %q, want both ends painted", lines[0])
		}
		if strings.Index(lines[0], "R") < 8 {
			t.Fatalf("line = %q, want R pushed to the last cells by the spacer", lines[0])
		}
	})
}
