package element

import (
	"unicode/utf8"

	"github.com/bluespada/ranch/pkg/style"
)

// The flat built-in paint path mirrors the existing Box and Text
// implementations without allocating a Box, child slice, or Text value per
// node. Complex built-ins (Table, ScrollView, Image, Input) use their existing
// Element implementations as a clean fallback.

// paintNode paints one built-in node from the layout stored by Measure.
func (b *Builder) paintNode(id BuilderNodeID, p *Painter) {
	n := b.node(id)
	if n == nil {
		return
	}
	switch n.kind {
	case BuilderKindBox:
		paintBuilderBox(b, id, p)
	case BuilderKindText:
		paintBuilderText(&n.text, p)
	case BuilderKindInput:
		n.input.Input.Paint(p)
	case BuilderKindImage:
		n.image.Image.Paint(p)
	case BuilderKindCustom:
		if n.custom != nil {
			n.custom.Paint(p)
		}
	case BuilderKindTable:
		b.paintBuilderTable(id, p)
	case BuilderKindScrollView:
		b.paintBuilderScrollView(id, p)
	}
}

func paintBuilderText(c *BuilderTextConfig, p *Painter) {
	size := p.Size()
	appearance := c.Style.appearance()
	wrap := c.wrapStyle()
	if wrap == (WrapStyle{}) && size.Height > 0 && singleLineText(c.Text, size.Width) {
		offset := c.Style.Alignment.horizontalOffset(len(c.Text), size.Width)
		p.Text(offset, 0, c.Text, appearance)
		return
	}
	lines, fade := c.layout(p.Env().layout, size.Width)
	for i, line := range lines {
		if i >= size.Height {
			return
		}
		offset := c.Style.Alignment.horizontalOffset(StringWidth(line), size.Width)
		if i < len(fade) && fade[i] {
			paintFade(p, offset, i, line, appearance)
			continue
		}
		p.Text(offset, i, line, appearance)
	}
}

// wrapStyle merges the direct text fields over the style wrap settings.
func (c *BuilderTextConfig) wrapStyle() WrapStyle {
	wrap := c.Style.Wrap
	if c.Overflow != TextOverflowWrap {
		wrap.Overflow = c.Overflow
	}
	if c.MaxLine > 0 {
		wrap.MaxLine = c.MaxLine
	}
	if c.SoftWrap {
		wrap.SoftWrap = true
	}
	return wrap
}

// layout returns the visible lines of built-in Text, reusing c's scratch
// slices across frames.
func (c *BuilderTextConfig) layout(cache *LayoutCache, width int) ([]string, []bool) {
	wrap := c.wrapStyle()
	if wrap == (WrapStyle{}) {
		if cache == nil {
			return WrapText(c.Text, width), nil
		}
		entry := wrapLayout(cache, c.Text, width)
		return entry.lines, nil
	}
	c.lines = c.lines[:0]
	c.fade = c.fade[:0]
	if wrap.Overflow == TextOverflowWrap || wrap.SoftWrap {
		appendWrapText(&c.lines, c.Text, width)
		for range c.lines {
			c.fade = append(c.fade, false)
		}
	} else {
		for start := 0; start <= len(c.Text); {
			end := start
			for end < len(c.Text) && c.Text[end] != '\n' {
				end++
			}
			clipped, marked := clipLine(c.Text[start:end], width, wrap.Overflow)
			c.lines = append(c.lines, clipped)
			c.fade = append(c.fade, marked)
			if end == len(c.Text) {
				break
			}
			start = end + 1
		}
	}
	if wrap.MaxLine > 0 && len(c.lines) > wrap.MaxLine {
		c.lines = c.lines[:wrap.MaxLine]
		c.fade = c.fade[:wrap.MaxLine]
		if len(c.lines) > 0 {
			last := len(c.lines) - 1
			c.lines[last], c.fade[last] = markOverflow(c.lines[last], width, wrap.Overflow)
		}
	}
	return c.lines, c.fade
}

// appendWrapText appends wrapped paragraphs into dst, reusing its backing
// array. It matches WrapText's handling of newlines and wide runes.
func appendWrapText(dst *[]string, s string, width int) {
	if s == "" {
		return
	}
	for start := 0; start <= len(s); {
		end := start
		for end < len(s) && s[end] != '\n' {
			end++
		}
		*dst = appendParagraphInto(*dst, s[start:end], width)
		if end == len(s) {
			return
		}
		start = end + 1
	}
}

