# Split

`ranch.Split` places two panes beside each other with a draggable divider. `Axis` selects whether the panes sit left and right or top and bottom.

```go
ranch.Split{
	Axis:   ranch.SplitHorizontal,
	Size:   app.SidebarWidth,
	Min:    16,
	Max:    60,
	First:  filesPane,
	Second: preview,
	OnResize: func(size int) {
		app.SidebarWidth = size
	},
}
```

## Fields

- `Axis ranch.SplitAxis` selects the direction. `SplitHorizontal` is the zero value and places the panes left and right with a vertical divider. `SplitVertical` places them top and bottom with a horizontal divider.
- `First ranch.Element` is the pane on the left or above the divider.
- `Second ranch.Element` is the pane on the right or below the divider. It takes the space left after the first pane and the divider.
- `Size int` is the main-axis extent of the first pane in cells before clamping.
- `Min` and `Max` bound the first pane when positive. Zero means unbounded.
- `OnResize func(size int)` receives the resolved size of the first pane after a drag. The application stores the value and renders the next frame with it in `Size`.

## Dragging

The divider is a one-cell line between the panes. It is a resize handle that stretches the full length of the split, so a press anywhere on the line starts a drag. The drag reports the first pane's total size in cells, clamped by `Min`, `Max`, and the space the split has left for both panes. It does not report a delta.

With hover enabled, the pointer shape changes over the divider with the matching resize cursor. See [Resizing and hover](../input.md#resizing-and-hover).
