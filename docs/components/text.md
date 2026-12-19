# Text

`ranch.Text` draws one string, wrapped to the width its parent gives it.

```go
ranch.Text{
	Child:  "cell diff renderer",
	Style:  ranch.TextStyle{Bold: true, Color: ranch.ColorHex("#FF8C00")},
	OnClick: func() { openDetails() },
}
```

## Fields

- `Child string` holds the text. A `\n` starts a new line.
- `Style ranch.TextStyle` sets colors, attributes, alignment, and wrapping. See [styles](styles.md).
- `OnPress func()` runs when the pointer presses a painted cell of the text.
- `OnClick func()` runs when the pointer releases over the same cell.
- `OnSelect func(text string)` runs when a drag selection ends on the text. If it is nil the selection bubbles to a parent element.

`ranch.Label(text, style)` returns a `ranch.Text` with that child and style. `ranch.Button(label, onPress)` returns a bold `ranch.Text` with padding spaces and `OnClick` set to the callback.

## Wrapping

`TextStyle.Wrap` is the single source of wrapping and overflow:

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

- `ranch.WrapStyle.Overflow` is `TextOverflowWrap` (zero), `TextOverflowClip`, `TextOverflowEllipsis`, or `TextOverflowFade`.
- `MaxLine` limits the visible lines when positive.
- `SoftWrap` wraps words to the width before overflow applies. With a clipping overflow and `SoftWrap` false, lines break only at newlines and each line is clipped.

With a zero `WrapStyle`, text wraps words to the rect width. A word wider than the width is split across lines. Whitespace runs collapse into one separator, so use `Box` padding or `Table` for aligned columns. A zero or negative width keeps each paragraph on one line, and lines that do not fit the rect height are dropped.

`ranch.Spans` draws multiple styled runs, and `ranch.WrapSpans` wraps them to a width. See [Spans and text helpers](../custom-elements.md#spans-and-text-helpers).

## Measurement

`Measure` reports the widest wrapped line and its line count, clipped to the parent's `MaxWidth` and `MaxHeight`. `Paint` uses the same wrapping, so a `Text` inside a fixed-width `Box` grows in height when it wraps. `ranch.StringWidth(s)` and `ranch.RuneWidth(r)` report display cells for layout work.
