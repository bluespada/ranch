package ranch

import (
	"testing"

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
