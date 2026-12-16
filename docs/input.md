# Input

Components handle keyboard input through interfaces and pointer input through handlers on elements. The engine owns the terminal input loop and sends events to the component that is rendering.

## Quit keys and key order

No key stops the loop by default: `q`, `Q`, `Esc`, and `Ctrl+C` all reach the application. `Options.CtrlCExit` opts in to `Ctrl+C` as a quit key. A key press goes through this order:

1. A focused `Input` runs `Style.CurPosHandler` when `Cursor` is set and the handler is present, then handles printable keys, `Backspace`, and, in multi-line mode, `Enter`. It also handles `Left`, `Right`, `Home`, `End`, `Ctrl+Home`, `Ctrl+End`, `Delete`, and, in multi-line mode, `Up` and `Down`. A key it handles does not reach the application or the engine.
2. `KeyBinder.Keybinds()` is checked in order. The first bind whose modifiers and key code match runs its handler and consumes the key. A matched bind stops the engine from applying its own quit keys or page keys.
3. `KeyPresser.OnKeyPress` runs. It returns nothing, so it cannot consume the key. Page keys and quit keys still run after it.
4. On the alternate screen, `PgUp` and `PgDn` scroll the viewport.
5. A `Ctrl+C` press requests a quit when `Options.CtrlCExit` is set.

An application binds its own quit key with `ranch.Quit`:

```go
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Keys: []ranch.KeyCode{ranch.KeyQ, 'Q', ranch.KeyEsc}, Handler: ranch.Quit},
	}
}
```

## Overlapping binds

`Keybinds` is one ordered list and the first matching bind wins, so two components
asking for the same combination cannot both run. When a parent component owns a
child component, the parent decides precedence by the order it returns the
merged list: put the focused or child component's binds first and the parent's
global binds after them. A parent override is then a pair of entries, the child's
bind included only while the child is active. The engine has no component tree
and no focus model, so it does not arbitrate between two handlers for the same
key.

Key repeats take the press path except that they never quit. Key releases go only to `KeyReleaser.OnKeyRelease` and never quit or scroll. Most terminals never report releases. Those events require the Kitty keyboard protocol, which the engine asks for on start.

## Key types

`ranch.Key` describes one key event:

- `Code KeyCode` is the key code.
- `Text string` is the printable text the key produced. It is empty for named keys and for combinations that produce no text.
- `Mods Mods` lists the modifiers held while the key was pressed.
- `Kind KeyKind` is `KeyPress`, `KeyRepeat`, or `KeyRelease`.

`ranch.KeyCode` uses the printable rune for a character key. The named constants cover common keys:

- Control keys: `KeyEsc`, `KeyEnter`, `KeyTab`, `KeyBackspace`, `KeySpace`.
- Named keys: `KeyUp`, `KeyDown`, `KeyLeft`, `KeyRight`, `KeyHome`, `KeyEnd`, `KeyPgUp`, `KeyPgDown`, `KeyInsert`, `KeyDelete`.
- Letter keys: `KeyA` through `KeyZ`. They hold the unshifted rune the terminal reports.
- Digit keys: `Key0` through `Key9`.

`ranch.Mods` combines `ModShift`, `ModAlt`, `ModCtrl`, and `ModSuper` with `|`. `Mods.Contains(other)` reports whether every bit in `other` is set. A bind matches with `Keybind.Matches(key)`, which compares modifiers and the key code and ignores the event kind. `Keybind.Keys` lists alternative key codes under the same modifiers, so `Keys: []ranch.KeyCode{ranch.KeyUp, ranch.KeyK}` binds both with one handler. A bind with a nil `Handler` still consumes the key.

The lower-level `pkg/input` package defines `Key`, `Mouse`, and the `Event` interface. The root `ranch` package re-exports the input types an application normally uses, so one import is enough for a tree and its handlers.

## Key handlers

Implement `KeyPresser` to observe presses and repeats:

```go
func (app *App) OnKeyPress(key ranch.Key) {
	if key.Code == ranch.KeySpace {
		app.toggle()
	}
}
```

Implement `KeyBinder` to bind combinations that consume the key:

```go
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Mods: ranch.ModCtrl, Key: ranch.KeyT, Handler: app.toggle},
	}
}
```

Implement `KeyReleaser` when key releases matter:

```go
func (app *App) OnKeyRelease(key ranch.Key) {
	// Runs only on terminals that report releases.
}
```

Implement `InputFocuser` on the component passed to `Runtime.Render` to observe
which `Input` is focused:

```go
func (app *App) OnInputFocus(input ranch.Input) {}
func (app *App) OnInputBlur(input ranch.Input)  {}
```

