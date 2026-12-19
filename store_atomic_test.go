package ranch

import (
	"testing"
)

// TestStoreSelectorGranularity pins frame-skip granularity: whole-state Use
// rebuilds on any bump, while a selector rebuilds only when its slice changes.
func TestStoreSelectorGranularity(t *testing.T) {
	t.Run("whole-state Use rebuilds when an unread field changes", func(t *testing.T) {
		type s struct{ A, B int }
		store := NewStore(s{A: 1, B: 1})
		session := beginFrame(Env{})
		defer endFrame()
		_ = store.Use()
		store.Update(func(v *s) { v.B = 2 })
		if !session.needsFrame() {
			t.Fatal("whole-state read must rebuild on a B-only change")
		}
	})

	t.Run("selector skips when only the other field changes", func(t *testing.T) {
		type s struct{ A, B int }
		store := NewStore(s{A: 1, B: 1})
		session := beginFrame(Env{})
		defer endFrame()
		_ = Use(store, func(v *s) int { return v.A })
		store.Update(func(v *s) { v.B = 99 })
		if session.needsFrame() {
			t.Fatal("selector on A must skip a B-only change")
		}
		store.Update(func(v *s) { v.A = 2 })
		if !session.needsFrame() {
			t.Fatal("selector on A must rebuild when A changes")
		}
	})

	t.Run("selector writing the same value skips", func(t *testing.T) {
		store := NewStore(5)
		session := beginFrame(Env{})
		defer endFrame()
		_ = Use(store, func(v *int) int { return *v })
		store.Set(5)
		if session.needsFrame() {
			t.Fatal("setting the same selected value must skip")
		}
	})

	t.Run("whole-state Use rebuilds even when set to an equal value", func(t *testing.T) {
		store := NewStore(5)
		session := beginFrame(Env{})
		defer endFrame()
		_ = store.Use()
		store.Set(5)
		if !session.needsFrame() {
			t.Fatal("whole-state Use is version-based and rebuilds on any bump")
		}
	})

	t.Run("slice selector detects in-place growth", func(t *testing.T) {
		type s struct{ Items []string }
		store := NewStore(s{Items: []string{"a"}})
		session := beginFrame(Env{})
		defer endFrame()
		_ = Use(store, func(v *s) []string { return v.Items })
		store.Update(func(v *s) { v.Items = append(v.Items, "b") })
		if !session.needsFrame() {
			t.Fatal("growing the selected slice must rebuild")
		}
	})
}

func TestDepIndexStoreSelection(t *testing.T) {
	t.Run("unchanged store keeps the scope clean", func(t *testing.T) {
		store := NewStore(1)
		index := newDepIndex()
		version := store.Version()
		session := beginFrame(Env{})
		defer endFrame()
		_ = Use(store, func(v *int) int { return *v })
		// Move the session reads into the index the way noteStore does,
		// including the comparator it extracts from the selection.
		for _, read := range session.stores {
			d := dependency{store: read.store, version: read.version, selected: read.selected, read: read.read, volatile: read.volatile}
			if compare, ok := read.selected.(interface{ changed(any) bool }); ok {
				d.changed = compare.changed
			}
			index.add(d)
		}
		_ = version
		if index.changed() {
			t.Fatal("index changed with no mutation")
		}
		store.Set(2)
		if !index.changed() {
			t.Fatal("index did not detect the mutation")
		}
	})
}
