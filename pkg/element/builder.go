package element

import "unicode/utf8"

// BuilderNodeID identifies one node in a Builder. IDs are stable until Reset,
// so a component can keep a handle between adding and painting children.
type BuilderNodeID int

// BuilderKind is the built-in element a flat node draws.
type BuilderKind uint8

// Built-in node kinds. BuilderKindCustom carries an Element supplied by the
// application; the other kinds are laid out without per-node Element values.
const (
	BuilderKindBox BuilderKind = iota
	BuilderKindText
	BuilderKindInput
	BuilderKindImage
	BuilderKindTable
	BuilderKindScrollView
	BuilderKindCustom
)

// BuilderBoxConfig is the reusable Box state stored in a flat node.
type BuilderBoxConfig struct {
	Style    BoxStyle
	OnPress  func()
	OnClick  func()
	OnSelect func(string)
	OnResize func(Size)
	Resize   ResizeEdges
}

// BuilderTextConfig is the reusable Text state stored in a flat node.
type BuilderTextConfig struct {
	Text     string
	Style    TextStyle
	OnPress  func()
	OnClick  func()
	OnSelect func(string)
	lines    []string
	fade     []bool
}

// BuilderInputConfig is the reusable Input state stored in a flat node.
type BuilderInputConfig struct{ Input Input }

// BuilderImageConfig is the reusable Image state stored in a flat node.
type BuilderImageConfig struct{ Image Image }

// BuilderTableConfig is the reusable Table state stored in a flat node.
type BuilderTableConfig struct {
	Columns  int
	Rows     int
	Selected int
	Style    TableStyle
	Width    int
	Height   int
	Resize   ResizeEdges
}

// ScrollOffsetValue reports the offset stored on a built-in ScrollView node.
func (c *BuilderScrollViewConfig) ScrollOffsetValue() int { return c.Offset }

// ScrollOffsetSet writes the clamped offset back to a built-in ScrollView node.
func (c *BuilderScrollViewConfig) ScrollOffsetSet(offset int) { c.Offset = offset }

// BuilderScrollViewConfig is the reusable ScrollView state stored in a flat node.
type BuilderScrollViewConfig struct {
	Style  ScrollStyle
	Offset int
	// measuredHeight caches the content height from the last measure at the
	// current width, so scrollbar hit testing does not remeasure every row.
	measuredHeight int
}

// BuilderNode is one node of a Builder. Nodes live in one contiguous slice;
// each node stores its built-in state without interface boxing or per-parent
// child slices. Reset clears the whole slice without dropping its capacity.
type BuilderNode struct {
	layoutSize  Size
	offset      Point
	firstChild  BuilderNodeID
	lastChild   BuilderNodeID
	nextSibling BuilderNodeID
	count       int
	kind        BuilderKind
	box         BuilderBoxConfig
	text        BuilderTextConfig
	input       BuilderInputConfig
	image       BuilderImageConfig
	table       BuilderTableConfig
	scroll      BuilderScrollViewConfig
	custom      Element
	tableCells  func(row, column int) Element
	tableFooter []Element
}

// Builder builds a tree of flat nodes and paints it as an Element. Reuse one
// Builder per component: Reset keeps the backing slices and clears every
// reference so rebuilding the same tree on every frame avoids allocations.
type Builder struct {
	nodes   []BuilderNode
	stack   []BuilderNodeID
	handles []BuilderRoot
	root    BuilderNodeID
	current BuilderNodeID
}

// NewBuilder returns an empty reusable builder with room for capacity nodes.
func NewBuilder(capacity int) *Builder {
	return &Builder{nodes: make([]BuilderNode, 0, max(capacity, 0))}
}

// Reset clears the tree while keeping the backing node storage. Every string,
// Element, and handler reference held by a node is cleared, so a large tree
// does not stay reachable through a reused Builder.
func (b *Builder) Reset() {
	for i := range b.nodes {
		b.nodes[i] = BuilderNode{}
	}
	b.nodes = b.nodes[:0]
	for i := range b.handles {
		b.handles[i] = BuilderRoot{}
	}
	b.handles = b.handles[:0]
	b.stack = b.stack[:0]
	b.root = 0
	b.current = 0
}

