package ranch

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

type fieldGraph struct {
	state  State
	rows   Field[[]string]
	root   *Scope
	reader *Scope
	writer *Scope
	reads  int
	builds map[string]int
}

func newFieldGraph(n int) *fieldGraph {
	g := &fieldGraph{builds: make(map[string]int)}
	g.rows.Init(make([]string, n))
	for i := range n {
		g.rows.value[i] = fmt.Sprintf("row %d", i)
	}
	g.reader = NewScope(func() Element {
		g.builds["reader"]++
		rows := UseField(&g.rows)
		g.reads = len(rows)
		return Text{Child: fmt.Sprintf("rows %d", len(rows))}
	})
	g.writer = NewScope(func() Element {
		g.builds["writer"]++
		return Text{Child: "writer"}
	})
	g.root = NewScope(func() Element {
		g.builds["root"]++
		return Box{Children: []Element{g.reader, g.writer}}
	})
	g.root.children = []*Scope{g.reader, g.writer}
	return g
}

func TestFieldUseScene(t *testing.T) {
	graph := newFieldGraph(2)
	buildScopeWithSession(graph.reader)
	buildScopeWithSession(graph.writer)
	version := graph.rows.Version()

	graph.state.Update(func() { graph.rows.Mutate(func(rows *[]string) { (*rows)[0] = "changed" }) })
	graph.state.Apply()

	if got := graph.rows.Version(); got != version+1 {
		t.Fatalf("version = %d, want %d", got, version+1)
	}
	if !graph.reader.deps.changed() {
		t.Fatal("reader dependency did not see the field update")
	}
	if graph.writer.deps.changed() {
		t.Fatal("writer dependency changed on an unrelated field")
	}
	if got := graph.builds["reader"]; got != 1 {
		t.Fatalf("reader builds = %d, want 1", got)
	}
}

func TestFieldLargeSliceUpdateIsO1(t *testing.T) {
	graph := newFieldGraph(10_000)
	buildScopeWithSession(graph.reader)
	version := graph.rows.Version()

	graph.state.Update(func() { graph.rows.Mutate(func(rows *[]string) { (*rows)[9999] = "changed" }) })
	graph.state.Apply()

	if got := graph.rows.Version(); got != version+1 {
		t.Fatalf("version = %d, want %d", got, version+1)
	}
	if !graph.reader.deps.changed() {
		t.Fatal("one-subscriber dependency check missed the 10k-element update")
	}
	if len(graph.reader.deps.deps) != 1 {
		t.Fatalf("dependencies = %d, want 1", len(graph.reader.deps.deps))
	}
}

func TestFieldSetBumpsVersionOnce(t *testing.T) {
	field := Field[int]{}
	field.Init(1)
	version := field.Version()
	field.Set(2)
	if got := field.Version(); got != version+1 {
		t.Fatalf("version = %d, want %d", got, version+1)
	}
	value, gotVersion := field.load()
	if value != 2 || gotVersion != version+1 {
		t.Fatalf("field = %v %d, want 2 %d", value, gotVersion, version+1)
	}
}

func TestFieldBindWake(t *testing.T) {
	field := Field[int]{}
	wakes := 0
	field.BindWake(func() { wakes++ })
	field.Set(1)
	if wakes != 1 {
		t.Fatalf("wakes = %d, want 1", wakes)
	}
	field.Mutate(func(v *int) { *v = 2 })
	if wakes != 2 {
		t.Fatalf("wakes = %d, want 2", wakes)
	}
}

func TestFieldMutateReleasesLockOnPanic(t *testing.T) {
	field := Field[int]{}
	field.Init(1)
	version := field.Version()
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("Mutate did not propagate the closure panic")
			}
		}()
		field.Mutate(func(value *int) { panic("boom") })
	}()
	done := make(chan uint64, 1)
	go func() { done <- field.Version() }()
	select {
	case got := <-done:
		if got != version {
			t.Fatalf("version = %d after panic, want %d", got, version)
		}
	case <-time.After(time.Second):
		t.Fatal("Field stayed locked after a panicking Mutate")
	}
	field.Mutate(func(value *int) { *value = 2 })
	if got, _ := field.load(); got != 2 {
		t.Fatalf("value = %d after later Mutate, want 2", got)
	}
}

func TestFieldMutateAllowsVersionReadInsideClosure(t *testing.T) {
	field := Field[int]{}
	field.Init(1)
	before := field.Version()
	seen := make(chan uint64, 1)
	go func() {
		field.Mutate(func(value *int) {
			seen <- field.Version()
			*value = 2
		})
	}()
	select {
	case got := <-seen:
		if got != before {
			t.Fatalf("Version inside Mutate = %d, want %d", got, before)
		}
	case <-time.After(time.Second):
		t.Fatal("Version deadlocked inside Mutate")
	}
	if got := field.Version(); got != before+1 {
		t.Fatalf("version after Mutate = %d, want %d", got, before+1)
	}
}

func TestFieldConcurrentUpdate(t *testing.T) {
	field := Field[[]int]{}
	field.Init(make([]int, 10))
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			field.Mutate(func(rows *[]int) { (*rows)[0]++ })
		}()
	}
	wg.Wait()
	if got := field.Version(); got != 8 {
		t.Fatalf("version = %d, want 8", got)
	}
	value, _ := field.load()
	if got := value[0]; got != 8 {
		t.Fatalf("value = %d, want 8", got)
	}
}

func BenchmarkPhase5LargeSliceUpdate(b *testing.B) {
	graph := newFieldGraph(10_000)
	buildScopeWithSession(graph.reader)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		graph.rows.Mutate(func(rows *[]string) { (*rows)[i%len(*rows)] = "changed" })
		_ = graph.reader.deps.changed()
	}
}
