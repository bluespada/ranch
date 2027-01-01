package engine

import (
	"testing"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

// The engine turns on Kitty flags 1 and 2 (enableKeyEvents), so a terminal
// sends press and release for one keystroke. dispatch drops the release, so the
// hook and a bind see the press once.
func TestKeybindReleaseDropped(t *testing.T) {
	bind := pkginput.Keybind{Mods: pkginput.ModCtrl, Key: pkginput.KeyQ}
	fired := 0
	var seen []pkginput.KeyKind
	hooks := Hooks{KeyPress: func(key pkginput.Key) bool {
		seen = append(seen, key.Kind)
		if bind.Matches(key) {
			fired++
		}
		return true
	}}
	e := &Engine{}
	e.dispatch(pkginput.Key{Code: pkginput.KeyQ, Mods: pkginput.ModCtrl, Kind: pkginput.KeyPress}, hooks)
	e.dispatch(pkginput.Key{Code: pkginput.KeyQ, Mods: pkginput.ModCtrl, Kind: pkginput.KeyRelease}, hooks)
	t.Logf("hook saw kinds=%v, bind fired %d", seen, fired)
	if fired != 1 {
		t.Fatalf("bind fired %d times for one press, want 1", fired)
	}
}

func TestKeyStateThroughDispatch(t *testing.T) {
	e := &Engine{}
	e.dispatch(pkginput.Key{Code: pkginput.KeyA, Kind: pkginput.KeyPress}, Hooks{})
	if !e.keyState.Held(pkginput.KeyA) {
		t.Fatal("Held(a) = false, want true after a press event")
	}
	e.dispatch(pkginput.Key{Code: pkginput.KeyA, Kind: pkginput.KeyRelease}, Hooks{})
	if e.keyState.Held(pkginput.KeyA) {
		t.Fatal("Held(a) = true, want false after a release event")
	}
	e.keyState.BeginFrame()
	if !e.keyState.Released(pkginput.KeyA) {
		t.Fatal("Released(a) = false, want true after the release frame")
	}
}
