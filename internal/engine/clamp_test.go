package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestResizeToClampsOversizedViewport(t *testing.T) {
	var out strings.Builder
	engine := sizeEngine(&out, screen.Alt, 10, 3)

	engine.resizeToMode(element.Size{Width: 65_535, Height: 65_535})

	got := engine.front.Size()
	if got.Width != state.MaxColumns || got.Width*got.Height > state.MaxCells {
		t.Fatalf("front size after resize = %v, want clamped within limits", got)
	}
	if engine.back.Size() != got {
		t.Fatalf("back size = %v, want front size %v", engine.back.Size(), got)
	}
}

func TestInlineDrawClampsContentHeight(t *testing.T) {
	var out strings.Builder
	engine := inlineEngine(&out, 20, 10)
	engine.writer = renderer.NewWriter(engine.term.Writer(), true)
	tree := func(Frame) element.Element {
		return element.Text{Child: strings.Repeat("x\n", state.MaxInlineRows+200)}
	}

	if err := engine.draw(tree); err != nil {
		t.Fatalf("draw() error = %v", err)
	}

	if got := engine.treeHeight; got > state.MaxInlineRows {
		t.Fatalf("treeHeight = %d, want at most %d", got, state.MaxInlineRows)
	}
	if got := engine.front.Size().Height; got > state.MaxInlineRows {
		t.Fatalf("front height = %d, want at most %d", got, state.MaxInlineRows)
	}
}
