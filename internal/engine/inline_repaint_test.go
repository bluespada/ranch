package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

func TestInlineRepaintWindowParksCursor(t *testing.T) {
	var out strings.Builder
	engine := inlineEngine(&out, 10, 3)
	engine.writer = renderer.NewWriter(engine.term.Writer(), true)

	if err := engine.draw(columnFrame("a", "b", "c", "d")); err != nil {
		t.Fatalf("draw() error = %v", err)
	}
	_ = engine.term.Flush()
	before := out.String()
	if err := engine.draw(columnFrame("a", "b", "c")); err != nil {
		t.Fatalf("draw() error = %v", err)
	}
	_ = engine.term.Flush()
	delta := out.String()[len(before):]
	if !strings.HasSuffix(delta, "\x1b[2A\r") {
		t.Fatalf("frame delta = %q, want the cursor parked on the first row", delta)
	}
}

func columnFrame(rows ...string) func(Frame) element.Element {
	return func(Frame) element.Element { return column(rows...) }
}
