# Box

`ranch.Box` groups children, adds padding and an optional border, and stacks its children along one axis.

```go
ranch.Box{
	Style: ranch.BoxStyle{
		Flex:       ranch.StyleFlexRow,
		Gap:        2,
		Width:      40,
		Height:     6,
		Justify:    ranch.JustifySpaceBetween,
		Align:      ranch.AlignCenter,
		Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
		Border:     ranch.BorderOutline{},
		Background: ranch.ColorHex("#1E2228"),
	},
	Children: []ranch.Element{left, right},
}
```

`ranch.Column(children...)` returns a box with `Flex: StyleFlexCol`, and `ranch.Row(children...)` returns a box with `Flex: StyleFlexRow`. `ranch.Spacer{}` is a box that takes all free main-axis space.

## Fields

- `Children []ranch.Element` are painted in order, so a later child covers an earlier one where their rects overlap.
- `Style ranch.BoxStyle` sets layout and appearance.
- `OnPress func()` runs when the pointer presses a painted cell of the box.
- `OnClick func()` runs when the user clicks a painted cell of the box.
- `OnSelect func(text string)` runs when a drag selection ends on the box.
- `OnResize func(size ranch.Size)` runs while the pointer drags an enabled edge. It receives the resolved size of the box.
- `Resize ranch.ResizeEdges` selects the edges the pointer can drag. Zero disables resizing.
- `Draw func(p *ranch.Painter, rect ranch.Rect)` paints cells under the children. Coordinates are local to the box and `rect` is the area the children occupy.

Pointer handlers need pointer input, which is on by default. See [Input](../input.md) for click, selection, and resize behavior.

## BoxStyle

- `Flex` sets the axis. `ranch.StyleFlexCol` is the zero value and stacks top to bottom. `ranch.StyleFlexRow` places children left to right.
- `Gap` is the number of empty cells between two children.
- `Width` and `Height` fix the outer size when positive, border and padding included. Zero fits the content. A fixed size still clips to the parent's constraints.
- `Grow` is the share of free main-axis space the box takes inside its parent. A positive value grows the box into leftover room. Multiple children share the room by weight.
- `Shrink` is the share of missing main-axis space the box absorbs inside its parent. A positive value shrinks the box down to its minimum size. Multiple children share the deficit by weight.
- `MinWidth`, `MaxWidth`, `MinHeight`, and `MaxHeight` bound the size the box can take inside its parent. A nonpositive bound is ignored.
- `Justify` distributes children along the main axis when the box has spare room. Values are `JustifyStart` (zero), `JustifyCenter`, `JustifyEnd`, and `JustifySpaceBetween`, also named `JustifyBetween`.
- `Align` places children across the main axis. Values are `AlignStretch` (zero), `AlignStart`, `AlignCenter`, and `AlignEnd`. Stretch gives a child the full cross axis, so a header box with a `Background` fills the width of a column parent.
- `Padding` is `ranch.Padding{Top, Right, Bottom, Left}`. `Horizontal()` and `Vertical()` report the totals.
- `Margin` is `ranch.Padding` too and reserves space around the box, outside its border and background. `Width` and `Height` name the box itself, so the total adds the margin. Margin cells are not painted by the box, so a parent background shows through.
- `Border` is `ranch.BorderOutline`, `ranch.BorderNone`, or `ranch.BorderStyleCustom`. A nil border draws nothing.
- `Color` colors the border.
- `Background` fills the whole rect, border and padding included. It also reaches cells painted through the box. A color a cell sets itself, such as `TextStyle.Background`, wins over it.

## Flex sizing

A box first measures each child at the size it asks for. When the children leave free main-axis space, the free cells are distributed to the children with `Grow > 0` in proportion to their weights. When the children exceed the available space, the deficit is taken from the children with `Shrink > 0` in proportion to their weights, capped so no child goes below its minimum.

```go
ranch.Column(
	ranch.Box{Style: ranch.BoxStyle{Grow: 1}, Children: []ranch.Element{files}},
	ranch.Box{Style: ranch.BoxStyle{Height: 6}, Children: []ranch.Element{branches}},
	ranch.Box{Style: ranch.BoxStyle{Height: 6}, Children: []ranch.Element{commits}},
)
```

