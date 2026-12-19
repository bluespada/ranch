# Box

`ranch.Box` groups children, adds padding and an optional border, and stacks its children along one axis.

```go
ranch.Box{
	Style: ranch.BoxStyle{
		Flex:       ranch.StyleFlexRow,
		Gap:        2,
		MinWidth:   20,
		MaxWidth:   60,
		Justify:    ranch.JustifySpaceBetween,
		Align:      ranch.AlignCenter,
		Padding:    ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
		Border:     ranch.BorderOutline{},
		Background: ranch.ColorHex("#1E2228"),
	},
	Children: []ranch.Element{left, right},
	Draw: func(p *ranch.Painter, rect ranch.Rect) {
		p.Fill(rect, ' ', ranch.Style{Fg: ranch.ColorBrightBlack})
	},
}
```

## Fields

- `Children []ranch.Element` are painted in order, so a later child covers an earlier one where rects overlap.
- `Style ranch.BoxStyle` sets layout and appearance.
- `OnPress func()` runs when the pointer presses a painted cell of the box.
- `OnClick func()` runs when the pointer releases over the same cell.
- `OnSelect func(text string)` runs when a drag selection ends on the box.
- `OnResize func(ranch.Size)` receives the resolved total size after a resize drag.
- `Resize ranch.ResizeEdges` selects which edges can be dragged. `ranch.ResizeNone` (zero) disables resizing.
- `Draw func(p *ranch.Painter, rect ranch.Rect)` paints cells under the children inside the box. Coordinates are local to the box and `rect` is the area the children occupy. Use the everyday painter methods here; engine-only operations are behind `p.Advanced()`.

`ranch.Button(label, onPress)` is a `ranch.Text` with `OnClick`. `ranch.Column(children...)` and `ranch.Row(children...)` are boxes with `StyleFlexCol` and `StyleFlexRow`. `ranch.Spacer{}` takes all free main-axis space from its parent.

## BoxStyle

- `Flex` sets the axis. `ranch.StyleFlexCol` (zero) stacks top to bottom; `ranch.StyleFlexRow` places children left to right.
- `Gap` is the number of empty cells between children.
- `Width` and `Height` fix the outer size when positive, border and padding included. Zero fits the content.
- `Grow` takes a share of free main-axis space inside a parent. `Shrink` absorbs negative space, bounded by the minimum size on that axis.
- `MinWidth`, `MaxWidth`, `MinHeight`, and `MaxHeight` bound the box inside its parent. Nonpositive bounds are ignored. They also clamp the size reported to `OnResize`.
- `Justify` distributes children along the main axis: `JustifyStart` (zero), `JustifyCenter`, `JustifyEnd`, `JustifySpaceBetween`, and its alias `JustifyBetween`.
- `Align` places children across the main axis: `AlignStretch` (zero), `AlignStart`, `AlignCenter`, and `AlignEnd`. Stretch gives a child the full cross axis.
- `Padding` reserves space between border and children with `Top`, `Right`, `Bottom`, and `Left`.
- `Margin` reserves space around the box, outside its border and background. Margin cells belong to the parent.
- `Border` is `ranch.BorderOutline`, `ranch.BorderNone`, `ranch.BorderStyleCustom`, or nil for no frame.
- `Color` colors the border. `Background` fills the whole rect, including padding and border cells, and reaches children that leave their own background unset.

## BorderOutline

`ranch.BorderOutline{}` draws all four sides. Setting any of `Top`, `Bottom`, `Left`, and `Right` draws only those sides. `Variant` selects `ranch.BorderVariantSquare` (zero, light corners) or `ranch.BorderVariantRounded`.

A label sits on one horizontal side:

```go
ranch.BorderOutline{
	BorderLabel:    "details",
	BorderLabelGap: 1,
	Position:       ranch.AnchorTopLeft,
}
```

`Position` is `AnchorTopLeft`, `AnchorTopRight`, `AnchorBottomLeft`, or `AnchorBottomRight`. `BorderLabelGap` adds cells to the one-cell spacing on each side of the label. The label is omitted when empty or when it does not fit, and it never changes the measured size. `ranch.BorderStyleCustom` takes caller-chosen corner and side glyphs; a zero rune falls back to the square glyph.

## Resizing with the pointer

A press on an enabled edge starts a resize drag instead of a click or selection. Hit testing uses the edge cells of the painted node, independent of painted ink. `OnResize` receives the resolved total size after clamping with the `BoxStyle` bounds. The application owns the size and renders the next frame with `BoxStyle.Width` and `BoxStyle.Height`.

```go
ranch.Box{
	Style: ranch.BoxStyle{
		Width:    store.Get().Width,
		MinWidth: 10,
		MaxWidth: 60,
		Border:   ranch.BorderOutline{},
	},
	Resize: ranch.ResizeHoriz,
	OnResize: func(size ranch.Size) {
		store.Update(func(s *State) { s.Width = size.Width })
	},
}
```

Use `ranch.ResizeVert` for top and bottom edges and `ranch.ResizeBoth` for all four. Pointer hover changes the shape over an enabled edge with OSC 22 when `Options.DisableHover` is false; see [Resizing and hover](../input.md#resizing-and-hover).
