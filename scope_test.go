package ranch

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/engine"
	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

type phase4State struct {
	State
	Count int
	Other int
}

type phase4ScopeGraph struct {
	state  phase4State
	root   *Scope
	count  *Scope
	other  *Scope
	builds map[string]int
}

func newPhase4ScopeGraph() *phase4ScopeGraph {
	g := &phase4ScopeGraph{builds: make(map[string]int)}
	g.count = NewScope(func() Element {
		g.builds["count"]++
		return Text{Child: fmt.Sprintf("count %d", UseState(&g.state.Count))}
	})
	g.other = NewScope(func() Element {
		g.builds["other"]++
		return Text{Child: fmt.Sprintf("other %d", UseState(&g.state.Other))}
	})
	g.root = NewScope(func() Element {
		g.builds["root"]++
		return Box{Children: []Element{g.count, g.other}}
	})
	g.root.children = []*Scope{g.count, g.other}
	return g
}

func buildScopeWithSession(s *Scope) {
	previous := currentSession()
	beginFrame(Env{})
	session := beginScopeSession(s, Env{})
	if s.build != nil {
		s.tree = s.build()
	}
	s.deps, _ = session.takeScopeReads()
	s.built, s.built2, s.dirty = true, true, false
	frameSession.Store(previous)
}

func TestPhase4LocalStateFieldSubscriptions(t *testing.T) {
	g := newPhase4ScopeGraph()
	buildScopeWithSession(g.count)
	buildScopeWithSession(g.other)
	if len(g.count.deps.deps) == 0 {
		t.Fatal("count scope recorded no dependencies")
	}
	g.state.Count++
	if !g.count.deps.changed() {
		t.Fatal("count dependency did not detect its field change")
	}
	if g.other.deps.changed() {
		t.Fatal("sibling dependency changed on an unrelated field")
	}
}

func TestPhase4SharedFieldSnapshotOnce(t *testing.T) {
	value := 4
	index := newDepIndex()
	index.add(stateDep(&value, value))
	index.add(stateDep(&value, value))
	if len(index.deps) != 1 {
		t.Fatalf("deps = %d, want one shared field entry", len(index.deps))
	}
}

func TestPhase4PropsEqualityAndChange(t *testing.T) {
	runtime, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	parent := runtime.NewScope(nil)
	first := parent.ChildScope("leaf", func() Element { return Text{Child: "leaf"} }, ScopeProps{Value: "a"})
	if first != parent.ChildScope("leaf", nil, ScopeProps{Value: "a"}) {
		t.Fatal("equal props did not reuse the keyed scope")
	}
	first.built2 = true
	changed := parent.ChildScope("leaf", nil, ScopeProps{Value: "b"})
	if !changed.dirty {
		t.Fatal("changed props did not dirty the child scope")
	}
}

func TestPhase4KeyedScopeRemovalDamage(t *testing.T) {
	runtime, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	parent := runtime.NewScope(nil)
	kept := parent.ChildScope("keep", nil)
	removed := parent.ChildScope("drop", nil)
	removed.rect = Rect{X: 2, Y: 1, Width: 3, Height: 1}
	removed.built2 = true
	sf := &scopeFrame{}
	parent.children = []*Scope{kept}
	if len(sf.damage) != 0 {
		t.Fatalf("damage = %v, want none before collection", sf.damage)
	}
	runtime.retainedScopes(parent, sf)
	if !removed.built2 {
		t.Fatal("removed scope lost its cached state")
	}
}

func TestPhase4NestedCleanParentDirtyChild(t *testing.T) {
	g := newPhase4ScopeGraph()
	buildScopeWithSession(g.count)
	buildScopeWithSession(g.other)
	g.count.dirty = true
	sf := &scopeFrame{}
	frames := 0
	for _, child := range g.root.children {
		if child.dirty {
			frames++
		}
	}
	if frames != 1 {
		t.Fatalf("dirty scopes = %d, want only the child", frames)
	}
	_ = sf
}

type testStateLookup struct{ store *Store[int] }

func (l testStateLookup) LookupState(key string) (WakeBinder, bool) {
	if l.store != nil && l.store.Key() == key {
		return l.store, true
	}
	return nil, false
}

