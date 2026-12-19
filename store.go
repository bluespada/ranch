package ranch

import (
	"sync"
	"sync/atomic"
)

// nextSubscriberID hands out unique subscriber identities.
var nextSubscriberID atomic.Uint64

// subscriber is one cancellation-controlled listener. The id comes from a
// monotonic counter: a zero-size struct pointer can alias another
// allocation, which would make two subscribers share an identity.
type subscriber struct {
	id uint64
	fn func()
}

// Store is one value shared by any goroutine. Store hooks bind its wake to the
// running frame, so Set and Update wake the loop without manual registration.
type Store[T any] struct {
	mu      sync.Mutex
	value   T
	version atomic.Uint64
	subs    []subscriber
	wake    func()
}

// NewStore returns a store holding initial.
func NewStore[T any](initial T) *Store[T] {
	return &Store[T]{value: initial}
}

// Get returns the current value. It is safe from any goroutine and records no
// dependency. A nil store returns the zero value.
func (s *Store[T]) Get() T {
	if s == nil {
		var zero T
		return zero
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value
}

// Set replaces the value, bumps the version, and notifies listeners.
func (s *Store[T]) Set(value T) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.value = value
	s.version.Add(1)
	subs, wake := s.takeNotifications()
	s.mu.Unlock()
	for _, sub := range subs {
		sub.fn()
	}
	if wake != nil {
		wake()
	}
}

// Update mutates the value in place, bumps the version, and notifies listeners.
// A nil closure is ignored.
func (s *Store[T]) Update(fn func(*T)) {
	if s == nil || fn == nil {
		return
	}
	subs, wake := func() ([]subscriber, func()) {
		s.mu.Lock()
		defer s.mu.Unlock()
		fn(&s.value)
		s.version.Add(1)
		return s.takeNotifications()
	}()
	for _, sub := range subs {
		sub.fn()
	}
	if wake != nil {
		wake()
	}
}

// Subscribe registers fn to run after every change. It returns a cancel func.
func (s *Store[T]) Subscribe(fn func()) (cancel func()) {
	if s == nil || fn == nil {
		return func() {}
	}
	id := nextSubscriberID.Add(1)
	s.mu.Lock()
	s.subs = append(s.subs, subscriber{id: id, fn: fn})
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			for i, sub := range s.subs {
				if sub.id == id {
					// Rebuild rather than shift in place: a list copy
					// handed to an in-flight notification must stay intact.
					next := make([]subscriber, 0, len(s.subs)-1)
					next = append(next, s.subs[:i]...)
					next = append(next, s.subs[i+1:]...)
					s.subs = next
					break
				}
			}
			s.mu.Unlock()
		})
	}
}

// Version reports how many times the store changed. A nil store reports zero.
func (s *Store[T]) Version() uint64 {
	if s == nil {
		return 0
	}
	return s.version.Load()
}

// Use returns the whole value and records a dependency on the store's version.
func (s *Store[T]) Use() T {
	if s == nil {
		var zero T
		return zero
	}
	version, value := s.load()
	session := currentSession()
	if session != nil {
		s.bindWake()
		session.noteStore[T, T](s, version, storeSelection[T]{value: value, volatile: true}, true, nil)
	}
	return value
}

// Use reads a selected value from s and records it for frame skipping.
func Use[T, S any](s *Store[T], selector func(*T) S) S {
	if s == nil {
		var zero S
		return zero
	}
	version := s.version.Load()
	session := currentSession()
	var selected S
	var read func(*S)
	s.mu.Lock()
	selected = selector(&s.value)
	if session != nil {
		read = func(out *S) {
			s.mu.Lock()
			*out = selector(&s.value)
			s.mu.Unlock()
		}
	}
	s.mu.Unlock()
	if session != nil {
		s.bindWake()
		selection := newStoreSelection(selected, nil)
		session.noteStore[T, S](s, version, selection, false, read)
	}
	return selected
}

// UseEqual reads a selected value from s, using equal to compare it on later
// frames. A nil equal falls back to snapshot equality.
func UseEqual[T, S any](s *Store[T], selector func(*T) S, equal func(a, b S) bool) S {
	if s == nil {
		var zero S
		return zero
	}
	version := s.version.Load()
	session := currentSession()
	var selected S
	var read func(*S)
	s.mu.Lock()
	selected = selector(&s.value)
	if session != nil {
		read = func(out *S) {
			s.mu.Lock()
			*out = selector(&s.value)
			s.mu.Unlock()
		}
	}
	s.mu.Unlock()
	if session != nil {
		s.bindWake()
		selection := newStoreSelection(selected, equal)
		session.noteStore[T, S](s, version, selection, false, read)
	}
	return selected
}

// load returns the version and value together under the value lock.
func (s *Store[T]) load() (uint64, T) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.version.Load(), s.value
}

// bindWake updates the store's wake to the active runtime. A global store reused
// by another runtime must not keep waking the old loop.
func (s *Store[T]) bindWake() {
	wake := currentWake()
	if wake == nil {
		return
	}
	s.mu.Lock()
	s.wake = wake
	s.mu.Unlock()
}

// takeNotifications returns the listener list and the wake. Subscribers stay
// registered until their cancel runs, so every change notifies them again.
// The caller holds the store lock and must copy before invoking.
func (s *Store[T]) takeNotifications() ([]subscriber, func()) {
	subs := append([]subscriber(nil), s.subs...)
	return subs, s.wake
}
