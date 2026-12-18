package element

import (
	"strings"

	"github.com/bluespada/ranch/pkg/style"
)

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

// TableVariant selects the border around and between table rows.
type TableVariant uint8

// Table variants. TableVariantNone is the zero value and draws no border.
const (
	// TableVariantNone draws cells with no borders or row rules.
	TableVariantNone TableVariant = iota
	// TableVariantHorizontal draws a joined horizontal rule under the header
	// and under each row, with no vertical borders.
	TableVariantHorizontal
	// TableVariantGrid draws an outer border with a horizontal rule between
	// rows and between columns.
	TableVariantGrid
)

// TableStyle is the appearance of a Table.
type TableStyle struct {
	// Variant selects the border style. The zero value draws no border.
	Variant TableVariant
	// BorderColor colors the variant borders and grid lines. Default uses
	// SeparatorColor.
	BorderColor style.Color
	// Responsive lets the table expand columns to fill the available width and
	// shrink them to wrap when the parent is narrower. It works with every
	// variant and is most useful with TableVariantGrid.
	Responsive bool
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
	// Width fixes the table width when positive. Zero fits the columns.
	Width int
	// Height fixes the table height when positive. Zero fits the rows.
	Height int
	// OnResize runs while the pointer drags an enabled edge of the table. The
	// application owns Width and Height and renders the delta back on the next
	// frame.
	OnResize func(delta Size)
	// Resize selects which edges the pointer can drag. Zero uses ResizeRight and
	// ResizeBottom.
	Resize ResizeEdges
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
	if t.Style.Variant == TableVariantGrid {
		return padding, "│", 1
	}
	separator = t.Style.Separator
	if separator == "" {
		separator = " "
	}
	return padding, separator, StringWidth(separator)
}

// borderColor reports the color of the variant border lines.
func (t Table[T]) borderColor() style.Color {
	if t.Style.BorderColor != style.Default {
		return t.Style.BorderColor
	}
	return t.Style.SeparatorColor
}

// columnWidths reports the content width of every column, without padding or
// separators, shrunk to fit maxWidth when it is positive.
func (t Table[T]) columnWidths(env Env, maxWidth int) []int {
	if t.Width > 0 && (maxWidth <= 0 || t.Width < maxWidth) {
		maxWidth = t.Width
	}
	if maxWidth > 0 && t.Style.Variant == TableVariantGrid {
		maxWidth = max(maxWidth-2, 1)
	}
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
	if (t.Style.Responsive || t.Width > 0) && total < maxWidth && len(widths) > 0 {
		extra := maxWidth - total
		base, remainder := extra/len(widths), extra%len(widths)
		for i := range widths {
			widths[i] += base
			if i < remainder {
				widths[i]++
			}
		}
	}
	return widths
}