func appendParagraphInto(lines []string, paragraph string, width int) []string {
	if width <= 0 {
		return append(lines, paragraph)
	}
	if paragraph == "" {
		return append(lines, "")
	}
	if isPlainASCII(paragraph) {
		return appendParagraphASCIIInto(lines, paragraph, width)
	}
	line := make([]byte, 0, min(width, len(paragraph))+1)
	lineWidth := 0
	paragraphLines := 0
	flush := func() {
		lines = append(lines, string(line))
		line = line[:0]
		lineWidth = 0
		paragraphLines++
	}
	i := 0
	for i < len(paragraph) {
		for i < len(paragraph) {
			cluster, rest, _ := nextCluster(paragraph[i:])
			if !isWrapSpaceCluster(cluster) {
				break
			}
			i = len(paragraph) - len(rest)
		}
		if i >= len(paragraph) {
			break
		}
		wordStart := i
		wordWidth := 0
		for i < len(paragraph) {
			cluster, rest, w := nextCluster(paragraph[i:])
			if isWrapSpaceCluster(cluster) {
				break
			}
			wordWidth += w
			i = len(paragraph) - len(rest)
		}
		if lineWidth > 0 && lineWidth+1+wordWidth > width {
			flush()
		}
		if lineWidth > 0 {
			line = append(line, ' ')
			lineWidth++
		}
		for j := wordStart; j < i; {
			cluster, rest, w := nextCluster(paragraph[j:])
			j = len(paragraph) - len(rest)
			if w == 0 {
				if first, _ := utf8.DecodeRuneInString(cluster); first >= utf8.RuneSelf {
					line = append(line, cluster...)
				}
				continue
			}
			if lineWidth+w > width {
				flush()
			}
			line = append(line, cluster...)
			lineWidth += w
		}
	}
	if lineWidth > 0 || paragraphLines == 0 {
		flush()
	}
	return lines
}

// isWrapSpaceCluster reports whether cluster is one wrap space rune, the
// separator words break on.
func isWrapSpaceCluster(cluster string) bool {
	r, size := utf8.DecodeRuneInString(cluster)
	return size == len(cluster) && isWrapSpace(r)
}

func appendParagraphASCIIInto(lines []string, paragraph string, width int) []string {
	line := make([]byte, 0, min(width, len(paragraph))+1)
	lineWidth := 0
	paragraphLines := 0
	flush := func() {
		lines = append(lines, string(line))
		line = line[:0]
		lineWidth = 0
		paragraphLines++
	}
	i := 0
	for i < len(paragraph) {
		for i < len(paragraph) && paragraph[i] == ' ' {
			i++
		}
		if i >= len(paragraph) {
			break
		}
		wordStart := i
		for i < len(paragraph) && paragraph[i] != ' ' {
			i++
		}
		if lineWidth > 0 && lineWidth+1+(i-wordStart) > width {
			flush()
		}
		if lineWidth > 0 {
			line = append(line, ' ')
			lineWidth++
		}
		for j := wordStart; j < i; j++ {
			if lineWidth+1 > width {
				flush()
			}
			line = append(line, paragraph[j])
			lineWidth++
		}
	}
	if lineWidth > 0 || paragraphLines == 0 {
		flush()
	}
	return lines
}

func paintBuilderBox(b *Builder, id BuilderNodeID, p *Painter) {
	n := b.node(id)
	paintBuilderChrome(p, n.box.Style)
	inner := builderInnerRect(p.Size(), n.box.Style)
	if inner.Width <= 0 || inner.Height <= 0 || n.count == 0 {
		return
	}
	row := n.box.Style.Flex == StyleFlexRow
	mainAvailable, crossAvailable := inner.Height, inner.Width
	if row {
		mainAvailable, crossAvailable = inner.Width, inner.Height
	}
	gap := max(n.box.Style.Gap, 0)
	align := n.box.Style.crossAlign()
	used := 0
	first := true
	b.eachChild(id, func(child BuilderNodeID) {
		if !first {
			used += gap
		}
		first = false
		size := b.nodes[child-1].layoutSize
		if row {
			used += size.Width
		} else {
			used += size.Height
		}
	})
	extra := max(mainAvailable-used, 0)
	start, gapExtra := 0, 0
	switch n.box.Style.Justify {
	case JustifyCenter:
		start = extra / 2
	case JustifyEnd:
		start = extra
	case JustifySpaceBetween:
		if n.count > 1 {
			gapExtra = extra / (n.count - 1)
		}
	}
	cursor := start
	child := n.firstChild
	for child != 0 {
		size := b.nodes[child-1].layoutSize
		rect := boxChildRect(row, inner, crossAvailable, align, size, cursor)
		b.nodes[child-1].offset = Point{X: rect.X, Y: rect.Y}
		b.paintChild(child, rect, p)
		if row {
			cursor += size.Width
		} else {
			cursor += size.Height
		}
		cursor += gap + gapExtra
		child = b.nodes[child-1].nextSibling
	}
}

