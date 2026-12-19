# Styles and colors

Every visual field named `Color` or `Background` takes a `ranch.Color`, the same value as `style.Color` from `pkg/style`.

## Colors

- `ranch.ColorDefault` leaves the terminal's own color in place. It is the zero value and equals `style.Default`.
- The 16 ANSI constants are `ColorBlack`, `ColorRed`, `ColorGreen`, `ColorYellow`, `ColorBlue`, `ColorMagenta`, `ColorCyan`, `ColorWhite`, and their `ColorBright*` versions.
- `ranch.Palette(index)` selects one of 256 palette entries. `ranch.RGB(r, g, b)` builds a 24-bit color from channels, and `ranch.Hex(0xRRGGBB)` packs a 24-bit color.
- `ranch.ColorHex("#RRGGBB")` parses text. It trims whitespace and accepts `#RGB` shorthand and a value without the leading `#`. Invalid text returns `ColorDefault`.
- `style.ANSI(index)` selects a basic color by index; it lives in `pkg/style` and is not re-exported by `ranch`.

The renderer emits basic colors as `30`-`37` and `90`-`97` for the foreground and `40`-`47` and `100`-`107` for the background. Palette colors use `38;5;n` or `48;5;n`, and 24-bit colors use `38;2;r;g;b` or `48;2;r;g;b`.

## Alignment and layout values

`ranch.Alignment` places content inside the space it was given. Horizontal and vertical bits combine with `|`:

- Horizontal: `AlignmentLeft`, `AlignmentRight`, and `AlignmentCenter`.
- Vertical: `AlignmentTop`, `AlignmentBottom`, and `AlignmentMiddle`.
- Zero places content at the top left. `AlignmentCenter | AlignmentBottom` places it at the bottom center.

`TextStyle`, `InputStyle`, and `ImageStyle` use these bits directly: `Text` aligns each wrapped line, `Input` aligns each visible line and cursor, and `Image` places the picture in its box.

`BoxStyle` instead uses `ranch.Align` and `ranch.Justify`:

- `AlignStretch` (zero), `AlignStart`, `AlignCenter`, and `AlignEnd` place Box children across the cross axis.
- `JustifyStart` (zero), `JustifyCenter`, `JustifyEnd`, and `JustifySpaceBetween` (alias `JustifyBetween`) distribute children along the main axis.

## TextStyle

Used by [Text](text.md) and [Link](link.md).

- `Color` is the foreground and `Background` is the background behind glyphs.
- `Alignment` places each wrapped line horizontally inside the text rect.
- `Wrap` is the single source of wrapping and overflow: `ranch.WrapStyle{Overflow, MaxLine, SoftWrap}`.
- `Bold`, `Dim`, `Italic`, `Underline`, `Blink`, `Reverse`, `Strike`, `Hidden`, and `Overline` turn on one attribute each.
- `Link` is an OSC 8 hyperlink target; empty draws no link.

## BoxStyle

Used by [Box](box.md). Appearance fields are `Color` for the border and `Background` for a fill of the whole rect. `Margin`, `Padding`, `Border`, `Width`, `Height`, `Gap`, `Flex`, `Grow`, `Shrink`, `MinWidth`, `MaxWidth`, `MinHeight`, `MaxHeight`, `Justify`, and `Align` control layout. Resize drags clamp through the minimum and maximum fields.

## InputStyle

Used by [Input](input.md). Fields are `Color`, `Background`, `Placeholder`, `Cursor`, `Attrs`, `Alignment`, `InputType`, `MaxLine`, and `CurPosHandler`.

## ImageStyle

Used by [Image](image.md). Fields are `Color`, `BlendMode`, `Alignment`, `Repeat`, and `Protocol`.

## TableStyle

Used by [Table](table.md). Header, selected row, footer, and separator each have color fields. `Variant` selects no border, horizontal rules, or a grid; `BorderColor` colors the lines and `Responsive` lets columns grow or wrap with the width.

## Low-level styles

`ranch.Style` is an alias for `style.Style`, with `Fg`, `Bg`, `Attrs`, and `Link`. `Attrs` is a set of flags combined with `|`. The flags are `style.Bold`, `style.Dim`, `style.Italic`, `style.Underline`, `style.Blink`, `style.Reverse`, `style.Strike`, `style.Hidden`, and `style.Overline`. `Style.IsDefault()` reports whether the style changes nothing, and `Style.SGR()` returns its escape sequence.

## Painter overlay

A custom container that paints child elements it does not own can tint them through `p.Advanced().SetOverlay(st)`. The overlay fills a foreground or background a cell left at `ColorDefault` and adds its attributes; a color the cell sets itself wins. `p.Advanced().Overlay()` reports the current value, and a zero style clears it. `Box` uses the overlay for `BoxStyle.Background`, and `Table` uses it for its row styles; see [Custom elements](../custom-elements.md#painter).
