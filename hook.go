package ranch

import (
	"sync"
	"sync/atomic"
)

// UseState reads a component state field inside Render and records that the frame
// depends on state:
//
//	func (app *App) Render() ranch.Element {
//		count := ranch.UseState(&app.State.Count)
//		...
//	}
//
// Read state through the hook rather than through the field directly: the hook is
// where a frame records what it looked at, which is what frame skipping uses. A
// frame whose recorded reads still hold the same values is skipped before Render
// runs.
//
// The hook is valid only while the engine renders a frame, on the goroutine that
// runs Render. A call from anywhere else still returns the value: outside a frame
// it records nothing, and during a frame it records into that frame safely. A
// nil value returns the zero value.
func UseState[T any](value *T) T {
	if value == nil {
		var zero T
		return zero
	}
	current := *value
	if session := currentSession(); session != nil {
		session.noteState(value, current)
	}
	return current
}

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

// ParentSize reports the box of the parent element. It is zero at the root.
func ParentSize() Size {
	return currentEnv().Parent
}

// currentEnv reports the environment of the frame being rendered.
func currentEnv() Env {
	if session := currentSession(); session != nil {
		return session.env
	}
	return Env{}
}

// storeRead records which store version one frame read.
type storeRead struct {
	store   interface{ Version() uint64 }
	version uint64
}

// fieldRead records which versioned field one frame read.
type fieldRead struct {
	field   interface{ Version() uint64 }
	version uint64
}

// session records what one frame reads and the geometry it is rendered in.
//
// The render goroutine is the only writer while it builds the frame. Hooks
// called from another goroutine record under mu, so a stray call returns a value
// instead of racing the frame that is being built.
type session struct {
	mu          sync.Mutex
	env         Env
	reads       int
	states      StateLookup
	stores      []storeRead
	fields      []fieldRead
	motions     *motionSet
	stateReads  []stateRead
	motionReads []motionRead
	// deps is the dependency index of the scope whose callback is running. It is
	// nil for a frame session opened by tests or outside a scope.
	deps *depIndex
	// scopeTree is the prepared tree of scopes for this frame.
	scopeTree any
	// scope is the scope whose callback is running, if any.
	scope *Scope
	// payload is the payload of the route Page.Build is running for.
	payload any
	// parent is the session that was active when this scope session opened, so
	// closing the scope restores the enclosing frame or parent scope session.
	parent *session
}

// frameSession is the session of the frame being rendered. The render goroutine
// stores and clears it; any goroutine may load it, so it is atomic.
var frameSession atomic.Pointer[session]

// currentSession reports the session of the frame being rendered, or nil.
func currentSession() *session { return frameSession.Load() }

// noteState records one UseState read.
func (s *session) noteState(ptr any, current any) {
	s.mu.Lock()
	s.reads++
	s.recordState(ptr, current)
	if s.deps != nil {
		s.deps.add(stateDep(ptr, current))
	}
	s.mu.Unlock()
}

// noteField records one UseField read.
func (s *session) noteField(field interface{ Version() uint64 }, version uint64) {
	s.mu.Lock()
	s.reads++
	s.fields = append(s.fields, fieldRead{field: field, version: version})
	if s.deps != nil {
		s.deps.add(dependency{field: field, version: version})
	}
	s.mu.Unlock()
}

// noteStore records one UseStore read.
func (s *session) noteStore(store interface{ Version() uint64 }, version uint64) {
	s.mu.Lock()
	s.reads++
	s.stores = append(s.stores, storeRead{store: store, version: version})
	if s.deps != nil {
		s.deps.add(dependency{store: store, version: version})
	}
	s.mu.Unlock()
}

// noteMotion records one MotionValue.Current read.
func (s *session) noteMotion(m *MotionValue, current float64) {
	s.mu.Lock()
	s.recordMotion(m, current)
	if s.deps != nil {
		s.deps.add(dependency{motion: m, current: current})
	}
	s.mu.Unlock()
}

// setPayload makes payload the route payload NavPayload reports and returns the
// payload it replaced.
func (s *session) setPayload(payload any) any {
	s.mu.Lock()
	previous := s.payload
	s.payload = payload
	s.mu.Unlock()
	return previous
}

// payloadValue reports the route payload NavPayload returns.
func (s *session) payloadValue() any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.payload
}

// takeScopeReads returns the dependency index and payload a scope session
// recorded while its build ran.
func (s *session) takeScopeReads() (*depIndex, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deps, s.payload
}

// beginFrame opens a hook session for one frame. states resolves keyed stores for
// UseStore and may be omitted by tests that do not use stores.
func beginFrame(env Env, states ...StateLookup) *session {
	var lookup StateLookup
	if len(states) > 0 {
		lookup = states[0]
	}
	session := &session{env: env, states: lookup}
	frameSession.Store(session)
	return session
}

// beginScopeSession opens the hook session for one scope build. It inherits the
// frame's state lookup, motion set, and payload so route hooks keep working in
// child scopes.
func beginScopeSession(s *Scope, env Env) *session {
	var states StateLookup
	var motions *motionSet
	var payload any
	if s != nil && s.owner != nil {
		states = s.owner.rootStates
		motions = s.owner.motions
		payload = s.owner.navPayload()
	}
	next := &session{
		env:     env,
		states:  states,
		motions: motions,
		deps:    newDepIndex(),
		scope:   s,
		payload: payload,
	}
	previous := currentSession()
	if previous != nil {
		if next.states == nil {
			next.states = previous.states
		}
		if next.motions == nil {
			next.motions = previous.motions
		}
		if next.payload == nil {
			next.payload = previous.payloadValue()
		}
	}
	next.parent = previous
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
