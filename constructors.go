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

// Button returns a clickable bold label with one cell of padding on each side.
func Button(label string, onPress func()) Element {
	return Box{
		Style:   BoxStyle{Flex: StyleFlexRow, Padding: Padding{Left: 1, Right: 1}},
		OnClick: onPress,
		Children: []Element{
			Text{Child: label, Style: TextStyle{Bold: true}},
		},
	}
}

// NewBuilder returns an empty reusable Builder with room for capacity nodes.
func NewBuilder(capacity int) *Builder {
	return element.NewBuilder(capacity)
}

// Spacer takes all free main-axis space its parent offers. It aliases the
// element implementation so the flex grow weight is visible to Box layout.
type Spacer = element.Spacer