// add appends one node and returns its ID. Zero means "none", so the first
// real node has ID 1.
func (b *Builder) add(kind BuilderKind) BuilderNodeID {
	b.nodes = append(b.nodes, BuilderNode{kind: kind})
	id := BuilderNodeID(len(b.nodes))
	b.handles = append(b.handles, BuilderRoot{b: b, id: id})
	if b.current != 0 {
		parent := &b.nodes[b.current-1]
		if parent.count == 0 {
			parent.firstChild = id
		} else {
			b.nodes[parent.lastChild-1].nextSibling = id
		}
		parent.lastChild = id
		parent.count++
	} else if b.root == 0 {
		b.root = id
	}
	return id
}

// Root reports the root node as an Element. A builder with no nodes paints
// nothing.
func (b *Builder) Root() Element {
	if b == nil || b.root == 0 {
		return nil
	}
	return &b.handles[b.root-1]
}

// Element returns a handle for any node of the builder. Handles stay valid
// until Reset reuses the tree.
func (b *Builder) Element(id BuilderNodeID) Element {
	if b == nil || int(id) <= 0 || int(id) > len(b.handles) {
		return nil
	}
	return &b.handles[id-1]
}

// ScrollViewMarker implements Scrollable for built-in ScrollView handles.
func (r BuilderRoot) ScrollViewMarker() {
	if n := r.b.node(r.id); n != nil && n.kind == BuilderKindScrollView {
		return
	}
}

// ScrollBarDrag implements ScrollBarDraggable for built-in ScrollView handles.
// It uses the height cached by Measure instead of measuring the whole tree again.
func (r BuilderRoot) ScrollBarDrag(local Point, rect Rect, env Env, path []int) (func(Point) ScrollCommand, ScrollCommand, bool) {
	n := r.b.node(r.id)
	if n == nil || n.kind != BuilderKindScrollView {
		return nil, ScrollCommand{}, false
	}
	size := rect.Size()
	if size.Width <= 0 || size.Height <= 0 || local.Y < 0 || local.Y >= size.Height {
		return nil, ScrollCommand{}, false
	}
	bar := 0
	if n.scroll.Style.ScrollBarCustom.Paint != nil {
		bar = max(n.scroll.Style.ScrollBarCustom.Width, 1)
	} else {
		switch n.scroll.Style.ScrollBar {
		case ScrollBarThin, ScrollBarBox:
			bar = 1
		case ScrollBarRail:
			bar = 2
		}
	}
	if bar == 0 || local.X < size.Width-bar || local.X >= size.Width {
		return nil, ScrollCommand{}, false
	}
	width := size.Width - bar
	if width <= 0 || n.firstChild == 0 {
		return nil, ScrollCommand{}, false
	}
	contentHeight := max(n.scroll.measuredHeight, 1)
	if n.scroll.measuredHeight == 0 {
		contentHeight = max(r.b.measureBuilderBox(n.firstChild, Constraints{MaxWidth: width, Env: env}).Height, 1)
	}
	if contentHeight <= size.Height {
		return nil, ScrollCommand{}, false
	}
	view := ScrollView{Style: n.scroll.Style}
	fraction := view.scrollBarFraction(local.Y, size, contentHeight)
	command := ScrollCommand{Path: path, Fraction: fraction, UseFraction: true}
	drag := func(pointer Point) ScrollCommand {
		y := min(max(pointer.Y-rect.Y, 0), size.Height-1)
		return ScrollCommand{Path: path, Fraction: view.scrollBarFraction(y, size, contentHeight), UseFraction: true}
	}
	return drag, command, true
}

// BuilderRoot is the Element handle for one flat node.
type BuilderRoot struct {
	b  *Builder
	id BuilderNodeID
}

// Measure implements Element. It computes layouts for the node and its
// built-in descendants and caches them in the Builder. Custom compatibility
// nodes are measured through their own Element implementation.
func (r BuilderRoot) Measure(c Constraints) Size {
	return r.b.measureNode(r.id, c)
}

