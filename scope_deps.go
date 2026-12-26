package ranch

import "sync"

// dependency is one store selection a scope read.
type dependency struct {
	store      any
	read       func() (any, bool)
	changed    func(any) bool
	changedNow func() bool
	version    uint64
	selected   any
	volatile   bool
}

// changedSelection reports whether the dependency differs from its recorded
// value. An unchanged store version keeps the scope clean; an unreadable or
// volatile selection always rebuilds it.
func (d dependency) changedSelection() bool {
	if store, ok := d.store.(interface{ Version() uint64 }); ok && store.Version() == d.version {
		return false
	}
	if d.changedNow != nil && d.read != nil {
		return d.changedNow()
	}
	current, ok := d.read()
	if !ok || d.volatile {
		return true
	}
	if selected, ok := d.selected.(interface{ volatileSelection() bool }); ok && selected.volatileSelection() {
		return true
	}
	if d.changed == nil {
		// No comparator was recorded (a whole-state read or a hand-built
		// dependency): the version check above already passed, so the
		// selection changed.
		return true
	}
	return d.changed(current)
}

// depIndex holds the dependencies read during one scope rebuild. Every store
// selection is kept separately, so two selectors on one store cannot overwrite
// each other's read and comparator.
//
// A stray hook call from another goroutine can record into the session's index
// while the loop reads it, so mu guards the slice.
type depIndex struct {
	mu   sync.Mutex
	deps []dependency
}

func newDepIndex() *depIndex { return &depIndex{} }

// reset clears the recorded dependencies while keeping the slice capacity so a
// reused scope rebuild does not allocate.
func (i *depIndex) reset() {
	i.mu.Lock()
	i.deps = i.deps[:0]
	i.mu.Unlock()
}

func (i *depIndex) add(d dependency) {
	i.mu.Lock()
	i.deps = append(i.deps, d)
	i.mu.Unlock()
}

// empty reports whether no dependency is recorded.
func (i *depIndex) empty() bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return len(i.deps) == 0
}

// each calls fn for every recorded dependency under the index lock.
func (i *depIndex) each(fn func(dependency)) {
	i.mu.Lock()
	defer i.mu.Unlock()
	for _, d := range i.deps {
		fn(d)
	}
}

func (i *depIndex) changed() bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	for _, d := range i.deps {
		if d.changedSelection() {
			return true
		}
	}
	return false
}
