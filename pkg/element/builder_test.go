package element_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

func buildBuilderBoxText() *element.Builder {
	b := element.NewBuilder(4)
	b.OpenBox(element.BoxStyle{Border: element.BorderOutline{}})
	b.AddText(element.BuilderTextConfig{Text: "hi"})
	b.Close()
	return b
}

func paintBuilder(b *element.Builder, w, h int) *renderer.Buffer {
	buffer := renderer.NewBuffer(w, h)
	env := element.Env{Terminal: element.Size{Width: w, Height: h}, Element: element.Size{Width: w, Height: h}}
	tree := b.Root()
	tree.Measure(element.Constraints{MaxWidth: w, MaxHeight: h, Env: env})
	tree.Paint(element.NewPainterIn(buffer, element.Rect{Width: w, Height: h}, env))
	return buffer
}

func paintElement(tree element.Element, w, h int) *renderer.Buffer {
	buffer := renderer.NewBuffer(w, h)
	env := element.Env{Terminal: element.Size{Width: w, Height: h}, Element: element.Size{Width: w, Height: h}}
	tree.Measure(element.Constraints{MaxWidth: w, MaxHeight: h, Env: env})
	tree.Paint(element.NewPainterIn(buffer, element.Rect{Width: w, Height: h}, env))
	return buffer
}

func TestBuilderShouldPaintBoxTextLikeElementPath(t *testing.T) {
	builder := buildBuilderBoxText()
	box := element.Box{
		Style:    element.BoxStyle{Border: element.BorderOutline{}},
		Children: []element.Element{element.Text{Child: "hi"}},
	}
	got := paintBuilder(builder, 7, 3).Lines()
	want := paintElement(box, 7, 3).Lines()
	for y := range want {
		if got[y] != want[y] {
			t.Fatalf("row %d = %q, want %q", y, got[y], want[y])
		}
	}
}

func TestBuilderShouldApplyPaddingAndJustifyLikeBox(t *testing.T) {
	builder := element.NewBuilder(8)
	builder.OpenBox(element.BoxStyle{
		Padding: element.Padding{Left: 1, Right: 1},
		Justify: element.JustifyCenter,
	})
	builder.AddText(element.BuilderTextConfig{Text: "ab"})
	builder.Close()
	box := element.Box{
		Style:    element.BoxStyle{Padding: element.Padding{Left: 1, Right: 1}, Justify: element.JustifyCenter},
		Children: []element.Element{element.Text{Child: "ab"}},
	}
	got := paintBuilder(builder, 10, 1).Lines()
	want := paintElement(box, 10, 1).Lines()
	if got[0] != want[0] {
		t.Fatalf("row = %q, want %q", got[0], want[0])
	}
}

func TestBuilderShouldWrapTextLikeTextElement(t *testing.T) {
	builder := element.NewBuilder(2)
	builder.AddText(element.BuilderTextConfig{Text: "hello world"})
	text := element.Text{Child: "hello world"}
	got := paintBuilder(builder, 7, 3).Lines()
	want := paintElement(text, 7, 3).Lines()
	for y := range want {
		if got[y] != want[y] {
			t.Fatalf("row %d = %q, want %q", y, got[y], want[y])
		}
	}
}

func TestBuilderShouldMeasureFlatTreeOnce(t *testing.T) {
	builder := buildBuilderBoxText()
	env := element.Env{Terminal: element.Size{Width: 20, Height: 10}}
	root := builder.Root()
	want := element.Size{Width: 4, Height: 3}
	if got := root.Measure(element.Constraints{MaxWidth: 20, Env: env}); got != want {
		t.Fatalf("Measure() = %v, want %v", got, want)
	}
	buffer := renderer.NewBuffer(7, 3)
	root.Paint(element.NewPainterIn(buffer, element.Rect{Width: 7, Height: 3}, env))
	lines := buffer.Lines()
	if lines[0] != "┌─────┐" || lines[1] != "│hi   │" || lines[2] != "└─────┘" {
		t.Fatalf("painted = %q, want bordered hi", lines)
	}
}

type countingElement struct {
	border    element.BorderStyle
	measures  *int
	paints    *int
	remainder int
}

func (c countingElement) Measure(element.Constraints) element.Size {
	*c.measures++
	return element.Size{Width: 3, Height: 1}
}

