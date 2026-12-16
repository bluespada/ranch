package ranch

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	pkginput "github.com/bluespada/ranch/pkg/input"
)

// keyApp is a component that records the key handling a test asserts on.
type keyApp struct {
	pressed  []pkginput.Key
	bindRuns int
}

func (a *keyApp) Render() Element {
	return Text{Child: "app"}
}

func (a *keyApp) OnKeyPress(key pkginput.Key) {
	a.pressed = append(a.pressed, key)
}

func (a *keyApp) Keybinds() []Keybind {
	return []Keybind{{Mods: ModCtrl, Key: KeyT, Handler: func() { a.bindRuns++ }}}
}

// focusApp records the focus callbacks a component receives.
type focusApp struct {
	focused string
	blurred string
}

func (a *focusApp) Render() Element {
	return Text{Child: "app"}
}

func (a *focusApp) OnInputFocus(input Input) {
	a.focused = input.Value
}

func (a *focusApp) OnInputBlur(input Input) {
	a.blurred = input.Value
}

func TestInputFocuserHook(t *testing.T) {
	t.Run("should_wire_focus_callbacks_to_the_engine_hook", func(t *testing.T) {
		app := &focusApp{}
		hooks := hooksOf(app)

		if hooks.FocusedInput == nil {
			t.Fatalf("hooks.FocusedInput = nil, want an input focus hook")
		}
		hooks.FocusedInput(element.Input{Value: "draft"}, true)
		hooks.FocusedInput(element.Input{Value: "draft"}, false)

		if app.focused != "draft" {
			t.Fatalf("OnInputFocus value = %q, want draft", app.focused)
		}
		if app.blurred != "draft" {
			t.Fatalf("OnInputBlur value = %q, want draft", app.blurred)
		}
	})

	t.Run("should_leave_the_hook_unset_when_the_component_does_not_implement_it", func(t *testing.T) {
		hooks := hooksOf(&keyApp{})

		if hooks.FocusedInput != nil {
			t.Fatalf("hooks.FocusedInput = set, want nil")
		}
	})
}

func TestKeyPressHandler(t *testing.T) {
	t.Run("should_run_bind_and_skip_handler_when_bind_matches", func(t *testing.T) {
		app := &keyApp{}
		handler := keyPressHandler(app)

		handled := handler(pkginput.Key{Code: KeyT, Mods: ModCtrl})

		if !handled {
			t.Fatalf("handler(ctrl+t) = false, want true")
		}
		if app.bindRuns != 1 {
			t.Fatalf("bind runs = %d, want 1", app.bindRuns)
		}
		if len(app.pressed) != 0 {
			t.Fatalf("OnKeyPress calls = %d, want 0 when a bind matched", len(app.pressed))
		}
	})

	t.Run("should_call_component_handler_when_no_bind_matches", func(t *testing.T) {
		app := &keyApp{}
		handler := keyPressHandler(app)

		handled := handler(pkginput.Key{Code: KeyA})

		if handled {
			t.Fatalf("handler(a) = true, want false")
		}
		if app.bindRuns != 0 {
			t.Fatalf("bind runs = %d, want 0", app.bindRuns)
		}
		if len(app.pressed) != 1 {
			t.Fatalf("OnKeyPress calls = %d, want 1", len(app.pressed))
		}
	})

	t.Run("should_report_not_handled_when_component_has_no_key_handling", func(t *testing.T) {
		handler := keyPressHandler(staticComponent{tree: Text{Child: "static"}})

		handled := handler(pkginput.Key{Code: KeyA})

		if handled {
			t.Fatalf("handler(a) = true, want false")
		}
	})
}
