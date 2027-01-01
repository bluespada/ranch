package ranch

import "github.com/bluespada/ranch/pkg/input"

// Keyboard and pointer types, re-exported so an application handles input with one
// import. The documentation of each type lives in the input package.
type (
	// Key is one key event.
	Key = input.Key
	// KeyCode is the code of a key. A printable key uses its rune.
	KeyCode = input.KeyCode
	// KeyKind tells a press from a repeat and a release.
	KeyKind = input.KeyKind
	// Mods is a set of modifier keys.
	Mods = input.Mods
	// Paste is bracketed-paste content from the terminal.
	Paste = input.Paste
	// PasteFile is one file a paste or drop named.
	PasteFile = input.PasteFile
	// Mouse is one pointer event in frame cells.
	Mouse = input.Mouse
	// MouseButton identifies the button a pointer event belongs to.
	MouseButton = input.MouseButton
	// MouseKind tells what a pointer event did.
	MouseKind = input.MouseKind
)

// Key kinds.
const (
	KeyPress   KeyKind = input.KeyPress
	KeyRepeat  KeyKind = input.KeyRepeat
	KeyRelease KeyKind = input.KeyRelease
)

// Mouse kinds.
const (
	MouseClick   MouseKind = input.MouseClick
	MouseRelease MouseKind = input.MouseRelease
	MouseMotion  MouseKind = input.MouseMotion
	MouseWheel   MouseKind = input.MouseWheel
)

// Mouse buttons.
const (
	ButtonNone       MouseButton = input.ButtonNone
	ButtonLeft       MouseButton = input.ButtonLeft
	ButtonMiddle     MouseButton = input.ButtonMiddle
	ButtonRight      MouseButton = input.ButtonRight
	ButtonWheelUp    MouseButton = input.ButtonWheelUp
	ButtonWheelDown  MouseButton = input.ButtonWheelDown
	ButtonWheelLeft  MouseButton = input.ButtonWheelLeft
	ButtonWheelRight MouseButton = input.ButtonWheelRight
)

// Modifier keys. Combine them with |.
const (
	ModShift Mods = input.ModShift
	ModAlt   Mods = input.ModAlt
	ModCtrl  Mods = input.ModCtrl
	ModSuper Mods = input.ModSuper
)

// Control and named keys.
const (
	KeyEsc       KeyCode = input.KeyEsc
	KeyEnter     KeyCode = input.KeyEnter
	KeyTab       KeyCode = input.KeyTab
	KeyBackspace KeyCode = input.KeyBackspace
	KeySpace     KeyCode = input.KeySpace

	KeyUp     KeyCode = input.KeyUp
	KeyDown   KeyCode = input.KeyDown
	KeyLeft   KeyCode = input.KeyLeft
	KeyRight  KeyCode = input.KeyRight
	KeyHome   KeyCode = input.KeyHome
	KeyEnd    KeyCode = input.KeyEnd
	KeyPgUp   KeyCode = input.KeyPgUp
	KeyPgDown KeyCode = input.KeyPgDown
	KeyInsert KeyCode = input.KeyInsert
	KeyDelete KeyCode = input.KeyDelete
)

// Letter and digit keys. They hold the unshifted rune the terminal reports.
const (
	KeyA KeyCode = input.KeyA
	KeyB KeyCode = input.KeyB
	KeyC KeyCode = input.KeyC
	KeyD KeyCode = input.KeyD
	KeyE KeyCode = input.KeyE
	KeyF KeyCode = input.KeyF
	KeyG KeyCode = input.KeyG
	KeyH KeyCode = input.KeyH
	KeyI KeyCode = input.KeyI
	KeyJ KeyCode = input.KeyJ
	KeyK KeyCode = input.KeyK
	KeyL KeyCode = input.KeyL
	KeyM KeyCode = input.KeyM
	KeyN KeyCode = input.KeyN
	KeyO KeyCode = input.KeyO
	KeyP KeyCode = input.KeyP
	KeyQ KeyCode = input.KeyQ
	KeyR KeyCode = input.KeyR
	KeyS KeyCode = input.KeyS
	KeyT KeyCode = input.KeyT
	KeyU KeyCode = input.KeyU
	KeyV KeyCode = input.KeyV
	KeyW KeyCode = input.KeyW
	KeyX KeyCode = input.KeyX
	KeyY KeyCode = input.KeyY
	KeyZ KeyCode = input.KeyZ

	Key0 KeyCode = input.Key0
	Key1 KeyCode = input.Key1
	Key2 KeyCode = input.Key2
	Key3 KeyCode = input.Key3
	Key4 KeyCode = input.Key4
	Key5 KeyCode = input.Key5
	Key6 KeyCode = input.Key6
	Key7 KeyCode = input.Key7
	Key8 KeyCode = input.Key8
	Key9 KeyCode = input.Key9
)
