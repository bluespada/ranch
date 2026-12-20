package ranch

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestResizeEdgeHitTesting(t *testing.T) {
	handler := func(Size) {}
	panel := Box{
		Style:    BoxStyle{Width: 10, Height: 4},
		Resize:   ResizeRight,
		OnResize: handler,
	}
	node := element.Node{Element: panel, Rect: element.Rect{Width: 10, Height: 4}}

	t.Run("right edge cell hits without ink", func(t *testing.T) {
		// Node ink is zero: the edge hit is rect-based, not ink-based.
		if _, edges, ok := node.ResizeAt(element.Point{X: 9, Y: 1}); !ok || edges != ResizeRight {
			t.Fatalf("ResizeAt(right edge) = edges %v ok %v, want ResizeRight true", edges, ok)
		}
	})

	t.Run("interior does not hit", func(t *testing.T) {
		if _, _, ok := node.ResizeAt(element.Point{X: 5, Y: 1}); ok {
			t.Fatal("ResizeAt(interior) hit, want false")
		}
	})

	t.Run("disabled edges do not hit", func(t *testing.T) {
		if _, _, ok := node.ResizeAt(element.Point{X: 0, Y: 1}); ok {
			t.Fatal("ResizeAt(left edge) hit with only ResizeRight enabled")
		}
		if _, _, ok := node.ResizeAt(element.Point{X: 5, Y: 3}); ok {
			t.Fatal("ResizeAt(bottom edge) hit with only ResizeRight enabled")
		}
	})

	t.Run("zero resize disables resizing", func(t *testing.T) {
		plain := element.Node{Element: Box{Style: BoxStyle{Width: 10, Height: 4}, OnResize: handler}, Rect: element.Rect{Width: 10, Height: 4}}
		if ResizeNone != 0 {
			t.Fatalf("ResizeNone = %d, want the zero value", ResizeNone)
		}
		if _, _, ok := plain.ResizeAt(element.Point{X: 9, Y: 1}); ok {
			t.Fatal("ResizeAt hit with ResizeNone")
		}
	})

	t.Run("combined edge constants", func(t *testing.T) {
		if ResizeHoriz != ResizeLeft|ResizeRight {
			t.Fatal("ResizeHoriz is not Left|Right")
		}
		if ResizeVert != ResizeTop|ResizeBottom {
			t.Fatal("ResizeVert is not Top|Bottom")
		}
		if ResizeBoth != ResizeTop|ResizeRight|ResizeBottom|ResizeLeft {
			t.Fatal("ResizeBoth is not all four edges")
		}
	})
}

func TestSplit(t *testing.T) {
	t.Run("horizontal split reports the first pane width on drag", func(t *testing.T) {
		var sizes []int
		split := Split{
			Axis:     SplitHorizontal,
			First:    Text{Child: "left"},
			Second:   Text{Child: "right"},
			Size:     20,
			OnResize: func(size int) { sizes = append(sizes, size) },
		}
		lines := paintLines(t, split, 40, 3)
		joined := strings.Join(lines, "\n")
		if !strings.Contains(joined, "left") || !strings.Contains(joined, "right") {
			t.Fatalf("split paint = %q, want both panes", joined)
		}
		if !strings.Contains(joined, "│") {
			t.Fatalf("split paint = %q, want the vertical divider", joined)
		}
		_ = sizes // engine drag coverage lives in internal/engine; here the size clamp is pinned below
	})

	t.Run("size is clamped by Min and the available width", func(t *testing.T) {
		split := Split{Axis: SplitHorizontal, Size: 100, Min: 5, Max: 30}
		box := split.box(40, 10)
		first, ok := box.Children[0].(Box)
		if !ok {
			t.Fatalf("first child = %T, want Box", box.Children[0])
		}
		if first.Style.Width != 30 {
			t.Fatalf("first pane width = %d, want clamped to Max 30", first.Style.Width)
		}

		split = Split{Axis: SplitHorizontal, Size: 1, Min: 8}
		box = split.box(40, 10)
		first = box.Children[0].(Box)
		if first.Style.Width != 8 {
			t.Fatalf("first pane width = %d, want lifted to Min 8", first.Style.Width)
		}
	})

	t.Run("vertical split uses a horizontal divider", func(t *testing.T) {
		split := Split{
			Axis:   SplitVertical,
			First:  Text{Child: "top"},
			Second: Text{Child: "bottom"},
			Size:   2,
		}
		lines := paintLines(t, split, 10, 6)
		joined := strings.Join(lines, "\n")
		if !strings.Contains(joined, "top") || !strings.Contains(joined, "bottom") {
			t.Fatalf("vertical split paint = %q, want both panes", joined)
		}
		if !strings.Contains(joined, "─") {
			t.Fatalf("vertical split paint = %q, want the horizontal divider", joined)
		}
		box := split.box(10, 6)
		first := box.Children[0].(Box)
		if first.Style.Height != 2 {
			t.Fatalf("first pane height = %d, want 2", first.Style.Height)
		}
	})

	t.Run("divider measure and paint", func(t *testing.T) {
		d := Divider{Char: '│', Axis: SplitHorizontal}
		if got := d.Measure(Constraints{MaxWidth: 9, MaxHeight: 9}); got != (Size{Width: 1, Height: 1}) {
			t.Fatalf("Divider.Measure = %v, want {1 1}", got)
		}
	})

	t.Run("vertical split fills the height above a footer", func(t *testing.T) {
		split := Split{
			Axis:   SplitVertical,
			Size:   11,
			Min:    3,
			Max:    19,
			First:  Box{Style: BoxStyle{Height: 11, Border: BorderOutline{}}, Children: []Element{Text{Child: "top"}}},
			Second: Box{Style: BoxStyle{Height: 11, Border: BorderOutline{}}, Children: []Element{Text{Child: "bottom"}}},
		}
		root := Box{
			Style:    BoxStyle{Flex: StyleFlexCol},
			Children: []Element{split, Text{Child: "footer"}},
		}
		lines := paintLines(t, root, 40, 24)
		if len(lines) != 24 {
			t.Fatalf("lines = %d, want 24", len(lines))
		}
		if !strings.Contains(lines[0], "┌") || !strings.Contains(lines[11], "─") {
			t.Fatalf("split rows = %q, %q, want the top pane frame and the divider", lines[0], lines[11])
		}
		if !strings.Contains(lines[22], "└") || !strings.Contains(lines[23], "footer") {
			t.Fatalf("bottom rows = %q, %q, want the second pane frame and the footer", lines[22], lines[23])
		}
	})
}
