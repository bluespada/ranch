package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestAltScrollDeltaRow(t *testing.T) {
	var out strings.Builder
	engine := sizeEngine(&out, screen.Alt, 10, 3)
	engine.writer.SetPersistStyle(true)
	engine.writer.SetPersistCursor(true)
	first := func(Frame) element.Element { return column("a", "b", "c", "d", "e") }
	if err := engine.drawPlan(first, Plan{}, true); err != nil {
		t.Fatalf("first draw error = %v", err)
	}
	_ = engine.term.Flush()
	if engine.windowTop != 2 {
		t.Fatalf("windowTop = %d, want 2", engine.windowTop)
	}
	out.Reset()

	second := func(Frame) element.Element { return column("a", "b", "X", "d", "e") }
	if err := engine.drawPlan(second, Plan{}, true); err != nil {
		t.Fatalf("second draw error = %v", err)
	}
	_ = engine.term.Flush()

	if got, want := out.String(), "\x1b[2AX"; got != want {
		t.Fatalf("output = %q, want %q; the changed row must be written at screen row 1", got, want)
	}
}
