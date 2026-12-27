package element

import "github.com/bluespada/ranch/pkg/style"

// Flex selects the axis a Box stacks its children along.
type Flex uint8

// Flex directions. StyleFlexCol is the zero value.
const (
	// StyleFlexCol stacks children from top to bottom.
	StyleFlexCol Flex = iota
	// StyleFlexRow places children from left to right.
	StyleFlexRow
)

// Justify distributes children along the main axis of a Box.
type Justify uint8

// Justify values. JustifyStart is the zero value.
const (
	// JustifyStart packs children from the start of the main axis.
	JustifyStart Justify = iota
	// JustifyCenter centers the children on the main axis.
	JustifyCenter
	// JustifyEnd packs children against the end of the main axis.
	JustifyEnd
	// JustifySpaceBetween puts the free space between the children, with the
	// first child at the start and the last at the end.
	JustifySpaceBetween
	// JustifyBetween is another name for JustifySpaceBetween.
	JustifyBetween = JustifySpaceBetween
)

// Alignment places content in the space it was given. Horizontal and vertical
// bits combine with |, so AlignmentCenter|AlignmentBottom places content at the
// bottom center.
type Alignment uint8

// Alignment values. The zero value places content at the start, the top left.
const (
	// AlignmentLeft places content at the left edge.
	AlignmentLeft Alignment = 1 << 0
	// AlignmentRight places content at the right edge.
	AlignmentRight Alignment = 1 << 1
	// AlignmentCenter centers content horizontally.
	AlignmentCenter = AlignmentLeft | AlignmentRight
	// AlignmentTop places content at the top edge.
	AlignmentTop Alignment = 1 << 2
	// AlignmentBottom places content at the bottom edge.
	AlignmentBottom Alignment = 1 << 3
	// AlignmentMiddle centers content vertically.
	AlignmentMiddle = AlignmentTop | AlignmentBottom
)

// horizontalOffset reports where content of width sits in available cells.
func (a Alignment) horizontalOffset(width, available int) int {
	if available <= width {
		return 0
	}
	switch {
	case a&AlignmentCenter == AlignmentCenter:
		return (available - width) / 2
	case a&AlignmentRight != 0:
		return available - width
	default:
		return 0
	}
}

// verticalOffset reports where content of height sits in available cells.
func (a Alignment) verticalOffset(height, available int) int {
	if available <= height {
		return 0
	}
	switch {
	case a&AlignmentMiddle == AlignmentMiddle:
		return (available - height) / 2
	case a&AlignmentBottom != 0:
		return available - height
	default:
		return 0
	}
}

// Anchor names the corner where a border label sits.
type Anchor uint8

// Border label anchors.
const (
	// AnchorTopLeft draws the label on the top side near the left corner.
	AnchorTopLeft Anchor = iota
	// AnchorTopRight draws the label on the top side near the right corner.
	AnchorTopRight
	// AnchorBottomLeft draws the label on the bottom side near the left corner.
	AnchorBottomLeft
	// AnchorBottomRight draws the label on the bottom side near the right corner.
	AnchorBottomRight
)

// ScrollAxis selects the axis a scrollable element moves its content along.
type ScrollAxis uint8

// Scroll axes. AxisVertical is the zero value.
const (
	// AxisVertical scrolls content up and down.
	AxisVertical ScrollAxis = iota
	// AxisHorizontal scrolls content left and right.
	AxisHorizontal
)

// Align places children across the main axis of a Box.
type Align uint8

// Align values. AlignStretch is the zero value, so children get the full cross
// axis unless the box asks otherwise.
const (
	// AlignStretch gives every child the full cross axis of the box.
	AlignStretch Align = iota
	// AlignStart places the child at the start of the cross axis.
	AlignStart
	// AlignCenter centers the child on the cross axis.
	AlignCenter
	// AlignEnd places the child at the end of the cross axis.
	AlignEnd
)

// Padding is the space a Box reserves between its border and its children.
type Padding struct {
	// Top is the number of empty rows above the children.
	Top int
	// Right is the number of empty columns to the right of the children.
	Right int
	// Bottom is the number of empty rows below the children.
	Bottom int
	// Left is the number of empty columns to the left of the children.
	Left int
}

// Horizontal reports the cells the padding uses on the left and the right.
func (p Padding) Horizontal() int {
	return p.Left + p.Right
}

// Vertical reports the cells the padding uses on the top and the bottom.
func (p Padding) Vertical() int {
	return p.Top + p.Bottom
}

// borderGlyphs holds the six cells a line frame is drawn with.
type borderGlyphs struct {
	topLeft, topRight, bottomLeft, bottomRight, horizontal, vertical rune
}

// BorderVariant selects the glyph set of an outline border. BorderVariantSquare
// is the zero value and uses light single-line corners. BorderVariantRounded
// uses rounded corners with the same light lines.
type BorderVariant uint8

