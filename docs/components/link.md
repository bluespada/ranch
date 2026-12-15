# Link

`ranch.Link` draws a label as an OSC 8 terminal hyperlink. A terminal that
supports OSC 8 opens `Href` when the label is activated, usually with
Ctrl+click. Terminals without OSC 8 show the label text and ignore the target.

```go
ranch.Link{
	Href:  "https://example.com",
	Label: "example",
}
```

## Fields

- `Href string` is the target URL. It is attached to every painted cell with the
  OSC 8 escape sequence. Control characters are dropped before the sequence is
  written.
- `Label string` is the visible text. When empty, `Href` is drawn.
- `Style ranch.TextStyle` sets the appearance. The zero value draws the label
  underlined in bright blue. Setting any style field replaces the default
  appearance, and `Link` is always set from `Href`.

`Link` measures and paints like `Text`, so it wraps to the width it is given.
A custom element can attach a hyperlink to any painted cells by setting
`ranch.Style.Link` (or `ranch.TextStyle.Link`) to the target URL.