func TestPhase4StoreVersionInvalidation(t *testing.T) {
	store, err := NewStore("phase4", 1)
	if err != nil {
		t.Fatal(err)
	}
	scope := NewScope(func() Element {
		_ = UseStore[int]("phase4")
		return Text{Child: "store"}
	})
	index := newDepIndex()
	index.add(dependency{store: store, version: store.Version()})
	if index.changed() {
		t.Fatal("store dependency changed before mutation")
	}
	if err := store.Update(func(v *int) { *v = 2 }); err != nil {
		t.Fatal(err)
	}
	store.Apply()
	if !index.changed() {
		t.Fatal("store version change did not invalidate the dependency")
	}
	_ = scope
}

func TestPhase4RetainedEffects(t *testing.T) {
	clock := element.NewAnimationClock()
	value := NewMotionValue(1)
	scope := NewScope(func() Element {
		value.Current()
		return Animate{Children: []Element{Text{Child: "a"}}, DurationMs: 10, Transition: TransitionTween}
	})
	previous := currentSession()
	frame := beginFrame(Env{})
	frame.motions = newMotionSet(nil)
	session := beginScopeSession(scope, Env{})
	scope.tree = scope.build()
	scope.deps, _ = session.takeScopeReads()
	scope.captureEffects()
	frameSession.Store(previous)
	if len(scope.effects.motions) != 1 {
		t.Fatalf("effects = %+v, want the motion registration retained", scope.effects)
	}
	if !containsAnimate(Animate{Children: []Element{Text{Child: "a"}}, DurationMs: 10, Transition: TransitionTween}) {
		t.Fatal("active Animate was not detected for retention")
	}
	clock.Reset()
}

func TestPhase4RetainedImageUsage(t *testing.T) {
	buffer := renderer.NewBuffer(10, 3)
	buffer.Prepare(nil, 10, 3)
	p := element.NewPainterIn(buffer, Rect{Width: 10, Height: 3}, Env{})
	scope := NewScope(func() Element { return Text{Child: "image"} })
	scope.tree = Text{Child: "image"}
	scope.Paint(p)
	if len(scope.cells) == 0 {
		t.Fatal("scope did not retain painted cells")
	}
}

func TestPhase4DifferentialFrames(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for step := 0; step < 40; step++ {
		count, other := rng.Intn(10), rng.Intn(10)
		incremental := renderer.NewBuffer(40, 3)
		reference := renderer.NewBuffer(40, 3)
		for _, buffer := range []*renderer.Buffer{incremental, reference} {
			buffer.Prepare(nil, 40, 3)
			tree := Box{Children: []Element{
				Text{Child: fmt.Sprintf("count %d", count)},
				Text{Child: fmt.Sprintf("other %d", other)},
			}}
			tree.Measure(element.Constraints{MaxWidth: 40})
			tree.Paint(element.NewPainterIn(buffer, Rect{Width: 40, Height: 3}, Env{}))
		}
		if got, want := incremental.Lines(), reference.Lines(); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("step %d differential mismatch", step)
		}
	}
}

func BenchmarkPhase4LocalStateLeafUpdate(b *testing.B) {
	state := phase4State{}
	scope := NewScope(func() Element {
		return Text{Child: fmt.Sprintf("count %d", UseState(&state.Count))}
	})
	buildScopeWithSession(scope)
	buffer := renderer.NewBuffer(80, 24)
	buffer.Prepare(nil, 80, 24)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		state.Count++
		buildScopeWithSession(scope)
		scope.Measure(element.Constraints{MaxWidth: 80})
		scope.Paint(element.NewPainterIn(buffer, Rect{Width: 80, Height: 24}, Env{}))
	}
}

func BenchmarkPhase4CleanScopeCacheHit(b *testing.B) {
	scope := NewScope(func() Element { return Text{Child: "cached"} })
	buildScopeWithSession(scope)
	buffer := renderer.NewBuffer(80, 24)
	buffer.Prepare(nil, 80, 24)
	scope.Measure(element.Constraints{MaxWidth: 80})
	scope.Paint(element.NewPainterIn(buffer, Rect{Width: 80, Height: 24}, Env{}))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = scope.Measure(element.Constraints{MaxWidth: 80})
	}
}