func (c countingElement) Paint(p *element.Painter) {
	*c.paints++
	box := element.Box{Style: element.BoxStyle{Border: c.border}, Children: []element.Element{
		element.Text{Child: strings.Repeat("x", c.remainder)},
	}}
	box.Paint(p)
}

func TestBuilderShouldKeepCustomElementOnMeasurePaintPath(t *testing.T) {
	measures, paints := 0, 0
	builder := element.NewBuilder(2)
	builder.OpenBox(element.BoxStyle{})
	custom := countingElement{border: element.BorderOutline{}, measures: &measures, paints: &paints, remainder: 1}
	builder.AddCustom(custom)
	builder.Close()
	root := builder.Root()
	env := element.Env{Terminal: element.Size{Width: 10, Height: 3}}
	root.Measure(element.Constraints{MaxWidth: 20, Env: env})
	root.Paint(element.NewPainterIn(renderer.NewBuffer(10, 3), element.Rect{Width: 10, Height: 3}, env))
	if measures != 1 {
		t.Fatalf("custom measures = %d, want 1", measures)
	}
	if paints != 1 {
		t.Fatalf("custom paints = %d, want 1", paints)
	}
}

type measureCountingChild struct{ count *int }

func (c measureCountingChild) Measure(element.Constraints) element.Size {
	*c.count++
	return element.Size{Width: 8, Height: 10}
}

func (c measureCountingChild) Paint(p *element.Painter) {
	element.Text{Child: "scroll child"}.Paint(p)
}

func TestScrollViewShouldMeasureFreshChildForEveryPaint(t *testing.T) {
	measures := 0
	view := element.ScrollView{
		Style: element.ScrollStyle{ScrollBar: element.ScrollBarThin},
		Child: measureCountingChild{count: &measures},
		Store: element.AsScrollOffsetStore(&intStore{value: 2}),
	}
	buffer := renderer.NewBuffer(10, 3)
	rect := element.Rect{Width: 9, Height: 3}
	env := element.Env{Terminal: element.Size{Width: 10, Height: 3}, Element: rect.Size()}
	measured := view.Measure(element.Constraints{MaxWidth: rect.Width, Env: env})
	if measured.Width != 9 || measured.Height != 10 {
		t.Fatalf("Measure() = %v, want {9 10}", measured)
	}
	view.Paint(element.NewPainterIn(buffer, rect, env))
	if measures != 3 {
		t.Fatalf("child measures with reserved width = %d, want 3", measures)
	}
	beforeRepaint := measures
	view.Paint(element.NewPainterIn(buffer, rect, env))
	if measures != beforeRepaint+2 {
		t.Fatalf("child measures after repaint = %d, want %d", measures, beforeRepaint+2)
	}
	// A different child under the same width must remeasure. The old per-painter
	// cache could return a stale size here after a dirty child changed its layout.
	other := element.ScrollView{Style: view.Style, Child: measureCountingChild{count: &measures}}
	other.Paint(element.NewPainterIn(buffer, rect, env))
	if measures <= beforeRepaint+2 {
		t.Fatalf("child measures after child change = %d, want more than %d", measures, beforeRepaint+2)
	}
}

func TestScrollViewShouldMeasureChildWhenWidthIsNotReserved(t *testing.T) {
	measures := 0
	view := element.ScrollView{
		Style: element.ScrollStyle{ScrollBar: element.ScrollBarThin},
		Child: measureCountingChild{count: &measures},
		Store: element.AsScrollOffsetStore(&intStore{value: 2}),
	}
	buffer := renderer.NewBuffer(10, 3)
	rect := element.Rect{Width: 10, Height: 3}
	env := element.Env{Terminal: element.Size{Width: 10, Height: 3}, Element: rect.Size()}
	view.Paint(element.NewPainterIn(buffer, rect, env))
	if measures != 2 {
		t.Fatalf("child measures without reserved width = %d, want 2", measures)
	}
}

type countingBuilderComponent struct {
	builder  *element.Builder
	measures *int
	paints   *int
}

func (c countingBuilderComponent) Measure(cons element.Constraints) element.Size {
	*c.measures++
	return c.builder.Root().Measure(cons)
}

func (c countingBuilderComponent) Paint(p *element.Painter) {
	*c.paints++
	c.builder.Root().Paint(p)
}

