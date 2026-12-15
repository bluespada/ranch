package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
)

// inputEngine returns an engine drawing onto a 12 by 3 alternate screen, so a
// test can install a focused input and send keys to it.
func inputEngine(out *strings.Builder, config Config) *Engine {
	engine := &Engine{
		term:   renderer.OpenTerminal(nil, out),
		state:  state.New(screen.Alt, 12, 3),
		front:  renderer.NewBuffer(12, 3),
		back:   renderer.NewBuffer(12, 3),
		config: config,
	}
	engine.writer = renderer.NewWriter(engine.term.Writer(), false)
	return engine
}

func keyPress(code input.KeyCode, text string) input.Key {
	return input.Key{Code: code, Text: text, Kind: input.KeyPress}
}

func TestFocusedInput(t *testing.T) {
	t.Run("should_append_a_printable_key_when_the_input_is_focused", func(t *testing.T) {
		var out strings.Builder
		var changed string
		engine := inputEngine(&out, Config{})
		drawErr := engine.draw(func(Frame) element.Element {
			return element.Input{
				Value:   "hi",
				Focused: true,
				OnChange: func(value string) {
					changed = value
				},
			}
		})

		quit := engine.dispatch(keyPress(input.KeyX, "x"), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if quit {
			t.Fatalf("dispatch(x) = quit, want the input to consume it")
		}
		if changed != "hix" {
			t.Fatalf("changed value = %q, want %q", changed, "hix")
		}
	})

	t.Run("should_remove_the_last_rune_when_backspace_is_pressed", func(t *testing.T) {
		var out strings.Builder
		var changed string
		engine := inputEngine(&out, Config{})
		drawErr := engine.draw(func(Frame) element.Element {
			return element.Input{
				Value:   "hé",
				Focused: true,
				OnChange: func(value string) {
					changed = value
				},
			}
		})

		engine.dispatch(keyPress(input.KeyBackspace, ""), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if changed != "h" {
			t.Fatalf("changed value = %q, want %q", changed, "h")
		}
	})

	t.Run("should_append_a_digit_when_number_input_is_set", func(t *testing.T) {
		var out strings.Builder
		var changed string
		engine := inputEngine(&out, Config{})
		drawErr := engine.draw(func(Frame) element.Element {
			return element.Input{
				Value:       "12",
				Focused:     true,
				NumberInput: true,
				OnChange: func(value string) {
					changed = value
				},
			}
		})

		engine.dispatch(keyPress(input.Key3, "3"), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if changed != "123" {
			t.Fatalf("changed value = %q, want %q", changed, "123")
		}
	})

	t.Run("should_consume_a_letter_without_changing_when_number_input_is_set", func(t *testing.T) {
		var out strings.Builder
		var changed string
		engine := inputEngine(&out, Config{})
		drawErr := engine.draw(func(Frame) element.Element {
			return element.Input{
				Value:       "12",
				Focused:     true,
				NumberInput: true,
				OnChange: func(value string) {
					changed = value
				},
			}
		})

		quit := engine.dispatch(keyPress(input.KeyX, "x"), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if quit {
			t.Fatalf("dispatch(x) = quit, want the input to consume it")
		}
		if changed != "" {
			t.Fatalf("changed value = %q, want no change", changed)
		}
	})

	t.Run("should_consume_q_so_the_loop_does_not_quit_when_the_input_is_focused", func(t *testing.T) {
		var out strings.Builder
		var changed string
		engine := inputEngine(&out, Config{})
		drawErr := engine.draw(func(Frame) element.Element {
			return element.Input{
				Value:   "",
				Focused: true,
				OnChange: func(value string) {
					changed = value
				},
			}
		})

		quit := engine.dispatch(keyPress(input.KeyQ, "q"), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if quit {
			t.Fatalf("dispatch(q) = quit, want the input to consume it")
		}
		if changed != "q" {
			t.Fatalf("changed value = %q, want %q", changed, "q")
		}
	})

	t.Run("should_not_quit_on_q_when_the_input_is_not_focused", func(t *testing.T) {
		var out strings.Builder
		var changed string
		engine := inputEngine(&out, Config{})
		drawErr := engine.draw(func(Frame) element.Element {
			return element.Input{
				Value: "",
				OnChange: func(value string) {
					changed = value
				},
			}
		})

		quit := engine.dispatch(keyPress(input.KeyQ, "q"), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if quit {
			t.Fatalf("dispatch(q) = quit, want no quit since q is not a default quit key")
		}
		if changed != "" {
			t.Fatalf("changed value = %q, want no change", changed)
		}
	})

	t.Run("should_leave_control_c_to_the_quit_key_when_the_input_is_focused", func(t *testing.T) {
		var out strings.Builder
		var changed string
		engine := inputEngine(&out, Config{CtrlCExit: true})
		drawErr := engine.draw(func(Frame) element.Element {
			return element.Input{
				Value:   "",
				Focused: true,
				OnChange: func(value string) {
					changed = value
				},
			}
		})

		quit := engine.dispatch(input.Key{Code: input.KeyC, Mods: input.ModCtrl, Kind: input.KeyPress}, Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if !quit {
			t.Fatalf("dispatch(ctrl+c) = no quit, want quit")
		}
		if changed != "" {
			t.Fatalf("changed value = %q, want no change", changed)
		}
	})

	t.Run("should_leave_arrow_keys_for_the_application_when_the_input_is_focused", func(t *testing.T) {
		var out strings.Builder
		var changed string
		engine := inputEngine(&out, Config{})
		drawErr := engine.draw(func(Frame) element.Element {
			return element.Input{
				Value:   "hi",
				Focused: true,
				OnChange: func(value string) {
					changed = value
				},
			}
		})

		quit := engine.dispatch(keyPress(input.KeyUp, ""), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if quit {
			t.Fatalf("dispatch(up) = quit, want no quit")
		}
		if changed != "" {
			t.Fatalf("changed value = %q, want no change", changed)
		}
	})

	t.Run("should_leave_enter_for_the_application_when_the_input_is_focused", func(t *testing.T) {
		var out strings.Builder
		var changed string
		engine := inputEngine(&out, Config{})
		drawErr := engine.draw(func(Frame) element.Element {
			return element.Input{
				Value:   "hi",
				Focused: true,
				OnChange: func(value string) {
					changed = value
				},
			}
		})

		quit := engine.dispatch(keyPress(input.KeyEnter, ""), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if quit {
			t.Fatalf("dispatch(enter) = quit, want no quit")
		}
		if changed != "" {
			t.Fatalf("changed value = %q, want no change", changed)
		}
	})
}
