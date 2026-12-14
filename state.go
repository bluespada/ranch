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
	s.mutex.Unlock()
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
