package ranch

import "testing"

func TestSessionTrimReadersShouldDropUnusedSlots(t *testing.T) {
	t.Run("should_keep_the_readers_when_the_store_count_matches", func(t *testing.T) {
		session := &session{readers: make([]storeReader, 2), stores: make([]storeRead, 2)}

		session.trimReaders()

		if got := len(session.readers); got != 2 {
			t.Fatalf("readers = %d, want 2", got)
		}
	})

	t.Run("should_trim_readers_past_the_recorded_stores", func(t *testing.T) {
		session := &session{readers: make([]storeReader, 4), stores: make([]storeRead, 1)}

		session.trimReaders()

		if got := len(session.readers); got != 1 {
			t.Fatalf("readers = %d, want 1", got)
		}
	})
}

func TestScopeBuildShouldTrimReadersWhenDependenciesShrink(t *testing.T) {
	storeA := NewStore(1)
	storeB := NewStore(2)
	varyB := NewStore(true)
	var seen []int
	app := componentFunc(func() Element {
		seen = append(seen, Use(storeA, func(v *int) int { return *v }))
		if Use(varyB, func(v *bool) bool { return *v }) {
			seen = append(seen, Use(storeB, func(v *int) int { return *v }))
		}
		return Text{Child: "x"}
	})
	runtime := mountRuntime(t, app)
	prepare := runtime.prepareFrame()
	prepare(testEngineFrame())
	first := runtime.scopeRoot.children
	if runtime.scopeRoot.buildSession == nil {
		t.Fatal("buildSession = nil after first prepare")
	}
	if got := len(runtime.scopeRoot.buildSession.readers); got != 3 {
		t.Fatalf("readers after first prepare = %d, want 3", got)
	}
	_ = first

	varyB.Set(false)
	prepare(testEngineFrame())

	if got := len(runtime.scopeRoot.buildSession.readers); got != 2 {
		t.Fatalf("readers after a frame with fewer dependencies = %d, want 2", got)
	}
	if got := len(seen); got == 0 {
		t.Fatal("component did not render")
	}
}
