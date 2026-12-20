package ranch

// dependency is one store selection a scope read.
type dependency struct {
	store    any
	read     func() (any, bool)
	changed  func(any) bool
	version  uint64
	selected any
	volatile bool
}

// changedSelection reports whether the dependency differs from its recorded
// value. An unchanged store version keeps the scope clean; an unreadable or
// volatile selection always rebuilds it.
func (d dependency) changedSelection() bool {
	if store, ok := d.store.(interface{ Version() uint64 }); ok && store.Version() == d.version {
		return false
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
type depIndex struct {
	deps []dependency
}

func newDepIndex() *depIndex { return &depIndex{} }

// reset clears the recorded dependencies while keeping the slice capacity so a
// reused scope rebuild does not allocate.
func (i *depIndex) reset() {
	i.deps = i.deps[:0]
}

func (i *depIndex) add(d dependency) {
	i.deps = append(i.deps, d)
}

func (i *depIndex) changed() bool {
	for _, d := range i.deps {
		if d.changedSelection() {
			return true
		}
	}
	return false
}
