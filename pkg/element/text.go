package element

// Text draws one string, word wrapped to the width it is given.
type Text struct {
	// Child is the text to draw. A newline starts a new line.
	Child string
	// Style is the appearance of the text.
	Style TextStyle
	// OnClick runs when the user clicks the text.
	OnClick func()
	// OnSelect runs when a drag selection ends on this text. It receives the
	// selected text, and the application decides whether to copy it, store it, or
	// ignore it.
	OnSelect func(text string)
	// Overflow selects how a line wider than the rect or past MaxLine is
	// handled. The zero value wraps.
	Overflow TextOverflow
	// MaxLine limits the number of visible lines when positive.
	MaxLine int
	// SoftWrap wraps words before overflow applies. With Overflow set to a
	// clipping mode and SoftWrap false, lines only break at newlines and each
	// line is clipped to the width.
	SoftWrap bool
}

// wrapStyle merges the direct Text fields over the style wrap settings.
func (t Text) wrapStyle() WrapStyle {
	wrap := t.Style.Wrap
	if t.Overflow != TextOverflowWrap {
		wrap.Overflow = t.Overflow
	}
	if t.MaxLine > 0 {
		wrap.MaxLine = t.MaxLine
	}
	if t.SoftWrap {
		wrap.SoftWrap = true
	}
	return wrap
}

// layout reports the visible lines and which lines fade at the end.
func (t Text) layout(cache *LayoutCache, width int) textLayout {
	wrap := t.wrapStyle()
	if wrap == (WrapStyle{}) {
		wrapped := wrapLayout(cache, t.Child, width)
		return textLayout{lines: wrapped.lines}
	}
	return layoutStyled(t.Child, width, wrap)
}

// singleLineText reports that s wraps to one line at width with the same text
// and no allocation. It accepts plain printable ASCII with single interior
// spaces, which is the common case for rows and labels.
func singleLineText(s string, width int) bool {
	if s == "" || width <= 0 || len(s) > width {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c >= 0x7F {
			return false
		}
		if c == ' ' && (i == 0 || i == len(s)-1 || s[i+1] == ' ') {
			return false
		}
	}
	return true
}

// Measure implements Element. The width is the widest visible line and the
// height the number of visible lines, after overflow and MaxLine.
func (t Text) Measure(c Constraints) Size {
	if t.wrapStyle() == (WrapStyle{}) && singleLineText(t.Child, c.MaxWidth) {
		size := Size{Width: len(t.Child), Height: 1}
		if c.MaxWidth > 0 && size.Width > c.MaxWidth {
			size.Width = c.MaxWidth
		}
		if c.MaxHeight > 0 && size.Height > c.MaxHeight {
			size.Height = c.MaxHeight
		}
		return size
	}
	layout := t.layout(c.Env.layout, c.MaxWidth)
	width := 0
	for _, line := range layout.lines {
		width = max(width, StringWidth(line))
	}
	size := Size{Width: width, Height: len(layout.lines)}
	if c.MaxWidth > 0 && size.Width > c.MaxWidth {
		size.Width = c.MaxWidth
	}
	if c.MaxHeight > 0 && size.Height > c.MaxHeight {
		size.Height = c.MaxHeight
	}
	return size
}

// Paint implements Element. Lines that do not fit in the rect are dropped.
func (t Text) Paint(p *Painter) {
	size := p.Size()
	appearance := t.Style.appearance()
	if t.wrapStyle() == (WrapStyle{}) && size.Height > 0 && singleLineText(t.Child, size.Width) {
		offset := t.Style.Alignment.horizontalOffset(len(t.Child), size.Width)
		p.Text(offset, 0, t.Child, appearance)
		return
	}
	layout := t.layout(p.Env().layout, size.Width)
	for i, line := range layout.lines {
		if i >= size.Height {
			return
		}
		offset := t.Style.Alignment.horizontalOffset(StringWidth(line), size.Width)
		if i < len(layout.fade) && layout.fade[i] {
			paintFade(p, offset, i, line, appearance)
			continue
		}
		p.Text(offset, i, line, appearance)
	}
}