func TestBuilderShouldKeepNestedBuilderSubtreeOnMeasurePaintPath(t *testing.T) {
	measures, paints := 0, 0
	child := element.NewBuilder(4)
	child.OpenBox(element.BoxStyle{Border: element.BorderOutline{}})
	child.AddText(element.BuilderTextConfig{Text: "sub"})
	child.Close()
	parent := element.NewBuilder(4)
	parent.AddSubtree(nil)
	component := countingBuilderComponent{builder: child, measures: &measures, paints: &paints}
	parent.AddCustom(component)
	root := parent.Root()
	env := element.Env{Terminal: element.Size{Width: 10, Height: 3}}
	root.Measure(element.Constraints{MaxWidth: 10, Env: env})
	root.Paint(element.NewPainterIn(renderer.NewBuffer(10, 3), element.Rect{Width: 10, Height: 3}, env))
	if measures != 1 {
		t.Fatalf("subtree measures = %d, want 1", measures)
	}
	if paints != 1 {
		t.Fatalf("subtree paints = %d, want 1", paints)
	}
}

func TestBuilderShouldDispatchClickAndSelectHandlers(t *testing.T) {
	clicked, selected := 0, ""
	builder := element.NewBuilder(4)
	id := builder.AddText(element.BuilderTextConfig{
		Text:     "hi",
		OnClick:  func() { clicked++ },
		OnSelect: func(s string) { selected = s },
	})
	handle := builder.Element(id)
	buffer := renderer.NewBuffer(10, 1)
	env := element.Env{Terminal: element.Size{Width: 10, Height: 1}}
	handle.Measure(element.Constraints{MaxWidth: 10, Env: env})
	p := element.NewPainterIn(buffer, element.Rect{Width: 10, Height: 1}, env)
	handle.Paint(p)
	node := element.Node{Element: handle, Rect: element.Rect{Width: 10, Height: 1}, Ink: p.Ink()}
	if !node.Click() || clicked != 1 {
		t.Fatalf("click handler ran %d times, want 1", clicked)
	}
	if !node.SelectAt(element.Point{X: 0, Y: 0}, "copied") || selected != "copied" {
		t.Fatalf("selected = %q, want copied", selected)
	}
}

func TestBuilderShouldClearReferencesOnReset(t *testing.T) {
	builder := element.NewBuilder(2)
	builder.AddText(element.BuilderTextConfig{Text: strings.Repeat("long-token-", 1000)})
	builder.AddCustom(element.Text{Child: strings.Repeat("custom-token-", 1000)})
	builder.Reset()
	if builder.Root() != nil {
		t.Fatalf("Root() after Reset = %v, want nil", builder.Root())
	}
}

func buildBuilder500(b *element.Builder, text string) {
	for group := 0; group < 50; group++ {
		b.OpenBox(element.BoxStyle{
			Border:  element.BorderOutline{},
			Padding: element.Padding{Left: 1, Right: 1},
			Gap:     1,
		})
		for row := 0; row < 9; row++ {
			b.AddText(element.BuilderTextConfig{Text: text})
		}
		b.Close()
	}
}

func TestBuilderShouldHaveZeroSteadyStateAllocationsWhenResetAndRebuilt(t *testing.T) {
	builder := element.NewBuilder(520)
	text := "ranch builder benchmark row"
	buildBuilder500(builder, text)
	env := element.Env{Terminal: element.Size{Width: 100, Height: 40}}
	allocs := testing.AllocsPerRun(100, func() {
		builder.Reset()
		buildBuilder500(builder, text)
		builder.Root().Measure(element.Constraints{MaxWidth: 100, MaxHeight: 40, Env: env})
	})
	if allocs != 0 {
		t.Fatalf("reset/build/layout allocations = %v, want 0", allocs)
	}
}

func TestBuilderShouldHaveZeroSteadyStatePaintAllocations(t *testing.T) {
	builder := element.NewBuilder(520)
	text := "ranch builder benchmark row"
	env := element.Env{Terminal: element.Size{Width: 100, Height: 40}, Element: element.Size{Width: 100, Height: 40}}
	buffer := renderer.NewBuffer(100, 40)
	buildBuilder500(builder, text)
	painter := element.NewPainterIn(buffer, element.Rect{Width: 100, Height: 40}, env)
	root := builder.Root()
	root.Measure(element.Constraints{MaxWidth: 100, MaxHeight: 40, Env: env})
	root.Paint(painter)
	allocs := testing.AllocsPerRun(100, func() {
		builder.Reset()
		buildBuilder500(builder, text)
		painter.Advanced().ResetPainters()
		root := builder.Root()
		root.Measure(element.Constraints{MaxWidth: 100, MaxHeight: 40, Env: env})
		root.Paint(painter)
	})
	if allocs != 0 {
		t.Fatalf("reset/build/measure/paint allocations = %v, want 0", allocs)
	}
}

