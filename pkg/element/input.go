package element

import (
	"strings"

	"github.com/bluespada/ranch/pkg/style"
)

// Input draws one line of text that the application can edit while the input is
// focused.
//
// Value is controlled. A key press appends or deletes a rune, then OnChange
// receives the new value, and the next frame draws whatever Value the application
// returns. The application owns Focused and usually sets it from OnClick.
type Input struct {
	// Style is the appearance of the input.
	Style InputStyle
	// Value is the current text. It is drawn as written when ObscureText is off.
	Value string
	// Placeholder is drawn when Value is empty.
	Placeholder string
	// OnChange runs with the whole new value after an edit. It is not called when
	// a key is rejected, such as a letter in a NumberInput.
	OnChange func(value string)
	// OnClick runs when the user clicks the input.
	OnClick func()
	// Focused reports whether keys go to this input. The application sets it.
	Focused bool
	// NumberInput accepts only the digits 0 through 9.
	NumberInput bool
	// ObscureText hides the value, for a password field.
	ObscureText bool
	// ObscureLabel is repeated once for every value rune when ObscureText is on.
	// An empty label uses "*".
	ObscureLabel string
}

// Measure implements Element. The width is the wider of the value and the
// placeholder plus one cell for the cursor, clipped to the parent's width. The
// height is always one row.
func (i Input) Measure(c Constraints) Size {
	width := max(StringWidth(i.display()), StringWidth(i.Placeholder)) + 1
	width = max(width, 1)
	if c.MaxWidth > 0 {
		width = min(width, c.MaxWidth)
	}
	return Size{Width: width, Height: 1}
}

// Paint implements Element. It fills the row so a click lands anywhere in the
// input, then draws the value or the placeholder, and finally the cursor when the
// input is focused.
func (i Input) Paint(p *Painter) {
	size := p.Size()
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	p.Fill(Rect{Width: size.Width, Height: size.Height}, ' ', style.Style{Bg: i.Style.Background})

	text := i.display()
	textStyle := style.Style{Fg: i.Style.Color, Bg: i.Style.Background, Attrs: i.Style.Attrs}
	offset := i.Style.Alignment.horizontalOffset(StringWidth(text), size.Width)
	if text != "" {
		p.Text(offset, 0, text, textStyle)
	} else if i.Placeholder != "" {
		offset = i.Style.Alignment.horizontalOffset(StringWidth(i.Placeholder), size.Width)
		p.Text(offset, 0, i.Placeholder, style.Style{Fg: i.Style.Placeholder, Bg: i.Style.Background})
	}
	if !i.Focused {
		return
	}

	if text == "" && i.Placeholder != "" {
		for _, r := range i.Placeholder {
			p.Set(offset, 0, r, i.cursorStyle(style.Style{Fg: i.Style.Placeholder, Bg: i.Style.Background}))
			return
		}
	}
	cursor := offset + min(StringWidth(text), max(size.Width-offset-1, 0))
	if StringWidth(text) >= size.Width-offset {
		if r, ok := runeAtCell(text, cursor-offset); ok {
			p.Set(cursor, 0, r, i.cursorStyle(textStyle))
			return
		}
	}
	p.Set(cursor, 0, ' ', i.cursorStyle(textStyle))
}

// runeAtCell reports the rune that starts at cell x in s.
func runeAtCell(s string, target int) (rune, bool) {
	x := 0
	for _, r := range s {
		width := RuneWidth(r)
		if width == 0 {
			continue
		}
		if x == target {
			return r, true
		}
		if x+width > target {
			return 0, false
		}
		x += width
	}
	return 0, false
}

// display reports the runes the input draws.
func (i Input) display() string {
	if !i.ObscureText {
		return i.Value
	}
	label := i.ObscureLabel
	if label == "" {
		label = "*"
	}
	return strings.Repeat(label, len([]rune(i.Value)))
}

// cursorStyle reports the style of the cursor cell. A cursor color wins; without
// one the cell is reversed.
func (i Input) cursorStyle(base style.Style) style.Style {
	if i.Style.Cursor != style.Default {
		base.Bg = i.Style.Cursor
		return base
	}
	base.Attrs |= style.Reverse
	return base
}
