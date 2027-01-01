# Input

Components handle keyboard input through `KeyHandler` and pointer input through handlers on elements. The engine owns the terminal input loop and routes each event to the rendered tree.

## Key routing

A key press is offered to each layer in this order. The first layer that handles the key stops the rest.

1. The focused `Input`. It handles printable keys, `Backspace`, `Delete`, navigation keys, and, in multi-line mode, `Enter` and vertical movement. Keys it does not handle flow on. See [Input](components/input.md#cursor-and-editing).
2. Element key handlers. The engine starts at the last-painted node and walks toward earlier ones, trying children before their parent, and calls the first `KeyHandler` that returns true. A `ListView` or another scrollable element takes its keys here when it is focused. An element that blocks input stops the walk from reaching elements painted before it.
3. Route components. Pushed pages and modals are offered the key from the top of the stack down.
4. The root component's `OnKey`.
5. On the alternate screen, `PgUp` and `PgDn` scroll the viewport.
6. `Ctrl+C` stops the loop unless `Options.DisableCtrlCExit` is set.

A key repeat follows the same path but never triggers a quit. A key release is ignored by the engine. The engine turns on the Kitty keyboard protocol so a terminal reports releases, and `ranch.Keybind` never matches one, because a release would fire the bind a second time. Most terminals report only presses unless the Kitty keyboard protocol is in use.

## Key types

`ranch.Key` describes one key event:

- `Code KeyCode` is the key code.
- `Text string` is the printable text the key produced. It is empty for named keys and for combinations that produce no text.
- `Mods Mods` lists the modifiers held while the key was pressed.
- `Kind KeyKind` is `KeyPress`, `KeyRepeat`, or `KeyRelease`.

`ranch.KeyCode` uses the printable rune for a character key. The named constants cover common keys:

- Control keys: `KeyEsc`, `KeyEnter`, `KeyTab`, `KeyBackspace`, `KeySpace`.
- Named keys: `KeyUp`, `KeyDown`, `KeyLeft`, `KeyRight`, `KeyHome`, `KeyEnd`, `KeyPgUp`, `KeyPgDown`, `KeyInsert`, `KeyDelete`.
- Letter keys: `KeyA` through `KeyZ`, holding the unshifted rune.
- Digit keys: `Key0` through `Key9`.

`ranch.Mods` combines `ModShift`, `ModAlt`, `ModCtrl`, and `ModSuper` with `|`. `Mods.Contains(other)` reports whether every bit in `other` is set.

The lower-level `pkg/input` package defines `Key`, `Mouse`, `Paste`, and the `Event` interface. The root `ranch` package re-exports the types an application normally uses.

A bracketed paste goes to the focused `Input` first (see [Input paste](components/input.md#paste)). With no focused input, components implementing `ranch.PasteHandler` receive it through `OnPaste`. `ranch.Paste` carries the payload between the paste markers verbatim in `Text`. Sanitizing is the engine's job before an `Input` sees it.

A terminal sends a pasted or dropped file as a `file://` URI or a path, one per line. `ranch.Paste.Files` holds those as `ranch.PasteFile{Path, MIME}`, parsed from `Text`. A payload of two files yields two entries. A focused `Input` passes them to its `PasteHandler` in `PasteContext.Files`. With no handler, the Input inserts the paths as text.

## Key handlers

Implement `ranch.KeyHandler` on a component to handle keys:

```go
func (app *App) OnKey(key ranch.Key) bool {
	switch key.Code {
	case ' ':
		app.toggle()
		return true
	case 'q':
		ranch.Quit()
		return true
	}
	return false
}
```

The root component is the last route component asked. Elements can also consume keys. See [Custom elements](custom-elements.md#key-handlers).

## Pointer events

`ranch.Mouse` describes one pointer event in frame cells. `X` is the column and `Y` is the row, with `(0,0)` at the top left of the frame. `Button` is a `MouseButton`, `Mods` is a `Mods` set, and `Kind` is a `MouseKind`.

The mouse kinds are `MouseClick`, `MouseRelease`, `MouseMotion`, and `MouseWheel`. The buttons are `ButtonNone`, `ButtonLeft`, `ButtonMiddle`, `ButtonRight`, `ButtonWheelUp`, `ButtonWheelDown`, `ButtonWheelLeft`, and `ButtonWheelRight`.

Pointer input is enabled by default. `Options.DisableMouse` keeps the terminal from reporting pointer events, and terminal-native text selection keeps working. Hover motion is enabled by default as well. `Options.DisableHover` turns it off while keeping clicks.

## Press and click

`Box`, `Text`, and `Input` have an `OnPress func()` field and an `OnClick func()` field. `OnPress` runs as the button goes down. `OnClick` runs on release when the pointer was not dragged off the pressed cell. A drag that moved to another cell does not produce a click, and a resize or scrollbar drag suppresses it too.

Hit testing matches painted cells. A blank tail of a text row and a transparent box with no painted descendant are not click targets. A press or click goes to the deepest node under the pointer and bubbles to parents when the child has no handler. A child handler stops the bubble.

```go
ranch.Box{
	Style:    ranch.BoxStyle{Border: ranch.BorderOutline{}},
	OnClick:  app.selectRow,
	OnPress:  app.startDrag,
}
```

The node helpers are `Node.PressAt(p)`, `Node.ClickAt(p)`, `Node.ClickableAt(p)`, `ClickHandler(n)`, and `PressHandler(n)`. `Pressable`, `Clickable`, and `Selectable` are closed to the `element` package, so custom element types handle pointer input through the built-in types.

## Selection

`Box` and `Text` have an `OnSelect func(text string)` field. A drag selection starts when a left-button drag leaves the pressed cell, and only when the pressed node or one of its parents handles `OnSelect`. A click without a drag never highlights cells. A scrollbar or resize drag does not start a selection.

The selection follows reading order in either direction. The region is clipped to the rect of the element that handles `OnSelect`, so put the handler on a container to select across its children, or on a single element to limit the selection to it.

Selected cells keep their colors and gain reverse video. When the terminal answers the selection color queries, the terminal's native selection colors are used instead.

`Runtime.SelectedText()` returns the current selected text without calling a handler. ranch never copies a selection by itself. Copying is the application's responsibility through a platform clipboard or an escape sequence written to `Options.Out`.

## Resizing and hover

`Box` and `Table` have an `OnResize func(size ranch.Size)` field and a `Resize ranch.ResizeEdges` field. A press on an enabled edge starts a resize drag instead of a click or a text selection. The edge is the outer rect of the element even where no cell is painted, so a box with no border still resizes on its rightmost column.

`Resize` selects the draggable edges with `ResizeTop`, `ResizeRight`, `ResizeBottom`, and `ResizeLeft`. The zero value `ResizeNone` disables resizing. The combined values are `ResizeHoriz` for the left and right edges, `ResizeVert` for the top and bottom edges, and `ResizeBoth` for all four.

Each motion calls `OnResize` with the total size the element resolves to, measured from the size at the press. A `Box` clamps the resolved size with `BoxStyle.MinWidth`, `MaxWidth`, `MinHeight`, and `MaxHeight`. A `Table` reports unbounded limits. The application stores the size and renders the next frame with it in `BoxStyle.Width` and `BoxStyle.Height`.

```go
ranch.Box{
	Style: ranch.BoxStyle{
		Width:    app.Width,
		Height:   app.Height,
		MinWidth: 10,
		MinHeight: 3,
		Border:   ranch.BorderOutline{},
	},
	Resize: ranch.ResizeHoriz,
	OnResize: func(size ranch.Size) {
		app.Width = size.Width
	},
}
```

With hover enabled, the engine changes the pointer shape over a resizable edge with OSC 22. The shapes are `ew-resize` for left and right edges, `ns-resize` for top and bottom edges, `nwse-resize` for any corner, and `default` everywhere else. Terminals that do not support OSC 22 ignore the sequence.

The node helpers are `Node.ResizeAt(p) (func(ranch.Size), ranch.ResizeEdges, bool)`. A custom element can implement `ranch.Resizable` with a `ResizeHandle() (func(ranch.Size), ranch.ResizeEdges)` method, and `ranch.ResizeLimits` to bound the resolved size.

## Dragging

`ranch.DragRegion` wraps a child and reports pointer drags over its painted cells: `OnDragStart` runs on a left-button press, `OnDrag` runs on each pointer motion while the button is held, and `OnDragEnd` runs on release. A drag consumes the press, so the element under the region does not also receive a click or start a text selection. It draws nothing itself.

```go
ranch.DragRegion{
	Child: window,
	OnDragStart: func(event ranch.DragEvent) { app.start = event.Point },
	OnDrag: func(event ranch.DragEvent) {
		app.Offset = event.Delta()
	},
	OnDragEnd: func(event ranch.DragEvent) { app.commit(event.Delta()) },
}
```

`ranch.DragEvent` carries `Start`, the frame cell where the press landed, and `Point`, the current frame cell. `Delta()` reports the pointer movement since the press. Both points stay in frame cells when the dragged element moves under the pointer.

With hover enabled, the engine sends the `grab` OSC 22 pointer shape over a drag region and `grabbing` while a drag is active. Terminals that do not support OSC 22 ignore the sequence.

The node helper is `Node.DragAt(p) (ranch.DragCallbacks, ranch.Rect, bool)`. A custom element can implement `ranch.DragSource` with a `DragHandle() ranch.DragCallbacks` method.

### Value drags

For moving data between elements use `ranch.Draggable` and `ranch.DropZone`. A `Draggable` carries a `ranch.DragItem{Kind, ID}`. A press starts a drag only after the pointer leaves the pressed cell, so a press released without moving runs `OnClick`. `DropZone` accepts items with `Accepts`, reports an insertion slot from `Index`, and runs `OnDrop(item, index)` on release. A drop zone's `Highlight` overlay covers its cells while it is the active target.

```go
ranch.Draggable{
	Item:    ranch.DragItem{Kind: "card", ID: card.ID},
	OnClick: func() { app.open(card) },
	Child:   cardView,
}

ranch.DropZone{
	ID:      column.Title,
	Accepts: func(item ranch.DragItem) bool { return item.Kind == "card" },
	Index:   func(p ranch.Point, size ranch.Size) int { return app.slotAt(p.Y) },
	OnDrop:  func(item ranch.DragItem, at int) { app.moveCard(item.ID, at) },
	Child:   columnView,
}
```

`ranch.ActiveDrag()` reports the drag of the frame being rendered as a `ranch.DragState` (`Active`, `Pending`, `Item`, `Start`, `Point`, `HasTarget`, `Target`, `TargetID`, `Index`, and `Delta()`), so a component can highlight the dragged card or active column. `Node.DropAt(p, item)` resolves the deepest accepting drop zone and returns a `ranch.DropTarget` whose `Drop(item)` runs the zone's callback.

`ranch.SortableList[T]` stacks items and reorders them by dragging one over another, reporting `OnMove(from, to)` with final indices. `ranch.Movable` places a child at `Pos`, clamps it inside `Bounds`, and reports drag movement through `OnMove` for free-roam layers.

A drag cancels on `Esc` without dropping. See [todo-kanban](../example/todo-kanban/main.go) for a complete board built on this API.

`ranch.Split` combines two panes and a draggable divider. It applies the same resize limits and calls `OnResize` with the first pane's resolved size. See [Split](components/split.md).

## Wheel and scrolling

The engine sends a wheel event to the deepest scrollable element under the pointer. A `ScrollView`, `ListView`, or `Table` scrolls its own content and consumes the event. When no scrollable element is under the pointer, the wheel scrolls the alternate-screen viewport.

`PgUp` and `PgDn` scroll the alternate screen when no earlier layer handles them. Wheel events require mouse reporting. Page keys and `Runtime.ScrollBy` work without it. See [Scrolling](runtime.md#scrolling) and [ScrollView and ListView](components/scroll.md).