func BenchmarkBuilderBuild500(b *testing.B) {
	builder := element.NewBuilder(520)
	text := "ranch builder benchmark row"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		builder.Reset()
		buildBuilder500(builder, text)
	}
	benchSinkElement = builder.Root()
}

func BenchmarkBuilderMeasure500(b *testing.B) {
	builder := element.NewBuilder(520)
	text := "ranch builder benchmark row"
	env := element.Env{Terminal: element.Size{Width: 100, Height: 40}}
	builder.Reset()
	buildBuilder500(builder, text)
	root := builder.Root()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkSize = root.Measure(element.Constraints{MaxWidth: 100, MaxHeight: 40, Env: env})
	}
}

func buildValueTree500(text string) []element.Element {
	groups := make([]element.Element, 0, 50)
	boxStyle := element.BoxStyle{
		Border:  element.BorderOutline{},
		Padding: element.Padding{Left: 1, Right: 1},
		Gap:     1,
	}
	for group := 0; group < 50; group++ {
		rows := make([]element.Element, 0, 9)
		for row := 0; row < 9; row++ {
			rows = append(rows, element.Text{Child: text})
		}
		groups = append(groups, element.Box{Style: boxStyle, Children: rows})
	}
	return groups
}

func BenchmarkValueTreeBuild500(b *testing.B) {
	text := "ranch builder benchmark row"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkElements = buildValueTree500(text)
	}
}

func BenchmarkValueTreeMeasure500(b *testing.B) {
	text := "ranch builder benchmark row"
	tree := element.Box{
		Style:    element.BoxStyle{Flex: element.StyleFlexCol},
		Children: buildValueTree500(text),
	}
	env := element.Env{Terminal: element.Size{Width: 100, Height: 40}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkSize = tree.Measure(element.Constraints{MaxWidth: 100, MaxHeight: 40, Env: env})
	}
}

func BenchmarkBuilder500(b *testing.B) {
	builder := element.NewBuilder(520)
	text := "ranch builder benchmark row"
	env := element.Env{Terminal: element.Size{Width: 100, Height: 40}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		builder.Reset()
		buildBuilder500(builder, text)
		benchSinkSize = builder.Root().Measure(element.Constraints{MaxWidth: 100, MaxHeight: 40, Env: env})
	}
}

func BenchmarkBuilder500Paint(b *testing.B) {
	builder := element.NewBuilder(520)
	text := "ranch builder benchmark row"
	env := element.Env{Terminal: element.Size{Width: 100, Height: 40}}
	buffer := renderer.NewBuffer(100, 40)
	// One reused root painter, as the engine does. NewPainterIn per iteration
	// would rebuild the painter arena from empty on every iteration.
	painter := element.NewPainterIn(buffer, element.Rect{Width: 100, Height: 40}, env)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		builder.Reset()
		buildBuilder500(builder, text)
		root := builder.Root()
		root.Measure(element.Constraints{MaxWidth: 100, MaxHeight: 40, Env: env})
		root.Paint(element.ResetPainter(painter, buffer, element.Rect{Width: 100, Height: 40}, env))
	}
}

func BenchmarkBuilderDirtyLeaf(b *testing.B) {
	builder := element.NewBuilder(520)
	text := "ranch builder benchmark row"
	env := element.Env{Terminal: element.Size{Width: 100, Height: 40}}
	buffer := renderer.NewBuffer(100, 40)
	buildBuilder500(builder, text)
	root := builder.Root()
	root.Measure(element.Constraints{MaxWidth: 100, MaxHeight: 40, Env: env})
	// One reused root painter, as the engine does.
	painter := element.NewPainterIn(buffer, element.Rect{Width: 100, Height: 40}, env)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		root.Paint(element.ResetPainter(painter, buffer, element.Rect{Width: 100, Height: 40}, env))
	}
}
