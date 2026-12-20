package ranch

import "testing"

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
