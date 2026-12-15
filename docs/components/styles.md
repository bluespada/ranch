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

## TextStyle

Used by `Text`.

- `Color` is the foreground.
- `Background` is the background behind the glyphs.
- `Bold`, `Dim`, `Italic`, `Underline`, `Reverse`, and `Strike` turn on one text
  attribute each. A terminal that does not support an attribute ignores it.

## BoxStyle

Used by `Box`. See [box.md](box.md) for the layout fields. The appearance fields
are `Color` for the border and `Background` for a fill of the whole rect,
padding and border included.

## InputStyle

Used by `Input`. See [input.md](input.md). The fields are `Color`,
`Background`, `Placeholder`, and `Cursor`.

## TableStyle

Used by `Table`. See [table.md](table.md). The header, selected row, footer, and
separator each have a color field. The selected row can fill the foreground or
background of a cell that left that color unset, and a cell's own color wins.

## Low-level styles

`ranch.Style` is an alias for `style.Style`. It has three fields:

- `Fg` is the foreground color.
- `Bg` is the background color.
- `Attrs` is a set of `ranch.Attrs` flags combined with `|`.

The flags are `style.Bold`, `style.Dim`, `style.Italic`, `style.Underline`,
`style.Blink`, `style.Reverse`, and `style.Strike`. `TextStyle` exposes all of
them except `Blink`, so a custom element that needs blink writes a `ranch.Style`
directly through `Painter.Set`. `Style.IsDefault()` reports whether the style
changes nothing, and `Style.SGR()` returns the escape sequence that turns it on.

## Painter overlay

A custom container that paints child elements it does not own can tint them
without rebuilding their styles. `Painter.SetOverlay(style.Style)` fills a
foreground or background a cell left at `ColorDefault` and adds the overlay's
attributes. A color the cell sets itself wins. A zero style clears the overlay.
`Painter.Overlay` reports the current value.

This is how `Table` applies `SelectedColor`, `SelectedBackground`,
`HeaderColor`, and the footer colors to arbitrary cell elements.
