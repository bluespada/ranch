package rentest_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/rentest"
)

type counterApp struct {
	store *ranch.Store[int]
}

func (c *counterApp) Render() ranch.Element {
	n := ranch.Use(c.store, func(v *int) int { return *v })
	return ranch.Text{Child: strings.Repeat("x", n)}
}

func (c *counterApp) OnKey(key ranch.Key) bool {
	switch key.Code {
	case ranch.KeyDown:
		c.store.Update(func(v *int) { *v++ })
		return true
	case ranch.KeyQ:
		ranch.Quit()
		return true
	}
	return false
}

type typedApp struct {
	store *ranch.Store[string]
}

func (t *typedApp) Render() ranch.Element {
	return ranch.Text{Child: "v=" + ranch.Use(t.store, func(v *string) string { return *v })}
}

type clickApp struct {
	clicks  *int
	presses *int
}

func (c *clickApp) Render() ranch.Element {
	return ranch.Box{
		Style:   ranch.BoxStyle{Width: 8, Height: 2, Background: ranch.ColorBlue},
		OnPress: func() { *c.presses++ },
		OnClick: func() { *c.clicks++ },
	}
}

func TestRenderAndText(t *testing.T) {
	t.Run("first frame is drawn and readable", func(t *testing.T) {
		app := &counterApp{store: ranch.NewStore(3)}
		h := rentest.Render(t, app, rentest.Size{Width: 10, Height: 3})
		defer h.Close()
		if !strings.Contains(h.Text(), "xxx") {
			t.Fatalf("Text() = %q, want the counter row", h.Text())
		}
	})

	t.Run("zero size defaults to a usable viewport", func(t *testing.T) {
		h := rentest.Render(t, ranch.Text{Child: "hi"}, rentest.Size{})
		defer h.Close()
		if !strings.Contains(h.Text(), "hi") {
			t.Fatalf("Text() = %q, want hi", h.Text())
		}
	})
}

func TestKeyAndTypeInteraction(t *testing.T) {
	t.Run("Key drives OnKey handlers", func(t *testing.T) {
		app := &counterApp{store: ranch.NewStore(1)}
		h := rentest.Render(t, app, rentest.Size{Width: 10, Height: 3})
		defer h.Close()

		h.Key(ranch.KeyDown)
		h.Key(ranch.KeyDown)
		if got := app.store.Get(); got != 3 {
			t.Fatalf("store = %d, want 3 after two Down keys", got)
		}
		if !strings.Contains(h.Text(), "xxx") {
			t.Fatalf("Text() = %q, want three bars after keys", h.Text())
		}
	})

	t.Run("Type sends each rune", func(t *testing.T) {
		app := &typedApp{store: ranch.NewStore("")}
		h := rentest.Render(t, app, rentest.Size{Width: 10, Height: 3})
		defer h.Close()

		// No input element is focused, so typing only proves the harness
		// delivers bytes without error; the store stays empty.
		h.Type("ab")
		if got := app.store.Get(); got != "" {
			t.Fatalf("store = %q, want unchanged without a focused input", got)
		}
	})

	t.Run("typing into a focused input updates its value", func(t *testing.T) {
		store := ranch.NewStore("hi")
		comp := componentFunc(func() ranch.Element {
			return ranch.Input{Value: store.Get(), Focused: true, OnChange: func(v string) { store.Set(v) }}
		})
		h := rentest.Render(t, comp, rentest.Size{Width: 12, Height: 3})
		defer h.Close()

		h.Type("!")
		if got := store.Get(); got != "hi!" {
			t.Fatalf("input value = %q, want hi!", got)
		}
		if !strings.Contains(h.Text(), "hi!") {
			t.Fatalf("Text() = %q, want the typed value", h.Text())
		}
	})
}

type componentFunc func() ranch.Element

func (f componentFunc) Render() ranch.Element { return f() }

func TestClickAndDrag(t *testing.T) {
	t.Run("Click fires OnPress then OnClick", func(t *testing.T) {
		var clicks, presses int
		app := &clickApp{clicks: &clicks, presses: &presses}
		h := rentest.Render(t, app, rentest.Size{Width: 10, Height: 3})
		defer h.Close()

		h.Click(1, 0)
		if presses != 1 {
			t.Fatalf("presses = %d, want 1", presses)
		}
		if clicks != 1 {
			t.Fatalf("clicks = %d, want 1", clicks)
		}
	})

	t.Run("Drag suppresses the click", func(t *testing.T) {
		var clicks, presses int
		app := &clickApp{clicks: &clicks, presses: &presses}
		h := rentest.Render(t, app, rentest.Size{Width: 10, Height: 3})
		defer h.Close()

		h.Drag(rentest.Point{X: 1, Y: 0}, rentest.Point{X: 5, Y: 0})
		if presses != 1 {
			t.Fatalf("presses = %d, want 1 from the drag start", presses)
		}
		if clicks != 0 {
			t.Fatalf("clicks = %d, want 0 after a drag", clicks)
		}
	})
}

func TestResizeAndTick(t *testing.T) {
	t.Run("Resize reflows the tree to the new viewport", func(t *testing.T) {
		app := componentFunc(func() ranch.Element {
			return ranch.Text{Child: "abcdefghij"}
		})
		h := rentest.Render(t, app, rentest.Size{Width: 20, Height: 3})
		defer h.Close()

		first := h.Text()
		if !strings.Contains(first, "abcdefghij") {
			t.Fatalf("before resize Text() = %q, want one line", first)
		}
		h.Resize(5, 3)
		second := h.Text()
		if !strings.Contains(second, "abcde") || !strings.Contains(second, "fghij") {
			t.Fatalf("after resize Text() = %q, want the text wrapped at width 5", second)
		}
	})

	t.Run("Tick settles frames without a clock change", func(t *testing.T) {
		app := &counterApp{store: ranch.NewStore(2)}
		h := rentest.Render(t, app, rentest.Size{Width: 10, Height: 3})
		defer h.Close()

		h.Tick(time.Second)
		if !strings.Contains(h.Text(), "xx") {
			t.Fatalf("Text() after Tick = %q, want the counter row", h.Text())
		}
	})

	t.Run("Close is idempotent", func(t *testing.T) {
		h := rentest.Render(t, ranch.Text{Child: "x"}, rentest.Size{Width: 5, Height: 2})
		h.Close()
		h.Close() // second close must not hang or panic
	})
}
