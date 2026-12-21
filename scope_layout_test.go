package ranch

import (
	"io"
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

type scaleTree struct {
	size  element.Size
	calls *int
}

func (s scaleTree) Measure(element.Constraints) element.Size {
	*s.calls++
	return s.size
}

func (s scaleTree) Paint(*element.Painter) {}

func TestScopeShouldSkipAncestorRelayoutWhenTheMeasureIsUnchanged(t *testing.T) {
	runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	constraints := element.Constraints{MaxWidth: 20, MaxHeight: 4}
	parent := &Scope{owner: runtime, built: true, built2: true, measureValid: true,
		constraints: constraints, measure: element.Size{Width: 5, Height: 1}}
	calls := 0
	child := &Scope{owner: runtime, parent: parent, dirty: true, built: true, built2: true,
		measureValid: true, constraints: constraints, measure: element.Size{Width: 5, Height: 1},
		build: func() Element { return scaleTree{size: element.Size{Width: 5, Height: 1}, calls: &calls} }}
	parent.children = []*Scope{child}
	frame := &scopeFrame{owner: runtime}

	runtime.rebuildDirty(child, frame)

	if got := child.Measure(constraints); got != (element.Size{Width: 5, Height: 1}) {
		t.Fatalf("child.Measure() = %v, want the cached measure", got)
	}
	if calls != 1 {
		t.Fatalf("tree Measure() calls = %d, want 1 (layout skipped after rebuild)", calls)
	}
	if !parent.measureValid {
		t.Fatal("parent.measureValid = false, want true for an unchanged measure")
	}
}

func TestScopeShouldRelayoutAncestorsWhenTheMeasureChanges(t *testing.T) {
	runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	constraints := element.Constraints{MaxWidth: 20, MaxHeight: 4}
	parent := &Scope{owner: runtime, built: true, built2: true, measureValid: true,
		constraints: constraints, measure: element.Size{Width: 5, Height: 1}}
	calls := 0
	child := &Scope{owner: runtime, parent: parent, dirty: true, built: true, built2: true,
		measureValid: true, constraints: constraints, measure: element.Size{Width: 5, Height: 1},
		build: func() Element { return scaleTree{size: element.Size{Width: 6, Height: 1}, calls: &calls} }}
	parent.children = []*Scope{child}
	frame := &scopeFrame{owner: runtime}

	runtime.rebuildDirty(child, frame)

	if parent.measureValid {
		t.Fatal("parent.measureValid = true, want false after the child changed size")
	}
}