// Border variants.
const (
	// BorderVariantSquare draws light single-line corners.
	BorderVariantSquare BorderVariant = iota
	// BorderVariantRounded draws rounded corners.
	BorderVariantRounded
)

// borderVariants maps each variant to the six cells its frame is drawn with.
var borderVariants = [...]borderGlyphs{
	BorderVariantSquare:  {'┌', '┐', '└', '┘', '─', '│'},
	BorderVariantRounded: {'╭', '╮', '╰', '╯', '─', '│'},
}

// borderGlyphSet reports the glyphs for variant. Unknown variants use the square
// set so a bad value still draws a frame.
func borderGlyphSet(variant BorderVariant) borderGlyphs {
	if int(variant) >= len(borderVariants) {
		return borderVariants[BorderVariantSquare]
	}
	return borderVariants[variant]
}

// BorderStyle is the frame a Box draws around its children. The implementations
// are BorderOutline, BorderNone, and BorderStyleCustom; a nil BorderStyle draws
// nothing.
type BorderStyle interface {
	// sides reports which sides the border draws.
	sides() (top, bottom, left, right bool)
	// glyphs reports the cells the border draws with.
	glyphs() borderGlyphs
	// label reports the caption and its position, or an empty string when the
	// border has no label.
	label() (text string, gap int, position Anchor)
	// border keeps the set of implementations closed to this package.
	border()
}

// BorderNone draws no frame.
type BorderNone struct{}

func (BorderNone) sides() (top, bottom, left, right bool) {
	return false, false, false, false
}

func (BorderNone) glyphs() borderGlyphs { return borderGlyphs{} }

func (BorderNone) label() (string, int, Anchor) { return "", 0, 0 }

func (BorderNone) border() {}

// BorderOutline draws a single line frame.
//
// A BorderOutline with no side set draws all four sides, so BorderOutline{}
// frames the box and BorderOutline{Bottom: true} draws only the bottom line.
type BorderOutline struct {
	// Top draws the top side.
	Top bool
	// Bottom draws the bottom side.
	Bottom bool
	// Left draws the left side.
	Left bool
	// Right draws the right side.
	Right bool
	// Variant selects the border glyph set. The zero value is
	// BorderVariantSquare.
	Variant BorderVariant
	// BorderLabel is a caption drawn inside a gap in the selected border side.
	// An empty string draws no label.
	BorderLabel string
	// BorderLabelGap adds cells to the one-cell spacing on each side of the
	// label: zero leaves one cell per side and gap 2 leaves three.
	BorderLabelGap int
	// Position selects the corner of BorderLabel. Zero labels the top side near
	// the left corner. Unknown anchors label the top side near the left corner.
	Position Anchor
}

// labelSide reports the border side carrying the label.
func labelSide(position Anchor) (top, bottom bool) {
	switch position {
	case AnchorBottomLeft, AnchorBottomRight:
		return false, true
	default:
		return true, false
	}
}

// labelNearRight reports whether the label sits near the right corner.
func labelNearRight(position Anchor) bool {
	return position == AnchorTopRight || position == AnchorBottomRight
}

func (b BorderOutline) sides() (top, bottom, left, right bool) {
	if !b.Top && !b.Bottom && !b.Left && !b.Right {
		return true, true, true, true
	}
	return b.Top, b.Bottom, b.Left, b.Right
}

func (b BorderOutline) glyphs() borderGlyphs { return borderGlyphSet(b.Variant) }

func (b BorderOutline) label() (string, int, Anchor) {
	return b.BorderLabel, b.BorderLabelGap, b.Position
}

func (BorderOutline) border() {}

// BorderStyleCustom draws a frame with caller-chosen glyphs, for a rounded,
// double, heavy, or ASCII frame. A zero rune falls back to the light line
// glyph, so setting only the corners draws a rounded frame over single lines.
// Like BorderOutline, no side set means all four sides.
type BorderStyleCustom struct {
	// Top draws the top side.
	Top bool
	// Bottom draws the bottom side.
	Bottom bool
	// Left draws the left side.
	Left bool
	// Right draws the right side.
	Right bool
	// TopLeft, TopRight, BottomLeft, and BottomRight are the corner glyphs.
	TopLeft, TopRight, BottomLeft, BottomRight rune
	// Horizontal and Vertical are the side glyphs.
	Horizontal, Vertical rune
}

func (b BorderStyleCustom) sides() (top, bottom, left, right bool) {
	if !b.Top && !b.Bottom && !b.Left && !b.Right {
		return true, true, true, true
	}
	return b.Top, b.Bottom, b.Left, b.Right
}

