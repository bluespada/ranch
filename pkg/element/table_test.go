package element_test

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

type tableRowData struct {
	Name  string
	State string
}

func nameStateTable(painterStyle element.TableStyle, rows []tableRowData, selected int) element.Table[tableRowData] {
	return element.Table[tableRowData]{
		Columns: []element.Column[tableRowData]{
			{
				Title: "NAME",
				Cell: func(row tableRowData, _ int) element.Element {
					return element.Text{Child: row.Name}
				},
			},
			{
				Title: "STATE",
				Cell: func(row tableRowData, _ int) element.Element {
					return element.Text{Child: row.State}
				},
			},
		},
		Rows:     rows,
		Selected: selected,
		Style:    painterStyle,
	}
}

func TestTableMeasure(t *testing.T) {
	rows := []tableRowData{{Name: "web", State: "running"}, {Name: "db", State: "exited"}}

	t.Run("should_fit_the_widest_title_or_cell_plus_padding_and_separator", func(t *testing.T) {
		table := nameStateTable(element.TableStyle{Padding: -1, Separator: "|"}, rows, -1)

		got := table.Measure(element.Constraints{MaxWidth: 40})

		want := element.Size{Width: 12, Height: 3}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_use_one_cell_padding_and_a_space_separator_by_default", func(t *testing.T) {
		table := nameStateTable(element.TableStyle{}, rows, -1)

		got := table.Measure(element.Constraints{MaxWidth: 40})

		want := element.Size{Width: 16, Height: 3}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_honor_a_fixed_column_width", func(t *testing.T) {
		table := nameStateTable(element.TableStyle{Padding: -1, Separator: "|"}, rows, -1)
		table.Columns[0].Width = 3

		got := table.Measure(element.Constraints{MaxWidth: 40})

		// The fixed width is narrower than the NAME title, so the header wraps
		// onto a second line.
		want := element.Size{Width: 11, Height: 4}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_shrink_the_widest_columns_to_the_parent_width", func(t *testing.T) {
		table := nameStateTable(element.TableStyle{Padding: -1, Separator: "|"}, rows, -1)

		got := table.Measure(element.Constraints{MaxWidth: 10})

		if got.Width != 10 {
			t.Fatalf("Measure().Width = %d, want 10", got.Width)
		}
	})

	t.Run("should_count_the_footer_row", func(t *testing.T) {
		table := nameStateTable(element.TableStyle{Padding: -1, Separator: "|"}, rows, -1)
		table.Footer = []element.Element{element.Text{Child: "2"}}

		got := table.Measure(element.Constraints{MaxWidth: 40})

		want := element.Size{Width: 12, Height: 4}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_zero_size_without_columns", func(t *testing.T) {
		table := element.Table[tableRowData]{Rows: rows}

		got := table.Measure(element.Constraints{MaxWidth: 40})

		if got != (element.Size{}) {
			t.Fatalf("Measure() = %v, want zero size", got)
		}
	})
}

