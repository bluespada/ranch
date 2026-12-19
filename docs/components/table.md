# Table

`ranch.Table[T]` draws typed rows as aligned columns. `Columns` sets the order and header, and each column's `Cell` returns any element for one row.

```go
type Task struct {
	Name string
	Done bool
}

ranch.Table[Task]{
	Columns: []ranch.Column[Task]{
		{
			Title: "NAME",
			Cell: func(task Task, _ int) ranch.Element {
				return ranch.Text{Child: task.Name}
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
	OnSelect: func(index int) { app.Select(index) },
	Scroll:   ranch.ScrollStyle{Height: 12, ScrollBar: ranch.ScrollBarThin},
	Offset:   app.Offset,
}
```

## Fields

- `Columns []ranch.Column[T]` sets the header and the order of cells.
- `Rows []T` holds the row values passed to `Column.Cell`.
- `Selected int` picks the row for the selected style. Zero selects the first row; `-1` selects none.
- `OnSelect func(index int)` receives the row index when a data row is clicked. A click anywhere in the painted row works.
- `Footer []ranch.Element` lays out one footer row, paired with columns by position.
- `Style ranch.TableStyle` sets the appearance.
- `Width` and `Height` fix the table size when positive. Zero fits the columns and rows. A fixed width expands or shrinks columns like `Responsive`.
- `Resize ranch.ResizeEdges` selects draggable edges. `ranch.ResizeNone` (zero) disables resizing; use `ResizeHoriz`, `ResizeVert`, or `ResizeBoth`.
- `OnResize func(ranch.Size)` receives the resolved total size after clamping. The application owns `Width` and `Height` and renders them on the next frame.
- `Scroll ranch.ScrollStyle` lays out data rows as a scrollable viewport with fixed header and footer. Zero uses an unsized view with no bar.
- `Offset` is an optional `*ranch.Store[int]`; a nil store leaves the data-row offset engine-owned. The table implements `ranch.Scrollable`, so the wheel routes to it under the pointer.

When `Scroll` is set, data rows are virtualized: only rows near the viewport build their cells. The header and footer stay fixed. See [Virtual content](scroll.md#virtual-content).

## Column

- `Title string` is the header text and the default width.
- `Width int` sets the preferred content width when positive. Zero fits the widest title or cell. A fixed column still shrinks when the table must fit the parent width.
- `Align` places a cell in the column: `ranch.AlignLeft` (zero), `ranch.AlignRight`, or `ranch.AlignCenter`.
- `Cell func(row T, index int) ranch.Element` returns the element for one row. A nil result draws an empty cell.

## TableStyle

- `HeaderColor`, `HeaderBackground`, and `HeaderBold` style the title row.
- `SelectedColor` and `SelectedBackground` style the selected row. They fill a foreground or background a cell left unset; a cell's own color wins.
- `FooterColor` and `FooterBackground` style the footer row.
- `Separator` sits between columns and defaults to one space. `SeparatorColor` colors it.
- `Padding` is the number of cells on each side of a cell, including outer row edges. Zero uses 1; negative uses 0.
- `Variant` is `TableVariantNone` (zero), `TableVariantHorizontal` for rules under the header and rows, or `TableVariantGrid` for an outer border with column and row lines. `BorderColor` colors those lines, defaulting to `SeparatorColor`. The grid variant ignores `Separator` and uses `│`.
- `Responsive` lets columns expand to fill the available width and shrink to wrap when the parent is narrower.

## Width and wrapping

A column with `Width` 0 measures its title and every cell, except that virtualized tables with `Scroll.Height` set sample only the visible rows, so set `Column.Width` explicitly to avoid clipping a wide later row. When the table is narrower than its columns need, the widest columns shrink until the table fits or every column reaches one cell. Cells wrap inside their column and a row grows to the tallest cell. Separators repeat down every wrapped line, and the footer follows the same widths and alignment. Footer elements past `len(Columns)` are ignored, and the header is always painted.

Selected, header, and footer styles reach arbitrary cell elements through `p.Advanced().SetOverlay`; a cell that leaves its colors unset receives the row style.
