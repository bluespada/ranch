package element_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

var (
	benchSinkSize     element.Size
	benchSinkWidth    int
	benchSinkElement  element.Element
	benchSinkElements []element.Element
)

const benchParagraph = "ranch draws only the cells that changed: " +
	"a cell buffer holds the frame, the engine compares it with the previous " +
	"frame, and the writer encodes the difference as terminal escape sequences. " +
	"Wide runes cover two cells and continuation cells are skipped."

func BenchmarkRuneWidthASCII(b *testing.B) {
	s := "The quick brown fox jumps over the lazy dog 0123456789"
	var sink int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, r := range s {
			sink += element.RuneWidth(r)
		}
	}
	benchSinkWidth = sink
}

func BenchmarkRuneWidthWide(b *testing.B) {
	s := "日本語のテキストを描画するテスト"
	var sink int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, r := range s {
			sink += element.RuneWidth(r)
		}
	}
	benchSinkWidth = sink
}

func BenchmarkStringWidthASCII(b *testing.B) {
	s := strings.Repeat("The quick brown fox jumps over the lazy dog. ", 4)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkWidth = element.StringWidth(s)
	}
}

func BenchmarkWrapText(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkWidth = len(element.WrapText(benchParagraph, 60))
	}
}

func BenchmarkTextMeasurePaint(b *testing.B) {
	text := element.Text{Child: benchParagraph, Style: element.TextStyle{Bold: true}}
	buffer := renderer.NewBuffer(120, 40)
	env := element.Env{Terminal: element.Size{Width: 120, Height: 40}, Element: element.Size{Width: 120, Height: 40}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkSize = text.Measure(element.Constraints{MaxWidth: 120, MaxHeight: 40, Env: env})
		painter := element.NewPainterIn(buffer, element.Rect{Width: 120, Height: 40}, env)
		text.Paint(painter)
	}
}

func benchTree() element.Element {
	children := make([]element.Element, 0, 16)
	children = append(children, element.Text{
		Child: "ranch benchmark",
		Style: element.TextStyle{Bold: true, Color: style.Hex(0xFF8C00)},
	})
	for i := 0; i < 12; i++ {
		children = append(children, element.Text{
			Child: "row " + strings.Repeat("value ", 6),
		})
	}
	return element.Box{
		Style: element.BoxStyle{
			Flex:    element.StyleFlexCol,
			Padding: element.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  element.BorderOutline{},
		},
		Children: children,
	}
}

// BenchmarkBuilder500PaintReused allocates one painter for the frame and
// resets its arena between paints. The engine can do this for a full frame; a
// cached scope keeps its painter storage so its retained nodes stay valid.
func BenchmarkBuilder500PaintReused(b *testing.B) {
	builder := element.NewBuilder(520)
	text := "ranch builder benchmark row"
	env := element.Env{Terminal: element.Size{Width: 100, Height: 40}, Element: element.Size{Width: 100, Height: 40}}
	buffer := renderer.NewBuffer(100, 40)
	builder.Reset()
	for group := 0; group < 50; group++ {
		builder.OpenBox(element.BoxStyle{
			Border:  element.BorderOutline{},
			Padding: element.Padding{Left: 1, Right: 1},
			Gap:     1,
		})
		for row := 0; row < 9; row++ {
			builder.AddText(element.BuilderTextConfig{Text: text})
		}
		builder.Close()
	}
	root := builder.Root()
	root.Measure(element.Constraints{MaxWidth: 100, MaxHeight: 40, Env: env})
	painter := element.NewPainterIn(buffer, element.Rect{Width: 100, Height: 40}, env)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		builder.Reset()
		for group := 0; group < 50; group++ {
			builder.OpenBox(element.BoxStyle{
				Border:  element.BorderOutline{},
				Padding: element.Padding{Left: 1, Right: 1},
				Gap:     1,
			})
			for row := 0; row < 9; row++ {
				builder.AddText(element.BuilderTextConfig{Text: text})
			}
			builder.Close()
		}
		painter.Advanced().ResetPainters()
		root.Measure(element.Constraints{MaxWidth: 100, MaxHeight: 40, Env: env})
		root.Paint(painter)
	}
}

func benchLayeredBlocks(shift int) element.Element {
	children := make([]element.Element, 100)
	for i := range children {
		children[i] = element.Positioned{
			Child: element.Box{Style: element.BoxStyle{
				Width:      20,
				Height:     10,
				Background: style.Blue,
			}},
			Left: (i + shift) % 80,
			Top:  (i + shift) % 30,
		}
	}
	return element.Stack{Children: children}
}

// BenchmarkLayeredBlocks100PaintDiff draws 100 overlapping opaque blocks and
// diffs the resulting frame against the previous alternating frame.
func BenchmarkLayeredBlocks100PaintDiff(b *testing.B) {
	trees := [2]element.Element{benchLayeredBlocks(0), benchLayeredBlocks(1)}
	const width, height = 120, 40
	env := element.Env{Terminal: element.Size{Width: width, Height: height}, Element: element.Size{Width: width, Height: height}}
	previous := renderer.NewBuffer(width, height)
	next := renderer.NewBuffer(width, height)
	var painter *element.Painter
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tree := trees[i&1]
		next.Clear()
		painter = element.ResetPainter(painter, next, element.Rect{Width: width, Height: height}, env)
		benchSinkSize = tree.Measure(element.Constraints{MaxWidth: width, MaxHeight: height, Env: env})
		tree.Paint(painter)
		benchSinkSpans = renderer.Diff(previous, next)
		previous, next = next, previous
	}
}

var benchSinkSpans []renderer.Span

func BenchmarkBoxMeasurePaint(b *testing.B) {
	tree := benchTree()
	buffer := renderer.NewBuffer(120, 40)
	env := element.Env{Terminal: element.Size{Width: 120, Height: 40}, Element: element.Size{Width: 120, Height: 40}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSinkSize = tree.Measure(element.Constraints{MaxWidth: 120, MaxHeight: 40, Env: env})
		painter := element.NewPainterIn(buffer, element.Rect{Width: 120, Height: 40}, env)
		tree.Paint(painter)
	}
}
