package ranch

import pkginput "github.com/bluespada/ranch/pkg/input"

// KeyPresser is implemented by components that handle key presses and repeats:
//
//	func (app *App) OnKeyPress(key ranch.Key) {
//		if key.Code == ranch.KeySpace {
//			app.Toggle()
//		}
//	}
type KeyPresser interface {
	OnKeyPress(Key)
}

// KeyReleaser is implemented by components that handle key releases.
//
// Most terminals never report a release; only terminals that speak the Kitty
// keyboard protocol do, and the engine asks for them on start.
type KeyReleaser interface {
	OnKeyRelease(Key)
}

// KeyBinder is implemented by components that bind key combinations:
//
//	func (app *App) Keybinds() []ranch.Keybind {
//		return []ranch.Keybind{
//			{Mods: ranch.ModCtrl, Key: ranch.KeyT, Handler: app.Toggle},
//		}
//	}
//
// Binds are matched before OnKeyPress and a matched bind reports the key as
// handled, so the engine does not treat it as one of its own quit keys.
type KeyBinder interface {
	Keybinds() []Keybind
}

// InputFocuser is implemented by components that observe the focused Input.
// OnInputFocus runs once when an Input becomes focused and OnInputBlur runs
// once when that Input stops being focused.
type InputFocuser interface {
	OnInputFocus(input Input)
	OnInputBlur(input Input)
}

// keyPressHandler returns the callback that runs binds before the component's own
// key handler. The callback reports whether the application handled the key.
func keyPressHandler(component Component) func(pkginput.Key) bool {
	binder, binds := component.(KeyBinder)
	presser, presses := component.(KeyPresser)
	return func(key pkginput.Key) bool {
		if binds {
			for _, bind := range binder.Keybinds() {
				if bind.Matches(key) {
					if bind.Handler != nil {
						bind.Handler()
					}
					return true
				}
			}
		}
		if presses {
			presser.OnKeyPress(key)
		}
		return false
	}
}