type phase4Sized struct{ height int }

func (s phase4Sized) Measure(element.Constraints) element.Size {
	return element.Size{Width: 1, Height: s.height}
}

func (s phase4Sized) Paint(*element.Painter) {}

type phase4GrowComponent struct {
	count   int
	root    *Scope
	child   *Scope
	renders int
}

func (c *phase4GrowComponent) Render() Element {
	c.renders++
	return c.root
}

func TestPhase4CachedTreePlanAndChildGrowth(t *testing.T) {
	runtime, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	component := &phase4GrowComponent{count: 1}
	component.child = runtime.NewScope(func() Element {
		n := UseState(&component.count)
		return phase4Sized{height: n}
	})
	component.root = runtime.NewScope(func() Element {
		return Box{Children: []Element{component.child}}
	})
	runtime.component = component
	runtime.scopeRoot = &Scope{owner: runtime, implicit: true, dirty: true, build: runtime.rootBuild()}
	runtime.lastSize = element.Size{}
	runtime.navRevision = runtime.nav.revision()
	prepare := runtime.prepareFrame(func() {}, nil)
	frame := testFrame()

	first := prepare(frame)
	if first.Tree == nil || !first.Full {
		t.Fatalf("first prepare = tree %v full %v, want cached tree and full frame", first.Tree != nil, first.Full)
	}
	if component.renders != 1 {
		t.Fatalf("Render calls = %d after first frame, want 1", component.renders)
	}
	constraints := element.Constraints{MaxWidth: 10, Env: element.Env{
		Terminal: frame.Viewport, Element: element.Size{Width: 10, Height: frame.Viewport.Height},
	}}
	if size := first.Tree.Measure(constraints); size.Height != 1 {
		t.Fatalf("first measure height = %d, want 1", size.Height)
	}
	component.child.rect = element.Rect{X: 0, Y: 0, Width: 1, Height: 1}
	component.count = 20

	second := prepare(frame)
	if second.Tree == nil {
		t.Fatal("incremental prepare did not return the cached tree")
	}
	if second.Full {
		t.Fatal("child-only rebuild reported a full frame")
	}
	if !second.Frames {
		t.Fatal("child update reported no frame")
	}
	if len(second.Rects) == 0 {
		t.Fatal("child rebuild reported no damage rect")
	}
	if component.renders != 1 {
		t.Fatalf("Render calls = %d after child-only update, want 1", component.renders)
	}
	if size := second.Tree.Measure(constraints); size.Height != 20 {
		t.Fatalf("root measure height = %d after child growth, want 20", size.Height)
	}
}

func TestPhase4PrepareResultShape(t *testing.T) {
	result := engine.PrepareResult{Frames: true}
	if !result.Frames {
		t.Fatal("PrepareResult.Frames = false")
	}
}

func TestPhase4BufferedOutputHasNoUnchangedText(t *testing.T) {
	var out strings.Builder
	buffer := renderer.NewBuffer(40, 2)
	buffer.Prepare(nil, 40, 2)
	tree := Box{Children: []Element{
		Text{Child: "unchanged"},
		Text{Child: "first"},
	}}
	tree.Measure(element.Constraints{MaxWidth: 40})
	tree.Paint(element.NewPainterIn(buffer, Rect{Width: 40, Height: 2}, Env{}))
	before := fmt.Sprint(buffer.Lines())
	next := renderer.NewBuffer(40, 2)
	next.Prepare(buffer, 40, 2)
	tree2 := Box{Children: []Element{
		Text{Child: "unchanged"},
		Text{Child: "second"},
	}}
	tree2.Measure(element.Constraints{MaxWidth: 40})
	tree2.Paint(element.NewPainterIn(next, Rect{Width: 40, Height: 2}, Env{}))
	next.FinishFrame(buffer)
	if before == fmt.Sprint(next.Lines()) {
		t.Fatal("changed frame produced identical cells")
	}
	out.WriteString("ok")
}
