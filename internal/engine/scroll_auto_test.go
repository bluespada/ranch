package engine

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
	"github.com/bluespada/ranch/pkg/style"
)

type virtualRows struct {
	count int
	built []int
}

func (v *virtualRows) Measure(element.Constraints) element.Size { return element.Size{} }
func (v *virtualRows) Paint(*element.Painter)                   {}

func (v *virtualRows) ItemCount() int { return v.count }
func (v *virtualRows) Item(i int) element.Element {
	v.built = append(v.built, i)
	return element.Text{Child: fmt.Sprintf("row%02d", i)}
}
func (v *virtualRows) ItemExtent(int) int { return 1 }

func TestVirtualAutoVirtualization(t *testing.T) {
	t.Run("builds only rows near the viewport", func(t *testing.T) {
		var out strings.Builder
		eng := sizeEngine(&out, screen.Alt, 10, 3)
		rows := &virtualRows{count: 100}
		store := &scrollStore{}
		root := func(Frame) element.Element {
			return element.ScrollView{
				Style: element.ScrollStyle{Width: 10, Height: 3},
				Child: rows,
				Store: store,
			}
		}
		if err := eng.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		if len(rows.built) == 0 || len(rows.built) > 6 {
			t.Fatalf("built %d rows %v, want only near-viewport rows of 100", len(rows.built), rows.built)
		}
		for _, i := range rows.built {
			if i > 4 {
				t.Fatalf("built row %d far below viewport at offset 0", i)
			}
		}
		lines := trimmedLines(eng.front)
		if len(lines) < 3 || lines[0] != "row00" {
			t.Fatalf("lines = %v, want first row row00", lines)
		}

		rows.built = nil
		store.offset = 50
		if err := eng.draw(root); err != nil {
			t.Fatalf("redraw() error = %v", err)
		}
		if len(rows.built) == 0 {
			t.Fatal("no rows built at offset 50")
		}
		for _, i := range rows.built {
			if i < 49 || i > 54 {
				t.Fatalf("built row %d, want only rows near offset 50", i)
			}
		}
		lines = trimmedLines(eng.front)
		if lines[0] != "row50" {
			t.Fatalf("lines = %v, want first visible row50", lines)
		}
	})
}

func TestScrollStylePhysicsAndHideAfter(t *testing.T) {
	t.Run("ScrollNever pins the offset to zero", func(t *testing.T) {
		var out strings.Builder
		eng := sizeEngine(&out, screen.Alt, 10, 3)
		store := &scrollStore{offset: 2}
		root := func(Frame) element.Element {
			return element.ScrollView{
				Style: element.ScrollStyle{Width: 10, Height: 3, Physics: element.ScrollNever},
				Child: column("a", "b", "c", "d", "e"),
				Store: store,
			}
		}
		if err := eng.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		if store.offset != 0 {
			t.Fatalf("offset = %d, want 0 under ScrollNever", store.offset)
		}
		if lines := trimmedLines(eng.front); lines[0] != "a" {
			t.Fatalf("lines = %v, want first row a", lines)
		}
	})

	t.Run("ScrollBounce keeps an overscroll within one viewport", func(t *testing.T) {
		var out strings.Builder
		eng := sizeEngine(&out, screen.Alt, 10, 3)
		store := &scrollStore{offset: 999}
		root := func(Frame) element.Element {
			return element.ScrollView{
				Style: element.ScrollStyle{Width: 10, Height: 3, Physics: element.ScrollBounce},
				Child: column("a", "b", "c", "d", "e"),
				Store: store,
			}
		}
		if err := eng.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		if store.offset != 5 {
			t.Fatalf("offset = %d, want 5 (maxOffset 2 + viewport 3)", store.offset)
		}
	})

	t.Run("horizontal axis scrolls on width", func(t *testing.T) {
		var out strings.Builder
		eng := sizeEngine(&out, screen.Alt, 10, 3)
		store := &scrollStore{offset: 3}
		root := func(Frame) element.Element {
			return element.ScrollView{
				Style: element.ScrollStyle{Width: 10, Height: 3, Axis: element.AxisHorizontal},
				Child: element.Text{Child: "abcdefghij"},
				Store: store,
			}
		}
		if err := eng.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		if store.offset != 0 {
			t.Fatalf("offset = %d, want 0 when content fits the width", store.offset)
		}
	})

	t.Run("HideAfter hides the bar after inactivity", func(t *testing.T) {
		// The bar and its hide timer live in element paint, driven by the
		// paint-time clock (nowFor) and per-path activity. Seed activity
		// through the engine PathOffsetStore at the root path, then paint
		// with a fake clock inside the painter env.
		var out strings.Builder
		eng := sizeEngine(&out, screen.Alt, 10, 3)
		store := &scrollStore{}
		now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		eng.now = func() time.Time { return now }
		root := func(Frame) element.Element {
			return element.ScrollView{
				Style: element.ScrollStyle{Width: 10, Height: 3, ScrollBar: element.ScrollBarThin, HideAfter: time.Second},
				Child: column("a", "b", "c", "d", "e", "f"),
				Store: store,
			}
		}
		if err := eng.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		barCell := eng.front.Cell(9, 0).Rune
		if barCell == ' ' || barCell == 0 {
			t.Fatalf("bar cell at (9,0) = %q, want a visible bar before any activity timeout", barCell)
		}

		// Record wheel activity at `now` on the scroll view's painted path.
		// The root node is the ScrollView itself, so its path is empty;
		// applyScrollCommand records activity there. Dispatching wheel at a
		// point inside the view exercises that path end to end.
		eng.applyScrollCommand(element.ScrollCommand{Path: nil, Delta: 1}, now)
		if err := eng.draw(root); err != nil {
			t.Fatalf("draw after activity error = %v", err)
		}
		if c := eng.front.Cell(9, 0).Rune; c == ' ' || c == 0 {
			t.Fatalf("bar cell right after activity = %q, want bar visible", c)
		}
		if want := now.Add(time.Second); !eng.hideAt.Equal(want) {
			t.Fatalf("hideAt = %v, want the auto-hide deadline %v", eng.hideAt, want)
		}

		// Advance the engine clock past HideAfter. Paint reads nowFor from
		// the path store, which reports the engine clock via NowAt.
		now = now.Add(2 * time.Second)
		if err := eng.draw(root); err != nil {
			t.Fatalf("draw after hide window error = %v", err)
		}
		if c := eng.front.Cell(9, 0).Rune; c != ' ' && c != 0 {
			t.Fatalf("bar cell after HideAfter elapsed = %q, want hidden (blank)", c)
		}
		if !eng.hideAt.IsZero() {
			t.Fatalf("hideAt = %v, want cleared once the bar is hidden", eng.hideAt)
		}
	})
}

