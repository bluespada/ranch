# Input

`ranch.Input` draws a controlled one-line text field. The application owns the
value and the focus flag, and the engine turns key presses into edits.

`Input` is the single-line field used for prompts, search boxes, and the message
composer of a chat interface. ranch is built to run agentic harnesses and
streaming chat front ends in the terminal, so `Input` stays small and
predictable for the prompt row.

```go
ranch.Input{
	Style: ranch.InputStyle{
		Color:       ranch.ColorWhite,
		Background:  ranch.ColorHex("#1E232C"),
		Placeholder: ranch.ColorBrightBlack,
		Cursor:      ranch.ColorBrightCyan,
	},
	Value:       app.Draft,
	Placeholder: "new task",
	Focused:     app.Editing,
	OnChange:    app.setDraft,
	OnClick:     app.startEditing,
}
```

## Fields

- `Value string` is the current text. The field draws whatever the application
  returns on the next frame.
- `Placeholder string` is drawn when `Value` is empty.
- `OnChange func(value string)` receives the whole new value after an edit. It
  is not called when a key is rejected, such as a letter in a `NumberInput`.
- `OnClick func()` runs when the user clicks the input. It needs
  `Options.Mouse` true and is usually where the application sets `Focused`.
- `Focused bool` reports whether keys go to this input. The application sets it.
- `NumberInput bool` accepts only the digits 0 through 9.
- `ObscureText bool` hides the value, for a password field.
- `ObscureLabel string` is repeated once per value rune when `ObscureText` is on.
  An empty label uses `*`.
- `Style ranch.InputStyle` sets the appearance.

## InputStyle

- `Color` is the value foreground.
- `Background` fills the whole input row.
- `Placeholder` is the placeholder foreground.
- `Cursor` is the background of the cursor cell. `ColorDefault` reverses the
  cursor cell instead.
- `Attrs` sets text attributes on the value, using the `ranch.Attrs` flags from
  [styles](styles.md).
- `Alignment` places the value and cursor horizontally inside the row. The zero
  value starts at the left edge.

## Editing and keys

The engine finds the first focused input in the painted tree and routes keys to
it before application handlers. A focused input consumes printable keys and
`Backspace`. Named keys such as `Enter`, `Tab`, arrows, and control combinations
still reach the application or the engine, so an application can bind them to
focus changes or submit actions.

The editor appends and backspaces at the end of the value. Cursor movement with
arrows is not implemented yet. A rejected key leaves `OnChange` uncalled. For
example, a letter in a `NumberInput` is consumed by the field but does not
change `Value`.

## Measurement

`Measure` reports the wider of the value and the placeholder plus one cell for
the cursor, clipped to the parent width. The height is always one row. `Paint`
fills the row with the background, draws the value or placeholder, and draws the
cursor cell when `Focused` is true.
