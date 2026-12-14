// Package input translates the events of the terminal input parser into the events
// ranch dispatches.
package input

import (
	xinput "github.com/charmbracelet/x/input"

	"github.com/bluespada/ranch/pkg/input"
)

// Translate reports the ranch event one parser event stands for, and whether it is
// an event ranch dispatches. Paste, focus, window size and unparsed input are
// dropped, because the engine handles those itself or not at all yet.
func Translate(event xinput.Event) (input.Event, bool) {
	switch value := event.(type) {
	case xinput.KeyPressEvent:
		return translateKey(xinput.Key(value), pressKind(xinput.Key(value))), true
	case xinput.KeyReleaseEvent:
		return translateKey(xinput.Key(value), input.KeyRelease), true
	case xinput.MouseClickEvent:
		return translateMouse(xinput.Mouse(value), input.MouseClick), true
	case xinput.MouseReleaseEvent:
		return translateMouse(xinput.Mouse(value), input.MouseRelease), true
	case xinput.MouseMotionEvent:
		return translateMouse(xinput.Mouse(value), input.MouseMotion), true
	case xinput.MouseWheelEvent:
		return translateMouse(xinput.Mouse(value), input.MouseWheel), true
	}
	return nil, false
}

// pressKind reports a repeat when the terminal says the key is held.
func pressKind(key xinput.Key) input.KeyKind {
	if key.IsRepeat {
		return input.KeyRepeat
	}
	return input.KeyPress
}

func translateKey(key xinput.Key, kind input.KeyKind) input.Key {
	return input.Key{
		Code: keyCode(key.Code),
		Text: key.Text,
		Mods: mods(key.Mod),
		Kind: kind,
	}
}

func translateMouse(event xinput.Mouse, kind input.MouseKind) input.Mouse {
	return input.Mouse{
		X:      event.X,
		Y:      event.Y,
		Button: button(event.Button),
		Mods:   mods(event.Mod),
		Kind:   kind,
	}
}

// keyCode maps parser key codes onto ranch key codes. Printable keys keep their
// rune; named keys are renumbered so a ranch constant never collides with a rune a
// keyboard can produce.
func keyCode(code rune) input.KeyCode {
	switch code {
	case xinput.KeyUp:
		return input.KeyUp
	case xinput.KeyDown:
		return input.KeyDown
	case xinput.KeyLeft:
		return input.KeyLeft
	case xinput.KeyRight:
		return input.KeyRight
	case xinput.KeyHome:
		return input.KeyHome
	case xinput.KeyEnd:
		return input.KeyEnd
	case xinput.KeyPgUp:
		return input.KeyPgUp
	case xinput.KeyPgDown:
		return input.KeyPgDown
	case xinput.KeyInsert:
		return input.KeyInsert
	case xinput.KeyDelete:
		return input.KeyDelete
	}
	return input.KeyCode(code)
}

func mods(mod xinput.KeyMod) input.Mods {
	result := input.Mods(0)
	if mod.Contains(xinput.ModShift) {
		result |= input.ModShift
	}
	if mod.Contains(xinput.ModAlt) {
		result |= input.ModAlt
	}
	if mod.Contains(xinput.ModCtrl) {
		result |= input.ModCtrl
	}
	if mod.Contains(xinput.ModSuper) {
		result |= input.ModSuper
	}
	return result
}

func button(pressed xinput.MouseButton) input.MouseButton {
	switch pressed {
	case xinput.MouseLeft:
		return input.ButtonLeft
	case xinput.MouseMiddle:
		return input.ButtonMiddle
	case xinput.MouseRight:
		return input.ButtonRight
	case xinput.MouseWheelUp:
		return input.ButtonWheelUp
	case xinput.MouseWheelDown:
		return input.ButtonWheelDown
	case xinput.MouseWheelLeft:
		return input.ButtonWheelLeft
	case xinput.MouseWheelRight:
		return input.ButtonWheelRight
	}
	return input.ButtonNone
}
