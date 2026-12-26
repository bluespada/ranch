package ranch

import "testing"

func TestScopeRebuildShouldNotAllocate(t *testing.T) {
	store := NewStore(0)
	app := componentFunc(func() Element {
		return Widget(func() Element {
			_ = Use(store, func(v *int) int { return *v })
			return Text{Child: "x"}
		})
	})
	runtime := mountRuntime(t, app)
	prepare := runtime.prepareFrame()
	prepare(testEngineFrame())

	allocs := testing.AllocsPerRun(20, func() {
		store.Set(store.Get() + 1)
		prepare(testEngineFrame())
	})
	if allocs != 0 {
		t.Fatalf("scope rebuild allocated %v times, want 0", allocs)
	}
}

func TestUseShouldNotAllocateInSteadyScopeRebuild(t *testing.T) {
	store := NewStore(0)
	scope := &Scope{}
	var session *session
	allocs := testing.AllocsPerRun(100, func() {
		session = beginScopeSessionReuse(scope, Env{}, session)
		value := Use(store, func(state *int) int { return *state })
		if value != 0 {
			t.Fatalf("Use() = %d, want 0", value)
		}
		endScopeSession(session)
	})
	if allocs != 0 {
		t.Fatalf("steady Use allocated %v times, want 0", allocs)
	}
}