func (b BorderStyleCustom) glyphs() borderGlyphs {
	pick := func(r, fallback rune) rune {
		if r == 0 {
			return fallback
		}
		return r
	}
	fallback := borderGlyphSet(BorderVariantSquare)
	return borderGlyphs{
		topLeft:     pick(b.TopLeft, fallback.topLeft),
		topRight:    pick(b.TopRight, fallback.topRight),
		bottomLeft:  pick(b.BottomLeft, fallback.bottomLeft),
		bottomRight: pick(b.BottomRight, fallback.bottomRight),
		horizontal:  pick(b.Horizontal, fallback.horizontal),
		vertical:    pick(b.Vertical, fallback.vertical),
	}
}

func (BorderStyleCustom) label() (string, int, Anchor) { return "", 0, 0 }

func (BorderStyleCustom) border() {}

// borderSides reports the sides a border draws, treating no border as no sides.
func borderSides(border BorderStyle) (top, bottom, left, right bool) {
	if border == nil {
		return false, false, false, false
	}
	return border.sides()
}

// borderChrome reports the cells a border spends on each axis.
func borderChrome(border BorderStyle) (horizontal, vertical int) {
	top, bottom, left, right := borderSides(border)
	return cells(left) + cells(right), cells(top) + cells(bottom)
}

// cells reports 1 when a side is drawn.
func cells(drawn bool) int {
	if drawn {
		return 1
	}
	return 0
}

// BoxStyle is the layout and appearance of a Box.
type BoxStyle struct {
	// Flex is the axis children are stacked along.
	Flex Flex
	// Gap is the number of empty cells between two children.
	Gap int
	// Width fixes the outer width of the box, border and padding included, when
	// positive. Zero fits the content.
	Width int
	// Height fixes the outer height of the box, border and padding included, when
	// positive. Zero fits the content.
	Height int
	// Grow is the share of free main-axis space this box takes inside a parent.
	Grow int
	// Shrink is the share of negative main-axis space this box absorbs inside a
	// parent, capped by its minimum size on that axis.
	Shrink int
	// MinWidth and MaxWidth bound the width a box can take inside its parent. A
	// nonpositive bound is ignored.
	MinWidth, MaxWidth int
	// MinHeight and MaxHeight bound the height a box can take inside its parent. A
	// nonpositive bound is ignored.
	MinHeight, MaxHeight int
	// Justify distributes children along the main axis when the box has spare
	// room from Width, Height, or the parent.
	Justify Justify
	// Align places children across the main axis. The zero value stretches
	// them to the box.
	Align Align
	// Padding is the space between the border and the children.
	Padding Padding
	// Margin is the space reserved around the box, outside its border and
	// background. The cells a margin covers belong to the parent, so a parent
	// background shows through and the margin is transparent when there is none.
	Margin Padding
	// Border is the frame drawn around the box.
	Border BorderStyle
	// Color colors the border.
	Color style.Color
	// Background fills the whole rect of the box, including padding and border
	// cells.
	Background style.Color
}

// borderAppearance reports the style the border is drawn with.
func (s BoxStyle) borderAppearance() style.Style {
	return style.Style{Fg: s.Color}
}

// fillAppearance reports the style the box background is painted with.
func (s BoxStyle) fillAppearance() style.Style {
	return style.Style{Bg: s.Background}
}

// InputType selects how an Input lays out its value.
type InputType uint8

// Input layout modes.
const (
	// InputTypeSingleLine keeps the value on one row and scrolls horizontally,
	// marking each hidden side with "...".
	InputTypeSingleLine InputType = iota
	// InputTypeMultiLine splits the value on newlines and scrolls vertically.
	InputTypeMultiLine
)

// InputStyle is the appearance of an Input.
type InputStyle struct {
	// Color is the value foreground.
	Color style.Color
	// Background fills the whole input row.
	Background style.Color
	// Placeholder is the placeholder foreground.
	Placeholder style.Color
	// Cursor is the background of the cursor cell. Default reverses the cell
	// instead.
	Cursor style.Color
	// Attrs sets text attributes for the value, the same bits TextStyle uses.
	// The cursor keeps the value attributes and adds reverse when Cursor is
	// default.
	Attrs style.Attrs
	// Alignment places the value horizontally inside the row. The zero value
	// starts at the left edge.
	Alignment Alignment
	// InputType selects single-line or multi-line layout. The zero value is
	// InputTypeSingleLine.
	InputType InputType
	// MaxLine bounds the visible rows of a multi-line input when positive.
	// Extra lines scroll out of view without a scrollbar. Zero shows every line.
	MaxLine int
	// CurPosHandler overrides cursor movement for custom keybinds such as
	// h/j/k/l. Set Cursor to enable it. Nil uses the built-in arrows, Home and
	// End.
	CurPosHandler InputCursorHandler
	// CursorNative shows the terminal's own cursor at the caret instead of
	// painting a cursor cell. The terminal controls the shape and blink, so
	// Cursor and the reverse default do not apply. The cursor is hidden again
	// when the input loses focus or leaves the visible frame.
	CursorNative bool
	// Highlight splits one displayed line of the value into styled runs. It
	// runs on the line as painted, after windowing and any "..." overflow
	// markers. Nil paints the whole line with Color and Attrs. A run's
	// non-default colors replace the value colors and its attributes add to
	// them; the runs should cover the line in order.
	Highlight func(line string) []Span
}