// Paint implements Element. Built-in descendants are painted from the layout
// stored by Measure without calling Measure again.
func (r BuilderRoot) Paint(p *Painter) {
	r.b.paintNode(r.id, p)
}

// BuiltinInput exposes the built-in Input state of an input node so the engine
// can route focus, keys, and caret damage to it; BuilderRoot is the Element the
// painted node carries instead of element.Input.
func (r BuilderRoot) BuiltinInput() (Input, bool) {
	n := r.b.node(r.id)
	if n == nil || n.kind != BuilderKindInput {
		return Input{}, false
	}
	return n.input.Input, true
}

// SetBuiltinInput writes the edited input state back to a Builder's flat node.
// BuilderRoot is the painted Element, so edits cannot be stored on it directly.
func (r BuilderRoot) SetBuiltinInput(field Input) {
	if n := r.b.node(r.id); n != nil && n.kind == BuilderKindInput {
		n.input.Input = field
	}
}

// onPress implements Pressable for built-in Box and Text nodes.
func (r BuilderRoot) onPress() func() {
	n := r.b.node(r.id)
	if n == nil {
		return nil
	}
	switch n.kind {
	case BuilderKindBox:
		return n.box.OnPress
	case BuilderKindText:
		return n.text.OnPress
	}
	return nil
}

// onClick implements Clickable for built-in Box and Text nodes.
func (r BuilderRoot) onClick() func() {
	n := r.b.node(r.id)
	if n == nil {
		return nil
	}
	switch n.kind {
	case BuilderKindBox:
		return n.box.OnClick
	case BuilderKindText:
		return n.text.OnClick
	case BuilderKindInput:
		return n.input.Input.OnClick
	}
	return nil
}

// onSelect implements Selectable for built-in Box and Text nodes.
func (r BuilderRoot) onSelect() func(string) {
	n := r.b.node(r.id)
	if n == nil {
		return nil
	}
	switch n.kind {
	case BuilderKindBox:
		return n.box.OnSelect
	case BuilderKindText:
		return n.text.OnSelect
	}
	return nil
}

// ResizeHandle implements Resizable for built-in Box and Table nodes.
func (r BuilderRoot) ResizeHandle() (func(Size), ResizeEdges) {
	n := r.b.node(r.id)
	if n == nil {
		return nil, 0
	}
	if n.kind == BuilderKindBox {
		return n.box.OnResize, n.box.Resize
	}
	if n.kind == BuilderKindTable {
		return nil, n.table.Resize
	}
	return nil, 0
}

// BlocksInput implements InputBlocker for custom compatibility nodes.
func (r BuilderRoot) BlocksInput() bool {
	if n := r.b.node(r.id); n != nil && n.kind == BuilderKindCustom {
		blocker, ok := n.custom.(InputBlocker)
		return ok && blocker.BlocksInput()
	}
	return false
}

// OpenBox opens a built-in Box container and returns its ID. Children added
// before Close belong to the box.
func (b *Builder) OpenBox(style BoxStyle) BuilderNodeID {
	id := b.add(BuilderKindBox)
	b.nodes[id-1].box.Style = style
	b.stack = append(b.stack, id)
	b.current = id
	return id
}

// SetBoxHandlers installs pointer callbacks on a built-in Box node.
func (b *Builder) SetBoxHandlers(id BuilderNodeID, onPress, onClick func(), onSelect func(string), onResize func(Size), resize ResizeEdges) {
	n := b.node(id)
	if n == nil || n.kind != BuilderKindBox {
		return
	}
	n.box.OnPress = onPress
	n.box.OnClick = onClick
	n.box.OnSelect = onSelect
	n.box.OnResize = onResize
	n.box.Resize = resize
}

// OpenScrollView opens a built-in ScrollView container and returns its ID.
func (b *Builder) OpenScrollView(style ScrollStyle, offset int) BuilderNodeID {
	id := b.add(BuilderKindScrollView)
	n := &b.nodes[id-1]
	n.scroll.Style = style
	n.scroll.Offset = offset
	b.stack = append(b.stack, id)
	b.current = id
	return id
}

