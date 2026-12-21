package element

import (
	"strings"

	"github.com/bluespada/ranch/pkg/style"
)

// TableAlign places a cell inside its column.
type TableAlign uint8

// Cell alignments. TableAlignLeft is the zero value.
const (
	TableAlignLeft TableAlign = iota
	TableAlignRight
	TableAlignCenter
)

// Cell alignment shorthands.
const (
	AlignLeft  = TableAlignLeft
	AlignRight = TableAlignRight
)

// Column describes one column of a Table. T is the row type.
type Column[T any] struct {
	// Title is the header text and the column's default width.
	Title string
	// Width fixes the content width when positive. Zero fits the widest cell.
	Width int
	// Align places a cell inside the column.
	Align TableAlign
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
	// TableVariantFramed draws an outer border, vertical column separators,
	// and a rule under the header. Data rows have no rules between them, so
	// dense reports stay compact.
	TableVariantFramed
)

// framed reports whether the variant draws an outer border and column
// separators.
func (s TableStyle) framed() bool {
	return s.Variant == TableVariantGrid || s.Variant == TableVariantFramed
}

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
	// RowHeight fixes each data row's extent in cells. Zero measures rows on
	// demand, which builds every row's cells to compute the scroll extent.
	RowHeight int
	// OnResize runs while the pointer drags an enabled edge of the table. It
	// receives the resolved size of the table. The application owns Width and
	// Height and renders the next frame with them.
	OnResize func(size Size)
	// Resize selects which edges the pointer can drag. Zero disables resizing.
	Resize ResizeEdges
	// Scroll lays out the data rows as a scrollable viewport. The header and
	// footer stay fixed. Zero uses an unsized view with no bar.
	Scroll ScrollStyle
	// Offset is the optional data-row scroll position. A nil store lets the engine
	// retain the offset by painted path.
	Offset IntStore
}

// ScrollViewMarker marks the table as a scrollable element for wheel routing.
func (t Table[T]) ScrollViewMarker() {}

// ScrollOffsetValue reports the application-owned offset.
func (t Table[T]) ScrollOffsetValue() int {
	if t.Offset == nil {
		return 0
	}
	return t.Offset.Get()
}

// ScrollOffsetSet writes the application-owned offset.
func (t Table[T]) ScrollOffsetSet(offset int) {
	if t.Offset != nil {
		t.Offset.Set(offset)
	}
}

// HasScrollOffsetStore reports whether the table has an application-owned offset.
func (t Table[T]) HasScrollOffsetStore() bool { return t.Offset != nil }

// ScrollTargetPath reports the painted path of the table's inner scroll view.
// The header row paints first, so the scroll view is child 1.
func (t Table[T]) ScrollTargetPath(path []int) []int {
	return append(append([]int(nil), path...), 1)
}

// ScrollExtent reports the content extent and viewport for scrollbar mapping.
func (t Table[T]) ScrollExtent(size Size, env Env) (int, int) {
	sample := t.sampleRows()
	rows := newTableRows(t, t.columnWidths(env, size.Width, sample), env, 0, size.Width, size.Width, 0, "", style.Default)
	return rows.Extent(), ScrollView{Style: t.Scroll}.ViewportSize(size)
}

// sampleRows reports the rows Measure, Paint, and ScrollExtent measure widths
// from: the first Scroll.Height+1 rows when scrolling is sized.
func (t Table[T]) sampleRows() []T {
	limit := t.scrollSampleLimit()
	if limit <= 0 {
		return t.Rows
	}
	return t.Rows[:min(len(t.Rows), limit+1)]
}

