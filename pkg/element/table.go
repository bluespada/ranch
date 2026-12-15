package element

import "github.com/bluespada/ranch/pkg/style"

// Align places a cell inside its column.
type Align uint8

// Cell alignments. AlignLeft is the zero value.
const (
	AlignLeft Align = iota
	AlignRight
	AlignCenter
)

// Column describes one column of a Table. T is the row type.
type Column[T any] struct {
	// Title is the header text and the column's default width.
	Title string
	// Width fixes the content width when positive. Zero fits the widest cell.
	Width int
	// Align places a cell inside the column.
	Align Align
	// Cell returns the element drawn for one row. A nil result draws an empty
	// cell.
	Cell func(row T, index int) Element
}

// TableStyle is the appearance of a Table.
type TableStyle struct {
	// HeaderColor is the foreground of the title row.
	HeaderColor style.Color
	// HeaderBackground is the background of the title row.
	HeaderBackground style.Color
	// HeaderBold draws the title row in a heavier weight.
	HeaderBold bool
	// SelectedColor is the foreground of the selected row. It only fills a color
	// the cell left unset.
	SelectedColor style.Color
	// SelectedBackground is the background of the selected row. It only fills a
	// color the cell left unset.
	SelectedBackground style.Color
	// FooterColor is the foreground of the footer row.
	FooterColor style.Color
	// FooterBackground is the background of the footer row.
	FooterBackground style.Color
	// Separator sits between two columns. An empty separator draws one space.
	Separator string
	// SeparatorColor colors the separator.
	SeparatorColor style.Color
	// Padding is the number of cells on each side of a cell. Zero uses 1, and a
	// negative value uses 0.
	Padding int
}

// Table draws typed rows as aligned columns.
//
// Columns set the header and the order of the cells. Rows are the values passed
// to Column.Cell. A Column with Width 0 fits its widest title or cell; when the
// table is narrower than the columns need, the widest columns shrink and cells
// wrap inside their column.
//
// Selected picks a row for the selected style; zero selects the first row and -1
// selects none. OnSelect receives the row index when a row is clicked. Footer,
// when not empty, is laid out like one more row with the column alignment.
type Table[T any] struct {
	// Columns sets the order, header, and cells of the table.
	Columns []Column[T]
	// Rows holds the values passed to each Column.Cell.
	Rows []T
	// Selected picks the row that receives the selected style. Zero selects the
	// first row. Use -1 for no selection.
	Selected int
	// OnSelect receives the row index when a data row is clicked. It needs
	// Options.Mouse true.
	OnSelect func(index int)
	// Footer holds one footer element per column, paired by position.
	Footer []Element
	// Style sets the appearance of the table.
	Style TableStyle
}

// resolveStyle reports the horizontal padding, separator, and separator width.
func (t Table[T]) resolveStyle() (padding int, separator string, separatorWidth int) {
	padding = t.Style.Padding
	if padding == 0 {
		padding = 1
	}
	if padding < 0 {
		padding = 0
	}
	separator = t.Style.Separator
	if separator == "" {
		separator = " "
	}
	return padding, separator, StringWidth(separator)
}

// columnWidths reports the content width of every column, without padding or
// separators, shrunk to fit maxWidth when it is positive.
func (t Table[T]) columnWidths(env Env, maxWidth int) []int {
	widths := make([]int, len(t.Columns))
	for i, column := range t.Columns {
		width := column.Width
		if width <= 0 {
			width = StringWidth(column.Title)
			for row := range t.Rows {
				cell := t.dataCell(row, i)
				if cell == nil {
					continue
				}
				width = max(width, cell.Measure(Constraints{Env: env}).Width)
			}
		}
		widths[i] = max(width, 1)
	}
	if maxWidth <= 0 || len(widths) == 0 {
		return widths
	}
	padding, _, separatorWidth := t.resolveStyle()
	total := (len(widths) - 1) * separatorWidth
	for _, width := range widths {
		total += width + 2*padding
	}
	for total > maxWidth {
		widest := -1
		for i, width := range widths {
			if width > 1 && (widest < 0 || width > widths[widest]) {
				widest = i
			}
		}
		if widest < 0 {
			break
		}
		widths[widest]--
		total--
	}
	return widths
}

// dataCell reports the element for one row and column, or nil when the column
// has no cell function.
func (t Table[T]) dataCell(row, column int) Element {
	if row < 0 || row >= len(t.Rows) || column < 0 || column >= len(t.Columns) {
		return nil
	}
	cell := t.Columns[column].Cell
	if cell == nil {
		return nil
	}
	return cell(t.Rows[row], row)
}

// dataCells reports every cell of one row.
func (t Table[T]) dataCells(row int) []Element {
	cells := make([]Element, len(t.Columns))
	for column := range t.Columns {
		cells[column] = t.dataCell(row, column)
	}
	return cells
}

// headerCells reports the title element of every column.
func (t Table[T]) headerCells() []Element {
	cells := make([]Element, len(t.Columns))
	for i, column := range t.Columns {
		cells[i] = Text{Child: column.Title}
	}
	return cells
}

// footerCells reports the footer element of every column.
func (t Table[T]) footerCells() []Element {
	cells := make([]Element, len(t.Columns))
	for i := range cells {
		if i < len(t.Footer) {
			cells[i] = t.Footer[i]
		}
	}
	return cells
}

