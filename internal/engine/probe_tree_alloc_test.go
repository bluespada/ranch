package engine

import (
	"fmt"
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

type probeOffsetStore struct{ offset int }

func (s *probeOffsetStore) ScrollOffsetValue() int { return s.offset }
func (s *probeOffsetStore) ScrollOffsetSet(v int)  { s.offset = v }

// probeScrollTree builds a ScrollView whose child is a tall column of Text rows.
// The viewport is only 120x40, but the whole child tree is measured and painted.
func probeScrollTree(rows int) element.Element {
	if rows < 1 {
		rows = 1
	}
	tail := strings.Repeat("x", 40)
	children := make([]element.Element, rows)
	for i := range children {
		children[i] = element.Text{Child: fmt.Sprintf("row %07d %s", i, tail)}
	}
	return element.ScrollView{
		Style: element.ScrollStyle{Width: 120, Height: 40},
		Store: &probeOffsetStore{offset: rows / 2},
		Child: element.Box{
			Style:    element.BoxStyle{Flex: element.StyleFlexCol},
			Children: children,
		},
	}
}

func BenchmarkProbeScrollTreeAlloc(b *testing.B) {
	for _, tc := range []struct {
		name string
		rows int
	}{
		{name: "1K", rows: 1_000},
		{name: "10K", rows: 10_000},
		{name: "100K", rows: 100_000},
		{name: "1M", rows: 1_000_000},
	} {
		b.Run(tc.name, func(b *testing.B) {
			tree := probeScrollTree(tc.rows)
			root := func(Frame) element.Element { return tree }
			e := newBenchEngine()
			if err := e.draw(root); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ReportMetric(float64(tc.rows), "rows")
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := e.draw(root); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
