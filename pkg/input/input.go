// Package input describes the keyboard and mouse events a ranch application
// handles.
package input

// Mods is a set of modifier keys. Combine values with |.
type Mods uint8

// Modifier keys.
const (
	ModShift Mods = 1 << iota
	ModAlt
	ModCtrl
	ModSuper
)

// Contains reports whether every bit of other is set in m.
func (m Mods) Contains(other Mods) bool {
	return m&other == other
}

// KeyKind tells a press from a repeat and a release.
type KeyKind uint8

// Key kinds.
const (
	// KeyPress is a key going down.
	KeyPress KeyKind = iota
	// KeyRepeat is a key held long enough to repeat. Only terminals that speak the
	// Kitty keyboard protocol report it; elsewhere a repeat arrives as a press.
	KeyRepeat
	// KeyRelease is a key going up. Only terminals that speak the Kitty keyboard
	// protocol report it, so most terminals never send one.
	KeyRelease
)

// KeyCode is the code of a key. A printable key uses its rune, so pressing q
// reports KeyCode('q'). Keys that produce no text use the constants below.
type KeyCode rune

// Control and space keys.
const (
	KeyEsc       KeyCode = 0x1b
	KeyEnter     KeyCode = '\r'
	KeyTab       KeyCode = '\t'
	KeyBackspace KeyCode = 0x7f
	KeySpace     KeyCode = ' '
)

const namedKey KeyCode = 0x110000 // Named keys. They start above the Unicode range, so no rune a keyboard produces
// collides with one of them.
const (
	KeyUp KeyCode = namedKey + 1 + iota
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPgUp
	KeyPgDown
	KeyInsert
	KeyDelete
)

// Letter and digit keys, so a bind reads as KeyQ instead of a bare 'q'. They hold
// the unshifted rune the terminal reports.
const (
	KeyA KeyCode = 'a'
	KeyB KeyCode = 'b'
	KeyC KeyCode = 'c'
	KeyD KeyCode = 'd'
	KeyE KeyCode = 'e'
	KeyF KeyCode = 'f'
	KeyG KeyCode = 'g'
	KeyH KeyCode = 'h'
	KeyI KeyCode = 'i'
	KeyJ KeyCode = 'j'
	KeyK KeyCode = 'k'
	KeyL KeyCode = 'l'
	KeyM KeyCode = 'm'
	KeyN KeyCode = 'n'
	KeyO KeyCode = 'o'
	KeyP KeyCode = 'p'
	KeyQ KeyCode = 'q'
	KeyR KeyCode = 'r'
	KeyS KeyCode = 's'
	KeyT KeyCode = 't'
	KeyU KeyCode = 'u'
	KeyV KeyCode = 'v'
	KeyW KeyCode = 'w'
	KeyX KeyCode = 'x'
	KeyY KeyCode = 'y'
	KeyZ KeyCode = 'z'

	Key0 KeyCode = '0'
	Key1 KeyCode = '1'
	Key2 KeyCode = '2'
	Key3 KeyCode = '3'
	Key4 KeyCode = '4'
	Key5 KeyCode = '5'
	Key6 KeyCode = '6'
	Key7 KeyCode = '7'
	Key8 KeyCode = '8'
	Key9 KeyCode = '9'
)

// Key is one key event.
type Key struct {
	// Code is the key itself.
	Code KeyCode
	// Text is the printable text the key produced. It is empty for named keys and
	// for combinations that produce no text.
	Text string
	// Mods are the modifiers held while the key was pressed.
	Mods Mods
	// Kind tells a press from a repeat and a release.
	Kind KeyKind
}

func (Key) event() {}

// MouseKind tells what a pointer event did.
type MouseKind uint8

// Mouse kinds.
const (
	// MouseClick is a button going down.
	MouseClick MouseKind = iota
	// MouseRelease is a button going up.
	MouseRelease
	// MouseMotion is the pointer moving with a button held.
	MouseMotion
	// MouseWheel is the wheel turning.
	MouseWheel
)

// MouseButton identifies the button a pointer event belongs to.
type MouseButton uint8

// Mouse buttons.
const (
	ButtonNone MouseButton = iota
	ButtonLeft
	ButtonMiddle
	ButtonRight
	ButtonWheelUp
	ButtonWheelDown
	ButtonWheelLeft
	ButtonWheelRight
)

// Paste is bracketed-paste content from the terminal. Text is the payload
// between the paste markers, verbatim: the engine sanitizes it before it
// reaches a focused Input, and an application hook receives it as written.
// Files holds the paths a pasted or dropped file list named, parsed from Text.
// A plain text paste has no Files.
type Paste struct {
	Text  string
	Files []PasteFile
}

// PasteFile is one file a terminal paste or drag-and-drop named. Path is the
// filesystem path with quotes and escapes removed, and MIME is guessed from the
// extension.
type PasteFile struct {
	Path string
	MIME string
}

func (Paste) event() {}

// Mouse is one pointer event in frame cells, with (0,0) the top left cell of the
// frame, so a handler never deals with screen coordinates.
type Mouse struct {
	// X is the column in frame cells.
	X int
	// Y is the row in frame cells.
	Y int
	// Button is the button the event belongs to.
	Button MouseButton
	// Mods are the modifiers held while the event arrived.
	Mods Mods
	// Kind tells what the pointer did.
	Kind MouseKind
}

func (Mouse) event() {}

// Event is one input event: a Key, a Mouse, or a Paste.
type Event interface {
	event()
}

// Keybind pairs a key combination with a handler. Mods and Key are matched
// exactly; a key release matches no bind. Keys lists alternative codes under
// the same modifiers.
type Keybind struct {
	// Mods are the modifiers the key must carry.
	Mods Mods
	// Key is the key code the bind matches. Zero is unset when Keys is used.
	Key KeyCode
	// Keys are further key codes the bind matches under Mods. A bind matches
	// when the key is Key or any code in Keys.
	Keys []KeyCode
	// Handler runs when the bind matches. A nil handler still consumes the key.
	Handler func()
}

// Matches reports whether key is the combination b binds. A key release never
// matches, because a terminal that reports releases sends one after every
// press and a bind answers the press.
func (b Keybind) Matches(key Key) bool {
	if b.Mods != key.Mods || key.Kind == KeyRelease {
		return false
	}
	if b.Key != 0 && b.Key == key.Code {
		return true
	}
	for _, code := range b.Keys {
		if code == key.Code {
			return true
		}
	}
	return false
}
