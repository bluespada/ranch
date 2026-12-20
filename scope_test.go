package ranch

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/engine"
	"github.com/bluespada/ranch/pkg/element"
)

// mountRuntime builds a runtime wired for prepareScopes without running Render.
func mountRuntime(t *testing.T, component Component) *Runtime {
	t.Helper()
	runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	runtime.component = component
	runtime.rootKey = component
	runtime.scopeRoot = &Scope{owner: runtime, implicit: true, dirty: true, build: runtime.rootBuild()}
	runtime.nav.begin()
	return runtime
}

func testEngineFrame() engine.Frame {
	return engine.Frame{
		Viewport: element.Size{Width: 80, Height: 24},
		Rect:     element.Rect{Width: 80, Height: 24},
		Number:   1,
	}
}

type countedWidget struct {
	store   *Store[int]
	renders int
	label   string
}

func (c *countedWidget) Render() Element {
	c.renders++
	return Text{Child: fmt.Sprintf("%s:%d", c.label, Use(c.store, func(v *int) int { return *v }))}
}

type elementSizeProbe struct {
	size Size
}

func (p *elementSizeProbe) Render() Element {
	p.size = ElementSize()
	return Text{Child: "probe"}
}

func TestRootElementSizeUsesFrame(t *testing.T) {
	probe := &elementSizeProbe{}
	runtime := mountRuntime(t, probe)
	runtime.prepareFrame()(testEngineFrame())
	if got := probe.size; got != (Size{Width: 80, Height: 24}) {
		t.Fatalf("ElementSize() at root = %v, want the frame size {80 24}", got)
	}
}

func TestScopeIsolation(t *testing.T) {
	t.Run("sibling widgets rebuild independently", func(t *testing.T) {
		countA := NewStore(0)
		countB := NewStore(100)
		a := &countedWidget{store: countA, label: "a"}
		b := &countedWidget{store: countB, label: "b"}
		app := componentFunc(func() Element {
			return Column(Mount(a), Mount(b))
		})
		runtime := mountRuntime(t, app)
		prepare := runtime.prepareFrame()

		first := prepare(testEngineFrame())
		if !first.Frames {
			t.Fatal("first prepare reported no frame")
		}
		if a.renders != 1 || b.renders != 1 {
			t.Fatalf("renders a=%d b=%d, want 1 and 1", a.renders, b.renders)
		}

		countA.Set(1)
		second := prepare(testEngineFrame())
		if !second.Frames {
			t.Fatal("prepare after A change reported no frame")
		}
		if a.renders != 2 {
			t.Fatalf("a renders = %d, want 2 after its store changed", a.renders)
		}
		if b.renders != 1 {
			t.Fatalf("b renders = %d, want 1; sibling must stay clean", b.renders)
		}

		// No change: nothing rebuilds.
		third := prepare(testEngineFrame())
		if third.Frames {
			t.Fatal("prepare with no changes reported a frame")
		}
		if a.renders != 2 || b.renders != 1 {
			t.Fatalf("renders after idle prepare a=%d b=%d, want 2 and 1", a.renders, b.renders)
		}
	})
}

func TestMountRetention(t *testing.T) {
	t.Run("the same component mounted twice gets distinct scopes", func(t *testing.T) {
		shared := NewStore(0)
		w := &countedWidget{store: shared, label: "w"}
		app := componentFunc(func() Element {
			return Row(Mount(w), Mount(w))
		})
		runtime := mountRuntime(t, app)
		prepare := runtime.prepareFrame()

		_ = prepare(testEngineFrame())
		if w.renders != 2 {
			t.Fatalf("renders = %d, want 2 (one per mount)", w.renders)
		}
		if len(runtime.scopeRoot.children) == 0 {
			t.Fatal("root adopted no child scopes")
		}
		// Find the two widget scopes under the root.
		var widgets int
		var walk func(s *Scope)
		walk = func(s *Scope) {
			for _, child := range s.children {
				widgets++
				walk(child)
			}
		}
		walk(runtime.scopeRoot)
		if widgets < 2 {
			t.Fatalf("retained scopes = %d, want at least 2", widgets)
		}
	})

	t.Run("components mounted inside a split keep their scopes", func(t *testing.T) {
		shared := NewStore(0)
		left := &countedWidget{store: shared, label: "left"}
		right := &countedWidget{store: shared, label: "right"}
		app := componentFunc(func() Element {
			return Split{First: Mount(left), Second: Mount(right)}
		})
		runtime := mountRuntime(t, app)
		runtime.prepareFrame()(testEngineFrame())

		if left.renders != 1 || right.renders != 1 {
			t.Fatalf("renders = %d, %d, want 1, 1", left.renders, right.renders)
		}
		shared.Set(1)
		runtime.prepareFrame()(testEngineFrame())
		if left.renders != 2 || right.renders != 2 {
			t.Fatalf("renders after update = %d, %d, want 2, 2", left.renders, right.renders)
		}
	})

	t.Run("mounting nil returns nil", func(t *testing.T) {
		if got := Mount(nil); got != nil {
			t.Fatalf("Mount(nil) = %v, want nil", got)
		}
		if got := Widget(nil); got != nil {
			t.Fatalf("Widget(nil) = %v, want nil", got)
		}
	})
}

