package element

import "github.com/bluespada/ranch/pkg/style"

// Link draws a label as an OSC 8 terminal hyperlink. Terminals that support
// OSC 8 open Href when the label is activated (usually with Ctrl+click);
// terminals that do not support it show the label text.
type Link struct {
	// Href is the target URL attached to the label with OSC 8.
	Href string
	// Label is the visible text. Empty draws Href.
	Label string
	// Style is the appearance of the label. The zero value draws it underlined
	// in bright blue; a non-zero style replaces the default appearance.
	Style TextStyle
}

// text returns the Text element that draws the label with the link attached.
func (l Link) text() Text {
	label := l.Label
	if label == "" {
		label = l.Href
	}
	st := l.Style
	if st == (TextStyle{}) {
		st = TextStyle{Color: style.BrightBlue, Underline: true}
	}
	st.Link = l.Href
	return Text{Child: label, Style: st}
}

// Measure implements Element.
func (l Link) Measure(c Constraints) Size {
	return l.text().Measure(c)
}

// Paint implements Element.
func (l Link) Paint(p *Painter) {
	l.text().Paint(p)
}