// rowHeight reports the tallest cell in a row, at least one row.
func (t Table[T]) rowHeight(cells []Element, widths []int, env Env) int {
	height := 1
	for i, cell := range cells {
		if cell == nil {
			continue
		}
		maxWidth := 0
		if i < len(widths) {
			maxWidth = widths[i]
		}
		size := cell.Measure(Constraints{MaxWidth: maxWidth, Env: env})
		height = max(height, size.Height)
	}
	return height
}

// Measure implements Element. The width is every column plus its padding and the
// separators, shrunk to the parent width. The height is the header, every row,
// and the footer.
func (t Table[T]) Measure(c Constraints) Size {
	if len(t.Columns) == 0 {
		return Size{}
	}
	padding, _, separatorWidth := t.resolveStyle()
	widths := t.columnWidths(c.Env, c.MaxWidth)
	width := (len(widths) - 1) * separatorWidth
	for _, columnWidth := range widths {
		width += columnWidth + 2*padding
	}
	height := t.rowHeight(t.headerCells(), widths, c.Env)
	for row := range t.Rows {
		height += t.rowHeight(t.dataCells(row), widths, c.Env)
	}
	if len(t.Footer) > 0 {
		height += t.rowHeight(t.footerCells(), widths, c.Env)
	}
	if c.MaxWidth > 0 {
		width = min(width, c.MaxWidth)
	}
	if c.MaxHeight > 0 {
		height = min(height, c.MaxHeight)
	}
	return Size{Width: width, Height: height}
}

// Paint implements Element. Header, rows, and footer are painted as child rows
// so a click on a row reaches the OnSelect handler of that row.
func (t Table[T]) Paint(p *Painter) {
	size := p.Size()
	if size.Width <= 0 || size.Height <= 0 || len(t.Columns) == 0 {
		return
	}
	env := p.Env()
	padding, separator, _ := t.resolveStyle()
	widths := t.columnWidths(env, size.Width)
	rowY := 0

	paintRow := func(cells []Element, overlay style.Style, background style.Color, onClick func()) {
		if rowY >= size.Height {
			return
		}
		height := t.rowHeight(cells, widths, env)
		height = min(height, size.Height-rowY)
		if height <= 0 {
			return
		}
		row := Box{
			Style:    BoxStyle{Flex: StyleFlexRow, Background: background},
			Children: t.rowChildren(cells, widths, padding, separator, env),
			OnClick:  onClick,
		}
		previous := p.Overlay()
		p.SetOverlay(overlay)
		p.Child(tableRow{row}, Rect{X: 0, Y: rowY, Width: size.Width, Height: height})
		p.SetOverlay(previous)
		rowY += height
	}

	headerOverlay := style.Style{
		Fg: t.Style.HeaderColor,
		Bg: t.Style.HeaderBackground,
	}
	if t.Style.HeaderBold {
		headerOverlay.Attrs |= style.Bold
	}
	paintRow(t.headerCells(), headerOverlay, t.Style.HeaderBackground, nil)

	for row := range t.Rows {
		var onClick func()
		if t.OnSelect != nil {
			index := row
			onClick = func() { t.OnSelect(index) }
		}
		overlay := style.Style{}
		background := style.Default
		if row == t.Selected {
			overlay = style.Style{Fg: t.Style.SelectedColor, Bg: t.Style.SelectedBackground}
			background = t.Style.SelectedBackground
		}
		paintRow(t.dataCells(row), overlay, background, onClick)
	}

	if len(t.Footer) > 0 {
		overlay := style.Style{Fg: t.Style.FooterColor, Bg: t.Style.FooterBackground}
		paintRow(t.footerCells(), overlay, t.Style.FooterBackground, nil)
	}
}

// rowChildren reports the cell boxes and separators of one row.
func (t Table[T]) rowChildren(cells []Element, widths []int, padding int, separator string, env Env) []Element {
	children := make([]Element, 0, len(widths)*2)
	for column, contentWidth := range widths {
		if column > 0 {
			children = append(children, Text{
				Style: TextStyle{Color: t.Style.SeparatorColor},
				Child: separator,
			})
		}
		var cell Element
		if column < len(cells) {
			cell = cells[column]
		}
		cellWidth := 0
		if cell != nil {
			cellWidth = cell.Measure(Constraints{MaxWidth: contentWidth, Env: env}).Width
		}
		offset := 0
		switch t.Columns[column].Align {
		case AlignRight:
			offset = max(contentWidth-cellWidth, 0)
		case AlignCenter:
			offset = max(contentWidth-cellWidth, 0) / 2
		}
		box := Box{
			Style: BoxStyle{Padding: StylePadding{
				Left:  padding + offset,
				Right: padding + max(contentWidth-offset-cellWidth, 0),
			}},
		}
		if cell != nil {
			box.Children = []Element{cell}
		}
		children = append(children, box)
	}
	return children
}

// tableRow paints every cell of its row so a click anywhere in the row reaches
// the row handler, including padding and the space past the last column.
type tableRow struct {
	Box
}

// Paint implements Element.
func (r tableRow) Paint(p *Painter) {
	size := p.Size()
	if size.Width > 0 && size.Height > 0 {
		p.Fill(Rect{Width: size.Width, Height: size.Height}, ' ', style.Style{Bg: r.Style.Background})
	}
	r.Box.Paint(p)
}
