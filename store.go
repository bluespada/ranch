package ranch

import "sync/atomic"

// nextSubscriberID hands out unique subscriber identities.
var nextSubscriberID atomic.Uint64

// nextTransitionID orders mailbox transitions so a panic can be matched back
// to the goroutine that submitted the transition.
var nextTransitionID atomic.Uint64

// subscriber is one cancellation-controlled listener. The id comes from a
// monotonic counter: a zero-size struct pointer can alias another
// allocation, which would make two subscribers share an identity.
type subscriber struct {
	id uint64
	fn func()
}

// subscriberList is the immutable listener set. Subscribe and cancel publish a
// new list instead of editing the loaded one, so a concurrent notify keeps
// iterating the list it loaded.
type subscriberList struct {
	subs []subscriber
}

// transition is one input of the store state machine. Set carries a value and
// Update carries a closure. It travels by value through the mailbox, so a
// steady Set or Update does not allocate.
type transition[T any] struct {
	seq   uint64
	set   bool
	value T
	fn    func(*T)
}

// storeState is what the mailbox owner owns. Only the goroutine holding the
// owner token touches it, so it carries no lock.
type storeState[T any] struct {
	value   T
	version uint64
}

// Store is one value shared by any goroutine. Store hooks bind its wake to the
// running frame, so Set and Update wake the loop without manual registration.
//
// The store is a mailbox state machine. Set and Update post a transition to a
// FIFO mailbox; the goroutine that finds work becomes the owner and applies
// every queued transition in mailbox order under an owner token. A transition
// is applied exactly once, never retried. Reads take the same token, so a
// version and a value always come from one applied state. No mutex is used.
type Store[T any] struct {
	state storeState[T]
	// draft is the owner's scratch copy for Update. It is committed to state
	// only when the closure returns, so a panic leaves state unchanged.
	draft T
	inbox chan transition[T]
	owner chan struct{}
	// failed holds the panic of a transition applied by another goroutine's
	// drain, keyed by transition id, until its submitter re-raises it.
	failed map[uint64]any
	subs   atomic.Pointer[subscriberList]
	wake   atomic.Pointer[wakeBox]
}

// NewStore returns a store holding initial. A store must be created with
// NewStore: its zero value has no mailbox to receive transitions.
func NewStore[T any](initial T) *Store[T] {
	return &Store[T]{
		state: storeState[T]{value: initial},
		inbox: make(chan transition[T], 1),
		owner: make(chan struct{}, 1),
	}
}

// Get returns the current value. It is safe from any goroutine and records no
// dependency. A nil store returns the zero value.
func (s *Store[T]) Get() T {
	if s == nil {
		var zero T
		return zero
	}
	s.owner <- struct{}{}
	value := s.state.value
	<-s.owner
	return value
}

// Set replaces the value, bumps the version, and notifies listeners.
func (s *Store[T]) Set(value T) {
	if s == nil {
		return
	}
	s.submit(transition[T]{set: true, value: value})
}

// Update applies fn to a copy of the value, bumps the version, and notifies
// listeners. A nil closure is ignored.
//
// fn runs under the owner token, so it must not call back into this store. The
// copy is shallow, the Zustand immutability rule: replace a slice or map
// instead of editing it in place. A panic in fn leaves the value and version
// unchanged, calls no listener, and is re-raised on the goroutine that called
// Update.
func (s *Store[T]) Update(fn func(*T)) {
	if s == nil || fn == nil {
		return
	}
	if panicValue, panicked := s.submit(transition[T]{fn: fn}); panicked {
		panic(panicValue)
	}
}

// Subscribe registers fn to run after every change. It returns a cancel func.
func (s *Store[T]) Subscribe(fn func()) (cancel func()) {
	if s == nil || fn == nil {
		return func() {}
	}
	id := nextSubscriberID.Add(1)
	for {
		old := s.subs.Load()
		var next subscriberList
		if old != nil {
			next.subs = make([]subscriber, len(old.subs), len(old.subs)+1)
			copy(next.subs, old.subs)
		}
		next.subs = append(next.subs, subscriber{id: id, fn: fn})
		if s.subs.CompareAndSwap(old, &next) {
			break
		}
	}
	var cancelled atomic.Bool
	return func() {
		if !cancelled.CompareAndSwap(false, true) {
			return
		}
		for {
			old := s.subs.Load()
			if old == nil {
				return
			}
			next := subscriberList{subs: make([]subscriber, 0, len(old.subs))}
			for _, sub := range old.subs {
				if sub.id != id {
					next.subs = append(next.subs, sub)
				}
			}
			if s.subs.CompareAndSwap(old, &next) {
				return
			}
		}
	}
}