// Close ends the innermost open container. Closing with no open container is a
// no-op.
func (b *Builder) Close() {
	if len(b.stack) == 0 {
		return
	}
	b.stack = b.stack[:len(b.stack)-1]
	if len(b.stack) == 0 {
		b.current = 0
		return
	}
	b.current = b.stack[len(b.stack)-1]
}

// AddText appends a built-in Text leaf and returns its ID.
func (b *Builder) AddText(config BuilderTextConfig) BuilderNodeID {
	id := b.add(BuilderKindText)
	b.nodes[id-1].text = config
	return id
}

// AddInput appends a built-in Input leaf and returns its ID.
func (b *Builder) AddInput(config BuilderInputConfig) BuilderNodeID {
	id := b.add(BuilderKindInput)
	b.nodes[id-1].input = config
	return id
}

// AddImage appends a built-in Image leaf and returns its ID.
func (b *Builder) AddImage(config BuilderImageConfig) BuilderNodeID {
	id := b.add(BuilderKindImage)
	b.nodes[id-1].image = config
	return id
}

// AddCustom appends an Element as a compatibility node and returns its ID.
// Custom nodes keep their own Measure and Paint behavior.
func (b *Builder) AddCustom(child Element) BuilderNodeID {
	id := b.add(BuilderKindCustom)
	b.nodes[id-1].custom = child
	return id
}

// AddSubtree appends another Builder's root as a compatibility node and
// returns its ID. The subtree uses its own Builder's Measure and Paint.
func (b *Builder) AddSubtree(child *Builder) BuilderNodeID {
	if child == nil {
		return 0
	}
	return b.AddCustom(child.Root())
}

// AddTable appends a built-in Table description. cells returns the cell Element
// for one row and column; the callback avoids materializing a row slice.
func (b *Builder) AddTable(config BuilderTableConfig, cells func(row, column int) Element, footer []Element) BuilderNodeID {
	id := b.add(BuilderKindTable)
	n := &b.nodes[id-1]
	n.table = config
	n.tableCells = cells
	n.tableFooter = footer
	return id
}

// WrapTable routes a flat Table node through the full Table element path. Use
// it for tables whose cells wrap; the flat layout otherwise measures one line
// per cell and would be wrong. The returned handle paints and measures the
// existing node through Table's implementation.
func (b *Builder) WrapTable[T any](id BuilderNodeID, table Table[T]) bool {
	n := b.node(id)
	if n == nil || n.kind != BuilderKindTable {
		return false
	}
	n.custom = table
	return true
}

// AddTableTyped appends a typed Table as a built-in node. Cells are read from
// the typed table's columns when the table is measured and painted.
func (b *Builder) AddTableTyped[T any](table Table[T]) BuilderNodeID {
	config := BuilderTableConfig{
		Columns:  len(table.Columns),
		Rows:     len(table.Rows),
		Selected: table.Selected,
		Style:    table.Style,
		Width:    table.Width,
		Height:   table.Height,
		Resize:   table.Resize,
	}
	return b.AddTable(config, func(row, column int) Element {
		return table.dataCell(row, column)
	}, table.Footer)
}

func (b *Builder) node(id BuilderNodeID) *BuilderNode {
	if b == nil || int(id) <= 0 || int(id) > len(b.nodes) {
		return nil
	}
	return &b.nodes[id-1]
}

// eachChild visits the children of id in order. The callback must not mutate
// the builder while it runs.
func (b *Builder) eachChild(id BuilderNodeID, visit func(BuilderNodeID)) {
	child := b.node(id).firstChild
	for child != 0 {
		visit(child)
		child = b.nodes[child-1].nextSibling
	}
}

// textElement converts a reusable text config to the Text element used by
// measure and fallback paths.
func (c *BuilderTextConfig) textElement() Text {
	return Text{
		Child:    c.Text,
		Style:    c.Style,
		OnPress:  c.OnPress,
		OnClick:  c.OnClick,
		OnSelect: c.OnSelect,
	}
}

