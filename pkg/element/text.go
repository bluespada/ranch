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
}

// Measure implements Element. The width is the widest wrapped line and the
// height the number of wrapped lines.
func (t Text) Measure(c Constraints) Size {
	lines := WrapText(t.Child, c.MaxWidth)
	size := Size{Height: len(lines)}
	for _, line := range lines {
		if width := StringWidth(line); width > size.Width {
			size.Width = width
		}
	}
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
	for i, line := range WrapText(t.Child, size.Width) {
		if i >= size.Height {
			return
		}
		p.Text(0, i, line, appearance)
	}
}
