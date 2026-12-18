package element_test

import (
	"fmt"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

func buildFlatScroll(b *element.Builder, rows int) {
	b.OpenScrollView(element.ScrollStyle{Height: 3, ScrollBar: element.ScrollBarThin}, 0)
	b.OpenBox(element.BoxStyle{})
	for i := range rows {
		b.AddText(element.BuilderTextConfig{Text: fmt.Sprintf("row %d", i)})
	}
	b.Close()
	b.Close()
}

func paintFlatScroll(b *element.Builder, offset int, w, h int) (*renderer.Buffer, element.Node) {
	env := element.Env{Terminal: element.Size{Width: w, Height: h}, Element: element.Size{Width: w, Height: h}}
	buffer := renderer.NewBuffer(w, h)
	buffer.Prepare(nil, w, h)
	root := b.Root()
	root.Measure(element.Constraints{MaxWidth: w, MaxHeight: h, Env: env})
	p := element.NewPainterIn(buffer, element.Rect{Width: w, Height: h}, env)
	root.Paint(p)
	return buffer, element.Node{Element: root, Rect: element.Rect{Width: w, Height: h}, Ink: p.Ink(), Children: p.Nodes()}
}

func buildFlatScrollAt(b *element.Builder, rows, offset int) {
	b.OpenScrollView(element.ScrollStyle{Height: 3, ScrollBar: element.ScrollBarThin}, offset)
	b.OpenBox(element.BoxStyle{})
	for i := range rows {
		b.AddText(element.BuilderTextConfig{Text: fmt.Sprintf("row %d", i)})
	}
	b.Close()
	b.Close()
}

func TestPhase5FlatScrollViewMatchesScrollView(t *testing.T) {
	const offset = 2
	builder := element.NewBuilder(1000)
	buildFlatScrollAt(builder, 1000, offset)

	children := make([]element.Element, 0, 1000)
	for i := range 1000 {
		children = append(children, element.Text{Child: fmt.Sprintf("row %d", i)})
	}
	view := element.ScrollView{
		Style:  element.ScrollStyle{Height: 3, ScrollBar: element.ScrollBarThin},
		Offset: offset,
		Child:  element.Box{Children: children},
	}
	got, _ := paintFlatScroll(builder, offset, 12, 3)
	want := paintElement(view, 12, 3)
	for y, line := range want.Lines() {
		if got.Lines()[y] != line {
			t.Fatalf("row %d = %q, want %q", y, got.Lines()[y], line)
		}
	}
}

func TestPhase5FlatScrollViewMatchesBoxChrome(t *testing.T) {
	const width, height = 16, 5
	style := element.BoxStyle{
		Border:  element.BorderOutline{},
		Padding: element.StylePadding{Top: 1, Left: 1},
		Justify: element.JustifyCenter,
	}
	scrollStyle := element.ScrollStyle{Height: height, ScrollBar: element.ScrollBarThin}
	builder := element.NewBuilder(64)
	builder.OpenScrollView(scrollStyle, 0)
	builder.OpenBox(style)
	children := make([]element.Element, 0, 8)
	for i := range 8 {
		label := fmt.Sprintf("row %d", i)
		builder.AddText(element.BuilderTextConfig{Text: label})
		children = append(children, element.Text{Child: label})
	}
	builder.Close()
	builder.Close()

	got, _ := paintFlatScroll(builder, 0, width, height)
	want := paintElement(element.ScrollView{Style: scrollStyle, Child: element.Box{Style: style, Children: children}}, width, height)
	for y, line := range want.Lines() {
		if got.Lines()[y] != line {
			t.Fatalf("row %d = %q, want %q", y, got.Lines()[y], line)
		}
	}
}

func TestPhase5FlatScrollViewKeepsHitTesting(t *testing.T) {
	builder := element.NewBuilder(20)
	buildFlatScroll(builder, 6)
	_, node := paintFlatScroll(builder, 0, 12, 8)
	count := 0
	var walk func(element.Node)
	walk = func(n element.Node) {
		if _, ok := n.Element.(element.BuilderRoot); ok {
			count++
		}
		for _, child := range n.Children {
			walk(child)
		}
	}
	walk(node)
	if count != 7 {
		t.Fatalf("builder nodes = %d, want 7", count)
	}
}

func BenchmarkPhase5FlatScroll10kPaint(b *testing.B) {
	builder := element.NewBuilder(10_005)
	buildFlatScroll(builder, 10_000)
	env := element.Env{Terminal: element.Size{Width: 100, Height: 40}, Element: element.Size{Width: 100, Height: 40}}
	buffer := renderer.NewBuffer(100, 40)
	root := builder.Root()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buffer.Prepare(nil, 100, 40)
		root.Measure(element.Constraints{MaxWidth: 100, MaxHeight: 40, Env: env})
		root.Paint(element.NewPainterIn(buffer, element.Rect{Width: 100, Height: 40}, env))
	}
}

func BenchmarkPhase5FlatScroll10kPaintReused(b *testing.B) {
	builder := element.NewBuilder(10_005)
	buildFlatScroll(builder, 10_000)
	env := element.Env{Terminal: element.Size{Width: 100, Height: 40}, Element: element.Size{Width: 100, Height: 40}}
	buffer := renderer.NewBuffer(100, 40)
	root := builder.Root()
	painter := element.NewPainterIn(buffer, element.Rect{Width: 100, Height: 40}, env)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		painter.ResetPainters()
		root.Measure(element.Constraints{MaxWidth: 100, MaxHeight: 40, Env: env})
		root.Paint(painter)
	}
}

func TestPhase5FlatScrollViewWheelAndScrollbar(t *testing.T) {
	builder := element.NewBuilder(6)
	wheel := 0
	scrollTo := float64(-1)
	scroll := builder.OpenScrollView(element.ScrollStyle{
		Height: 3, ScrollBar: element.ScrollBarThin,
	}, 0)
	builder.SetScrollViewHandlers(scroll, func(delta int) { wheel += delta }, func(f float64) { scrollTo = f })
	builder.OpenBox(element.BoxStyle{})
	for i := range 10 {
		builder.AddText(element.BuilderTextConfig{Text: fmt.Sprintf("row %d", i)})
	}
	builder.Close()
	builder.Close()

	_, node := paintFlatScroll(builder, 0, 12, 3)
	if handler, ok := node.ScrollAt(element.Point{X: 1, Y: 1}); !ok {
		t.Fatal("no wheel handler on the flat ScrollView")
	} else {
		handler(2)
	}
	if wheel != 2 {
		t.Fatalf("wheel delta = %d, want 2", wheel)
	}
	if drag, ok := node.ScrollBarAt(element.Point{X: 11, Y: 1}); !ok {
		t.Fatal("no scrollbar drag on the flat ScrollView")
	} else {
		drag(element.Point{X: 11, Y: 2})
	}
	if scrollTo < 0 || scrollTo > 1 {
		t.Fatalf("scroll fraction = %v, want 0..1", scrollTo)
	}
}
