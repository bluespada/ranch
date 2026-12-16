package engine

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
)

type focusBlocker struct {
	element.Box
	block bool
}

func (b focusBlocker) BlocksInput() bool {
	return b.block
}

func TestFocusedInputRespectsBlockingLayers(t *testing.T) {
	base := element.Node{
		Rect:    element.Rect{Width: 10, Height: 4},
		Element: element.Box{},
		Children: []element.Node{{
			Rect:    element.Rect{Width: 4, Height: 1},
			Element: element.Input{Focused: true, Value: "base"},
		}},
	}
	layer := element.Node{
		Rect:    element.Rect{Width: 10, Height: 4},
		Element: focusBlocker{block: true},
	}
	root := element.Node{
		Rect:     element.Rect{Width: 10, Height: 4},
		Element:  element.Box{},
		Children: []element.Node{base, layer},
	}

	t.Run("should_block_focus_in_a_layer_painted_before_the_blocker", func(t *testing.T) {
		if field, ok := focusedInput(root); ok {
			t.Fatalf("focusedInput() = %q, want no input behind a blocking layer", field.Value)
		}
	})

	t.Run("should_find_a_focused_input_inside_the_blocking_layer", func(t *testing.T) {
		withInput := layer
		withInput.Children = []element.Node{{
			Rect:    element.Rect{Width: 4, Height: 1},
			Element: element.Input{Focused: true, Value: "modal"},
		}}
		root.Children = []element.Node{base, withInput}
		field, ok := focusedInput(root)
		if !ok || field.Value != "modal" {
			t.Fatalf("focusedInput() = %q, %v, want modal", field.Value, ok)
		}
	})

	t.Run("should_keep_focus_when_the_element_does_not_block", func(t *testing.T) {
		open := layer
		open.Element = focusBlocker{block: false}
		root.Children = []element.Node{base, open}
		field, ok := focusedInput(root)
		if !ok || field.Value != "base" {
			t.Fatalf("focusedInput() = %q, %v, want base", field.Value, ok)
		}
	})
}