The engine records the focused input's painted node path after each frame. It
calls `OnInputFocus` once when a focused input first appears and `OnInputBlur`
when that input loses focus or leaves the tree. Switching between two inputs
calls blur for the old input, then focus for the new one. Replacing an input at
the same path while it stays focused does not fire again. When several inputs
set `Focused`, the first in painted order owns keys and focus; lookup stops at
an `InputBlocker`.

## Pointer events

`ranch.Mouse` describes one pointer event in frame cells. `X` is the column and `Y` is the row, with `(0,0)` at the top left of the frame. `Button` is a `MouseButton`, `Mods` is a `Mods` set, and `Kind` is a `MouseKind`.

The mouse kinds are `MouseClick`, `MouseRelease`, `MouseMotion`, and `MouseWheel`. The buttons are `ButtonNone`, `ButtonLeft`, `ButtonMiddle`, `ButtonRight`, `ButtonWheelUp`, `ButtonWheelDown`, `ButtonWheelLeft`, and `ButtonWheelRight`.

Applications normally act on pointer input through element handlers. There is no component-level mouse callback. Pointer input stays off until `Options.Mouse` is true. Enabling it also takes the mouse from terminal native selection.

## Clicks

`Box`, `Text`, and `Input` have an `OnClick func()` field. `Table` reports row clicks through `OnSelect func(index int)`. A click runs on pointer release when the press and release land on the same cell.

Hit testing uses painted cells, not layout rects. The blank tail of a text row and transparent padding are not click targets. A click goes to the deepest painted node with a handler and bubbles to parents when the child has none. A child handler stops the bubble.

The node helpers are `Node.Click()`, `Node.ClickAt(p)`, `Node.ClickableAt(p)`, and `ClickHandler(n)`. `Clickable` is closed to the `element` package. Custom element types can use clicks only through the built-in types.

## Selection

`Box` and `Text` have an `OnSelect func(text string)` field. A selection starts only after a left-button drag leaves the pressed cell, and only when the node under the press or one of its parents handles `OnSelect`; a click without a drag never highlights cells. A scrollbar press runs a scrollbar drag instead of starting a selection. The selection follows reading order even when the drag goes up or left. When the drag ends, the element under the press receives the selected text. If that element has no handler, the selection bubbles to a parent.

The selection region is clipped to the rect of the element whose `OnSelect` receives it, so dragging outside that element does not grow the highlight across unrelated parts of the interface. Put `OnSelect` on a container to select across its children.

Selected cells keep their own colors and gain reverse video. When the terminal answers the selection color queries (OSC 17 and OSC 19), their highlight background and foreground are used instead so the block follows the terminal's native selection palette.

`Runtime.SelectedText()` returns the current selected text without calling a handler. ranch never copies a selection by itself. Copying is the application's responsibility, whether that means writing clipboard escape sequences through `Options.Out`, running a platform clipboard program, or ignoring the text.

The node helpers are `Node.SelectAt(p, text)`, `Node.SelectableAt(p)`, and `SelectHandler(n)`. `Selectable` is closed to the `element` package. `Table` selection is a row highlight driven by `Table.Selected` and `OnSelect`, not a drag selection handler.

## Resizing and hover

`Box` has an `OnResize func(delta ranch.Size)` field and a `Resize ranch.ResizeEdges` field. With `Options.Mouse` true, a press on a painted edge of a resizable box starts a resize drag instead of a click or text selection. Each motion calls `OnResize` with the cell change since the previous event. Positive `Width` or `Height` grows the box. Dragging the left or top edge inverts the delta so moving outward still grows the box.

`Resize` selects the draggable edges with `ResizeTop`, `ResizeRight`, `ResizeBottom`, and `ResizeLeft`. Combine values with `|`. Zero uses `ResizeRight | ResizeBottom`. Leave `OnResize` nil to make a box unresizable.

The application owns the size. Store it in state, apply the delta with a clamp, and render the next frame with `BoxStyle.Width` and `BoxStyle.Height`. See [Box](components/box.md) for a resizing example.

With `Options.Hover` true together with `Options.Mouse`, the engine receives pointer motion when no button is held and changes the pointer shape over a resizable edge with OSC 22. The shapes are `ew-resize` for left and right edges, `ns-resize` for top and bottom edges, `nwse-resize` for a corner, and `default` everywhere else. Terminals that do not support OSC 22 ignore the sequence. The engine returns the pointer to `default` when the loop ends.

The node helpers are `Node.ResizeAt(p) (func(ranch.Size), ranch.ResizeEdges, bool)`. `Box` and `Table` implement `Resizable` with a `ResizeHandle() (func(ranch.Size), ranch.ResizeEdges)` method. A custom element can implement the same method to make its painted cells a drag handle.

## Wheel and page keys

The wheel scrolls the alternate screen when `Options.Mouse` is true. `PgUp` and `PgDn` scroll without mouse reporting. See [Runtime and options](runtime.md#scrolling) for the scroll rules and `Runtime.ScrollBy`.
