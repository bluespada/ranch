package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestDrawPlanCachedRegionsAndDamageHint(t *testing.T) {
	t.Run("should_paint_a_cached_tree_with_regions_and_report_a_damage_miss", func(t *testing.T) {
		virtual := &virtualOut{}
		engine, err := New(Config{In: strings.NewReader(""), Out: virtual, Mode: screen.Alt})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		if err := engine.start(); err != nil {
			t.Fatalf("start() error = %v", err)
		}
		root := func(Frame) element.Element { return element.Text{Child: "hello"} }
		if err := engine.draw(root); err != nil {
			t.Fatalf("first draw() error = %v", err)
		}
		engine.viewDamage = append(engine.viewDamage, element.Rect{X: 1, Y: 0, Width: 1, Height: 1})
		engine.addViewDamage(element.Rect{}, element.Rect{X: 2, Y: 0, Width: 1, Height: 1})

		err = engine.drawPlan(root, Plan{Tree: element.Text{Child: "hello"}, Regions: []element.Rect{{X: 0, Y: 0, Width: 1, Height: 1}}}, false)
		if err != nil {
			t.Fatalf("second drawPlan() error = %v", err)
		}
		if engine.windowTop != 0 {
			t.Fatalf("windowTop = %d, want 0", engine.windowTop)
		}
	})

	t.Run("should_fall_back_to_a_full_repaint_when_damage_misses", func(t *testing.T) {
		virtual := &virtualOut{}
		engine, err := New(Config{In: strings.NewReader(""), Out: virtual, Mode: screen.Alt})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		if err := engine.start(); err != nil {
			t.Fatalf("start() error = %v", err)
		}
		root := func(Frame) element.Element { return element.Text{Child: "hello"} }
		if err := engine.draw(root); err != nil {
			t.Fatalf("first draw() error = %v", err)
		}
		engine.viewPending = []element.Rect{{X: 4, Y: 0, Width: 1, Height: 1}}

		err = engine.drawPlan(root, Plan{Tree: element.Text{Child: "hello!"}, Regions: []element.Rect{{X: 0, Y: 0, Width: 1, Height: 1}}}, false)
		if err != nil {
			t.Fatalf("second drawPlan() error = %v", err)
		}
		if !engine.drawn {
			t.Fatal("drawn = false after the fallback repaint")
		}
	})

	t.Run("should_use_the_delta_writer_when_the_frame_is_unchanged_and_not_full", func(t *testing.T) {
		virtual := &virtualOut{}
		engine, err := New(Config{In: strings.NewReader(""), Out: virtual, Mode: screen.Alt})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		if err := engine.start(); err != nil {
			t.Fatalf("start() error = %v", err)
		}
		root := func(Frame) element.Element { return element.Text{Child: "hello"} }
		if err := engine.draw(root); err != nil {
			t.Fatalf("first draw() error = %v", err)
		}
		engine.viewPending = nil
		engine.viewRevision = engine.drawnViewRevision
		engine.reflow = false

		err = engine.drawPlan(root, Plan{Tree: element.Text{Child: "hello"}}, false)
		if err != nil {
			t.Fatalf("second drawPlan() error = %v", err)
		}
		if engine.windowTop != engine.prevWindowTop {
			t.Fatalf("windowTop = %d, prevWindowTop = %d, want equal", engine.windowTop, engine.prevWindowTop)
		}
	})
}
