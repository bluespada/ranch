package ranch

import "github.com/bluespada/ranch/pkg/element"

// Column returns a box that stacks children from top to bottom.
func Column(children ...Element) Element {
	return Box{
		Style:    BoxStyle{Flex: StyleFlexCol},
		Children: children,
	}
}

// Row returns a box that places children from left to right.
func Row(children ...Element) Element {
	return Box{
		Style:    BoxStyle{Flex: StyleFlexRow},
		Children: children,
	}
}

// Label returns styled text with the given content.
func Label(text string, style TextStyle) Element {
	return Text{Child: text, Style: style}
}

// Button returns a clickable label with room around its text.
func Button(label string, onPress func()) Element {
	return Text{
		Child:   " " + label + " ",
		Style:   TextStyle{Bold: true},
		OnClick: onPress,
	}
}

// Spacer takes all free main-axis space its parent offers. It aliases the
// element implementation so the flex grow weight is visible to Box layout.
type Spacer = element.Spacer