// measureNode lays out one node and caches its size. Built-in children are
// measured once in this pass.
func (b *Builder) measureNode(id BuilderNodeID, c Constraints) Size {
	n := b.node(id)
	if n == nil {
		return Size{}
	}
	var size Size
	switch n.kind {
	case BuilderKindText:
		size = b.measureBuilderText(&n.text, c)
	case BuilderKindInput:
		size = n.input.Input.Measure(c)
	case BuilderKindImage:
		size = n.image.Image.Measure(c)
	case BuilderKindCustom:
		if n.custom != nil {
			size = n.custom.Measure(c)
		}
	case BuilderKindTable:
		size = b.measureBuilderTable(id, c)
	case BuilderKindScrollView:
		size = b.measureBuilderScrollView(id, c)
	default:
		size = b.measureBuilderBox(id, c)
	}
	b.nodes[id-1].layoutSize = size
	return size
}

// measureBuilderText reports the size of a built-in Text node. The simple
// single-line path avoids a wrapping allocation; other layouts use the same
// wrapping implementation as Text.Measure.
func (b *Builder) measureBuilderText(c *BuilderTextConfig, cons Constraints) Size {
	if c.Style.Wrap == (WrapStyle{}) && singleLineText(c.Text, cons.MaxWidth) {
		size := Size{Width: utf8.RuneCountInString(c.Text), Height: 1}
		if cons.MaxWidth > 0 {
			size.Width = min(size.Width, cons.MaxWidth)
		}
		if cons.MaxHeight > 0 {
			size.Height = min(size.Height, cons.MaxHeight)
		}
		return size
	}
	lines, _ := c.layout(cons.Env.layout, cons.MaxWidth)
	width := 0
	for _, line := range lines {
		width = max(width, StringWidth(line))
	}
	size := Size{Width: width, Height: len(lines)}
	if cons.MaxWidth > 0 {
		size.Width = min(size.Width, cons.MaxWidth)
	}
	if cons.MaxHeight > 0 {
		size.Height = min(size.Height, cons.MaxHeight)
	}
	return size
}

// measureBuilderBox mirrors Box.Measure while storing child sizes in flat
// nodes, so Paint consumes those results without measuring again.
func (b *Builder) measureBuilderBox(id BuilderNodeID, c Constraints) Size {
	n := b.node(id)
	style := n.box.Style
	row := style.Flex == StyleFlexRow
	borderWidth, borderHeight := borderChrome(style.Border)
	chromeWidth := style.Padding.Horizontal() + borderWidth
	chromeHeight := style.Padding.Vertical() + borderHeight
	marginWidth, marginHeight := style.Margin.Horizontal(), style.Margin.Vertical()
	outerWidth, outerHeight := c.MaxWidth, c.MaxHeight
	if style.Width > 0 && (outerWidth <= 0 || style.Width+marginWidth < outerWidth) {
		outerWidth = style.Width + marginWidth
	}
	if style.Height > 0 && (outerHeight <= 0 || style.Height+marginHeight < outerHeight) {
		outerHeight = style.Height + marginHeight
	}
	inner := Constraints{MaxWidth: outerWidth, MaxHeight: outerHeight, Env: c.Env}
	if outerWidth > 0 {
		inner.MaxWidth = max(outerWidth-marginWidth-chromeWidth, 1)
	}
	if outerHeight > 0 {
		inner.MaxHeight = max(outerHeight-marginHeight-chromeHeight, 1)
	}
	var width, height int
	gap := max(style.Gap, 0)
	first := true
	for child := n.firstChild; child != 0; child = b.nodes[child-1].nextSibling {
		constraints := inner
		if row {
			if inner.MaxWidth > 0 {
				constraints.MaxWidth = max(inner.MaxWidth-width, 1)
			}
		} else if inner.MaxHeight > 0 {
			constraints.MaxHeight = max(inner.MaxHeight-height, 1)
		}
		size := b.measureNode(child, constraints)
		if !first {
			if row {
				width += gap
			} else {
				height += gap
			}
		}
		first = false
		if row {
			width += size.Width
			height = max(height, size.Height)
		} else {
			height += size.Height
			width = max(width, size.Width)
		}
	}
	size := Size{Width: width + chromeWidth + marginWidth, Height: height + chromeHeight + marginHeight}
	if style.Width > 0 {
		size.Width = style.Width + marginWidth
	}
	if style.Height > 0 {
		size.Height = style.Height + marginHeight
	}
	if c.MaxWidth > 0 {
		size.Width = min(size.Width, c.MaxWidth)
	}
	if c.MaxHeight > 0 {
		size.Height = min(size.Height, c.MaxHeight)
	}
	return size
}

