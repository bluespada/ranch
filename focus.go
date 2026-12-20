package ranch

import "sync"

// Focus owns an ordered list of focusable IDs and the active one. It draws
// nothing and owns no widgets: a library or an application supplies IDs, marks
// disabled ones, and builds its own controls around the active ID.
type Focus struct {
	mu       sync.Mutex
	active   *Store[string]
	order    []string
	disabled map[string]bool
	wrap     bool
}

// NewFocus returns a focus manager over order. The first enabled ID becomes
// active. Traversal wraps by default.
func NewFocus(order ...string) *Focus {
	f := &Focus{active: NewStore(""), wrap: true}
	f.order = append([]string(nil), order...)
	f.selectInitialLocked()
	return f
}

// Store returns the store holding the active ID. Read it with Use or UseEqual
// to record a frame dependency.
func (f *Focus) Store() *Store[string] {
	if f == nil {
		return nil
	}
	return f.active
}

// Use reads the active ID and records a dependency on it.
func (f *Focus) Use() string {
	if f == nil {
		return ""
	}
	return Use(f.active, func(value *string) string { return *value })
}

// SetOrder replaces the focus order. The active ID stays active when it is
// still in the new order; otherwise the first enabled ID becomes active.
func (f *Focus) SetOrder(order ...string) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order[:0], order...)
	active := f.active.Get()
	if active != "" && f.enabledLocked(active) {
		return
	}
	f.selectInitialLocked()
}

// SetDisabled marks id as skipped by Next and Prev.
func (f *Focus) SetDisabled(id string, disabled bool) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if disabled {
		if f.disabled == nil {
			f.disabled = make(map[string]bool)
		}
		f.disabled[id] = true
		if f.active.Get() == id {
			f.selectInitialLocked()
		}
		return
	}
	delete(f.disabled, id)
	if f.active.Get() == "" {
		f.selectInitialLocked()
	}
}

// SetWrap controls whether Next and Prev wrap at the ends.
func (f *Focus) SetWrap(wrap bool) {
	if f == nil {
		return
	}
	f.mu.Lock()
	f.wrap = wrap
	f.mu.Unlock()
}

// Active reports the active ID without recording a dependency.
func (f *Focus) Active() string {
	if f == nil {
		return ""
	}
	return f.active.Get()
}

// Set makes id active when it is in the order and enabled. It reports whether
// the active ID changed.
func (f *Focus) Set(id string) bool {
	if f == nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.enabledLocked(id) {
		return false
	}
	return f.activateLocked(id)
}

// Next moves to the next enabled ID and returns it. It returns the current ID
// when no other ID is enabled.
func (f *Focus) Next() string {
	return f.move(1)
}

// Prev moves to the previous enabled ID and returns it.
func (f *Focus) Prev() string {
	return f.move(-1)
}

// HandleKey moves focus on Tab and Shift+Tab. It reports whether the key was
// consumed.
func (f *Focus) HandleKey(key Key) bool {
	if f == nil || key.Code != KeyTab {
		return false
	}
	if key.Mods&ModShift != 0 {
		f.Prev()
		return true
	}
	f.Next()
	return true
}

func (f *Focus) move(direction int) string {
	if f == nil {
		return ""
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	active := f.active.Get()
	index := -1
	for i, id := range f.order {
		if id == active {
			index = i
			break
		}
	}
	if index < 0 {
		f.selectInitialLocked()
		return f.active.Get()
	}
	for step := 1; step <= len(f.order); step++ {
		next := index + direction*step
		if next < 0 || next >= len(f.order) {
			if !f.wrap {
				return active
			}
			next = (next%len(f.order) + len(f.order)) % len(f.order)
		}
		if f.enabledLocked(f.order[next]) {
			f.activateLocked(f.order[next])
			return f.order[next]
		}
	}
	return active
}

func (f *Focus) activateLocked(id string) bool {
	if f.active.Get() == id {
		return false
	}
	f.active.Set(id)
	return true
}

func (f *Focus) selectInitialLocked() {
	for _, id := range f.order {
		if f.enabledLocked(id) {
			f.active.Set(id)
			return
		}
	}
	f.active.Set("")
}

func (f *Focus) enabledLocked(id string) bool {
	if id == "" || f.disabled[id] {
		return false
	}
	for _, candidate := range f.order {
		if candidate == id {
			return true
		}
	}
	return false
}
