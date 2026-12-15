package ranch

import (
	"errors"
	"sync/atomic"
)

// Errors returned by the store API.
var (
	// ErrEmptyStoreKey reports a store created without a key.
	ErrEmptyStoreKey = errors.New("ranch: store key is empty")
	// ErrStoreInRender reports a store created while Render is running.
	ErrStoreInRender = errors.New("ranch: create stores before Render")
	// ErrNilStore reports a method called on a nil store.
	ErrNilStore = errors.New("ranch: nil store")
	// ErrNilMutation reports Store.Update called without a mutation.
	ErrNilMutation = errors.New("ranch: nil store mutation")
)

// Store is a keyed actor state shared through a component's StateSet. It embeds
// State, so it uses the same mutation queue, wake binding, and Apply timing as a
// component State.
//
//	store, err := ranch.NewStore("todos", TodoState{})
//	app.Use(store)
//	// inside Render:
//	todos := ranch.UseStore[TodoState]("todos")
type Store[T any] struct {
	State
	key     string
	value   T
	version atomic.Uint64
}

// NewStore returns a store registered under key with initial as its first value.
// Create stores before Render, usually while constructing the application.
func NewStore[T any](key string, initial T) (*Store[T], error) {
	if key == "" {
		return nil, ErrEmptyStoreKey
	}
	if frameSession != nil {
		return nil, ErrStoreInRender
	}
	return &Store[T]{key: key, value: initial}, nil
}

// Key reports the key the store was created with.
func (s *Store[T]) Key() string {
	if s == nil {
		return ""
	}
	return s.key
}

// Version reports how many mutations have been applied to the store.
func (s *Store[T]) Version() uint64 {
	if s == nil {
		return 0
	}
	return s.version.Load()
}

// Update queues a typed mutation. The mutation runs on the render goroutine when
// Apply runs, and the store version increments after it finishes.
func (s *Store[T]) Update(mutate func(*T)) error {
	if s == nil {
		return ErrNilStore
	}
	if mutate == nil {
		return ErrNilMutation
	}
	s.State.Update(func() {
		mutate(&s.value)
		s.version.Add(1)
	})
	return nil
}

// UseStore reads the store registered under key in the component that is
// rendering this frame. It returns the zero value when the key is not registered
// in the component or the registered store has a different type.
//
// UseStore records the store and its current version for frame skipping: the next
// frame is skipped while the version is unchanged and every other recorded
// dependency still matches.
func UseStore[T any](key string) T {
	var zero T
	if frameSession == nil || frameSession.states == nil {
		return zero
	}
	state, ok := frameSession.states.LookupState(key)
	if !ok {
		return zero
	}
	store, ok := state.(*Store[T])
	if !ok {
		return zero
	}
	frameSession.reads++
	frameSession.stores = append(frameSession.stores, storeRead{
		store:   store,
		version: store.Version(),
	})
	return store.value
}