// paintBuilderChrome paints a built-in Box's background and border without
// allocating a Box or child slice.
func paintBuilderChrome(p *Painter, style BoxStyle) {
	size := p.Size()
	if p.clip.Empty() || size.Width <= 0 || size.Height <= 0 {
		return
	}
	margin := style.Margin
	area := Rect{X: margin.Left, Y: margin.Top,
		Width: size.Width - margin.Horizontal(), Height: size.Height - margin.Vertical()}
	if area.Width <= 0 || area.Height <= 0 {
		return
	}
	if !style.fillAppearance().IsDefault() {
		p.Fill(area, ' ', style.fillAppearance())
	}
	if style.Background != stylepkgDefault {
		overlay := p.Overlay()
		if overlay.Bg == stylepkgDefault {
			previous := overlay
			overlay.Bg = style.Background
			p.SetOverlay(overlay)
			defer p.SetOverlay(previous)
		}
	}
	top, bottom, left, right := borderSides(style.Border)
	if top || bottom || left || right {
		drawBorder(p, area, style.Border, style.borderAppearance())
	}
}

// builderInnerRect reports the child area of a built-in Box after margin,
// padding, and border, mirroring Box.Paint.
func builderInnerRect(size Size, style BoxStyle) Rect {
	margin := style.Margin
	area := Rect{X: margin.Left, Y: margin.Top,
		Width: size.Width - margin.Horizontal(), Height: size.Height - margin.Vertical()}
	padding := style.Padding
	inner := Rect{
		X:      area.X + padding.Left,
		Y:      area.Y + padding.Top,
		Width:  area.Width - padding.Horizontal(),
		Height: area.Height - padding.Vertical(),
	}
	top, bottom, left, right := borderSides(style.Border)
	if left {
		inner.X++
		inner.Width--
	}
	if right {
		inner.Width--
	}
	if top {
		inner.Y++
		inner.Height--
	}
	if bottom {
		inner.Height--
	}
	return inner
}

// paintChild paints one flat node at rect, recording the child's geometry in
// the painted node tree. Clipped nodes record a zero ink so hit tests and cached
// cells ignore descendants whose cells were never written.
func (b *Builder) paintChild(id BuilderNodeID, rect Rect, p *Painter) {
	absolute := Rect{X: p.rect.X + rect.X, Y: p.rect.Y + rect.Y, Width: rect.Width, Height: rect.Height}.Intersect(p.rect)
	clip := absolute.Intersect(p.clip)
	if clip.Empty() {
		return
	}
	env := Env{
		Terminal: p.env.Terminal, Element: absolute.Size(), Parent: p.rect.Size(),
		Graphics: p.env.Graphics, layout: p.env.layout, clock: p.env.clock, inputCursor: p.env.inputCursor,
	}
	sub := p.newChild(absolute, clip, env)
	sub.parent = p
	sub.childIndex = len(p.children)
	if parentPath := p.inputPath(); len(parentPath) > 0 {
		sub.path = append(sub.path, parentPath...)
	}
	sub.path = append(sub.path, int(id))
	b.paintNode(id, sub)
	ink := sub.ink
	if len(sub.children) == 0 {
		ink = ink.Intersect(clip)
	}
	p.children = append(p.children, Node{Element: b.Element(id), Rect: absolute, Ink: ink, Env: env, Children: sub.children})
}

func (b *Builder) paintBuilderTable(id BuilderNodeID, p *Painter) {
	n := b.node(id)
	if n.custom != nil {
		n.custom.Paint(p)
	}
}

func (b *Builder) paintBuilderScrollView(id BuilderNodeID, p *Painter) {
	n := b.node(id)
	if n.custom != nil {
		n.custom.Paint(p)
		return
	}
	child := n.firstChild
	if child == 0 {
		return
	}
	if flat, ok := b.flatScrollViewChild(child); ok {
		b.paintFlatScrollView(id, flat, p)
		return
	}
	view := ScrollView{Style: n.scroll.Style, Offset: n.scroll.Offset,
		HideScrollBar: n.scroll.HideBar, OnScroll: n.scroll.OnScroll, OnScrollTo: n.scroll.OnScrollTo,
		Child: b.Element(child)}
	view.Paint(p)
}

