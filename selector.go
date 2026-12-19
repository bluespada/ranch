package ranch

// storeSelection records one selected value and how to compare it on a later
// frame. It keeps the hook and session dependency code independent of the store
// element type.
type storeSelection[S any] struct {
	value    S
	snapshot any
	equal    func(S, S) bool
	volatile bool
}

func newStoreSelection[S any](value S, equal func(S, S) bool) storeSelection[S] {
	snapshot, ok := snapshotValue(value)
	return storeSelection[S]{value: value, snapshot: snapshot, equal: equal, volatile: !ok}
}

// volatileSelection reports whether the selected value could not be snapshotted.
func (s storeSelection[S]) volatileSelection() bool { return s.volatile }

// changed reports whether current differs from the recorded selection.
func (s storeSelection[S]) changed(current any) bool {
	value, ok := current.(S)
	if !ok {
		return true
	}
	if s.equal != nil {
		return !s.equal(s.value, value)
	}
	return !equalSnapshot(s.snapshot, value)
}
