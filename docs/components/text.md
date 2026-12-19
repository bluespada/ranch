# Text and Spans

`ranch.Text` draws one string, wrapped to the width its parent gives it.

```go
ranch.Text{
	Style: ranch.TextStyle{Bold: true, Color: ranch.ColorHex("#FF8C00")},
	Child: "cell diff renderer",
}
```

## Text fields

- `Child string` holds the text. A `\n` starts a new line.
- `Style ranch.TextStyle` sets the appearance. See [styles](styles.md).
- `OnPress func()` runs when the pointer presses a painted cell of the text.
- `OnClick func()` runs when the user clicks a painted cell of the text.
- `OnSelect func(text string)` runs when a drag selection ends on the text. It receives the selected text. When nil, the selection bubbles to the parent element.

## Wrapping and overflow

`TextStyle.Wrap` is a `ranch.WrapStyle`:

```go
ranch.Text{
	Child: "a long line that needs an ending",
	Style: ranch.TextStyle{
		Wrap: ranch.WrapStyle{
			Overflow: ranch.TextOverflowEllipsis,
			MaxLine:  2,
			SoftWrap: true,
		},
	},
}
```

- `Overflow` selects how text past the rect width or `MaxLine` is handled:
  - `TextOverflowWrap` (zero) wraps words to the width.
  - `TextOverflowClip` drops characters past the width.
  - `TextOverflowEllipsis` truncates and writes `…` at the end.
  - `TextOverflowFade` truncates and dims the trailing cells.
- `MaxLine` limits the visible lines when positive. Extra lines are dropped, and `Overflow` marks the last visible line when it clips.
- `SoftWrap` wraps words before overflow applies. With a clipping overflow and `SoftWrap` false, lines break only at newlines and each line is clipped to the rect width.

`TextStyle.Alignment` places each wrapped line inside the rect. Its type is `element.Alignment` from `pkg/element`, with constants such as `element.AlignmentCenter`.

## Wrapping rules

`Text` wraps words to the width of its rect. A word wider than the width is split across lines before overflowing. A line break drops the spaces it replaces, so a wrapped line has no trailing space. A run of whitespace collapses into one separator. Use `Box` padding or `Table` for aligned columns rather than spaces.

A zero or negative width disables wrapping and keeps each paragraph on one line. Lines that do not fit the rect height are dropped. `Measure` also clips height to the parent's `MaxHeight`.

## Measurement

`Measure` reports the widest wrapped line and the number of lines. `Paint` uses the same wrap, so a `Text` inside a fixed-width `Box` grows in height when it wraps.

## Spans

`ranch.Spans` draws styled runs of text on one or more lines. Each `ranch.Span` has `Text` and a `Style` that overrides the base style of the `Spans` value.

```go
ranch.Spans{
	Lines: [][]ranch.Span{
		{
			{Text: "+", Style: ranch.TextStyle{Color: ranch.ColorGreen}},
			{Text: "func main()", Style: ranch.TextStyle{Color: ranch.ColorBrightWhite}},
		},
	},
	Style: ranch.TextStyle{Background: ranch.ColorHex("#1E2228")},
}
```

- `Lines` holds the runs, one slice per line when `Wrap` is false.
- `Wrap` wraps runs to the width it is given instead of clipping them.
- `Style` is the base appearance of every run.

`ranch.WrapSpans(spans []ranch.Span, width int) [][]ranch.Span` breaks runs into lines no wider than `width` cells and keeps grapheme clusters whole. It applies the same wrap rules as `Spans`, so a syntax highlighter can return spans and let `Spans` wrap them. A width of zero or less keeps each paragraph on one line.

```go
lines := ranch.WrapSpans(spans, 80)
element := ranch.Spans{Lines: lines}
```

`ranch.RuneWidth(r)` and `ranch.StringWidth(s)` report cell widths for laying out text by hand.
