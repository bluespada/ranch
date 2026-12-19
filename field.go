package ranch

import (
	"sync"
	"sync/atomic"
)

// Field[T] is a versioned cell for large values that change in place, such as a
// 10k-row slice or a map. Unlike UseState, reading a Field records the field's
// version (one uint64) instead of copying the whole value. Register the Field
// with StateSet.Use or Runtime.BindState so mutations wake the loop. Mutate it
// through State.Update on the owning State so the mutation runs on the render
// goroutine, and read it through UseField inside Render or a scope build. Use
// UseState for scalar or small values; use Field when snapshotting the whole
// value would cost more than comparing one version.
//
//	type AppState struct {
//		ranch.State
//		Rows ranch.Field[[]Row]
//	}
//
//	app.State.Rows.Init(make([]Row, 10000))
//	app.State.Update(func() {
//		app.State.Rows.Mutate(func(rows *[]Row) { (*rows)[0].Label = "changed" })
//	})
//	// inside Render or a scope build:
//	rows := ranch.UseField(&app.State.Rows)
type Field[T any] struct {
	mutex   sync.Mutex
	value   T
	version atomic.Uint64
	wake    func()
}

// Init sets the field's initial value. Call it before Render; it does not bump
// the version or wake the loop.
func (f *Field[T]) Init(initial T) {
	if f == nil {
		return
	}
	f.mutex.Lock()
	f.value = initial
	f.mutex.Unlock()
}

// Version reports how many Set or Mutate mutations have been applied. It reads
// an atomic counter, so calling it from inside a mutation closure does not
// deadlock on the field's value lock.
func (f *Field[T]) Version() uint64 {
	if f == nil {
		return 0
	}
	return f.version.Load()
}

// BindWake registers the function Set runs after it applies a mutation, so a
// Field registered with StateSet.Use wakes the loop like any other state.
func (f *Field[T]) BindWake(wake func()) {
	if f == nil {
		return
	}
	f.mutex.Lock()
	f.wake = wake
	f.mutex.Unlock()
}

// Set replaces the value and bumps the version once. It must be called on the
// render goroutine, normally from the mutation closure passed to State.Update.
func (f *Field[T]) Set(value T) {
	if f == nil {
		return
	}
	f.mutex.Lock()
	f.value = value
	f.version.Add(1)
	wake := f.wake
	f.mutex.Unlock()
	if wake != nil {
		wake()
	}
}

// Mutate changes the value in place and bumps the version once. It must be
// called on the render goroutine, normally from State.Update. A closure that
// panics releases the lock and leaves the version unchanged. The closure must
// not call Set, Mutate, or BindWake on the same field; Version is safe to call
// because it reads an atomic counter.
func (f *Field[T]) Mutate(mutate func(*T)) {
	if f == nil || mutate == nil {
		return
	}
	var wake func()
	func() {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		mutate(&f.value)
		f.version.Add(1)
		wake = f.wake
	}()
	if wake != nil {
		wake()
	}
}

// load returns the value and version together. The render goroutine is the
// only writer, so this is a cheap read; the mutex keeps concurrent Version
// readers and Update appliers race-safe.
func (f *Field[T]) load() (T, uint64) {
	if f == nil {
		var zero T
		return zero, 0
	}
	f.mutex.Lock()
	value := f.value
	version := f.version.Load()
	f.mutex.Unlock()
	return value, version
}

// UseField reads a versioned field inside Render or a scope build. It returns
// the field's current value and subscribes the current scope with the field's
// version, so only scopes that read the field are rebuilt when it changes.
// Outside a frame it still returns the current value and records nothing.
//
// Hooks belong to the render goroutine. A call from another goroutine while a
// frame is being built returns the value and records into that frame under the
// session lock, so it cannot crash or race the build; read a field from a worker
// through its own accessor rather than through this hook.
func UseField[T any](field *Field[T]) T {
	value, version := field.load()
	session := currentSession()
	if session == nil {
		return value
	}
	session.noteField(field, version)
	return value
}
