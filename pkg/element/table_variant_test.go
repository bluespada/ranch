package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func variantTable(style element.TableStyle) element.Table[tableRowData] {
	return element.Table[tableRowData]{
		Columns: []element.Column[tableRowData]{
			{
				Title: "A",
				Width: 1,
				Cell: func(row tableRowData, _ int) element.Element {
					return element.Text{Child: row.Name}
				},
			},
			{
				Title: "B",
				Width: 1,
				Cell: func(row tableRowData, _ int) element.Element {
					return element.Text{Child: row.State}
				},
			},
		},
		Rows: []tableRowData{
			{Name: "x", State: "y"},
		},
		Selected: -1,
		Style:    style,
	}
}

func TestTableVariants(t *testing.T) {
	t.Run("should_draw_a_framed_grid_without_rules_between_data_rows", func(t *testing.T) {
		table := variantTable(element.TableStyle{Variant: element.TableVariantFramed, Padding: -1})
		table.Rows = append(table.Rows, tableRowData{Name: "p", State: "q"})
		frame := newFrameRecorder(5, 6)
		painter := element.NewPainter(frame, element.Rect{Width: 5, Height: 6})

		table.Paint(painter)

		for y, want := range []string{"┌─┬─┐", "│A│B│", "├─┼─┤", "│x│y│", "│p│q│", "└─┴─┘"} {
			if got := frame.row(y); got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
	})

	t.Run("should_draw_a_joined_horizontal_rule_between_rows", func(t *testing.T) {
		table := variantTable(element.TableStyle{Variant: element.TableVariantHorizontal, Padding: -1})
		frame := newFrameRecorder(3, 4)
		painter := element.NewPainter(frame, element.Rect{Width: 3, Height: 4})

		table.Paint(painter)

		for y, want := range []string{"A B", "───", "x y", "───"} {
			if got := frame.row(y); got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
	})

	t.Run("should_draw_a_grid_border_with_junctions", func(t *testing.T) {
		table := variantTable(element.TableStyle{Variant: element.TableVariantGrid, Padding: -1})
		frame := newFrameRecorder(5, 5)
		painter := element.NewPainter(frame, element.Rect{Width: 5, Height: 5})

		table.Paint(painter)

		for y, want := range []string{"┌─┬─┐", "│A│B│", "├─┼─┤", "│x│y│", "└─┴─┘"} {
			if got := frame.row(y); got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
	})

	t.Run("should_keep_no_border_as_the_default_variant", func(t *testing.T) {
		table := variantTable(element.TableStyle{Padding: -1})
		frame := newFrameRecorder(3, 2)
		painter := element.NewPainter(frame, element.Rect{Width: 3, Height: 2})

		table.Paint(painter)

		for y, want := range []string{"A B", "x y"} {
			if got := frame.row(y); got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
	})

	t.Run("should_measure_the_border_rows_and_columns", func(t *testing.T) {
		table := variantTable(element.TableStyle{Variant: element.TableVariantGrid, Padding: -1})
		got := table.Measure(element.Constraints{MaxWidth: 40})
		want := element.Size{Width: 5, Height: 5}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_measure_horizontal_rules", func(t *testing.T) {
		table := variantTable(element.TableStyle{Variant: element.TableVariantHorizontal, Padding: -1})
		got := table.Measure(element.Constraints{MaxWidth: 40})
		want := element.Size{Width: 3, Height: 4}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})
}

func TestTableResponsive(t *testing.T) {
	t.Run("should_expand_columns_to_fill_the_available_width", func(t *testing.T) {
		table := variantTable(element.TableStyle{Variant: element.TableVariantGrid, Responsive: true, Padding: -1})
		got := table.Measure(element.Constraints{MaxWidth: 9})
		want := element.Size{Width: 9, Height: 5}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
		frame := newFrameRecorder(9, 5)
		painter := element.NewPainter(frame, element.Rect{Width: 9, Height: 5})
		table.Paint(painter)
		if got, want := frame.row(0), "┌───┬───┐"; got != want {
			t.Fatalf("border row = %q, want %q", got, want)
		}
	})

	t.Run("should_not_expand_without_responsive", func(t *testing.T) {
		table := variantTable(element.TableStyle{Variant: element.TableVariantGrid, Padding: -1})
		got := table.Measure(element.Constraints{MaxWidth: 9})
		want := element.Size{Width: 5, Height: 5}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_shrink_and_wrap_inside_the_grid_border", func(t *testing.T) {
		table := element.Table[tableRowData]{
			Columns: []element.Column[tableRowData]{
				{
					Title: "AAAA",
					Cell: func(row tableRowData, _ int) element.Element {
						return element.Text{Child: row.Name}
					},
				},
				{
					Title: "BBBB",
					Cell: func(row tableRowData, _ int) element.Element {
						return element.Text{Child: row.State}
					},
				},
			},
			Rows:     []tableRowData{{Name: "cccc", State: "dddd"}},
			Style:    element.TableStyle{Variant: element.TableVariantGrid, Responsive: true, Padding: -1},
			Selected: -1,
		}
		got := table.Measure(element.Constraints{MaxWidth: 9})
		if got.Width != 9 {
			t.Fatalf("Measure().Width = %d, want 9", got.Width)
		}
		if got.Height <= 5 {
			t.Fatalf("Measure().Height = %d, want wrapped rows taller than one line", got.Height)
		}
	})
}