func TestAutoHideWakesIdleLoop(t *testing.T) {
	store := &scrollStore{}
	var engine atomic.Pointer[Engine]
	var armed atomic.Bool
	root := func(Frame) element.Element {
		if armed.CompareAndSwap(true, false) {
			if e := engine.Load(); e != nil {
				e.applyScrollCommand(element.ScrollCommand{Path: nil, Delta: 1}, time.Now())
			}
		}
		return element.ScrollView{
			Style: element.ScrollStyle{Width: 10, Height: 3, ScrollBar: element.ScrollBarThin, HideAfter: 25 * time.Millisecond},
			Child: column("a", "b", "c", "d", "e", "f"),
			Store: store,
		}
	}
	harness := startLoop(t, Config{Mode: screen.Alt}, true, root)
	defer harness.stop(t)

	before := harness.renders.Load()
	engine.Store(harness.engine)
	armed.Store(true)
	harness.engine.Wake()
	waitRenders(t, harness, before+1, time.Second)

	// The hide deadline must draw a frame without any input or wake.
	waitRenders(t, harness, before+2, time.Second)
	settled := harness.renders.Load()
	time.Sleep(60 * time.Millisecond)
	if got := harness.renders.Load(); got != settled {
		t.Fatalf("renders after hide = %d, want no further frames beyond %d", got, settled)
	}
}

func TestEngineElementKeyRouting(t *testing.T) {
	t.Run("deepest last-painted key handler wins", func(t *testing.T) {
		var out strings.Builder
		eng := sizeEngine(&out, screen.Alt, 10, 3)
		var hits []string
		root := func(Frame) element.Element {
			return element.Box{Children: []element.Element{
				keyHandlerElement{id: "below", hits: &hits},
				keyHandlerElement{id: "top", hits: &hits},
			}}
		}
		if err := eng.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		eng.dispatch(input.Key{Code: input.KeyA, Kind: input.KeyPress}, Hooks{})
		if len(hits) != 1 || hits[0] != "top" {
			t.Fatalf("hits = %v, want [top]", hits)
		}
	})

	t.Run("unhandled element key falls through to the hook", func(t *testing.T) {
		var out strings.Builder
		eng := sizeEngine(&out, screen.Alt, 10, 3)
		var hits []string
		root := func(Frame) element.Element { return element.Text{Child: "x"} }
		if err := eng.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		hooks := Hooks{KeyPress: func(input.Key) bool { hits = append(hits, "hook"); return false }}
		eng.dispatch(input.Key{Code: input.KeyA, Kind: input.KeyPress}, hooks)
		if len(hits) != 1 {
			t.Fatalf("hits = %v, want [hook]", hits)
		}
	})

	t.Run("key release is ignored by dispatch", func(t *testing.T) {
		var out strings.Builder
		eng := sizeEngine(&out, screen.Alt, 10, 3)
		handled := false
		var hits []string
		root := func(Frame) element.Element {
			return keyHandlerElement{id: "k", hits: &hits, handled: &handled}
		}
		if err := eng.draw(root); err != nil {
			t.Fatalf("draw() error = %v", err)
		}
		eng.dispatch(input.Key{Code: input.KeyA, Kind: input.KeyRelease}, Hooks{})
		if handled {
			t.Fatal("release reached the element handler")
		}
	})
}

type keyHandlerElement struct {
	id      string
	hits    *[]string
	handled *bool
}

func (k keyHandlerElement) Measure(element.Constraints) element.Size {
	return element.Size{Width: len(k.id), Height: 1}
}
func (k keyHandlerElement) Paint(p *element.Painter) {
	p.Text(0, 0, k.id, style.Style{})
}
func (k keyHandlerElement) OnKey(input.Key) bool {
	*k.hits = append(*k.hits, k.id)
	if k.handled != nil {
		*k.handled = true
	}
	return true
}
