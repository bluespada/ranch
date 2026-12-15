# Box

`ranch.Box` groups children, adds padding and an optional border, and stacks its
children along one axis.

```go
ranch.Box{
	Style: ranch.BoxStyle{
		Flex:     ranch.StyleFlexRow,
		Gap:      2,
		Width:    40,
		Height:   6,
		Justify:  ranch.JustifySpaceBetween,
		Align:    ranch.BoxAlignCenter,
		Padding:  ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
		Border:   ranch.BorderOutline{},
		Color:    ranch.ColorBrightBlack,
		Background: ranch.ColorHex("#1E2228"),
	},
	Children: []ranch.Element{left, right},
}
```

## Fields

- `Children []ranch.Element` are painted in order, so a later child covers an
  earlier one where their rects overlap.
- `Style ranch.BoxStyle` sets layout and appearance.
- `OnClick func()` runs when the user clicks a painted cell of the box. It needs
  `Options.Mouse` true.
- `OnSelect func(text string)` runs when a drag selection ends on the box.
- `OnResize func(delta ranch.Size)` runs while the pointer drags an enabled edge.
- `Resize ranch.ResizeEdges` selects which edges can be dragged.

## BoxStyle

- `Flex` sets the axis. `ranch.StyleFlexCol` is the zero value and stacks top to
  bottom. `ranch.StyleFlexRow` places children left to right.
- `Gap` is the number of empty cells between two children.
- `Width` and `Height` fix the outer size when positive, border and padding
  included. Zero fits the content. A fixed size still clips to the parent's
  constraints.
- `Justify` distributes children along the main axis when spare room exists.
  Values are `JustifyStart` (zero), `JustifyCenter`, `JustifyEnd`,
  `JustifySpaceBetween`, and its alias `JustifyBetween`. Space between divides
  the extra cells evenly with integer division, so an uneven remainder stays at
  the end.
- `Align` places children on the cross axis. Values are `BoxAlignStretch`
  (zero), `BoxAlignStart`, `BoxAlignCenter`, and `BoxAlignEnd`. Stretch gives a
  child the full cross axis, which is why a header `Box` with a `Background`
  fills the width of a column parent.
- `Alignment` places children on the cross axis with the shared alignment bits.
  A column reads the left, center, and right bits. A row reads the top, middle,
  and bottom bits. It takes precedence over `Align` when a relevant bit is set.
- `Padding` is `ranch.StylePadding{Top, Right, Bottom, Left}`. `Horizontal` and
  `Vertical` report the totals.
- `Border` is `ranch.BorderOutline` or `ranch.BorderNone`. A nil border draws
  nothing.
- `Color` colors the border.
- `Background` fills the whole rect before the border is drawn. Border glyphs
  replace the cell style, so border cells lose the background unless a painter
  overlay sets it again. Padding and content cells keep it.

## BorderOutline

`BorderOutline{}` with no side set draws all four sides. Setting any side field
selects only the sides that are true, so `ranch.BorderOutline{Bottom: true}`
draws one line under the box. `BorderNone{}` draws no frame, and a nil `Border`
does the same. Only `BorderOutline` and `BorderNone` implement `BorderStyle`.

```go
ranch.BorderOutline{Top: true, Bottom: true}
ranch.BorderNone{}
```

## Sizing and alignment

A box measures its content when `Width` and `Height` are zero. With fixed size,
the content area is the size minus border and padding, and children wrap or
split to fit.

On the main axis, `Justify` positions the children after they are measured. On
the cross axis, `Align` positions each child. A `Box` child inside a stretched
parent gets the parent's cross-axis size in its rect, so a child with its own
`Background` paints that full band.

`example/grid-layout` builds a responsive card grid from nested row and column
boxes.

## Resizing with the pointer

A press on a painted edge of a resizable box starts a resize drag instead of a
click or text selection. Each motion calls `OnResize` with the cell change since
the previous event. Positive `Width` or `Height` grows the box. A drag from the
left edge or top edge is inverted so dragging outward still grows the box.

`Resize` selects the edges with `ResizeTop`, `ResizeRight`, `ResizeBottom`, and
`ResizeLeft`. Combine values with `|`. Zero uses `ResizeRight | ResizeBottom`.
There is no disabled value, so leave `OnResize` nil to make a box unresizable.

The application owns the size. Store it, apply the delta with a clamp, and pass
the value back through `BoxStyle.Width` and `BoxStyle.Height` on the next frame.

```go
ranch.Box{
	Style: ranch.BoxStyle{
		Width:  app.Width,
		Height: app.Height,
		Border: ranch.BorderOutline{},
	},
	OnResize: func(delta ranch.Size) {
		app.State.Update(func() {
			app.State.Width = max(app.State.Width+delta.Width, 10)
			app.State.Height = max(app.State.Height+delta.Height, 3)
		})
	},
}
```

A grab only starts on a painted cell, so give the box a border or background to
mark the edge. With `Options.Hover` true together with `Options.Mouse`, the
engine changes the pointer shape over a resizable edge through OSC 22. It sends
`ew-resize` for left and right edges, `ns-resize` for top and bottom edges,
`nwse-resize` for a corner, and `default` everywhere else. Terminals without
OSC 22 ignore the sequence.
