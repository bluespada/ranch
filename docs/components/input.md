# Input

`ranch.Input` draws a controlled text field. The application owns `Value`,
`Cursor`, and `Focused`; the engine turns key presses into edits and reports
changes through callbacks.

The default layout is one line. Set `Style.InputType` to
`ranch.InputTypeMultiLine` to split `Value` on `\n` and scroll up to
`Style.MaxLine` rows.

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
		Value:       app.Draft,
		Placeholder: "new task",
		Focused:     app.Editing,
		OnChange:    func(value string) { app.Draft = value },
		OnClick:     app.startEditing,
	}
}
```

Cursor movement and editing work with this default. The engine keeps a caret
for the focused input and starts it at the end of `Value`. Set
`Cursor: &app.Cursor` when the application wants to store or restore the caret
itself; `InputCursorEnd` reports the end position for a new session.

## Fields

- `Value string` is the current text. The field draws whatever the application
  returns on the next frame. In a multi-line input, `\n` starts a new line.
- `Placeholder string` is drawn when `Value` is empty.
- `OnChange func(value string)` receives the whole new value after an edit. It
  is not called when a key is rejected, such as a letter in a `NumberInput`.
- `OnCursorChange func(cursor InputCursor)` runs after the caret moves,
  including after an edit that moves it. It runs for both the engine default
  caret and a controlled `Cursor`.
- `Cursor *InputCursor` is the caret position. Nil lets the engine own a
  default caret for the focused input, starting at the end of `Value`, so
  navigation works without extra state. When non-nil the engine edits at the
  caret and writes each new position through the pointer.
- `Focused bool` reports whether keys go to this input. The application sets it.
- `OnClick func()` runs when the user clicks the input. It needs
  `Options.Mouse` true and is usually where the application sets `Focused`.
- `NumberInput bool` accepts only the digits 0 through 9.
- `ObscureText bool` hides the value, for a password field.
- `ObscureLabel string` is repeated once per value rune when `ObscureText` is on,
  keeping line breaks intact. An empty label uses `*`.
- `Style ranch.InputStyle` sets the appearance and layout.

`InputCursor` has two fields: `X int` is the rune column and `Y int` is the
zero-based line, counting lines split on `\n`. The zero value is the start of
the value; `ranch.InputCursorEnd(value)` returns the end. Columns count runes,
not display cells.

## InputStyle

- `Color` is the value foreground.
- `Background` fills the whole input rect, including every visible row.
- `Placeholder` is the placeholder foreground.
- `Cursor` is the background of the cursor cell. `ColorDefault` reverses the
  cursor cell instead.
- `Attrs` sets text attributes on the value, using the `ranch.Attrs` flags from
  [styles](styles.md).
- `Alignment` places each line and the cursor horizontally inside the row when
  the line fits. The zero value starts at the left edge. Lines wider than the
  field use the ellipsis window below.
- `InputType` selects `InputTypeSingleLine` or `InputTypeMultiLine`. The zero
  value is single line.
- `MaxLine` bounds the visible rows of a multi-line input when positive. Extra
  lines scroll out of view without a scrollbar. Zero or negative shows every
  line.
- `CurPosHandler` overrides cursor movement for custom keybinds such as
  `h/j/k/l`. It runs before built-in handling for every key press and repeat
  routed to the focused input when `Cursor` is non-nil; when `Cursor` is nil
  the handler is ignored. It receives the key and the current column and line.
  Returning a nil error moves the cursor to the returned position and consumes
  the key; returning an error falls back to the built-in editing and
  navigation. The returned position is clamped to the value: a negative `Y`
  becomes the start of the value, a `Y` past the last line becomes the end of
  the last line, and otherwise `X` clamps to the line length with a minimum of
  zero. Clamping uses the value's start or end for a negative or past-end line,
  so a returned `X` is ignored in those two cases.

## Cursor and editing

The engine routes keys to the first focused `Input` in the painted tree before
application key handlers. Focus lookup follows painted order and stops at an
`InputBlocker`, so a modal route owns keyboard focus while it is open. See
[Routing](../routing.md#modal-input-blocking).

A focused `Input` handles printable keys, `Backspace`, and, in multi-line mode,
`Enter`. It also handles `Left`, `Right`, `Home`, `End`, `Ctrl+Home`,
`Ctrl+End`, `Delete`, and, in multi-line mode, `Up` and `Down`. With `Cursor`
set and `Style.CurPosHandler` present, the handler runs before all built-in
handling and can consume the key; with `Cursor` nil the handler is ignored.
`Ctrl+Left` and `Ctrl+Right` stay with the application. Other keys reach the
application or the engine, including `Tab` and single-line `Enter`.

Navigation moves the caret by rune and crosses line boundaries in multi-line
mode. `Home` and `End` move to the current line's bounds. `Up` and `Down` keep
the column when the target line has room and clamp it to the line length.
`Backspace` at the start of a line joins it with the previous line; `Delete` at
the end joins the next line. `Enter` inserts `\n` at the caret in multi-line
mode. `NumberInput` accepts only ASCII digits. Navigation, `Backspace`, and
`Delete` still work; any other printable key and multi-line `Enter` are consumed
by the field, leave `Value` unchanged, and do not call `OnChange`. Existing
characters in `Value` are drawn as stored.

When `Cursor` is nil, the engine keeps a default caret for the focused input.
It starts at the end of `Value` when focus moves to the input or `Value` changes
outside an edit, and the keys above move it. `OnCursorChange` runs for this
default caret too. Set `Cursor` to own the caret position or to enable
`CurPosHandler`. An unfocused input with `Cursor` nil uses the end of `Value`
for its ellipsis window.

Modifier handling is narrow. `Shift` does not change navigation or multi-line
`Enter`. `Ctrl+Left`, `Ctrl+Right`, `Ctrl+Up`, `Ctrl+Down`, and `Alt` or `Super`
combinations on navigation keys stay with the application. On `Enter`, `Ctrl`,
`Alt`, and `Super` combinations leave multi-line `Enter` to the application;
plain `Enter` and `Shift+Enter` insert a newline in multi-line mode unless
`NumberInput` is set. `Backspace` and `Delete` are handled regardless of
modifiers. When `Cursor` is set, `CurPosHandler` sees every key press and repeat
first.

The engine clamps the caret to `Value` when it paints and before an edit. For a
controlled `Cursor` the clamp is transient: it does not write the clamped
position back to `Cursor` or call `OnCursorChange`. An application that reads
its stored cursor after changing `Value` itself may see an out-of-range value
until a handled key moves the caret. The default caret restarts at the end when
`Value` changes outside an edit. On an edit that moves both, the engine writes
the new position through `Cursor` or the default caret, calls `OnChange` with
the new value, then calls `OnCursorChange` with the new caret. `OnChange` and
`OnCursorChange` run only when the value or caret actually changes.

Custom cursor keys can run before the built-in handling:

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
			case 'k':
				return x, y - 1, nil
			case 'j':
				return x, y + 1, nil
			}
			return x, y, errNotCursorKey
		},
	},
	Value:  app.Body,
	Cursor: &app.BodyCursor,
}
```

