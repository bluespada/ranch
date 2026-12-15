# Text

`ranch.Text` draws one string, wrapped to the width its parent gives it.

```go
ranch.Text{
	Style: ranch.TextStyle{Bold: true, Color: ranch.ColorHex("#FF8C00")},
	Child: "cell diff renderer",
}
```

## Fields

- `Child string` holds the text. A `\n` starts a new line.
- `Style ranch.TextStyle` sets the appearance. See [styles](styles.md).
- `OnClick func()` runs when the user clicks a painted cell of the text. It
  needs `Options.Mouse` true.
- `OnSelect func(text string)` runs when a drag selection ends on the text. It
  receives the full selected text. If this handler is nil the selection bubbles
  to the parent element. It needs `Options.Mouse` true.

## Wrapping

`Text` wraps words to the width of its rect. A word wider than the width is
split across lines rather than overflowing. A line break drops the spaces it
replaces, so a wrapped line has no trailing space. Any run of spaces or other
whitespace collapses into one separator, which matters when you try to align columns with space padding.
Use `Box` padding or `Table` for columns instead.

A zero or negative width disables wrapping and keeps each paragraph on one line.
Lines that do not fit the rect height are dropped. `Measure` also clips height
to the parent's `MaxHeight`.

## Measurement

`Measure` reports the widest wrapped line and the number of lines. `Paint` uses
the same wrap, so a `Text` inside a fixed-width `Box` grows in height when it
wraps.
