# Input

`ranch.Input` draws a controlled text field. The application owns `Value`, `Cursor`, and `Focused`; the engine turns key presses into edits and reports changes through callbacks.

The default layout is one line. Set `Style.InputType` to `ranch.InputTypeMultiLine` to split `Value` on `\n` and scroll up to `Style.MaxLine` rows.

## Prompt field

```go
func (app *App) prompt() ranch.Element {
	return ranch.Input{
		Style: ranch.InputStyle{
			Color:       ranch.ColorWhite,
			Background:  ranch.ColorHex("#1E232C"),
			Placeholder: ranch.ColorBrightBlack,
			Cursor:      ranch.ColorBrightCyan,
		},
		Value:       app.Store.Get().Draft,
		Placeholder: "new task",
		Focused:     app.Store.Get().Editing,
		OnChange:    func(value string) { app.setDraft(value) },
		OnClick:     app.startEditing,
	}
}
```

Key routing gives the focused input typing before component and element key handlers, so typing `q` enters `q` instead of quitting. See [Key routing order](../input.md#key-routing-order).

## Fields

- `Value string` is the current text, drawn as written on the next frame. In multi-line mode, `\n` starts a new line.
- `Placeholder string` is drawn when `Value` is empty.
- `OnChange func(value string)` receives the whole new value after an edit. It is not called when a key is rejected, such as a letter in a number input.
- `OnCursorChange func(cursor ranch.InputCursor)` runs after the caret moves.
- `Cursor *ranch.InputCursor` is the caret position. Nil lets the engine own a default caret for the focused input, starting at the end of `Value`. A non-nil pointer makes the engine edit at that position and write each new position through it.
- `Focused bool` reports whether keys go to this input. The application sets it, usually from `OnClick`.
- `OnClick func()` runs when the user clicks the input. It needs mouse reporting, which is on by default.
- `NumberInput bool` accepts only the digits 0 through 9.
- `ObscureText bool` hides the value. `ObscureLabel` is repeated once per value rune, keeping line breaks; an empty label uses `*`.
- `Style ranch.InputStyle` sets appearance and layout.

`ranch.InputCursor` has `X int` (rune column) and `Y int` (zero-based line). `ranch.InputCursorEnd(value)` returns the end position.

## InputStyle

- `Color` and `Background` set the value foreground and row background.
- `Placeholder` is the placeholder foreground. `Cursor` is the cursor cell background; `ranch.ColorDefault` reverses the cell instead.
- `Attrs` sets text attributes with the `ranch.Attrs` flags from [styles](styles.md).
- `Alignment` places each line and the cursor horizontally when the line fits.
- `InputType` is `InputTypeSingleLine` (zero) or `InputTypeMultiLine`.
- `MaxLine` bounds the visible rows in multi-line mode. Zero shows every line.
- `CurPosHandler func(key ranch.Key, x, y int) (int, int, error)` overrides cursor movement when `Cursor` is non-nil. A nil error moves the cursor to the returned position and consumes the key; an error falls back to built-in handling.

## Editing

A focused input handles printable keys, `Backspace`, `Delete`, and, in multi-line mode, `Enter`. It also handles `Left`, `Right`, `Home`, `End`, `Ctrl+Home`, `Ctrl+End`, and, in multi-line mode, `Up` and `Down`. `Tab`, single-line `Enter`, `Ctrl+Left`, and `Ctrl+Right` reach the application. `Shift` does not change navigation or multi-line `Enter`; `Alt` and `Super` modifiers stay with the application.

When `Cursor` is nil, the engine keeps a default caret starting at the end of `Value`. It restarts at the end when `Value` changes outside an edit. `OnCursorChange` runs for this caret too. A controlled cursor is clamped for painting, but the clamped value is not written back until a handled key moves the caret. `OnChange` and `OnCursorChange` run only when the value or caret actually changes.

Custom cursor keys can run before built-in handling:

```go
var errNotCursorKey = errors.New("not a cursor key")

ranch.Input{
	Style: ranch.InputStyle{
		InputType: ranch.InputTypeMultiLine,
		MaxLine:   4,
		CurPosHandler: func(key ranch.Key, x, y int) (int, int, error) {
			switch key.Code {
			case 'h':
				return x - 1, y, nil
			case 'l':
				return x + 1, y, nil
			}
			return x, y, errNotCursorKey
		},
	},
	Value:  app.Store.Get().Body,
	Cursor: &app.BodyCursor,
}
```

## Overflow and multi-line scrolling

When a line is wider than the field, the visible window follows the caret and keeps it visible. Hidden text on the right shows `...` at the end; hidden text on the left shows `...` at the start; both sides show both marks. Other multi-line lines start at the left edge and end with `...`. The visible rows follow the caret line within `MaxLine`; there is no scrollbar.

## Focus and measurement

Focus lookup follows painted order and stops at an `ranch.InputBlocker`, so a modal route owns keyboard focus while it is open; see [Modal input blocking](../routing.md#input-blocking). When several inputs set `Focused`, the first in painted order owns keys and focus. The engine tracks focus by painted node path, so replacing an input at the same path does not restart its caret.

`Measure` reports the widest line or placeholder plus one cursor cell, clipped to the parent's `MaxWidth`, and clips multi-line height to `MaxLine` and the parent's `MaxHeight`. `Paint` fills the rect with the background, draws the ellipsis window or placeholder, and draws the cursor when `Focused` is true.
