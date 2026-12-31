package engine

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
	"github.com/bluespada/ranch/pkg/style"
)

// countingMeasure wraps Measure counting to prove double-measure.
type countingElem struct {
	name  string
	child element.Element
	count *int
}

func (c countingElem) Measure(constraints element.Constraints) element.Size {
	*c.count++
	if c.child != nil {
		return c.child.Measure(constraints)
	}
	return element.Size{Width: 1, Height: 1}
}

func (c countingElem) Paint(p *element.Painter) {}

func newSizedBenchEngine(w, h int) *Engine {
	e, err := New(Config{Mode: screen.Alt, In: strings.NewReader(""), Out: io.Discard})
	if err != nil {
		panic(err)
	}
	e.term = renderer.OpenTerminal(strings.NewReader(""), io.Discard)
	e.output = false
	e.state = state.New(screen.Alt, w, h)
	e.writer = renderer.NewWriter(e.term.Writer(), false)
	e.front = renderer.NewBuffer(w, h)
	e.back = renderer.NewBuffer(w, h)
	return e
}

func tallRoot(rows int) func(Frame) element.Element {
	children := make([]element.Element, 0, rows+2)
	children = append(children, element.Text{Child: "tall"})
	for i := 0; i < rows; i++ {
		children = append(children, element.Text{Child: fmt.Sprintf("row %d", i)})
	}
	tree := element.Element(element.Box{
		Style:    element.BoxStyle{Flex: element.StyleFlexCol},
		Children: children,
	})
	return func(Frame) element.Element { return tree }
}

func BenchmarkEngineDrawSizes(b *testing.B) {
	for _, wh := range [][2]int{{120, 40}, {200, 100}} {
		w, h := wh[0], wh[1]
		b.Run(fmt.Sprintf("%dx%d", w, h), func(b *testing.B) {
			e := newSizedBenchEngine(w, h)
			root := tallRoot(h * 2)
			if err := e.draw(root); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := e.draw(root); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkMeasureTallIsolatesDoubleMeasure times only the Measure pass the
// engine does for Alt trees taller than the viewport.
func BenchmarkMeasureTall(b *testing.B) {
	const w, h = 200, 100
	rows := make([]element.Element, 0, 202)
	rows = append(rows, element.Text{Child: "tall"})
	for i := 0; i < 200; i++ {
		rows = append(rows, element.Text{Child: fmt.Sprintf("row %d static", i)})
	}
	tree := element.Element(element.Box{Style: element.BoxStyle{Flex: element.StyleFlexCol}, Children: rows})
	env := element.WithLayoutCache(element.Env{Terminal: element.Size{Width: w, Height: h}}, element.NewLayoutCache())
	bounded := element.Constraints{MaxWidth: w, MaxHeight: h, Env: env}
	unbounded := element.Constraints{MaxWidth: w, Env: env}
	_ = tree.Measure(bounded)
	_ = tree.Measure(unbounded)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = tree.Measure(bounded)
		_ = tree.Measure(unbounded)
	}
}

func BenchmarkPresentEncode(b *testing.B) {
	for _, wh := range [][2]int{{120, 40}, {200, 100}} {
		w, h := wh[0], wh[1]
		b.Run(fmt.Sprintf("%dx%d", w, h), func(b *testing.B) {
			e := newSizedBenchEngine(w, h)
			root := tallRoot(h)
			if err := e.draw(root); err != nil {
				b.Fatal(err)
			}
			// Steady draw includes encode+present to io.Discard via bufio.
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := e.draw(root); err != nil {
					b.Fatal(err)
				}
			}
			_ = style.Green
		})
	}
}
