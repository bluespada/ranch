package ranch

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestTerminalSizeHook(t *testing.T) {
	t.Run("reports the viewport while a frame is open", func(t *testing.T) {
		beginFrame(Env{Terminal: Size{Width: 120, Height: 40}})
		defer endFrame()
		if got := TerminalSize(); got != (Size{Width: 120, Height: 40}) {
			t.Fatalf("TerminalSize() = %v, want {120 40}", got)
		}
	})

	t.Run("reports zero outside a frame", func(t *testing.T) {
		if got := TerminalSize(); got != (Size{}) {
			t.Fatalf("TerminalSize() = %v, want zero", got)
		}
	})
}

func TestActiveDragHook(t *testing.T) {
	t.Run("reports the drag state of the frame", func(t *testing.T) {
		state := DragState{Active: true, Item: DragItem{Kind: "card", ID: "c1"}, Start: Point{X: 1}, Point: Point{X: 4, Y: 2}}
		beginFrame(element.WithDrag(Env{}, &state))
		defer endFrame()
		if got := ActiveDrag(); got != state {
			t.Fatalf("ActiveDrag() = %+v, want %+v", got, state)
		}
		if got := ActiveDrag().Delta(); got != (Point{X: 3, Y: 2}) {
			t.Fatalf("Delta() = %v, want {3 2}", got)
		}
	})

	t.Run("reports an inactive state outside a frame", func(t *testing.T) {
		if got := ActiveDrag(); got.Active || got.Pending || got.HasTarget {
			t.Fatalf("ActiveDrag() = %+v, want zero", got)
		}
	})
}

func TestElementAndParentSizeHooks(t *testing.T) {
	beginFrame(Env{Element: Size{Width: 40, Height: 10}, Parent: Size{Width: 100, Height: 30}})
	defer endFrame()
	if got := ElementSize(); got != (Size{Width: 40, Height: 10}) {
		t.Fatalf("ElementSize() = %v, want {40 10}", got)
	}
	if got := ParentSize(); got != (Size{Width: 100, Height: 30}) {
		t.Fatalf("ParentSize() = %v, want {100 30}", got)
	}
}

func TestScopeSessionInheritsFrame(t *testing.T) {
	t.Run("child scope inherits wake and payload", func(t *testing.T) {
		frame := beginFrame(Env{Terminal: Size{Width: 10, Height: 5}})
		frame.wake = &wakeBox{fn: func() {}}
		frame.setPayload("root-payload")
		scope := &Scope{}
		child := beginScopeSession(scope, Env{})
		if child.wake == nil {
			t.Fatal("child session did not inherit the frame wake")
		}
		if got := child.payloadValue(); got != "root-payload" {
			t.Fatalf("child payload = %v, want root-payload", got)
		}
		endScopeSession(child)
		if currentSession() != frame {
			t.Fatal("endScopeSession did not restore the frame session")
		}
		endFrame()
	})

	t.Run("scope reads are captured by takeScopeReads", func(t *testing.T) {
		beginFrame(Env{})
		defer endFrame()
		scope := &Scope{}
		child := beginScopeSession(scope, Env{})
		store := NewStore(7)
		_ = store.Use()
		deps, _ := child.takeScopeReads()
		endScopeSession(child)
		if deps == nil || len(deps.deps) != 1 {
			t.Fatalf("deps = %v, want one recorded dependency", deps)
		}
		store.Set(8)
		if !deps.changed() {
			t.Fatal("scope dependency did not detect the store change")
		}
	})
}

func TestFrameSkipSemantics(t *testing.T) {
	t.Run("no recorded reads means a frame is needed", func(t *testing.T) {
		session := beginFrame(Env{})
		endFrame()
		if !session.needsFrame() {
			t.Fatal("a frame with no reads must not be skipped")
		}
	})

	t.Run("unchanged selector read skips", func(t *testing.T) {
		store := NewStore(3)
		session := beginFrame(Env{})
		_ = Use(store, func(v *int) int { return *v })
		endFrame()
		if session.needsFrame() {
			t.Fatal("unchanged read must skip")
		}
	})

	t.Run("changed selector read needs a frame", func(t *testing.T) {
		store := NewStore(3)
		session := beginFrame(Env{})
		_ = Use(store, func(v *int) int { return *v })
		endFrame()
		store.Set(4)
		if !session.needsFrame() {
			t.Fatal("changed read must need a frame")
		}
	})
}
