package ranch

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

// waitForQueuedTransition yields until store's mailbox holds one transition.
// It lines up a transition behind an owner still inside a previous closure,
// which makes the mailbox order deterministic.
func waitForQueuedTransition[T any](store *Store[T]) {
	for len(store.inbox) == 0 {
		runtime.Gosched()
	}
}

func TestStoreQueuedUpdateShouldApplyAfterHolderCommit(t *testing.T) {
	store := NewStore(0)
	holderInside := make(chan struct{})
	holderDone := make(chan struct{})
	go func() {
		defer close(holderDone)
		store.Update(func(v *int) {
			close(holderInside)
			waitForQueuedTransition(store)
			*v = 7
		})
	}()
	<-holderInside
	pendingDone := make(chan struct{})
	go func() {
		defer close(pendingDone)
		store.Update(func(v *int) { *v = *v * 10 })
	}()
	<-holderDone
	<-pendingDone

	if got := store.Get(); got != 70 {
		t.Fatalf("Get() = %d, want 70; queued Update did not run after the holder commit", got)
	}
	if got := store.Version(); got != 2 {
		t.Fatalf("Version() = %d, want 2", got)
	}
}

func TestStoreUpdatePanicShouldReachSubmitterWhenAnotherGoroutineDrains(t *testing.T) {
	store := NewStore(0)
	holderInside := make(chan struct{})
	holderDone := make(chan any, 1)
	go func() {
		defer func() { holderDone <- recover() }()
		store.Update(func(v *int) {
			close(holderInside)
			waitForQueuedTransition(store)
			*v = 1
		})
	}()
	<-holderInside
	pendingDone := make(chan any, 1)
	go func() {
		defer func() { pendingDone <- recover() }()
		store.Update(func(v *int) {
			*v = 99
			panic("pending boom")
		})
	}()

	if got := <-holderDone; got != nil {
		t.Fatalf("holder recovered %v, want nil", got)
	}
	if got := <-pendingDone; got != "pending boom" {
		t.Fatalf("pending recovered %v, want pending boom", got)
	}
	if got := store.Get(); got != 1 {
		t.Fatalf("Get() = %d, want 1; the panicking Update must not commit", got)
	}
	if got := store.Version(); got != 1 {
		t.Fatalf("Version() = %d, want 1", got)
	}
}

func TestStoreUpdatePanicShouldLeaveValueAndVersionUnchanged(t *testing.T) {
	store := NewStore(5)
	var calls atomic.Int32
	store.Subscribe(func() { calls.Add(1) })

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		store.Update(func(v *int) {
			*v = 99
			panic("update boom")
		})
	}()

	if recovered != "update boom" {
		t.Fatalf("recovered = %v, want update boom", recovered)
	}
	if got := store.Get(); got != 5 {
		t.Fatalf("Get() = %d, want 5 after a panicking Update", got)
	}
	if got := store.Version(); got != 0 {
		t.Fatalf("Version() = %d, want 0 after a panicking Update", got)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("subscriber calls = %d, want 0 after a panicking Update", got)
	}
}

func TestStoreNotifyShouldRunAfterTransitionApplied(t *testing.T) {
	store := NewStore(0)
	var seen int
	cancel := store.Subscribe(func() { seen = store.Get() })
	defer cancel()

	store.Set(7)

	if seen != 7 {
		t.Fatalf("subscriber saw %d, want 7", seen)
	}
}

func TestStoreUseShouldReleaseOwnerWhenSelectorPanics(t *testing.T) {
	store := NewStore(3)
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_ = Use(store, func(v *int) int {
			panic("selector boom")
		})
	}()

	if recovered != "selector boom" {
		t.Fatalf("recovered = %v, want selector boom", recovered)
	}
	if got := store.Get(); got != 3 {
		t.Fatalf("Get() after selector panic = %d, want 3", got)
	}
	store.Set(7)
	if got := store.Get(); got != 7 {
		t.Fatalf("Get() after Set = %d, want 7; owner token was not released", got)
	}
}

func TestStoreConcurrentReadsShouldSeeCommittedPairs(t *testing.T) {
	type pair struct {
		N      int
		Mirror int
	}
	store := NewStore(pair{})
	const writers = 100
	stop := make(chan struct{})
	var mismatch atomic.Int32
	var readers sync.WaitGroup
	for range 4 {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-stop:
					return
				default:
					got := store.Get()
					if got.N != got.Mirror {
						mismatch.Add(1)
					}
				}
			}
		}()
	}
	var wg sync.WaitGroup
	for range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			store.Update(func(v *pair) {
				v.N++
				v.Mirror = v.N
			})
		}()
	}
	wg.Wait()
	close(stop)
	readers.Wait()

	if got := mismatch.Load(); got != 0 {
		t.Fatalf("torn reads = %d, want 0", got)
	}
	if got := store.Get(); got != (pair{N: 100, Mirror: 100}) {
		t.Fatalf("Get() = %+v, want {N:100 Mirror:100}", got)
	}
	if got := store.Version(); got != writers {
		t.Fatalf("Version() = %d, want %d", got, writers)
	}
}
