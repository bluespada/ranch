# Layout primitives

These elements cover the cases that flex `Box` does not: overlapping children, flow layout, clipping, rules, and constraint-driven builders.

## Stack and Positioned

`ranch.Stack` paints its children over one another in the same rect, in order, so a later child covers an earlier one. A child that is not a `Positioned` sits at the top left with the size it measures.

```go
ranch.Stack{Children: []ranch.Element{
	panel,
	ranch.Positioned{Right: 1, Top: 0, Child: badge},
}}
```

`ranch.Positioned` has `Left`, `Top`, `Right`, `Bottom`, `Width`, and `Height`.

- A positive `Right` or `Bottom` anchors the child from that edge and takes precedence over `Left` or `Top`. Zero means that anchor is unset, so `Left: 0` and `Top: 0` are the default. A positive value leaves that many cells between the child and the edge.
- `Width` and `Height` fix the child size when positive; otherwise the child is measured against the remaining space. Anchoring uses the fixed size when one is set.
- Bottom right is `ranch.Positioned{Right: 1, Bottom: 1, Child: badge}`. The badge overlaps the panel; the panel does not reserve space for it.

## Wrap

`ranch.Wrap` lays children left to right and starts a new line when the next child does not fit.

```go
ranch.Wrap{Gap: 1, LineGap: 0, Children: tags}
```

`Gap` is the horizontal space between children on one line; `LineGap` is the vertical space between lines.

## Clip

`ranch.Clip` paints its child inside a rect and drops cells outside it. A zero `Rect` clips to the whole element rect.

```go
ranch.Clip{Rect: ranch.Rect{Width: 20, Height: 5}, Child: content}
```

## Separator

`ranch.Separator` draws a one-cell rule. The horizontal form fills its rect with a row of `Char` (default `─`); `Vertical: true` fills it with a column (default `│`). `Color` sets the foreground.

## LayoutBuilder

`ranch.LayoutBuilder` calls `Build` with the constraints it receives and paints the returned child in its own rect. Build should be pure and cheap: it runs for Measure and again for Paint. Constraints carry `MaxWidth` and `MaxHeight`; zero means that axis is unbounded.

```go
ranch.LayoutBuilder{Build: func(c ranch.Constraints) ranch.Element {
	if c.MaxWidth >= 80 {
		return wideLayout()
	}
	return narrowLayout()
}}
```

## PointerRegion

`ranch.PointerRegion` wraps a child and reports pointer events over its painted cells: `OnClick`, `OnPress`, `OnSelect`, `OnHover`, and `OnLeave`. The hover callback receives a point local to the region. `OnLeave` runs when the pointer moves off the region or out of the frame. It draws nothing itself.

```go
ranch.PointerRegion{
	Child:   label,
	OnClick: func() { app.open() },
	OnHover: func(p ranch.Point) { app.hovered = p },
}
```

## DragRegion

`ranch.DragRegion` wraps a child and reports pointer drags over its painted cells: `OnDragStart`, `OnDrag`, and `OnDragEnd`. Each callback receives a `ranch.DragEvent` with the press cell, the current cell, and `Delta()`. It draws nothing itself and shows the terminal's `grab` pointer over the region and `grabbing` during a drag.

```go
ranch.DragRegion{
	Child:   panel,
	OnDrag:  func(event ranch.DragEvent) { app.Offset = event.Delta() },
	OnDragEnd: func(event ranch.DragEvent) { app.commit(event.Delta()) },
}
```

## Draggable and DropZone

`ranch.Draggable` wraps a child and carries a `ranch.DragItem` to drop zones. A press starts the drag after the pointer leaves the pressed cell; a press released in place runs `OnClick`. `ranch.DropZone` wraps a child, accepts items with `Accepts`, reports a slot from `Index(point, size)`, and runs `OnDrop(item, index)` on release. Its `Highlight` overlay marks the zone while it is the active drop target. See [Dragging](../input.md#dragging) for the shared drag state and `ranch.ActiveDrag()`.

`ranch.SortableList[T]` is the ready-made reorderable column: items are draggable, they accept drops from each other, and `OnMove(from, to)` reports final indices. `ranch.Movable` positions a child at `Pos` inside `Bounds` and drives `OnMove` for popups and free-roam layers.

## Focus

`ranch.Focus` is a focus manager with no widget. It owns an ordered list of IDs, the active ID, disabled entries, and Tab traversal.

```go
focus := ranch.NewFocus("name", "email")
active := focus.Use()
```

- `Use()` reads the active ID and records a dependency, so a scope that calls it repaints when focus moves. `Store()` returns the underlying store for `UseEqual` or `Set`.
- `Active()` reads the active ID without recording a dependency.
- `Next()` and `Prev()` change focus and return the active ID after the call. `Set(id)` makes an enabled ID active and reports whether the active ID changed; it returns false for an unknown or disabled ID.
- `SetOrder` replaces the order; an active ID missing from the new order is replaced by the first enabled ID.
- `SetDisabled(id, true)` skips an ID; disabling the active ID moves focus to the first enabled ID.
- `HandleKey(key)` consumes `Tab` and `Shift+Tab` and reports whether it did. Call it from the application's `OnKey` handler or an element key handler before other Tab handling.
- Traversal wraps by default; `SetWrap(false)` stops at the ends.