func TestTablePaint(t *testing.T) {
	t.Run("should_paint_the_header_and_rows_with_alignment_and_separator", func(t *testing.T) {
		table := element.Table[tableRowData]{
			Columns: []element.Column[tableRowData]{
				{
					Title: "N",
					Width: 5,
					Align: element.TableAlignRight,
					Cell: func(row tableRowData, _ int) element.Element {
						return element.Text{Child: row.Name}
					},
				},
				{
					Title: "S",
					Width: 7,
					Align: element.TableAlignCenter,
					Cell: func(row tableRowData, _ int) element.Element {
						return element.Text{Child: row.State}
					},
				},
			},
			Rows: []tableRowData{
				{Name: "web", State: "running"},
				{Name: "db", State: "exited"},
			},
			Selected: -1,
			Style:    element.TableStyle{Padding: -1, Separator: "|"},
		}
		frame := newFrameRecorder(13, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 13, Height: 3})

		table.Paint(painter)

		for y, want := range []string{"    N|   S   ", "  web|running", "   db|exited "} {
			if got := frame.row(y); got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
	})

	t.Run("should_paint_the_footer_with_the_same_columns_and_footer_style", func(t *testing.T) {
		table := element.Table[tableRowData]{
			Columns: []element.Column[tableRowData]{
				{
					Title: "N",
					Width: 5,
					Align: element.TableAlignRight,
					Cell: func(row tableRowData, _ int) element.Element {
						return element.Text{Child: row.Name}
					},
				},
				{
					Title: "S",
					Width: 7,
					Align: element.TableAlignCenter,
					Cell: func(row tableRowData, _ int) element.Element {
						return element.Text{Child: row.State}
					},
				},
			},
			Rows:   []tableRowData{{Name: "web", State: "running"}},
			Footer: []element.Element{element.Text{Child: "sum"}, element.Text{Child: "2"}},
			Style: element.TableStyle{
				Padding:          -1,
				Separator:        "|",
				FooterColor:      style.Green,
				FooterBackground: style.Blue,
			},
		}
		frame := newFrameRecorder(13, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 13, Height: 3})

		table.Paint(painter)

		if got := frame.row(2); got != "  sum|   2   " {
			t.Fatalf("footer row = %q, want %q", got, "  sum|   2   ")
		}
		cell := frame.cells[point{2, 2}]
		if cell.rune != 's' {
			t.Fatalf("footer cell rune = %q, want 's'", cell.rune)
		}
		if cell.style.Fg != style.Green || cell.style.Bg != style.Blue {
			t.Fatalf("footer style = %+v, want fg Green and bg Blue", cell.style)
		}
	})

	t.Run("should_tint_the_selected_row_without_overriding_a_cell_color", func(t *testing.T) {
		table := element.Table[tableRowData]{
			Columns: []element.Column[tableRowData]{
				{
					Title: "A",
					Width: 3,
					Cell: func(row tableRowData, _ int) element.Element {
						return element.Text{Child: "x"}
					},
				},
				{
					Title: "B",
					Width: 3,
					Cell: func(row tableRowData, _ int) element.Element {
						return element.Text{
							Child: "y",
							Style: element.TextStyle{Color: style.Green},
						}
					},
				},
			},
			Rows: []tableRowData{{Name: "first"}, {Name: "second"}},
			Style: element.TableStyle{
				Padding:            -1,
				Separator:          "|",
				SelectedColor:      style.Yellow,
				SelectedBackground: style.Blue,
			},
		}
		frame := newFrameRecorder(7, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 7, Height: 3})

		table.Paint(painter)

		selected := frame.cells[point{0, 1}]
		if selected.rune != 'x' {
			t.Fatalf("selected cell rune = %q, want 'x'", selected.rune)
		}
		if selected.style.Fg != style.Yellow || selected.style.Bg != style.Blue {
			t.Fatalf("selected cell style = %+v, want fg Yellow and bg Blue", selected.style)
		}
		explicit := frame.cells[point{4, 1}]
		if explicit.rune != 'y' {
			t.Fatalf("explicit cell rune = %q, want 'y'", explicit.rune)
		}
		if explicit.style.Fg != style.Green || explicit.style.Bg != style.Blue {
			t.Fatalf("explicit cell style = %+v, want fg Green and bg Blue", explicit.style)
		}
		plain := frame.cells[point{0, 2}]
		if plain.style.Fg != style.Default || plain.style.Bg != style.Default {
			t.Fatalf("unselected cell style = %+v, want default colors", plain.style)
		}
	})

	t.Run("should_style_the_header_with_its_own_colors_and_bold", func(t *testing.T) {
		table := nameStateTable(element.TableStyle{
			Padding:          -1,
			Separator:        "|",
			HeaderColor:      style.Cyan,
			HeaderBackground: style.Black,
			HeaderBold:       true,
		}, []tableRowData{{Name: "web", State: "running"}}, -1)
		frame := newFrameRecorder(13, 2)
		painter := element.NewPainter(frame, element.Rect{Width: 13, Height: 2})

		table.Paint(painter)

		cell := frame.cells[point{0, 0}]
		if cell.rune != 'N' {
			t.Fatalf("header cell rune = %q, want 'N'", cell.rune)
		}
		if cell.style.Fg != style.Cyan || cell.style.Bg != style.Black {
			t.Fatalf("header style = %+v, want fg Cyan and bg Black", cell.style)
		}
		if cell.style.Attrs&style.Bold == 0 {
			t.Fatalf("header attrs = %v, want Bold", cell.style.Attrs)
		}
	})
}

