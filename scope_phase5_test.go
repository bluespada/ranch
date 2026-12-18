package ranch

import (
	"fmt"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestPhase5RemovedScopeStopsWaking(t *testing.T) {
	runtime, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	parent := runtime.NewScope(nil)
	field := Field[int]{}
	field.Init(1)
	removed := parent.ChildScope("removed", func() Element {
		field := UseField(&field)
		return Text{Child: fmt.Sprint(field)}
	})
	buildScopeWithSession(removed)
	if removed.deps == nil || len(removed.deps.deps) == 0 {
		t.Fatal("removed scope did not record its field")
	}
	field.Set(2)
	if !removed.deps.changed() {
		t.Fatal("field update did not dirty the scope before removal")
	}
	parent.children = nil
	runtime.collectRemovedScopes(parent)
	if !removed.removed {
		t.Fatal("removed scope still marked live")
	}
	if removed.deps != nil {
		t.Fatal("removed scope retained its dependencies")
	}
	if removed.tree != nil || removed.cells != nil {
		t.Fatal("removed scope retained its tree or cells")
	}
	runtime.checkScopes(removed, &scopeFrame{})
	if removed.dirty {
		t.Fatal("removed scope was dirtied by checkScopes")
	}
}

func TestPhase5UnmountedChildReleasesTree(t *testing.T) {
	runtime, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	parent := runtime.NewScope(nil)
	child := parent.ChildScope("child", func() Element { return Text{Child: "child"} })
	grandchild := child.ChildScope("grandchild", func() Element { return Text{Child: "grandchild"} })
	buildScopeWithSession(grandchild)
	buildScopeWithSession(child)
	if child.tree == nil {
		t.Fatal("child did not retain its tree")
	}
	parent.children = nil
	runtime.collectRemovedScopes(parent)
	if child.tree != nil || child.deps != nil {
		t.Fatal("unmounted child retained its tree or dependencies")
	}
	if grandchild.tree != nil || grandchild.deps != nil {
		t.Fatal("unmounted grandchild retained its tree or dependencies")
	}
}

func TestPhase5MovedScopeRectEmitsDamage(t *testing.T) {
	moved := &Scope{built2: true, rect: element.Rect{X: 5, Y: 1, Width: 3, Height: 1}}
	previous := map[*Scope]element.Rect{moved: {X: 1, Y: 1, Width: 3, Height: 1}}
	damage := movedScopeRects(previous, moved)
	want := []element.Rect{{X: 1, Y: 1, Width: 3, Height: 1}, moved.rect}
	if len(damage) != len(want) {
		t.Fatalf("damage = %v, want %v", damage, want)
	}
	for i := range want {
		if damage[i] != want[i] {
			t.Fatalf("damage[%d] = %v, want %v", i, damage[i], want[i])
		}
	}
}