// Version reports how many times the store changed. A nil store reports zero.
func (s *Store[T]) Version() uint64 {
	if s == nil {
		return 0
	}
	s.owner <- struct{}{}
	version := s.state.version
	<-s.owner
	return version
}

// Use returns the whole value and records a dependency on the store's version.
func (s *Store[T]) Use() T {
	if s == nil {
		var zero T
		return zero
	}
	s.owner <- struct{}{}
	version := s.state.version
	value := s.state.value
	<-s.owner
	session := currentSession()
	if session != nil {
		s.bindWake(session)
		session.noteStore[T, T](s, version, value, nil, true, nil)
	}
	return value
}

// Use reads a selected value from s and records it for frame skipping. The
// selector runs under the owner token, so it must only read the value.
func Use[T, S any](s *Store[T], selector func(*T) S) S {
	if s == nil {
		var zero S
		return zero
	}
	selected, version := owned(s, selector)
	session := currentSession()
	if session != nil {
		s.bindWake(session)
		session.noteStore[T, S](s, version, selected, nil, false, selector)
	}
	return selected
}

// UseEqual reads a selected value from s, using equal to compare it on later
// frames. A nil equal falls back to snapshot equality. The selector runs under
// the owner token, so it must only read the value.
func UseEqual[T, S any](s *Store[T], selector func(*T) S, equal func(a, b S) bool) S {
	if s == nil {
		var zero S
		return zero
	}
	selected, version := owned(s, selector)
	session := currentSession()
	if session != nil {
		s.bindWake(session)
		session.noteStore[T, S](s, version, selected, equal, false, selector)
	}
	return selected
}

// owned runs fn under the owner token and returns its result with the version
// it was read from. The token is released even when fn panics.
func owned[T, R any](s *Store[T], fn func(*T) R) (R, uint64) {
	s.owner <- struct{}{}
	defer func() { <-s.owner }()
	return fn(&s.state.value), s.state.version
}

// submit posts tr to the mailbox and drains the mailbox under the owner token,
// so when it returns tr has been applied. A panic recorded for tr's id is
// returned to the goroutine that submitted it.
func (s *Store[T]) submit(tr transition[T]) (any, bool) {
	tr.seq = nextTransitionID.Add(1)
	subs := s.subs.Load()
	s.inbox <- tr
	panicValue, panicked := s.drain(tr.seq)
	if panicked {
		return panicValue, true
	}
	s.notify(subs)
	return nil, false
}

// drain takes the owner token, applies every queued transition in mailbox
// order, and releases the token. It reports the panic recorded for seq.
func (s *Store[T]) drain(seq uint64) (any, bool) {
	s.owner <- struct{}{}
	defer func() { <-s.owner }()
	for {
		select {
		case next := <-s.inbox:
			s.step(next)
		default:
			panicValue, panicked := s.failed[seq]
			if panicked {
				delete(s.failed, seq)
			}
			return panicValue, panicked
		}
	}
}

// step applies one transition to the owned state. An Update closure runs on
// draft and commits only when it returns, so a panic leaves the value and
// version as they were.
func (s *Store[T]) step(tr transition[T]) {
	if tr.set {
		s.state.value = tr.value
		s.state.version++
		return
	}
	s.draft = s.state.value
	if panicValue, panicked := runUpdate(tr.fn, &s.draft); panicked {
		if s.failed == nil {
			s.failed = make(map[uint64]any)
		}
		s.failed[tr.seq] = panicValue
		return
	}
	s.state.value = s.draft
	s.state.version++
}

// runUpdate calls fn on value and reports a panic instead of letting it unwind
// through the mailbox owner, which can be a different goroutine.
func runUpdate[T any](fn func(*T), value *T) (panicValue any, panicked bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			panicValue, panicked = recovered, true
		}
	}()
	fn(value)
	return nil, false
}

// notify runs the listeners captured when the change was submitted, then wakes
// the bound frame loop. It runs after the owner token is released, so a
// listener may call back into the store.
func (s *Store[T]) notify(subs *subscriberList) {
	if subs != nil {
		for _, sub := range subs.subs {
			sub.fn()
		}
	}
	s.wake.Load().wake()
}

// bindWake points the store at the loop whose session read it. A global store
// reused by another runtime must not keep waking the old loop. The wake box is
// the loop's identity, so a steady Use does not allocate a new binding.
func (s *Store[T]) bindWake(session *session) {
	wake := currentWakeFor(session)
	if wake == nil || s.wake.Load() == wake {
		return
	}
	s.wake.Store(wake)
}