func TestTableWrap(t *testing.T) {
	newWrappedTable := func(footer []element.Element) element.Table[tableRowData] {
		return element.Table[tableRowData]{
			Columns: []element.Column[tableRowData]{
				{
					Title: "A",
					Width: 3,
					Cell: func(row tableRowData, _ int) element.Element {
						return element.Text{Child: row.Name}
					},
				},
				{
					Title: "B",
					Width: 4,
					Cell: func(row tableRowData, _ int) element.Element {
						return element.Text{Child: row.State}
					},
				},
			},
			Rows:   []tableRowData{{Name: "ab cd", State: "ok"}},
			Footer: footer,
			Style:  element.TableStyle{Padding: -1, Separator: "|"},
		}
	}

	t.Run("should_wrap_a_cell_inside_its_column_and_keep_separators_aligned", func(t *testing.T) {
		table := newWrappedTable(nil)
		frame := newFrameRecorder(8, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 8, Height: 3})

		table.Paint(painter)

		for y, want := range []string{"A  |B   ", "ab |ok  ", "cd |    "} {
			if got := frame.row(y); got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
	})

	t.Run("should_wrap_a_footer_cell_inside_its_column", func(t *testing.T) {
		table := newWrappedTable([]element.Element{
			element.Text{Child: "longer"},
			element.Text{Child: "ok"},
		})
		frame := newFrameRecorder(8, 5)
		painter := element.NewPainter(frame, element.Rect{Width: 8, Height: 5})

		table.Paint(painter)

		for y, want := range []string{"A  |B   ", "ab |ok  ", "cd |    ", "lon|ok  ", "ger|    "} {
			if got := frame.row(y); got != want {
				t.Fatalf("row %d = %q, want %q", y, got, want)
			}
		}
	})
}

func TestTableClick(t *testing.T) {
	newTable := func(clicks *[]int) element.Table[tableRowData] {
		return element.Table[tableRowData]{
			Columns: []element.Column[tableRowData]{
				{
					Title: "NAME",
					Cell: func(row tableRowData, _ int) element.Element {
						return element.Text{Child: row.Name}
					},
				},
			},
			Rows: []tableRowData{{Name: "web"}, {Name: "db"}},
			OnSelect: func(index int) {
				*clicks = append(*clicks, index)
			},
			Style: element.TableStyle{Padding: -1, Separator: "|"},
		}
	}

	t.Run("should_report_the_row_index_when_a_row_is_clicked", func(t *testing.T) {
		var clicks []int
		table := newTable(&clicks)
		frame := newFrameRecorder(20, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 20, Height: 3})
		table.Paint(painter)
		root := element.Node{Children: painter.Advanced().Nodes()}

		if !root.ClickAt(element.Point{X: 2, Y: 2}) {
			t.Fatalf("ClickAt({2,2}) = false, want the row handler to run")
		}
		if len(clicks) != 1 || clicks[0] != 1 {
			t.Fatalf("clicks = %v, want [1]", clicks)
		}
	})

	t.Run("should_click_the_row_anywhere_across_its_width", func(t *testing.T) {
		var clicks []int
		table := newTable(&clicks)
		frame := newFrameRecorder(20, 3)
		painter := element.NewPainter(frame, element.Rect{Width: 20, Height: 3})
		table.Paint(painter)
		root := element.Node{Children: painter.Advanced().Nodes()}

		if !root.ClickAt(element.Point{X: 18, Y: 1}) {
			t.Fatalf("ClickAt({18,1}) = false, want the row handler to run")
		}
		if len(clicks) != 1 || clicks[0] != 0 {
			t.Fatalf("clicks = %v, want [0]", clicks)
		}
	})

	t.Run("should_not_run_a_handler_for_the_header_or_outside", func(t *testing.T) {
		var clicks []int
		table := newTable(&clicks)
		frame := newFrameRecorder(20, 4)
		painter := element.NewPainter(frame, element.Rect{Width: 20, Height: 4})
		table.Paint(painter)
		root := element.Node{Children: painter.Advanced().Nodes()}

		if root.ClickAt(element.Point{X: 2, Y: 0}) {
			t.Fatalf("ClickAt({2,0}) = true, want no handler on the header")
		}
		if root.ClickAt(element.Point{X: 2, Y: 3}) {
			t.Fatalf("ClickAt({2,3}) = true, want no handler outside the rows")
		}
		if len(clicks) != 0 {
			t.Fatalf("clicks = %v, want none", clicks)
		}
	})
}