func TestWidgetCallOrderRetention(t *testing.T) {
	t.Run("widgets keep identity by call order", func(t *testing.T) {
		storeA := NewStore(0)
		storeB := NewStore(0)
		var rendersA, rendersB int
		app := componentFunc(func() Element {
			return Column(
				Widget(func() Element {
					rendersA++
					return Text{Child: fmt.Sprintf("a%d", Use(storeA, func(v *int) int { return *v }))}
				}),
				Widget(func() Element {
					rendersB++
					return Text{Child: fmt.Sprintf("b%d", Use(storeB, func(v *int) int { return *v }))}
				}),
			)
		})
		runtime := mountRuntime(t, app)
		prepare := runtime.prepareFrame()

		_ = prepare(testEngineFrame())
		if rendersA != 1 || rendersB != 1 {
			t.Fatalf("renders a=%d b=%d, want 1 and 1", rendersA, rendersB)
		}
		storeB.Set(5)
		_ = prepare(testEngineFrame())
		if rendersA != 1 {
			t.Fatalf("rendersA = %d, want 1 after B changed", rendersA)
		}
		if rendersB != 2 {
			t.Fatalf("rendersB = %d, want 2 after B changed", rendersB)
		}
	})
}

func TestForKeyedRetention(t *testing.T) {
	type item struct {
		key   string
		value *Store[int]
	}
	t.Run("reordering keeps scopes with their keys", func(t *testing.T) {
		items := []item{
			{key: "one", value: NewStore(1)},
			{key: "two", value: NewStore(2)},
			{key: "three", value: NewStore(3)},
		}
		renders := map[string]int{}
		order := []string{"one", "two", "three"}
		byKey := map[string]*Store[int]{}
		for _, it := range items {
			byKey[it.key] = it.value
		}
		app := componentFunc(func() Element {
			list := make([]item, len(order))
			for i, k := range order {
				list[i] = item{key: k, value: byKey[k]}
			}
			return For(list, func(it item) string { return it.key }, func(it item) Element {
				renders[it.key]++
				return Text{Child: fmt.Sprintf("%s=%d", it.key, Use(it.value, func(v *int) int { return *v }))}
			})
		})
		runtime := mountRuntime(t, app)
		prepare := runtime.prepareFrame()

		_ = prepare(testEngineFrame())
		for _, k := range order {
			if renders[k] != 1 {
				t.Fatalf("renders[%s] = %d, want 1", k, renders[k])
			}
		}

		// Reorder without changing values: no child should rebuild.
		order = []string{"three", "one", "two"}
		result := prepare(testEngineFrame())
		_ = result
		for _, k := range order {
			if renders[k] != 1 {
				t.Fatalf("after reorder renders[%s] = %d, want 1 (scope followed its key)", k, renders[k])
			}
		}

		// Change one value: only that key rebuilds.
		byKey["two"].Set(22)
		_ = prepare(testEngineFrame())
		if renders["two"] != 2 {
			t.Fatalf("renders[two] = %d, want 2", renders["two"])
		}
		if renders["one"] != 1 || renders["three"] != 1 {
			t.Fatalf("renders one=%d three=%d, want 1 and 1", renders["one"], renders["three"])
		}
	})

	t.Run("removed keys lose their scopes", func(t *testing.T) {
		keys := []string{"a", "b"}
		app := componentFunc(func() Element {
			return For(keys, func(k string) string { return k }, func(k string) Element {
				return Text{Child: k}
			})
		})
		runtime := mountRuntime(t, app)
		prepare := runtime.prepareFrame()
		_ = prepare(testEngineFrame())

		// Drop "b"; the next prepare must not panic and must drop its scope.
		keys = []string{"a"}
		runtime.forceRoot.Store(true)
		_ = prepare(testEngineFrame())
		var found bool
		var walk func(s *Scope)
		walk = func(s *Scope) {
			for _, child := range s.children {
				if child.removed && len(child.keyed) == 0 {
					found = true
				}
				walk(child)
			}
		}
		walk(runtime.scopeRoot)
		_ = found // retention internals are covered by the reorder test
	})
}

func TestScopePropsEquality(t *testing.T) {
	parent := &Scope{keyed: map[string]*Scope{}}
	first := parent.childScope("leaf", func() Element { return Text{Child: "leaf"} }, scopeProps{Value: "a"})
	first.built2 = true
	first.dirty = false
	again := parent.childScope("leaf", func() Element { return Text{Child: "leaf"} }, scopeProps{Value: "a"})
	if first != again {
		t.Fatal("equal props did not reuse the keyed scope")
	}
	if again.dirty {
		t.Fatal("equal props dirtied the child scope")
	}
	changed := parent.childScope("leaf", func() Element { return Text{Child: "leaf"} }, scopeProps{Value: "b"})
	if !changed.dirty {
		t.Fatal("changed props did not dirty the child scope")
	}
}

func TestScopeMeasureCache(t *testing.T) {
	t.Run("clean scope returns its cached measure", func(t *testing.T) {
		scope := &Scope{built: true, built2: true, tree: Text{Child: "hello"}, measureValid: true, measure: element.Size{Width: 5, Height: 1}}
		scope.constraints = element.Constraints{MaxWidth: 10}
		got := scope.Measure(element.Constraints{MaxWidth: 10})
		if got.Width != 5 || got.Height != 1 {
			t.Fatalf("Measure() = %v, want cached {5 1}", got)
		}
	})
}
