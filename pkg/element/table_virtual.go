package element

import (
	"strings"

	"github.com/bluespada/ranch/pkg/style"
)

// tableRows exposes a Table's data rows to the shared Virtual scroll path.
// heights caches each row's measured height within one paint so the extent
// sum and the visible-row paints share a single cell build per row.
// The pointer receiver shares the cache among all virtual items.
type tableRows[T any] struct {
	table          Table[T]
	widths         []int
	env            Env
	rowX           int
	rowWidth       int
	tableWidth     int
	padding        int
	separator      string
	separatorColor style.Color
	heights        map[int]int
}

// newTableRows prepares the virtual rows for one paint. Each row's extent is
// measured and cached on first use.
func newTableRows[T any](t Table[T], widths []int, env Env, rowX, rowWidth, tableWidth, padding int, separator string, separatorColor style.Color) *tableRows[T] {
	return &tableRows[T]{
		table: t, widths: widths, env: env, rowX: rowX, rowWidth: rowWidth,
		tableWidth: tableWidth, padding: padding, separator: separator,
		separatorColor: separatorColor, heights: make(map[int]int, len(t.Rows)),
	}
}

// Measure implements Element.
func (v tableRows[T]) Measure(Constraints) Size { return Size{} }

// Paint implements Element. The enclosing ScrollView paints each row itself.
func (v tableRows[T]) Paint(*Painter) {}

// ItemCount implements Virtual.
func (v tableRows[T]) ItemCount() int { return len(v.table.Rows) }

// Item implements Virtual.
func (v tableRows[T]) Item(i int) Element {
	return tableDataRow[T]{rows: v, index: i}
}

// ItemExtent implements Virtual. It returns the row's own height plus its
// trailing rule, measuring that row only when RowHeight is not fixed.
func (v *tableRows[T]) ItemExtent(i int) int {
	if i < 0 || i >= len(v.table.Rows) {
		return 0
	}
	if extent, ok := v.heights[i]; ok {
		return extent
	}
	extent := v.table.rowHeight(i, v.widths, v.env) + v.dataRule(i)
	v.heights[i] = extent
	return extent
}

// Extent reports the sum of every data row's extent.
func (v *tableRows[T]) Extent() int {
	total := 0
	for i := range v.table.Rows {
		total += v.ItemExtent(i)
	}
	return total
}

// dataRule reports the trailing rule painted after one data row.
func (v tableRows[T]) dataRule(i int) int { return v.table.rowRule(i) }

// tableDataRow paints one virtual Table data row with its fixed geometry.
type tableDataRow[T any] struct {
	rows  tableRows[T]
	index int
}

// Measure implements Element.
func (r tableDataRow[T]) Measure(Constraints) Size {
	rows := r.rows
	return Size{Width: rows.tableWidth, Height: (&rows).ItemExtent(r.index)}
}

// Paint implements Element.
func (r tableDataRow[T]) Paint(p *Painter) {
	v, t := r.rows, r.rows.table
	extent := (&v).ItemExtent(r.index)
	height := extent - v.dataRule(r.index)
	if height <= 0 || p.Size().Height <= 0 {
		return
	}
	var onClick func()
	if t.OnSelect != nil {
		index := r.index
		onClick = func() { t.OnSelect(index) }
	}
	overlay, background := style.Style{}, style.Default
	if r.index == t.Selected {
		overlay = style.Style{Fg: t.Style.SelectedColor, Bg: t.Style.SelectedBackground}
		background = t.Style.SelectedBackground
	}
	row := Box{
		Style:    BoxStyle{Flex: StyleFlexRow, Background: background},
		Children: t.rowChildren(t.cellsRow(1, r.index, nil), v.widths, v.padding, v.separator, v.separatorColor, v.env),
		OnClick:  onClick,
	}
	previous := p.Advanced().Overlay()
	p.Advanced().SetOverlay(overlay)
	p.Child(tableRow{row}, Rect{X: v.rowX, Y: 0, Width: v.rowWidth, Height: height})
	p.Advanced().SetOverlay(previous)
	if v.table.Style.Variant == TableVariantGrid {
		border := style.Style{Fg: t.borderColor()}
		for y := range height {
			p.Text(0, y, "│", border)
			p.Text(v.tableWidth-1, y, "│", border)
		}
	}
	if v.dataRule(r.index) == 1 && p.Size().Height >= height {
		if v.table.Style.Variant == TableVariantGrid {
			p.Text(0, height, gridRule(v.widths, v.padding, "├", "┼", "┤"), style.Style{Fg: t.borderColor()})
		} else {
			p.Text(0, height, strings.Repeat("─", v.tableWidth), style.Style{Fg: t.borderColor()})
		}
	}
}