A handled key does not insert its character. Returning `errNotCursorKey` lets
the key continue to normal editing and navigation.

## Overflow and multi-line scrolling

When a line is wider than the field, the visible window follows the caret and
keeps the cursor cell visible. When content is hidden on the right, the visible
slice shows the start of the line and ends with `...`, such as `adsfadsf...`.
When content is hidden on the left, the slice starts with `...` and shows the
end, such as `...sdfsfsdf`. When both sides are hidden, the visible slice has
`...` on both sides. The three dots take three cells from the field.

When the cursor is inside a line, the start-anchored window wins when it keeps
the cursor, then the end-anchored window with a leading `...`. When the cursor
is at the end of the line, the end-anchored window uses a leading `...` and
reserves one cell for the cursor; a field too narrow for that clips the suffix
around the cursor without dots. If neither anchor keeps a cursor inside the
line and the field is wider than 6 cells, a window centered on the cursor uses
up to `width - 6` text cells between two `...` marks. Fields of 6 or fewer
cells, or a cursor rune that does not fit the middle window, show a slice
around the caret without dots. Focus does not change the rule; an unfocused
input with `Cursor` nil uses the end of `Value` as its caret.

In multi-line mode the caret line follows that horizontal rule. Other visible
lines that are wider than the field start at the left edge and end with `...`.
The visible rows follow the caret line and stay within `MaxLine`; there is no
scrollbar.

## Focus hooks

Implement `ranch.InputFocuser` on the component passed to `Runtime.Render`
(normally `App`) to observe which `Input` is focused. `OnInputFocus(input)`
runs once after a frame when a focused input first appears, and
`OnInputBlur(input)` runs when that input loses focus or leaves the tree.

Focus is keyed by the focused input's painted node path. Switching to another
input calls blur for the old input and then focus for the new one. Replacing an
input at the same path while it stays focused does not fire again. If several
inputs set `Focused`, the first in painted order owns focus and keys. See
[key handlers](../input.md#key-handlers).

## Measurement

`Measure` reports the width of the widest line or the placeholder plus one cell
for the cursor, clipped to the parent's `MaxWidth`. The extra cell is counted
even when `Cursor` is nil or `Focused` is false; `Paint` draws the cursor only
when `Focused` is true. `Measure` does not reserve cells for ellipses; `Paint`
fits the visible window into the given width. The height is one row for a
single-line input. For a multi-line input, the height is the number of lines in
`Value` split on `\n`, bounded by `MaxLine` and the parent's `MaxHeight`.
`Paint` fills the whole rect with the background, draws the value with the
ellipsis window or the placeholder clipped to the width, and draws the cursor
cell when `Focused` is true.