// flatScrollViewChild reports a built-in Box child whose children are all flat
// Text rows. It is the one shape the virtualized paint path can lay out without
// invoking an Element measure or paint per row.
func (b *Builder) flatScrollViewChild(child BuilderNodeID) (BuilderNodeID, bool) {
	n := b.node(child)
	if n == nil || n.kind != BuilderKindBox || n.custom != nil {
		return 0, false
	}
	if !flatScrollBoxStyle(n.box.Style) {
		return 0, false
	}
	held := 0
	for row := n.firstChild; row != 0; row = b.nodes[row-1].nextSibling {
		rowNode := b.nodes[row-1]
		if rowNode.kind != BuilderKindText || rowNode.custom != nil || rowNode.count > 0 {
			return 0, false
		}
		held++
	}
	return child, held > 0
}

// flatScrollBoxStyle reports whether the virtualized ScrollView path can paint
// a content Box without diverging from the full Box implementation. The path
// only stacks plain rows, so it rejects chrome, padding, alignment, fixed
// sizing, and row layout; those Box shapes fall back to the regular painter.
func flatScrollBoxStyle(st BoxStyle) bool {
	if st.Flex == StyleFlexRow || st.Width != 0 || st.Height != 0 {
		return false
	}
	if st.Justify != JustifyStart || st.Align != BoxAlignStretch || st.Alignment != 0 {
		return false
	}
	if st.Padding != (StylePadding{}) || st.Margin != (StylePadding{}) {
		return false
	}
	if st.Background != stylepkgDefault || st.Color != stylepkgDefault {
		return false
	}
	top, bottom, left, right := borderSides(st.Border)
	return !top && !bottom && !left && !right
}

// paintFlatScrollView paints only the rows intersecting the view. Flat row
// sizes come from the builder's measure pass; hidden rows keep their node and
// geometry so hit testing still sees the full content tree.
func (b *Builder) paintFlatScrollView(id, content BuilderNodeID, p *Painter) {
	view := b.node(id).scroll
	size := p.Size()
	bar := 0
	if view.Style.ScrollBarCustom.Paint != nil {
		bar = max(view.Style.ScrollBarCustom.Width, 1)
	} else {
		switch view.Style.ScrollBar {
		case ScrollBarThin, ScrollBarBox:
			bar = 1
		case ScrollBarRail:
			bar = 2
		}
	}
	width := size.Width
	constraintWidth := width
	if view.Style.Width > 0 && view.Style.Width < constraintWidth {
		constraintWidth = view.Style.Width
	}
	contentHeight := b.nodes[content-1].layoutSize.Height
	if bar > 0 && contentHeight > size.Height && constraintWidth > bar {
		width = constraintWidth - bar
		if width != constraintWidth {
			b.measureBuilderBox(content, Constraints{MaxWidth: width, Env: p.Env()})
		}
	} else {
		bar = 0
	}
	b.node(id).scroll.measuredHeight = b.nodes[content-1].layoutSize.Height
	contentHeight = b.nodes[content-1].layoutSize.Height
	offset := view.Offset
	maxOffset := max(contentHeight-size.Height, 0)
	switch view.Style.Physics {
	case ScrollNever:
		offset = 0
	case ScrollBounce:
		offset = min(max(offset, -size.Height), maxOffset+size.Height)
	default:
		offset = min(max(offset, 0), maxOffset)
	}
	inner := builderInnerRect(size, b.nodes[content-1].box.Style)
	gap := max(b.nodes[content-1].box.Style.Gap, 0)
	cursor := 0
	for row := b.nodes[content-1].firstChild; row != 0; row = b.nodes[row-1].nextSibling {
		height := b.nodes[row-1].layoutSize.Height
		if cursor+height > offset && cursor < offset+size.Height {
			rect := Rect{X: inner.X, Y: inner.Y + cursor - offset, Width: max(inner.Width, 0), Height: height}
			b.paintChild(row, rect, p)
		}
		cursor += height + gap
	}
	if bar > 0 && !view.HideBar {
		sv := ScrollView{Style: view.Style}
		sv.paintScrollBar(p, Rect{X: size.Width - bar, Y: 0, Width: bar, Height: size.Height}, ScrollBarMetrics{
			ViewportHeight: size.Height, ContentHeight: contentHeight, Offset: offset, MaxOffset: maxOffset,
		})
	}
}

const stylepkgDefault = style.Default
