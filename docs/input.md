# Input

The engine owns the terminal input loop. A component handles keys by implementing `ranch.KeyHandler`; elements handle pointer events through callback fields.

## Key routing order

For each key press or repeat, the engine dispatches in this order and stops at the first consumer:

1. The focused `ranch.Input` handles typing, `Backspace`, `Delete`, and navigation keys. Typing a key goes to the input before any quit binding.
2. Painted elements with `OnKey` handle it, deepest last-painted handler first. `ranch.ListView` handles up, down, page up, page down, Home, End, and Enter here when it has a cursor.
3. Route components receive it from the top of the stack down, through `KeyHandler.OnKey`.
4. The root component passed to `Runtime.Render` receives it through `KeyHandler.OnKey`.
5. The engine applies its own scroll keys and then `Ctrl+C` as a quit key.

A handler returns `true` when it consumed the key, which stops the rest of the chain. Key releases are ignored and do not reach element or component handlers, quit, or scroll; most terminals never report releases. Key repeats take the press path and never quit.

```go
func (app *App) OnKey(key ranch.Key) bool {
	switch key.Code {
	case ranch.KeyQ, ranch.KeyEsc:
		ranch.Quit()
		return true
	case ranch.KeyR:
		app.Store.Update(func(s *State) { s.Refresh = !s.Refresh })
		return true
	}
	return false
}
```

`Ctrl+C` exits by default. `Options.DisableCtrlCExit` opts out, so the application can bind any key to `ranch.Quit` or `run.Quit()`.

## Key types

`ranch.Key` describes one key event:

- `Code KeyCode` is the key code. A printable key uses its rune, so `'q'` and `ranch.KeyQ` are the same value.
- `Text string` is the printable text the key produced, empty for named keys.
- `Mods Mods` lists modifiers: `ModShift`, `ModAlt`, `ModCtrl`, and `ModSuper`, combined with `|`.
- `Kind KeyKind` is `KeyPress`, `KeyRepeat`, or `KeyRelease`.

Named codes include `KeyEsc`, `KeyEnter`, `KeyTab`, `KeyBackspace`, `KeySpace`, the arrow keys, `KeyHome`, `KeyEnd`, `KeyPgUp`, `KeyPgDown`, `KeyInsert`, and `KeyDelete`, along with letter and digit codes. The lower-level definitions live in `pkg/input` and are re-exported by `ranch`.

## Painted element keys

`ranch.KeyHandler` is also implemented by elements. The engine walks painted nodes from the last painted child back, so a modal or overlapping layer gets the key before the page behind it. `ranch.ListView` uses this path for cursor movement and selection. A custom element can implement `OnKey(ranch.Key) bool` on the element itself; `Node.OnKey` and `ranch.KeyHandlerOf` are the node helpers.

## Pointer events

Mouse reporting is on by default. `Options.DisableMouse` turns it off, which also disables hover and the wheel. A pointer event is described by `ranch.Mouse`: `X` and `Y` in frame cells with `(0,0)` at the top left, `Button`, `Mods`, and `Kind`. Kinds are `MouseClick`, `MouseRelease`, `MouseMotion`, and `MouseWheel`; buttons include `ButtonLeft`, `ButtonMiddle`, `ButtonRight`, and the wheel directions.

Applications act on pointer input through element handlers:

- `ranch.Box` and `ranch.Text` have `OnPress func()` on pointer press and `OnClick func()` on release.
- `ranch.Input` has `OnClick func()`, usually used to set `Focused`.
- `ranch.Table` has `OnSelect func(index int)` for row clicks.
- `ranch.Button(label, onPress)` is a `ranch.Text` with `OnClick` set.
- `ranch.Split` handles drags on its divider.

A click runs when press and release land on the same cell. Hit testing follows painted ink, so transparent padding and the blank tail of a text row are not click targets. A click goes to the deepest painted node with a handler and bubbles to parents when the child has none.

## Text selection

`ranch.Box` and `ranch.Text` have `OnSelect func(text string)`. A selection starts only after a left-button drag leaves the pressed cell and the pressed node or one of its parents handles `OnSelect`. A click without a drag never highlights cells. The selection follows reading order even when the drag goes up or left, and it is clipped to the rect of the element whose handler receives it. Put `OnSelect` on a container to select across its children.

Selected cells keep their colors and gain reverse video, or use the terminal's OSC 17 and OSC 19 selection colors when the terminal answers the query. `Runtime.SelectedText()` returns the current selection text. ranch never copies a selection itself. `Node.SelectAt(p, text)`, `Node.SelectableAt(p)`, and `Node.SelectRectAt(p)` are the node helpers.

## Resizing and hover

`ranch.Box` and `ranch.Table` have:

- `Resize ranch.ResizeEdges` selects draggable edges. `ResizeNone` (zero) disables resizing; use `ResizeHoriz`, `ResizeVert`, or `ResizeBoth`, or combine `ResizeTop`, `ResizeRight`, `ResizeBottom`, and `ResizeLeft` with `|`.
- `OnResize func(ranch.Size)` receives the resolved total size after clamping.

A press on an enabled edge of the painted box starts a drag instead of a click or selection. Hit testing uses edge cells, independent of painted ink. `Box` clamps the resolved size with `BoxStyle.MinWidth`, `MaxWidth`, `MinHeight`, and `MaxHeight`; zero bounds are ignored. The application owns the size and renders the next frame with `BoxStyle.Width` and `BoxStyle.Height`.

```go
ranch.Box{
	Style: ranch.BoxStyle{
		Width:    store.Get().Width,
		MinWidth: 10,
		MaxWidth: 60,
		Border:   ranch.BorderOutline{},
	},
	Resize:   ranch.ResizeHoriz,
	OnResize: func(size ranch.Size) {
		store.Update(func(s *State) { s.Width = size.Width })
	},
}
```

With hover enabled, the engine changes the pointer shape over a resizable edge with OSC 22: `ew-resize` for left and right, `ns-resize` for top and bottom, and `nwse-resize` for a corner. Terminals without OSC 22 ignore it. `Node.ResizeAt(p)` reports the handler, edges, and whether an enabled edge covers a point. A custom element implements `ranch.Resizable` with `ResizeHandle() (func(ranch.Size), ranch.ResizeEdges)` and optionally `ranch.ResizeLimits`.

## Wheel and page keys

Scroll views handle the wheel under the pointer before the alternate-screen fallback. Clamping, bar drags, and auto-hide are handled by the shared scroll style; see [ScrollView](components/scroll.md). `PgUp` and `PgDn` scroll the alternate screen after component key handlers. Both need mouse reporting for the wheel; page keys and `Runtime.ScrollBy` work without it.
