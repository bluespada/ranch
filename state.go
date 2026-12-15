package ranch

import "sync"

// State is the base of a component's state.
//
// Embed it in the struct a component keeps its data in:
//
//	type AppState struct {
//		ranch.State
//		Count int
//	}
//
// Mutations go through Update, which queues them as messages. The engine applies
// queued mutations on the render goroutine before each frame, so a handler or a
// background goroutine never changes state while a frame is reading it, and Render
// never needs a lock.
type State struct {
	mutex   sync.Mutex
	pending []func()
	wake    func()
}

// BindWake registers the function Update runs after it queues a mutation.
// Runtime.BindState installs the frame loop's wake function, and a nil argument
// clears the binding.
func (s *State) BindWake(wake func()) {
	s.mutex.Lock()
	s.wake = wake
	s.mutex.Unlock()
}

// StateSet lets a component register the states it uses. Embed it in the component
// and call Use for each state, usually in the constructor. Runtime.Render binds
// every registered state before the loop starts and applies its queued mutations
// before each frame, so the component does not need an ApplyStateUpdates method.
//
//	type App struct {
//		ranch.StateSet
//		State AppState
//	}
//
//	func NewApp() *App {
//		app := &App{}
//		app.Use(&app.State)
//		return app
//	}
type StateSet struct {
	states []WakeBinder
	byKey  map[string]WakeBinder
}

// Use registers state with the component. Call it before Render, typically in the
// component constructor. A nil state is ignored. A keyed store is also available
// to UseStore by its key.
func (s *StateSet) Use(state WakeBinder) {
	if isNilBinder(state) {
		return
	}
	s.states = append(s.states, state)
	if keyed, ok := state.(interface{ Key() string }); ok {
		if s.byKey == nil {
			s.byKey = make(map[string]WakeBinder)
		}
		s.byKey[keyed.Key()] = state
	}
}

// UsedStates reports the states registered with Use.
func (s *StateSet) UsedStates() []WakeBinder {
	return s.states
}

// LookupState reports the registered state with key, usually a keyed Store.
func (s *StateSet) LookupState(key string) (WakeBinder, bool) {
	state, ok := s.byKey[key]
	return state, ok
}

// StateLookup is implemented by a component that can resolve a state by key.
type StateLookup interface {
	LookupState(key string) (WakeBinder, bool)
}

// StateUser is implemented by a component that registers its states with a
// StateSet. Runtime.Render binds every returned state before the loop starts.
type StateUser interface {
	UsedStates() []WakeBinder
}

// Update queues a mutation. Queued mutations are applied in submission order
// before the next frame, and Update is safe to call from any goroutine.
//
//	app.State.Update(func() { app.State.Count++ })
func (s *State) Update(mutate func()) {
	if mutate == nil {
		return
	}
	s.mutex.Lock()
	s.pending = append(s.pending, mutate)
	wake := s.wake
	s.mutex.Unlock()
	if wake != nil {
		wake()
	}
}

// Apply runs the mutations queued so far, in submission order. The engine calls it
// once before each frame; calling it from a handler only applies that mutation
// earlier.
func (s *State) Apply() {
	s.mutex.Lock()
	queued := s.pending
	s.pending = nil
	s.mutex.Unlock()
	for _, mutate := range queued {
		mutate()
	}
}

// Pending reports whether a mutation is waiting to be applied.
func (s *State) Pending() bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return len(s.pending) > 0
}
