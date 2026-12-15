# Table

`ranch.Table[T]` draws typed rows as aligned columns. `Columns` sets the order
and header, and each column's `Cell` returns any element for one row.

```go
type Task struct {
	Label string
	Done  bool
}

ranch.Table[Task]{
	Columns: []ranch.Column[Task]{
		{
			Title: "NAME",
			Cell: func(task Task, _ int) ranch.Element {
				return ranch.Text{Child: task.Label}
			},
		},
		{
			Title: "DONE",
			Width: 5,
			Align: ranch.AlignRight,
			Cell: func(task Task, _ int) ranch.Element {
				if task.Done {
					return ranch.Text{Child: "yes"}
				}
				return ranch.Text{Child: "no"}
			},
		},
	},
	Rows:     tasks,
	Selected: cursor,
	OnSelect: func(index int) { app.selectRow(index) },
	Footer:   []ranch.Element{ranch.Text{Child: fmt.Sprintf("%d tasks", len(tasks))}},
	Style: ranch.TableStyle{
		HeaderBold:         true,
		SelectedBackground: ranch.ColorHex("#30343B"),
	},
}
```

## Fields

- `Columns []ranch.Column[T]` sets the header and the order of the cells.
- `Rows []T` holds the row values passed to `Column.Cell`.
- `Selected int` picks the row for the selected style. Zero selects the first
  row. Use `-1` for no selection.
- `OnSelect func(index int)` receives the row index when a data row is clicked.
  It needs `Options.Mouse` true. A click anywhere in the row works, padding
  included.
- `Footer []ranch.Element` lays out one footer row. Elements pair with columns
  by position, and a missing element leaves that cell empty.
- `Style ranch.TableStyle` sets the appearance.
- `Width int` and `Height int` fix the table size when positive. Zero fits the
  columns and rows. A fixed width expands or shrinks columns the same way
  `Responsive` does.
- `OnResize func(delta ranch.Size)` runs while the pointer drags an enabled edge
  of the table. The application owns `Width` and `Height` and passes the updated
  values back on the next frame.
- `Resize ranch.ResizeEdges` selects which edges can be dragged. Zero uses
  `ResizeRight | ResizeBottom`. Leave `OnResize` nil to make the table
  unresizable.

```go
ranch.Table[Task]{
	Columns: columns,
	Rows:    tasks,
	Width:   app.TableWidth,
	Height:  app.TableHeight,
	Resize:  ranch.ResizeRight | ranch.ResizeBottom,
	OnResize: func(delta ranch.Size) {
		app.State.Update(func() {
			app.State.TableWidth += delta.Width
			app.State.TableHeight += delta.Height
		})
	},
}
```

The table is a resizable element like `Box`, so `Node.ResizeAt` finds it and the
engine starts a resize drag on a painted edge.

The table draws every row it is given. Slice `Rows` to the viewport and pass
`Selected` relative to that slice, as `example/docker` does.

## Column

- `Title string` is the header text and the default width.
- `Width int` sets the preferred content width when positive. Zero fits the
  widest title or cell. A fixed column still shrinks when the table has to fit
  the parent width, down to one cell.
- `Align ranch.Align` places a cell in the column. Values are `AlignLeft` (zero),
  `AlignRight`, and `AlignCenter`.
- `Cell func(row T, index int) ranch.Element` returns the element for one row. A
  nil result, or a nil `Cell`, draws an empty cell.

## TableStyle

- `HeaderColor`, `HeaderBackground`, and `HeaderBold` style the title row.
- `SelectedColor` and `SelectedBackground` style the selected row. They fill a
  foreground or background a cell left unset, so a cell that sets its own color
  keeps it. The selected row has no attribute field.
- `FooterColor` and `FooterBackground` style the footer row.
- `Separator` sits between columns. An empty separator draws one space.
- `SeparatorColor` colors the separator.
- `Padding` is the number of cells on each side of every cell, including the
  outer edges of the row, so the gap between cells is `2*Padding` plus the
  separator width. Zero uses 1, and a negative value uses 0.
- `Variant` selects the border:
  - `TableVariantNone` (zero) draws no border, the default.
  - `TableVariantHorizontal` draws one joined horizontal rule under the header
    and under every row, with no vertical borders. The rule spans the full table
    width, including column padding and separators, so there are no gaps.
  - `TableVariantGrid` draws an outer box, vertical column separators, and
    horizontal rules between rows joined with corner and junction glyphs, using
    `│`, `─`, `┌`, `┬`, `┐`, `├`, `┼`, `┤`, `└`, `┴`, and `┘`. Footer rows are
    separated by a rule and closed by the bottom border.
- `BorderColor` colors the variant rules and grid lines. `ColorDefault` uses
  `SeparatorColor`.
- `Responsive` lets the table grow columns to fill the available width and
  shrink them to wrap when the parent is narrower. With a grid variant the
  border and column widths recalculate for the new size. Without it the columns
  keep their natural widths and only shrink when the table would overflow.

The grid variant ignores `Separator` and uses a single `│` between columns.
`TableVariantHorizontal` keeps `Separator`, with one space by default.

## Width and wrapping

A column with `Width` 0 measures its title and every cell. When the table is
narrower than its columns need, the widest columns shrink until the table fits
the parent width or every column reaches one cell. Cells then wrap inside their
column, and a row grows to the tallest cell in it. The separators repeat down
every line of a wrapped row, so the columns stay aligned. The footer follows the
same widths, wrapping, and alignment. `Footer` elements past `len(Columns)` are ignored, and the
header row is always painted, even when every title is empty.

Selected and footer styles reach arbitrary cell elements through
`Painter.SetOverlay`. A cell element that leaves its foreground or background at
`ColorDefault` receives the row style. A cell that chooses its own color wins.