// TextOverflow selects how a line wider than its rect or past MaxLine is
// handled.
type TextOverflow uint8

// Text overflow modes. TextOverflowWrap is the zero value and keeps the usual
// word wrapping.
const (
	// TextOverflowWrap wraps text to fit the width.
	TextOverflowWrap TextOverflow = iota
	// TextOverflowClip drops characters past the width.
	TextOverflowClip
	// TextOverflowEllipsis truncates and writes an ellipsis at the end.
	TextOverflowEllipsis
	// TextOverflowFade truncates and dims the last cells to suggest a fade.
	TextOverflowFade
)

// WrapStyle controls wrapping and overflow for text.
type WrapStyle struct {
	// Overflow selects wrap, clip, ellipsis, or fade. Zero wraps words.
	Overflow TextOverflow
	// MaxLine limits the number of rendered lines when positive.
	MaxLine int
	// SoftWrap wraps words to the width before overflow applies. With a
	// clipping overflow and SoftWrap false, lines only break at newlines and
	// each line is clipped to the width.
	SoftWrap bool
}

// BlendMode selects how a color tint combines with image pixels.
type BlendMode uint8

// Blend modes for ImageStyle. BlendModeNormal leaves the image unchanged.
const (
	// BlendModeNormal draws image colors as they are and ignores Color.
	BlendModeNormal BlendMode = iota
	// BlendModeMultiply multiplies each channel by the tint.
	BlendModeMultiply
	// BlendModeScreen screens each channel with the tint.
	BlendModeScreen
	// BlendModeOverlay overlays the tint on the image.
	BlendModeOverlay
)

// ImageStyle is the appearance of an Image.
type ImageStyle struct {
	// Color is the tint combined with each pixel. Default leaves the pixels as
	// they are.
	Color style.Color
	// BlendMode selects how Color combines with the image. The zero value
	// leaves the image unchanged.
	BlendMode BlendMode
	// Alignment places the picture inside the space the Image was given. The
	// zero value places it at the top left. Use AlignmentCenter|AlignmentBottom
	// for bottom center.
	Alignment Alignment
	// Repeat tiles the picture at its natural cell size across the whole rect
	// instead of scaling it into the rect once. The Kitty placeholder path does
	// not tile, so Repeat draws with half-block cells.
	Repeat bool
	// Protocol overrides the runtime's detected image path for this image. The
	// zero value uses the detected path. A tint or Repeat also falls back to
	// half-block cells, because placeholder cells carry no tint and one
	// transmission covers one box.
	Protocol ImageProtocol
}

// TextStyle is the appearance of a Text.
type TextStyle struct {
	// Color is the foreground color.
	Color style.Color
	// Background is the background color.
	Background style.Color
	// Alignment places each wrapped line horizontally inside the text rect.
	// The zero value starts at the left edge.
	Alignment Alignment
	// Wrap controls line wrapping and overflow for the text.
	Wrap WrapStyle
	// Bold draws the text in a heavier weight.
	Bold bool
	// Dim draws the text fainter.
	Dim bool
	// Italic draws the text in italics.
	Italic bool
	// Underline draws a line under the text.
	Underline bool
	// Blink makes the text blink on terminals that support it.
	Blink bool
	// Reverse swaps the foreground and background.
	Reverse bool
	// Strike draws a line through the text.
	Strike bool
	// Hidden paints the text in the background color. It is useful for
	// password entry without an obscure label.
	Hidden bool
	// Overline draws a line above the text.
	Overline bool
	// Link is the OSC 8 hyperlink target for the text. Empty draws no link.
	Link string
}

// appearance converts the per attribute fields into one style.Style.
func (s TextStyle) appearance() style.Style {
	attrs := style.Attrs(0)
	for _, entry := range [...]struct {
		on   bool
		attr style.Attrs
	}{
		{s.Bold, style.Bold},
		{s.Dim, style.Dim},
		{s.Italic, style.Italic},
		{s.Underline, style.Underline},
		{s.Blink, style.Blink},
		{s.Reverse, style.Reverse},
		{s.Strike, style.Strike},
		{s.Hidden, style.Hidden},
		{s.Overline, style.Overline},
	} {
		if entry.on {
			attrs |= entry.attr
		}
	}
	return style.Style{Fg: s.Color, Bg: s.Background, Attrs: attrs, Link: s.Link}
}