// cellAt reports the element for one header, data, or footer cell. kind is 0
// for a header, 1 for a data row, and 2 for the footer.
func (t Table[T]) cellAt(kind, row, column int) Element {
	switch kind {
	case 0:
		return Text{Child: t.Columns[column].Title}
	case 1:
		return t.dataCell(row, column)
	default:
		if column < len(t.Footer) {
			return t.Footer[column]
		}
		return nil
	}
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

// cellsRow reports a row of cell elements into dst, reusing its backing array.
func (t Table[T]) cellsRow(kind, row int, dst []Element) []Element {
	if cap(dst) < len(t.Columns) {
		dst = make([]Element, len(t.Columns))
	}
	dst = dst[:len(t.Columns)]
	for column := range t.Columns {
		dst[column] = t.cellAt(kind, row, column)
	}
	return dst
}

// rowHeight reports the tallest cell in a row, at least one row. src selects
// the row: -1 is the header, -2 the footer, otherwise a data row index.
func (t Table[T]) rowHeight(src int, widths []int, env Env) int {
	height := 1
	for column, width := range widths {
		var cell Element
		switch src {
		case -1:
			if column < len(t.Columns) {
				cell = Text{Child: t.Columns[column].Title}
			}
		case -2:
			if column < len(t.Footer) {
				cell = t.Footer[column]
			}
		default:
			cell = t.dataCell(src, column)
		}
		if cell == nil {
			continue
		}
		size := cell.Measure(Constraints{MaxWidth: width, Env: env})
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
	if t.Style.Variant == TableVariantGrid {
		width += 2
	}
	headerHeight := t.rowHeight(-1, widths, c.Env)
	rowsHeight := 0
	for row := range t.Rows {
		rowsHeight += t.rowHeight(row, widths, c.Env)
	}
	footerHeight := 0
	if len(t.Footer) > 0 {
		footerHeight = t.rowHeight(-2, widths, c.Env)
	}
	height := headerHeight + rowsHeight + footerHeight
	switch t.Style.Variant {
	case TableVariantHorizontal:
		height = headerHeight + 1 + rowsHeight + len(t.Rows)
		if footerHeight > 0 {
			height += footerHeight + 1
		}
	case TableVariantGrid:
		height = 2 + headerHeight + 1 + rowsHeight
		if len(t.Rows) > 1 {
			height += len(t.Rows) - 1
		}
		if footerHeight > 0 {
			height += 1 + footerHeight
		}
	}
	if t.Width > 0 {
		width = t.Width
	}
	if t.Height > 0 {
		height = t.Height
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
	padding, separator, separatorWidth := t.resolveStyle()
	widths := t.columnWidths(env, size.Width)
	variant := t.Style.Variant
	tableWidth := (len(widths) - 1) * separatorWidth
	for _, columnWidth := range widths {
		tableWidth += columnWidth + 2*padding
	}
	if variant == TableVariantGrid {
		tableWidth += 2
	}
	if tableWidth > size.Width {
		tableWidth = size.Width
	}
	rowX, rowWidth := 0, size.Width
	if variant == TableVariantGrid {
		rowX, rowWidth = 1, max(tableWidth-2, 0)
	} else if variant == TableVariantHorizontal {
		rowWidth = tableWidth
	}
	borderStyle := style.Style{Fg: t.borderColor()}
	separatorColor := t.Style.SeparatorColor
	if variant == TableVariantGrid {
		separatorColor = t.borderColor()
	}
	rowY := 0
	var cellScratch []Element

	paintRule := func(text string) {
		if rowY >= size.Height {
			return
		}
		p.Text(0, rowY, text, borderStyle)
		rowY++
	}
	paintRow := func(src int, overlay style.Style, background style.Color, onClick func()) {
		if rowY >= size.Height {
			return
		}
		height := t.rowHeight(src, widths, env)
		height = min(height, size.Height-rowY)
		if height <= 0 {
			return
		}
		kind := 1
		if src == -1 {
			kind = 0
		} else if src == -2 {
			kind = 2
		}
		cellScratch = t.cellsRow(kind, src, cellScratch)
		cells := cellScratch
		cellScratch = nil
		row := Box{
			Style:    BoxStyle{Flex: StyleFlexRow, Background: background},
			Children: t.rowChildren(cells, widths, padding, separator, separatorColor, env),
			OnClick:  onClick,
		}
		previous := p.Overlay()
		p.SetOverlay(overlay)
		p.Child(tableRow{row}, Rect{X: rowX, Y: rowY, Width: rowWidth, Height: height})
		p.SetOverlay(previous)
		if variant == TableVariantGrid {
			for y := range height {
				p.Text(0, rowY+y, "│", borderStyle)
				p.Text(tableWidth-1, rowY+y, "│", borderStyle)
			}
		}
		rowY += height
	}

	headerOverlay := style.Style{
		Fg: t.Style.HeaderColor,
		Bg: t.Style.HeaderBackground,
	}
	if t.Style.HeaderBold {
		headerOverlay.Attrs |= style.Bold
	}
	paintHeader := func() {
		paintRow(-1, headerOverlay, t.Style.HeaderBackground, nil)
	}
	paintData := func(row int) {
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
		paintRow(row, overlay, background, onClick)
	}
	paintFooter := func() {
		overlay := style.Style{Fg: t.Style.FooterColor, Bg: t.Style.FooterBackground}
		paintRow(-2, overlay, t.Style.FooterBackground, nil)
	}

	switch variant {
	case TableVariantGrid:
		paintRule(gridRule(widths, padding, "┌", "┬", "┐"))
		paintHeader()
		paintRule(gridRule(widths, padding, "├", "┼", "┤"))
		for row := range t.Rows {
			paintData(row)
			if row < len(t.Rows)-1 {
				paintRule(gridRule(widths, padding, "├", "┼", "┤"))
			}
		}
		if len(t.Footer) > 0 {
			paintRule(gridRule(widths, padding, "├", "┼", "┤"))
			paintFooter()
		}
		paintRule(gridRule(widths, padding, "└", "┴", "┘"))
	case TableVariantHorizontal:
		paintHeader()
		paintRule(strings.Repeat("─", tableWidth))
		for row := range t.Rows {
			paintData(row)
			paintRule(strings.Repeat("─", tableWidth))
		}
		if len(t.Footer) > 0 {
			paintFooter()
			paintRule(strings.Repeat("─", tableWidth))
		}
	default:
		paintHeader()
		for row := range t.Rows {
			paintData(row)
		}
		if len(t.Footer) > 0 {
			paintFooter()
		}
	}
}

// gridRule builds one horizontal border line of a grid table, with junctions at
// the column edges.
func gridRule(widths []int, padding int, left, middle, right string) string {
	var line strings.Builder
	line.WriteString(left)
	for column, width := range widths {
		if column > 0 {
			line.WriteString(middle)
		}
		line.WriteString(strings.Repeat("─", max(width+2*padding, 0)))
	}
	line.WriteString(right)
	return line.String()
}

// rowChildren reports the cell boxes and separators of one row.
func (t Table[T]) rowChildren(cells []Element, widths []int, padding int, separator string, separatorColor style.Color, env Env) []Element {
	children := make([]Element, 0, len(widths)*2)
	for column, contentWidth := range widths {
		if column > 0 {
			children = append(children, tableSeparator{
				child: separator,
				style: TextStyle{Color: separatorColor},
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
		// The fixed width keeps a wrapped cell inside its column. Without it,
		// the cell box measures its child against the rest of the row and
		// grows past the column when the child's natural width is larger.
		box := Box{
			Style: BoxStyle{
				Width: contentWidth + 2*padding,
				Padding: StylePadding{
					Left:  padding + offset,
					Right: padding + max(contentWidth-offset-cellWidth, 0),
				},
			},
		}
		if cell != nil {
			box.Children = []Element{cell}
		}
		children = append(children, box)
	}
	return children
}

// tableSeparator paints the cell separator on every line of its rect, so a row
// that wraps keeps the column dividers down its full height.
type tableSeparator struct {
	child string
	style TextStyle
}

// Measure implements Element.
func (s tableSeparator) Measure(Constraints) Size {
	return Size{Width: StringWidth(s.child), Height: 1}
}

// Paint implements Element.
func (s tableSeparator) Paint(p *Painter) {
	size := p.Size()
	appearance := s.style.appearance()
	for y := range size.Height {
		p.Text(0, y, s.child, appearance)
	}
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
