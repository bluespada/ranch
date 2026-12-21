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

const (
	benchEngineWidth  = 120
	benchEngineHeight = 40
)

func newBenchEngine() *Engine {
	e, err := New(Config{
		Mode: screen.Alt,
		In:   strings.NewReader(""),
		Out:  io.Discard,
	})
	if err != nil {
		panic(err)
	}
	e.term = renderer.OpenTerminal(strings.NewReader(""), io.Discard)
	e.output = false
	e.state = state.New(screen.Alt, benchEngineWidth, benchEngineHeight)
	e.writer = renderer.NewWriter(e.term.Writer(), false)
	e.front = renderer.NewBuffer(benchEngineWidth, benchEngineHeight)
	e.back = renderer.NewBuffer(benchEngineWidth, benchEngineHeight)
	return e
}

func benchRows(dynamic bool) []element.Element {
	children := make([]element.Element, 0, 24)
	children = append(children, element.Text{
		Child: "ranch benchmark",
		Style: element.TextStyle{Bold: true, Color: style.Hex(0xFF8C00)},
	})
	for i := 0; i < 18; i++ {
		value := fmt.Sprintf("row %02d static value", i)
		if dynamic && i%6 == 0 {
			value = fmt.Sprintf("row %02d value %d", i, i*3)
		}
		children = append(children, element.Text{Child: value})
	}
	return children
}

func benchRoot(dynamic bool) func(Frame) element.Element {
	rows := benchRows(dynamic)
	box := func(children []element.Element) element.Element {
		return element.Box{
			Style: element.BoxStyle{
				Flex:    element.StyleFlexCol,
				Padding: element.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
				Border:  element.BorderOutline{},
			},
			Children: children,
		}
	}
	static := box(rows)
	if !dynamic {
		return func(Frame) element.Element { return static }
	}
	first := box(append([]element.Element{element.Text{Child: "frame 1"}}, rows...))
	second := box(append([]element.Element{element.Text{Child: "frame 2"}}, rows...))
	next := false
	return func(Frame) element.Element {
		next = !next
		if next {
			return first
		}
		return second
	}
}

func BenchmarkEngineDrawStatic(b *testing.B) {
	e := newBenchEngine()
	root := benchRoot(false)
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
}

func BenchmarkEngineDrawSmallUpdate(b *testing.B) {
	e := newBenchEngine()
	root := benchRoot(true)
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
}
