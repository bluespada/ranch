package ranch

import (
	"sync/atomic"

	"github.com/bluespada/ranch/internal/goid"
)

// TerminalSize reports the size of the terminal window for the frame being
// rendered, the value a browser calls innerWidth and innerHeight. Build a
// responsive tree from it:
//
//	width := ranch.TerminalSize().Width
//
// It reports a zero size outside Render.
func TerminalSize() Size {
	return currentEnv().Terminal
}

// ElementSize reports the box this element was given by its parent: the space it
// may use. At the root it is the frame the engine made, which is the whole viewport
// on the alternate screen and the content height inline.
//
// It reports a zero size before the first frame and outside Render.
func ElementSize() Size {
	return currentEnv().Element
}

// ActiveDrag reports the pointer drag of the frame being rendered, so a
// component can highlight the dragged item or its active drop zone.
//
// It reports an inactive state outside Render.
func ActiveDrag() DragState {
	return currentEnv().DragState()
}

// KeyHeld reports whether key is down in the frame being rendered, so a hold
// action can sample it each frame. It reports false outside Render.
func KeyHeld(code KeyCode) bool {
	if state := currentEnv().KeyState(); state != nil {
		return state.Held(code)
	}
	return false
}

// KeyPressed reports whether key went down in the frame being rendered. It
// reports false outside Render.
func KeyPressed(code KeyCode) bool {
	if state := currentEnv().KeyState(); state != nil {
		return state.Pressed(code)
	}
	return false
}

// KeyReleased reports whether key went up in the frame being rendered. It
// reports false outside Render.
func KeyReleased(code KeyCode) bool {
	if state := currentEnv().KeyState(); state != nil {
		return state.Released(code)
	}
	return false
}

// ParentSize reports the box of the parent element. It is zero at the root.
func ParentSize() Size {
	return currentEnv().Parent
}

// currentEnv reports the environment of the frame being rendered.
func currentEnv() Env {
	if session := ownSession(); session != nil {
		return session.env
	}
	return Env{}
}

// session records what one frame reads and the geometry it is rendered in.
//
// The render goroutine is the only writer while it builds the frame. Hooks
// called from another goroutine record under mu, so a stray call returns a value
// instead of racing the frame that is being built.
type session struct {
	// owner identifies the goroutine that opened this session. Only that
	// goroutine records into it, so its fields carry no lock.
	owner   uintptr
	env     Env
	stores  []storeRead
	motions *motionSet
	wake    *wakeBox
	// deps is the dependency index of the scope whose callback is running. It is
	// nil for a frame session opened by tests or outside a scope.
	deps *depIndex
	// scopeTree is the prepared tree of scopes for this frame.
	scopeTree any
	// scope is the scope whose callback is running, if any.
	scope *Scope
	// payload is the payload of the route being rendered.
	payload any
	// readers caches one selection and selector reader per dependency slot so a
	// steady scope rebuild does not allocate them again.
	readers []storeReader
	// parent is the session that was active when this scope session opened, so
	// closing the scope restores the enclosing frame or parent scope session.
	parent *session
}

type storeReader struct {
	selection any
	read      any
	current   func() (any, bool)
	changed   func(any) bool
	// differs compares the current store selection with the recorded one
	// without boxing it through any.
	differs func() bool
	// scratch is a *S the differs closure reuses, so reading the current
	// selection does not escape a local value to the heap.
	scratch any
}

// frameSession is the session of the frame being rendered. The render goroutine
// stores and clears it; any goroutine may load it, so it is atomic.
var frameSession atomic.Pointer[session]

// currentSession reports the session of the frame being rendered, or nil.
func currentSession() *session { return frameSession.Load() }

// ownSession reports the frame session for the calling goroutine, or nil when
// there is no frame open or the caller is not the goroutine that opened it.
// A stray hook call from another goroutine records nothing, so the session
// stays owned by one goroutine and needs no lock.
func ownSession() *session {
	s := frameSession.Load()
	if s == nil || s.owner != goid.Current() {
		return nil
	}
	return s
}

// wakeBox carries one frame loop's wake callback. Its pointer identifies the
// loop, so a store compares it to skip rebinding its wake on every read.
type wakeBox struct {
	fn func()
}

// wake calls the loop wake. A nil box or callback is a no-op.
func (b *wakeBox) wake() {
	if b != nil && b.fn != nil {
		b.fn()
	}
}

// setWake installs the frame loop's wake on the session.
func (s *session) setWake(wake *wakeBox) {
	s.wake = wake
}

// currentWakeFor reports session's wake, or nil for a nil session.
func currentWakeFor(session *session) *wakeBox {
	if session == nil {
		return nil
	}
	return session.wake
}

