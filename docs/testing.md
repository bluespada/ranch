# Testing

`pkg/rentest` runs an application against an in-memory terminal and drives it without a TTY. The runtime, engine, scopes, renderer, and input parser all run for real.

```go
func TestCounter(t *testing.T) {
	h := rentest.Render(t, NewApp(), rentest.Size{Width: 80, Height: 24})
	defer h.Close()

	h.Click(4, 2)
	if !strings.Contains(h.Text(), "count: 1") {
		t.Fatal(h.Text())
	}
}
```

## Input

- `Key(ranch.KeyCode)` sends one key press with no modifiers.
- `Press(ranch.Key)` sends one key with modifiers. `Mods` is a bit set; combine flags with `|`, for example `ranch.ModShift|ranch.ModCtrl`.
- `Type("hello")` sends one key press per rune.
- `Click(x, y)` sends a left press and release.
- `Drag(from, to)` sends a left press, motion, and release.
- `Hover(x, y)` moves the pointer without a button.
- `Release(x, y)` releases the left button.
- `Wheel(delta)` sends wheel notches at the viewport center; `WheelAt(x, y, delta)` sends them at a cell.
- `Resize(width, height)` changes the viewport and settles a frame.

Shift+Tab is `Press(ranch.Key{Code: ranch.KeyTab, Mods: ranch.ModShift})`; `Key(ranch.KeyTab)` sends plain Tab.

## Reading the screen

- `Text()` returns rows joined by newlines, trailing spaces trimmed.
- `Lines()` returns one full-width row per line.
- `Cell(x, y)` returns the text in one cell, or a space for an empty cell.
- `Size()` reports the current viewport.
- `Frames()` reports how many frames completed.

## Waiting

- `Wait()` waits until the screen is stable after a wake request. It does not wait for content to appear.
- `Tick(d)` advances the harness clock by a duration and waits for one frame.
- `WaitFor(func() bool)` polls until the predicate is true or 5 seconds pass. It returns whether the predicate became true.
- `WaitText(substr)` calls `WaitFor` with `strings.Contains(h.Text(), substr)` and returns the same bool. Check the result; a timeout does not fail the test by itself.

## Golden files

```go
h := rentest.Render(t, NewApp(), rentest.Size{Width: 60, Height: 12})
defer h.Close()
rentest.AssertGolden(t, "counter", h.Text())
```

The golden path is `testdata/name.golden` relative to the package directory. Run `go test -update` to write or rewrite every golden file the run touches; the directory is created when missing. A mismatch prints the expected and actual strings. The file stores the string passed in, so use `Text()` (which trims trailing spaces) or `Lines()` (full width) consistently.

## Components

`rentest` drives a whole application. For a single element, paint it into a small frame with `ranch.NewPainter` or `element.NewPainterIn` and inspect the recorded nodes, as shown in [Custom elements](custom-elements.md#testing-an-element).
