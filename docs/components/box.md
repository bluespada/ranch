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
- `Margin` uses `ranch.StylePadding` too and reserves space around the box,
  outside its border and background. `Measure` includes it in the size, and
  `Width` and `Height` still name the box itself, so the total adds the margin.
  Margin cells are not painted by the box, so a parent background shows through
  and the margin is empty when there is none.
- `Border` is `ranch.BorderOutline` or `ranch.BorderNone`. A nil border draws
  nothing.
- `Color` colors the border.
- `Background` fills the whole rect, border and padding included. It also
  reaches the cells drawn through the box: border glyphs and any descendant
  that leaves its own background unset take the box background. A background a
  cell sets itself, such as `TextStyle.Background` or `InputStyle.Background`,
  wins over it.

## BorderOutline

`BorderOutline{}` with no side set draws all four sides. Setting any side field
selects only the sides that are true, so `ranch.BorderOutline{Bottom: true}`
draws one line under the box. `BorderNone{}` draws no frame, and a nil `Border`
does the same.

`Variant` selects the outline glyph set. `ranch.BorderVariantSquare` is the zero
value and draws `┌ ┐ └ ┘`. `ranch.BorderVariantRounded` draws `╭ ╮ ╰ ╯` with the
same light lines:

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

A zero rune falls back to the square light-line glyph, so only the fields that
differ need setting. It takes the same `Top`, `Bottom`, `Left`, `Right` side flags
as `BorderOutline`, and no side set means all four. `BorderOutline`,
`BorderNone`, and `BorderStyleCustom` are the `BorderStyle` values.

`BorderOutline` can carry a label on one horizontal border side:

```go
ranch.BorderOutline{
	BorderLabel:    "This is border label",
	BorderLabelGap: 2,
	Position:       ranch.AnchorTopLeft,
}
```

`Position` selects one of four corners with `AnchorTopLeft`, `AnchorTopRight`,
`AnchorBottomLeft`, or `AnchorBottomRight`. Top anchors draw the label on the top
side and bottom anchors draw it on the bottom side. Left anchors sit near the
left corner and right anchors sit near the right corner. Zero selects
`AnchorTopLeft`, and an unknown anchor uses `AnchorTopLeft`. `BorderLabelGap`
adds cells to the one-cell spacing on each side of the label: zero keeps one
cell per side, gap 2 leaves three, and gap 4 leaves five. With gap 2 the top
side starts with `┌───This is border label───`; with gap 4 it starts with
`┌─────This is border label─────`. The label is omitted when it is empty, when
the selected side is not drawn, or when it does not fit between the corners. A
label never changes the measured size of the box.

Earlier builds accepted `Alignment` bits in `Position`. Replace them with the
matching `Anchor`: `AlignmentTop|AlignmentLeft` with `AnchorTopLeft`,
`AlignmentTop|AlignmentRight` with `AnchorTopRight`,
`AlignmentBottom|AlignmentLeft` with `AnchorBottomLeft`, and
`AlignmentBottom|AlignmentRight` with `AnchorBottomRight`.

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
