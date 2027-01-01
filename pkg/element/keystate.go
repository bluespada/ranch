package element

import pkginput "github.com/bluespada/ranch/pkg/input"

// KeyState tracks the held state of every key. The input layer applies each
// key event before any handler runs, and the engine marks the frame boundary,
// so an application queries the table during Render.
type KeyState struct {
	keys map[pkginput.KeyCode]keyEntry
}

type keyEntry struct {
	held           bool
	pressed        bool
	released       bool
	pendingPress   bool
	pendingRelease bool
}

// WithKeys returns env with the held-key table attached. The caller keeps
// state alive for the length of the frame.
func WithKeys(env Env, state *KeyState) Env {
	env.keys = state
	return env
}

// BeginFrame promotes the edges recorded since the last frame so Pressed and
// Released report the events of the frame now being built.
func (s *KeyState) BeginFrame() {
	for code, entry := range s.keys {
		entry.pressed = entry.pendingPress
		entry.released = entry.pendingRelease
		entry.pendingPress = false
		entry.pendingRelease = false
		s.keys[code] = entry
	}
}

// Apply records one key event. A press or repeat marks the key held and a
// release clears it.
func (s *KeyState) Apply(key pkginput.Key) {
	if s.keys == nil {
		s.keys = make(map[pkginput.KeyCode]keyEntry, 8)
	}
	entry := s.keys[key.Code]
	if key.Kind == pkginput.KeyRelease {
		entry.held = false
		entry.pendingRelease = true
	} else {
		entry.held = true
		entry.pendingPress = true
	}
	s.keys[key.Code] = entry
}

// Held reports whether the key is down now.
func (s *KeyState) Held(code pkginput.KeyCode) bool {
	return s.keys[code].held
}

// Pressed reports whether the key went down in the frame being built.
func (s *KeyState) Pressed(code pkginput.KeyCode) bool {
	return s.keys[code].pressed
}

// Released reports whether the key went up in the frame being built.
func (s *KeyState) Released(code pkginput.KeyCode) bool {
	return s.keys[code].released
}

// ReleaseAll clears every held key, for a focus loss where no release arrives.
func (s *KeyState) ReleaseAll() {
	for code, entry := range s.keys {
		if entry.held {
			entry.held = false
			entry.pendingRelease = true
			s.keys[code] = entry
		}
	}
}
