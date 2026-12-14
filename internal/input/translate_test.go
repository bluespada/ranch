package input_test

import (
	"testing"

	xinput "github.com/charmbracelet/x/input"

	"github.com/bluespada/ranch/internal/input"
	pkginput "github.com/bluespada/ranch/pkg/input"
)

func TestTranslateKey(t *testing.T) {
	t.Run("should_translate_press_when_a_letter_key_is_pressed", func(t *testing.T) {
		event := xinput.KeyPressEvent(xinput.Key{Code: 'q', Text: "q"})

		got, ok := input.Translate(event)

		if !ok {
			t.Fatalf("Translate() = ignored, want a key event")
		}
		key, isKey := got.(pkginput.Key)
		if !isKey {
			t.Fatalf("Translate() = %T, want pkginput.Key", got)
		}
		want := pkginput.Key{Code: 'q', Text: "q", Kind: pkginput.KeyPress}
		if key != want {
			t.Fatalf("Translate() = %+v, want %+v", key, want)
		}
	})

	t.Run("should_report_repeat_when_the_key_is_held", func(t *testing.T) {
		event := xinput.KeyPressEvent(xinput.Key{Code: 'a', IsRepeat: true})

		got, ok := input.Translate(event)

		if !ok {
			t.Fatalf("Translate() = ignored, want a key event")
		}
		key := got.(pkginput.Key)
		if key.Kind != pkginput.KeyRepeat {
			t.Fatalf("Translate().Kind = %v, want %v", key.Kind, pkginput.KeyRepeat)
		}
	})

	t.Run("should_report_release_when_the_key_is_released", func(t *testing.T) {
		event := xinput.KeyReleaseEvent(xinput.Key{Code: 'a'})

		got, ok := input.Translate(event)

		if !ok {
			t.Fatalf("Translate() = ignored, want a key event")
		}
		key := got.(pkginput.Key)
		if key.Kind != pkginput.KeyRelease {
			t.Fatalf("Translate().Kind = %v, want %v", key.Kind, pkginput.KeyRelease)
		}
	})

	t.Run("should_translate_modifiers_when_several_are_held", func(t *testing.T) {
		event := xinput.KeyPressEvent(xinput.Key{Code: 'q', Mod: xinput.ModCtrl | xinput.ModAlt})

		got, ok := input.Translate(event)

		if !ok {
			t.Fatalf("Translate() = ignored, want a key event")
		}
		key := got.(pkginput.Key)
		want := pkginput.ModCtrl | pkginput.ModAlt
		if key.Mods != want {
			t.Fatalf("Translate().Mods = %v, want %v", key.Mods, want)
		}
	})

	t.Run("should_translate_named_key_when_an_arrow_is_pressed", func(t *testing.T) {
		event := xinput.KeyPressEvent(xinput.Key{Code: xinput.KeyUp})

		got, ok := input.Translate(event)

		if !ok {
			t.Fatalf("Translate() = ignored, want a key event")
		}
		key := got.(pkginput.Key)
		if key.Code != pkginput.KeyUp {
			t.Fatalf("Translate().Code = %v, want %v", key.Code, pkginput.KeyUp)
		}
	})
}

func TestTranslateMouse(t *testing.T) {
	t.Run("should_translate_click_when_the_left_button_is_pressed", func(t *testing.T) {
		event := xinput.MouseClickEvent(xinput.Mouse{X: 3, Y: 2, Button: xinput.MouseLeft})

		got, ok := input.Translate(event)

		if !ok {
			t.Fatalf("Translate() = ignored, want a mouse event")
		}
		mouse, isMouse := got.(pkginput.Mouse)
		if !isMouse {
			t.Fatalf("Translate() = %T, want pkginput.Mouse", got)
		}
		want := pkginput.Mouse{X: 3, Y: 2, Button: pkginput.ButtonLeft, Kind: pkginput.MouseClick}
		if mouse != want {
			t.Fatalf("Translate() = %+v, want %+v", mouse, want)
		}
	})

	t.Run("should_translate_release_when_the_button_is_released", func(t *testing.T) {
		event := xinput.MouseReleaseEvent(xinput.Mouse{X: 1, Y: 1, Button: xinput.MouseLeft})

		got, ok := input.Translate(event)

		if !ok {
			t.Fatalf("Translate() = ignored, want a mouse event")
		}
		mouse := got.(pkginput.Mouse)
		if mouse.Kind != pkginput.MouseRelease {
			t.Fatalf("Translate().Kind = %v, want %v", mouse.Kind, pkginput.MouseRelease)
		}
	})

	t.Run("should_translate_motion_when_the_pointer_moves", func(t *testing.T) {
		event := xinput.MouseMotionEvent(xinput.Mouse{X: 5, Y: 4})

		got, ok := input.Translate(event)

		if !ok {
			t.Fatalf("Translate() = ignored, want a mouse event")
		}
		mouse := got.(pkginput.Mouse)
		if mouse.Kind != pkginput.MouseMotion {
			t.Fatalf("Translate().Kind = %v, want %v", mouse.Kind, pkginput.MouseMotion)
		}
	})

	t.Run("should_translate_wheel_when_the_wheel_turns_up", func(t *testing.T) {
		event := xinput.MouseWheelEvent(xinput.Mouse{X: 2, Y: 2, Button: xinput.MouseWheelUp})

		got, ok := input.Translate(event)

		if !ok {
			t.Fatalf("Translate() = ignored, want a mouse event")
		}
		mouse := got.(pkginput.Mouse)
		want := pkginput.Mouse{X: 2, Y: 2, Button: pkginput.ButtonWheelUp, Kind: pkginput.MouseWheel}
		if mouse != want {
			t.Fatalf("Translate() = %+v, want %+v", mouse, want)
		}
	})
}

func TestTranslateIgnores(t *testing.T) {
	t.Run("should_ignore_window_size_when_the_terminal_resizes", func(t *testing.T) {
		if _, ok := input.Translate(xinput.WindowSizeEvent{}); ok {
			t.Fatalf("Translate(WindowSizeEvent) = kept, want ignored")
		}
	})

	t.Run("should_ignore_paste_when_text_is_pasted", func(t *testing.T) {
		if _, ok := input.Translate(xinput.PasteEvent("pasted")); ok {
			t.Fatalf("Translate(PasteEvent) = kept, want ignored")
		}
	})

	t.Run("should_ignore_unknown_when_the_event_was_not_parsed", func(t *testing.T) {
		if _, ok := input.Translate(xinput.UnknownEvent("?")); ok {
			t.Fatalf("Translate(UnknownEvent) = kept, want ignored")
		}
	})
}