func (b *Builder) measureBuilderTable(id BuilderNodeID, c Constraints) Size {
	n := b.node(id)
	if n.table.Columns == 0 {
		return Size{}
	}
	if n.custom != nil {
		return n.custom.Measure(c)
	}
	config := n.table
	separatorWidth := 1
	if config.Style.Variant != TableVariantGrid && config.Style.Variant != TableVariantFramed && config.Style.Separator != "" {
		separatorWidth = max(StringWidth(config.Style.Separator), 1)
	}
	padding := config.Style.Padding
	if padding == 0 {
		padding = 1
	} else {
		padding = max(padding, 0)
	}
	width := (config.Columns-1)*separatorWidth + config.Columns*2*padding
	for column := 0; column < config.Columns; column++ {
		columnWidth := 1
		for row := 0; row < config.Rows && n.tableCells != nil; row++ {
			if cell := n.tableCells(row, column); cell != nil {
				columnWidth = max(columnWidth, cell.Measure(Constraints{Env: c.Env}).Width)
			}
		}
		width += columnWidth
	}
	if config.Style.framed() {
		width += 2
	}
	height := 1 + config.Rows
	if len(n.tableFooter) > 0 {
		height++
	}
	switch config.Style.Variant {
	case TableVariantHorizontal:
		height = 1 + 1 + config.Rows
		if len(n.tableFooter) > 0 {
			height += 2
		}
	case TableVariantGrid:
		height = 2 + 1 + config.Rows + max(config.Rows-1, 0)
		if len(n.tableFooter) > 0 {
			height += 2
		}
	case TableVariantFramed:
		height = 2 + 1 + config.Rows
		if len(n.tableFooter) > 0 {
			height += 2
		}
	}
	if config.Width > 0 {
		width = config.Width
	}
	if config.Height > 0 {
		height = config.Height
	}
	if c.MaxWidth > 0 {
		width = min(width, c.MaxWidth)
	}
	if c.MaxHeight > 0 {
		height = min(height, c.MaxHeight)
	}
	return Size{Width: width, Height: height}
}

func (b *Builder) measureBuilderScrollView(id BuilderNodeID, c Constraints) Size {
	n := b.node(id)
	if n.custom != nil {
		return n.custom.Measure(c)
	}
	style := n.scroll.Style
	availableWidth := c.MaxWidth
	if style.Width > 0 && (availableWidth <= 0 || style.Width < availableWidth) {
		availableWidth = style.Width
	}
	var child Size
	b.eachChild(id, func(childID BuilderNodeID) {
		size := b.measureNode(childID, Constraints{MaxWidth: availableWidth, Env: c.Env})
		child.Width = max(child.Width, size.Width)
		child.Height = max(child.Height, size.Height)
	})
	width := availableWidth
	if style.Width > 0 {
		width = style.Width
	} else if width <= 0 {
		width = child.Width
	}
	if c.MaxWidth > 0 {
		width = min(width, c.MaxWidth)
	}
	n.scroll.measuredHeight = child.Height
	height := child.Height
	if style.Height > 0 {
		height = style.Height
	} else if !style.ShrinkWrap && c.MaxHeight > 0 {
		height = c.MaxHeight
	}
	if c.MaxHeight > 0 {
		height = min(height, c.MaxHeight)
	}
	return Size{Width: max(width, 0), Height: max(height, 0)}
}
