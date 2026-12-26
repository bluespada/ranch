package ranch

import "reflect"

// storeSelection records one selected value and how to compare it on a later
// frame. It keeps the hook and session dependency code independent of the store
// element type. A session reuses one selection per dependency slot.
type storeSelection[S any] struct {
	value      S
	snapshot   any
	equal      func(S, S) bool
	volatile   bool
	comparable bool
	ready      bool
}

func (s *storeSelection[S]) prepare() {
	if s.ready {
		return
	}
	s.comparable = reflect.TypeOf((*S)(nil)).Elem().Comparable()
	s.ready = true
}

func (s *storeSelection[S]) set(value S, equal func(S, S) bool, versionOnly bool) {
	s.prepare()
	s.value = value
	s.equal = equal
	s.volatile = versionOnly
	if versionOnly || s.comparable {
		s.snapshot = nil
		return
	}
	snapshot, ok := snapshotValue(value)
	s.snapshot = snapshot
	if !ok {
		s.volatile = true
	}
}

// volatileSelection reports whether the selected value could not be snapshotted.
func (s *storeSelection[S]) volatileSelection() bool { return s.volatile }

// changed reports whether current differs from the recorded selection.
func (s *storeSelection[S]) changed(current any) bool {
	value, ok := current.(S)
	if !ok {
		return true
	}
	return s.changedValue(value)
}

// changedValue is changed for a typed current value, so a selector check does
// not box the value into an interface just to compare it.
func (s *storeSelection[S]) changedValue(value S) bool {
	if s.volatile {
		return true
	}
	if s.equal != nil {
		return !s.equal(s.value, value)
	}
	if s.comparable {
		return any(s.value) != any(value)
	}
	return !equalSnapshot(s.snapshot, value)
}