// scrollSampleLimit reports the row sample used by Measure and Paint.
func (t Table[T]) scrollSampleLimit() int {
	limit := t.Scroll.Height
	if t.Height > 0 && (limit <= 0 || t.Height < limit) {
		limit = t.Height
	}
	return max(limit, 0)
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
	if t.Style.framed() {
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
func (t Table[T]) columnWidths(env Env, maxWidth int, rows []T) []int {
	if t.Width > 0 && (maxWidth <= 0 || t.Width < maxWidth) {
		maxWidth = t.Width
	}
	if maxWidth > 0 && t.Style.framed() {
		maxWidth = max(maxWidth-2, 1)
	}
	widths := make([]int, len(t.Columns))
	for i, column := range t.Columns {
		width := column.Width
		if width <= 0 {
			width = StringWidth(column.Title)
			for row, value := range rows {
				cell := t.Columns[i].Cell
				if cell == nil {
					continue
				}
				width = max(width, cell(value, row).Measure(Constraints{Env: env}).Width)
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
// the row: -1 is the header, -2 the footer, otherwise a data row index. When
// RowHeight is fixed, data rows use it instead of building their cells.
func (t Table[T]) rowHeight(src int, widths []int, env Env) int {
	if src >= 0 && t.RowHeight > 0 {
		return t.RowHeight
	}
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

// rowRule reports the trailing rule painted after data row i. A data row paints
// a rule only when another data row follows; Table.Paint paints the header,
// footer, and bottom rules.
func (t Table[T]) rowRule(i int) int {
	if i >= len(t.Rows)-1 || (t.Style.Variant != TableVariantHorizontal && t.Style.Variant != TableVariantGrid) {
		return 0
	}
	return 1
}

// Measure implements Element. The width is every column plus its padding and the
// separators, shrunk to the parent width. The height is the header, every row,
// and the footer.
func (t Table[T]) Measure(c Constraints) Size {
	if len(t.Columns) == 0 {
		return Size{}
	}
	padding, _, separatorWidth := t.resolveStyle()
	sampleRows := t.sampleRows()
	widths := t.columnWidths(c.Env, c.MaxWidth, sampleRows)
	width := (len(widths) - 1) * separatorWidth
	for _, columnWidth := range widths {
		width += columnWidth + 2*padding
	}
	if t.Style.framed() {
		width += 2
	}
	headerHeight := t.rowHeight(-1, widths, c.Env)
	footerHeight := 0
	if len(t.Footer) > 0 {
		footerHeight = t.rowHeight(-2, widths, c.Env)
	}
	rowsHeight := 0
	for row := range sampleRows {
		rowsHeight += t.rowHeight(row, widths, c.Env) + t.rowRule(row)
	}
	if len(sampleRows) < len(t.Rows) {
		rowsHeight += (len(t.Rows) - len(sampleRows)) * max(1, rowsHeight/max(len(sampleRows), 1))
	}
	frame := headerHeight + footerHeight
	switch t.Style.Variant {
	case TableVariantHorizontal:
		frame += 2 // header rule and bottom rule
		if footerHeight > 0 {
			frame++ // rule above the footer
		}
	case TableVariantGrid, TableVariantFramed:
		frame += 3 // top border, header rule, and bottom border
		if footerHeight > 0 {
			frame++ // rule above the footer
		}
	}
	height := frame + rowsHeight
	if t.Width > 0 {
		width = t.Width
	}
	if t.Height > 0 {
		height = t.Height
	}
	if t.Scroll.Height > 0 && height-frame > t.Scroll.Height {
		height = frame + t.Scroll.Height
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
	widths := t.columnWidths(env, size.Width, t.sampleRows())
	variant := t.Style.Variant
	tableWidth := (len(widths) - 1) * separatorWidth
	for _, columnWidth := range widths {
		tableWidth += columnWidth + 2*padding
	}
	if t.Style.framed() {
		tableWidth += 2
	}
	if tableWidth > size.Width {
		tableWidth = size.Width
	}
	rowX, rowWidth := 0, size.Width
	if t.Style.framed() {
		rowX, rowWidth = 1, max(tableWidth-2, 0)
	} else if variant == TableVariantHorizontal {
		rowWidth = tableWidth
	}
	borderStyle := style.Style{Fg: t.borderColor()}
	separatorColor := t.Style.SeparatorColor
	if t.Style.framed() {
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
		previous := p.Advanced().Overlay()
		p.Advanced().SetOverlay(overlay)
		p.Child(tableRow{row}, Rect{X: rowX, Y: rowY, Width: rowWidth, Height: height})
		p.Advanced().SetOverlay(previous)
		if t.Style.framed() {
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
	paintFooter := func() {
		overlay := style.Style{Fg: t.Style.FooterColor, Bg: t.Style.FooterBackground}
		paintRow(-2, overlay, t.Style.FooterBackground, nil)
	}

	if t.Style.framed() {
		paintRule(gridRule(widths, padding, "┌", "┬", "┐"))
	}
	paintHeader()
	if t.Style.framed() {
		paintRule(gridRule(widths, padding, "├", "┼", "┤"))
	} else if variant == TableVariantHorizontal {
		paintRule(strings.Repeat("─", tableWidth))
	}

	scrollStyle := t.Scroll
	if scrollStyle.Width <= 0 {
		scrollStyle.Width = size.Width
	}
	footerHeight := 0
	if len(t.Footer) > 0 {
		footerHeight = t.rowHeight(-2, widths, env)
	}
	frame := rowY + footerHeight
	switch variant {
	case TableVariantHorizontal:
		frame++ // bottom rule
		if len(t.Footer) > 0 {
			frame++ // rule above the footer
		}
	case TableVariantGrid, TableVariantFramed:
		if len(t.Footer) > 0 {
			frame++ // rule above the footer
		}
		frame++ // bottom border
	}
	scrollHeight := max(size.Height-frame, 0)
	if scrollStyle.Height > 0 {
		scrollHeight = min(scrollHeight, scrollStyle.Height)
	}
	if scrollHeight > 0 && len(t.Rows) > 0 {
		rows := newTableRows(t, widths, env, rowX, rowWidth, tableWidth, padding, separator, separatorColor)
		if scrollStyle.Height <= 0 || scrollHeight < scrollStyle.Height {
			scrollStyle.Height = scrollHeight
		}
		view := ScrollView{Style: scrollStyle, Child: rows, Store: AsScrollOffsetStore(t.Offset)}
		p.Child(view, Rect{Y: rowY, Width: size.Width, Height: scrollHeight})
		rowY += scrollHeight
	}

	switch variant {
	case TableVariantGrid, TableVariantFramed:
		if len(t.Footer) > 0 {
			paintRule(gridRule(widths, padding, "├", "┼", "┤"))
			paintFooter()
		}
		paintRule(gridRule(widths, padding, "└", "┴", "┘"))
	case TableVariantHorizontal:
		if len(t.Footer) > 0 {
			paintRule(strings.Repeat("─", tableWidth))
			paintFooter()
		}
		paintRule(strings.Repeat("─", tableWidth))
	default:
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
		case TableAlignRight:
			offset = max(contentWidth-cellWidth, 0)
		case TableAlignCenter:
			offset = max(contentWidth-cellWidth, 0) / 2
		}
		// The fixed width keeps a wrapped cell inside its column. Without it,
		// the cell box measures its child against the rest of the row and
		// grows past the column when the child's natural width is larger.
		box := Box{
			Style: BoxStyle{
				Width: contentWidth + 2*padding,
				Padding: Padding{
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
