# Styles and colors

Every visual field named `Color` or `Background` takes a `ranch.Color`, which is
the same value as `style.Color` from `pkg/style`.

## Colors

- `ranch.ColorDefault` leaves the terminal's own foreground or background in
  place. It is the zero value and is the same as `style.Default`.
- The 16 ANSI constants are `ColorBlack`, `ColorRed`, `ColorGreen`,
  `ColorYellow`, `ColorBlue`, `ColorMagenta`, `ColorCyan`, `ColorWhite`, and
  their `ColorBright*` versions such as `ColorBrightCyan` and
  `ColorBrightWhite`.
- `ranch.Palette(index)` selects one of the 256 palette entries.
- `ranch.RGB(r, g, b)` builds a 24-bit color from its channels.
- `ranch.Hex(0xRRGGBB)` builds a 24-bit color from a packed value.
- `ranch.ColorHex("#RRGGBB")` parses text. It trims surrounding whitespace and
  also accepts `#RGB` shorthand and a string without the leading `#`. Only 3 or
  6 hex digits are accepted. Any other text returns `ColorDefault`, so a typo
  in a theme leaves the cell in the terminal's own color instead of painting it
  black.
- `style.ANSI(index)` returns one of the 16 basic colors by index. It is
  available from `pkg/style` rather than re-exported by `ranch`.

The renderer emits the 16 basic colors as `30` to `37` and `90` to `97` for the
foreground and `40` to `47` and `100` to `107` for the background. A
`ranch.Palette` color uses `38;5;n` or `48;5;n`, and a 24-bit color uses
`38;2;r;g;b` or `48;2;r;g;b`.

## Alignment

`ranch.Alignment` places content inside the space it was given. Horizontal and
vertical bits combine with `|`:

- Horizontal: `AlignmentLeft`, `AlignmentRight`, and `AlignmentCenter`, which is
  `AlignmentLeft | AlignmentRight`.
- Vertical: `AlignmentTop`, `AlignmentBottom`, and `AlignmentMiddle`, which is
  `AlignmentTop | AlignmentBottom`.
- The zero value places content at the top left.
- `AlignmentCenter | AlignmentBottom` places content at the bottom center.

`BoxStyle`, `TextStyle`, `InputStyle`, and `ImageStyle` all have an `Alignment`
field. `BoxStyle` uses the bits for the axis across its `Flex` direction and
falls back to `Align` when no relevant bit is set. `Text` aligns each wrapped line
inside its rect, `Input` aligns each visible line and the cursor inside the row,
and `Image` places the picture inside its box.

## TextStyle

Used by `Text`.

- `Color` is the foreground.
- `Background` is the background behind the glyphs.
- `Alignment` places each wrapped line horizontally inside the text rect.
- `Wrap` is a `ranch.WrapStyle` with `Overflow`, `MaxLine`, and `SoftWrap` for
  clipping, ellipsis, fade, and line limits.
- `Bold`, `Dim`, `Italic`, `Underline`, `Blink`, `Reverse`, `Strike`, `Hidden`,
  and `Overline` turn on one text attribute each. A terminal that does not
  support an attribute ignores it.
- `Link` is an OSC 8 hyperlink target. Empty draws no link; a non-empty value
  wraps the painted cells in the OSC 8 escape sequences. `Link` sets this field
  from its `Href`.

## BoxStyle

Used by `Box`. See [box.md](box.md) for the layout fields. The appearance fields
are `Color` for the border and `Background` for a fill of the whole rect,
padding and border included. `Margin`, `Padding`, `Border`, `Width`, `Height`,
`Gap`, `Flex`, `Justify`, `Align`, and `Alignment` control layout.

## InputStyle

Used by `Input`. See [input.md](input.md). The fields are `Color`,
`Background`, `Placeholder`, `Cursor`, `Attrs`, `Alignment`, `InputType`,
`MaxLine`, and `CurPosHandler`.

## ImageStyle

Used by `Image`. See [image.md](image.md). The fields are `Color`, `BlendMode`,
`Alignment`, `Repeat`, and `Protocol`.

## TableStyle

Used by `Table`. See [table.md](table.md). The header, selected row, footer, and
separator each have a color field. `Variant` selects no border, horizontal row
rules, or a full grid, `BorderColor` colors those lines, and `Responsive` lets
columns expand or wrap with the available width. The selected row can fill the
foreground or background of a cell that left that color unset, and a cell's own
color wins.

## Low-level styles

`ranch.Style` is an alias for `style.Style`. It has four fields:

- `Fg` is the foreground color.
- `Bg` is the background color.
- `Attrs` is a set of `ranch.Attrs` flags combined with `|`.
- `Link` is an OSC 8 hyperlink target, empty for no link. The renderer opens
  and closes the OSC 8 sequences around cells carrying it.

The flags are `style.Bold`, `style.Dim`, `style.Italic`, `style.Underline`,
`style.Blink`, `style.Reverse`, `style.Strike`, `style.Hidden`, and
`style.Overline`. `TextStyle` exposes each one, and `InputStyle.Attrs` takes the
same bits directly. `Style.IsDefault()` reports whether the style
changes nothing, and `Style.SGR()` returns the escape sequence that turns it on.

## Painter overlay

A custom container that paints child elements it does not own can tint them
without rebuilding their styles. `Painter.SetOverlay(style.Style)` fills a
foreground or background a cell left at `ColorDefault` and adds the overlay's
attributes. A color the cell sets itself wins. A zero style clears the overlay.
`Painter.Overlay` reports the current value.

`Box` uses it to spread `BoxStyle.Background` to the border and every
descendant, so a text or input inside a colored box sits on that color
without naming it. `Table` uses it for `SelectedColor`, `SelectedBackground`,
`HeaderColor`, and the footer colors.
