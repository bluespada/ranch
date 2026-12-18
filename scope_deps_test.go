package ranch

import "testing"

func TestDepIndexTracksStateField(t *testing.T) {
	count := 3
	index := newDepIndex()
	index.add(stateDep(&count, count))
	if len(index.deps) != 1 {
		t.Fatalf("deps = %d, want 1", len(index.deps))
	}
	if index.changed() {
		t.Fatal("changed() = true before mutation")
	}
	count = 4
	if !index.changed() {
		t.Fatal("changed() = false after mutation")
	}
}