With zero weights the sizes are unchanged, so a box that sets no `Grow` or `Shrink` keeps its measured content size.

`MinWidth`, `MaxWidth`, `MinHeight`, and `MaxHeight` bound a child during distribution. They also bound the size reported to a resize drag. See [Resizing](#resizing-with-the-pointer).

## BorderOutline

`BorderOutline{}` with no side set draws all four sides. Setting any side field selects only the sides that are true, so `ranch.BorderOutline{Bottom: true}` draws one line under the box. `BorderNone{}` draws no frame, and a nil `Border` does the same.

`Variant` selects the outline glyph set. `ranch.BorderVariantSquare` is the zero value and draws `┌ ┐ └ ┘`. `ranch.BorderVariantRounded` draws `╭ ╮ ╰ ╯` with the same light lines:

```go
ranch.BorderOutline{Variant: ranch.BorderVariantRounded}
```

`ranch.BorderStyleCustom` draws with caller-chosen glyphs:

```go
ranch.BorderStyleCustom{
	TopLeft: '╭', TopRight: '╮', BottomLeft: '╰', BottomRight: '╯',
	Horizontal: '─', Vertical: '│',
}
```

A zero rune falls back to the square light-line glyph, so only the fields that differ need setting. It takes the same `Top`, `Bottom`, `Left`, and `Right` side flags as `BorderOutline`, and no side set means all four.

`BorderOutline` can carry a label on one horizontal border side:

```go
ranch.BorderOutline{
	BorderLabel:    "This is border label",
	BorderLabelGap: 2,
	Position:       ranch.AnchorTopLeft,
}
```

`Position` selects one of four corners with `AnchorTopLeft`, `AnchorTopRight`, `AnchorBottomLeft`, or `AnchorBottomRight`. Top anchors draw the label on the top side and bottom anchors draw it on the bottom side. Left anchors sit near the left corner and right anchors sit near the right corner. Zero selects `AnchorTopLeft`. `BorderLabelGap` adds cells to the one-cell spacing on each side of the label. The label is omitted when it is empty, when the selected side is not drawn, or when it does not fit between the corners.

## Draw hook

`Draw` paints inside the box after its border, padding, and background are drawn and before its children. It is the place for a chart, progress bar, or custom rule that does not need its own layout element:

```go
ranch.Box{
	Style: ranch.BoxStyle{Height: 2, Background: ranch.ColorHex("#1E2228")},
	Draw: func(p *ranch.Painter, rect ranch.Rect) {
		p.Fill(ranch.Rect{Width: rect.Width}, '▁', ranch.Style{Fg: ranch.ColorCyan})
	},
}
```

`rect` is the area the children occupy. Coordinates passed to the painter are local to the box. For a custom element that owns its own measurement, implement `ranch.Element` instead. See [Custom elements](../custom-elements.md).

## Resizing with the pointer

A press on an enabled edge of a resizable box starts a resize drag instead of a click or text selection. The edge is the outer rect of the box, so a border is not required.

`Resize` selects the edges with `ResizeTop`, `ResizeRight`, `ResizeBottom`, and `ResizeLeft`. Combine values with `|`. The zero value `ResizeNone` disables resizing. `ResizeHoriz` selects the left and right edges, `ResizeVert` selects the top and bottom edges, and `ResizeBoth` selects all four.

`OnResize` receives the total size the box resolves to. The runtime measures the drag from the size at the press and clamps the result with `BoxStyle.MinWidth`, `MaxWidth`, `MinHeight`, and `MaxHeight`.

```go
ranch.Box{
	Style: ranch.BoxStyle{
		Width:     app.Width,
		Height:    app.Height,
		MinWidth:  10,
		MinHeight: 3,
		Border:    ranch.BorderOutline{},
	},
	Resize: ranch.ResizeHoriz,
	OnResize: func(size ranch.Size) {
		app.Width = size.Width
	},
}
```

The application owns the size and passes the value back on the next frame through `BoxStyle.Width` and `BoxStyle.Height`. With hover enabled, the engine changes the pointer shape over a resizable edge through OSC 22. It sends `ew-resize` for left and right edges, `ns-resize` for top and bottom edges, `nwse-resize` for any corner, and `default` everywhere else. Terminals without OSC 22 ignore the sequence.