// noteStore records one store dependency for the current frame and scope.
func (s *session) noteStore[T, S any](store *Store[T], version uint64, value S, equal func(S, S) bool, versionOnly bool, selector func(*T) S) {
	index := len(s.stores)
	for len(s.readers) <= index {
		s.readers = append(s.readers, storeReader{})
	}
	slot := &s.readers[index]
	selection, ok := slot.selection.(*storeSelection[S])
	if !ok || selection == nil {
		selection = &storeSelection[S]{}
		slot.selection = selection
		slot.read = nil
		slot.current = nil
		slot.changed = selection.changed
		slot.differs = nil
		slot.scratch = nil
	}
	selection.set(value, equal, versionOnly)
	if slot.current == nil {
		if versionOnly || selector == nil {
			slot.current = func() (any, bool) { return nil, false }
		} else {
			read, ok := slot.read.(func(*S))
			if !ok || read == nil {
				read = func(out *S) {
					selected, _ := owned(store, selector)
					*out = selected
				}
				slot.read = read
			}
			r := read
			slot.current = func() (any, bool) {
				var current S
				r(&current)
				return current, true
			}
		}
	}
	current := slot.current
	s.stores = append(s.stores, storeRead{
		store:       store,
		version:     version,
		selected:    selection,
		read:        current,
		differs:     slot.differs,
		versionOnly: versionOnly,
		volatile:    versionOnly,
	})
	if versionOnly || selector == nil {
		slot.differs = nil
	} else if slot.differs == nil {
		typedRead := slot.read.(func(*S))
		latest, _ := slot.scratch.(*S)
		if latest == nil {
			latest = new(S)
			slot.scratch = latest
		}
		slot.differs = func() bool {
			typedRead(latest)
			return selection.changedValue(*latest)
		}
	}
	if s.deps != nil {
		d := dependency{store: store, version: version, selected: selection, read: current, changed: slot.changed, changedNow: slot.differs}
		s.deps.add(d)
	}
}

// setPayload makes payload the route payload NavPayload reports and returns the
// payload it replaced.
func (s *session) setPayload(payload any) any {
	previous := s.payload
	s.payload = payload
	return previous
}

// payloadValue reports the route payload NavPayload returns.
func (s *session) payloadValue() any {
	return s.payload
}

// takeScopeReads returns the dependency index and payload a scope session
// recorded while its build ran.
func (s *session) takeScopeReads() (*depIndex, any) {
	s.trimReadersLocked()
	return s.deps, s.payload
}

// trimReadersLocked drops reader slots left over from a frame that read more
// dependencies than the last one, so a shrinking dependency set does not pin
// closures and selected values forever.
func (s *session) trimReadersLocked() {
	if len(s.readers) <= len(s.stores) {
		return
	}
	clear(s.readers[len(s.stores):])
	s.readers = s.readers[:len(s.stores)]
}

// trimReaders drops the readers past the recorded stores under the session lock.
func (s *session) trimReaders() {
	s.trimReadersLocked()
}

// beginFrame opens a hook session for one frame.
func beginFrame(env Env) *session {
	session := &session{env: env, owner: goid.Current()}
	frameSession.Store(session)
	return session
}

// beginFrameReuse opens a frame session reusing next when the runtime keeps one
// across frames, so a steady frame prepares without allocating a session.
func beginFrameReuse(env Env, next *session) *session {
	if next == nil {
		next = &session{}
	}
	next.env = env
	next.stores = next.stores[:0]
	next.motions = nil
	next.wake = nil
	next.deps = nil
	next.scopeTree = nil
	next.scope = nil
	next.payload = nil
	next.parent = nil
	frameSession.Store(next)
	return next
}

// beginScopeSession opens the hook session for one scope build. It inherits the
// frame's motion set, wake, and payload so route hooks keep working in child
// scopes.
func beginScopeSession(s *Scope, env Env) *session {
	return beginScopeSessionReuse(s, env, nil)
}

// beginScopeSessionReuse opens the scope session for s, reusing next when the
// scope keeps one across rebuilds. Reusing a session and its dependency index
// keeps a steady rebuild free of per-frame allocations.
func beginScopeSessionReuse(s *Scope, env Env, next *session) *session {
	var motions *motionSet
	var payload any
	if s != nil && s.owner != nil {
		motions = s.owner.motions
		payload = s.owner.navPayload()
	}
	previous := currentSession()
	wake := currentWakeFor(previous)
	if next == nil {
		next = &session{}
	}
	if previous != nil {
		if motions == nil {
			motions = previous.motions
		}
		if payload == nil {
			payload = previous.payloadValue()
		}
	}
	next.owner = goid.Current()
	next.env = env
	next.motions = motions
	if next.deps == nil {
		next.deps = &depIndex{}
	} else {
		next.deps.reset()
	}
	next.scope = s
	next.payload = payload
	next.parent = previous
	next.wake = wake
	next.stores = next.stores[:0]
	frameSession.Store(next)
	return next
}

// endScopeSession closes a scope session opened by beginScopeSession, restoring
// the frame or parent scope session that was active before it.
func endScopeSession(session *session) {
	if session == nil {
		endFrame()
		return
	}
	frameSession.Store(session.parent)
}

// endFrame closes the hook session of the current frame.
func endFrame() {
	frameSession.Store(nil)
}
