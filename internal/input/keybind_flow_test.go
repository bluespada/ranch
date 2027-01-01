package input

import (
	"testing"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

// A Kitty terminal with flag 2 reports press, repeat and release. The decoder
// turns one keystroke into a press and a release, and a bind fires once.
func TestKeybindFiresOncePerKeystroke(t *testing.T) {
	d := NewDecoder()
	f := NewFramer(Policy{})
	seq := []byte("\x1b[113;5:1u\x1b[113;5:3u") // ctrl+q press, ctrl+q release
	frames := f.Feed(seq)
	var keys []pkginput.Key
	for _, fr := range frames {
		dec := d.Decode(fr)
		if k, ok := dec.Event.(pkginput.Key); ok {
			keys = append(keys, k)
		}
	}
	if len(keys) != 2 {
		t.Fatalf("decoded keys = %d, want 2 (%+v)", len(keys), keys)
	}
	bind := pkginput.Keybind{Mods: pkginput.ModCtrl, Key: pkginput.KeyQ}
	fired := 0
	for _, k := range keys {
		if bind.Matches(k) {
			fired++
		}
	}
	if fired != 1 {
		t.Fatalf("handler fired %d times for one press+release, want 1 (keys: %+v)", fired, keys)
	}
}
