package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

func TestSelectionClearsStaleCells(t *testing.T) {
	var out strings.Builder
	engine := selectionEngine(&out, Config{})

	current := "abcdefghij"
	root := func(Frame) element.Element {
		return element.Text{Child: current, OnSelect: func(string) {}}
	}
	if err := engine.draw(root); err != nil {
		t.Fatalf("draw() error = %v", err)
	}
	engine.dispatch(press(0, 0), Hooks{})
	engine.dispatch(motion(9, 0), Hooks{})

	current = "xy"
	if err := engine.draw(root); err != nil {
		t.Fatalf("draw() error = %v", err)
	}
	for x := 2; x < 10; x++ {
		if got := engine.front.Cell(x, 0).Rune; got != ' ' {
			t.Fatalf("cell(%d, 0) rune = %q, want a cleared blank", x, got)
		}
	}
}
