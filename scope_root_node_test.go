package ranch

import (
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// rootNodeFrame is the minimal Frame a hit-test test paints into: it records
// nothing and only reports its size.
type rootNodeFrame struct {
	size element.Size
}

func (f rootNodeFrame) Set(int, int, rune, style.Style) {}
func (f rootNodeFrame) Size() element.Size              { return f.size }

// TestScopeRootKeepsHitTestableNode pins that a scope's tree root is recorded
// as its own node, so a resizable or clickable root panel keeps working.
func TestScopeRootKeepsHitTestableNode(t *testing.T) {
	resized := 0
	clicked := 0
	panel := Box{
		Style:    BoxStyle{Width: 10, Height: 4, Background: ColorBlue},
		Resize:   ResizeRight,
		OnResize: func(Size) { resized++ },
		OnClick:  func() { clicked++ },
	}
	scope := &Scope{built: true, tree: panel}
	frame := rootNodeFrame{size: element.Size{Width: 10, Height: 4}}
	rect := element.Rect{Width: 10, Height: 4}
	painter := element.NewPainterIn(frame, rect, element.Env{
		Terminal: element.Size{Width: 10, Height: 4},
		Element:  element.Size{Width: 10, Height: 4},
	})
	painter.Child(scope, rect)

	nodes := painter.Advanced().Nodes()
	if len(nodes) != 1 {
		t.Fatalf("painted nodes = %d, want the scope node", len(nodes))
	}
	if nodes[0].Element != scope {
		t.Fatalf("scope node element = %T, want *Scope", nodes[0].Element)
	}
	root := element.Node{
		Element:  Box{},
		Rect:     rect,
		Ink:      painter.Ink(),
		Children: nodes,
	}
	rootNode, ok := findRootPanelNode(nodes[0])
	if !ok {
		t.Fatal("scope tree root was not recorded as a node")
	}
	if !rootNode.Ink.Contains(element.Point{X: 5, Y: 2}) {
		t.Fatalf("root node ink = %+v, want the painted panel background", rootNode.Ink)
	}

	handler, edges, ok := root.ResizeAt(element.Point{X: 9, Y: 1})
	if !ok || edges != element.ResizeRight {
		t.Fatalf("ResizeAt(right border) = %v, %v, %v; want a ResizeRight handler", handler != nil, edges, ok)
	}
	handler(element.Size{Width: 1})
	if resized != 1 {
		t.Fatalf("resize handler calls = %d, want 1", resized)
	}
	if !root.ClickAt(element.Point{X: 5, Y: 2}) {
		t.Fatal("ClickAt(center) did not reach the scope root's OnClick")
	}
	if clicked != 1 {
		t.Fatalf("clicked = %d, want 1", clicked)
	}
}

// findRootPanelNode reports the node of the painted Box root of the scope.
func findRootPanelNode(node element.Node) (element.Node, bool) {
	if _, ok := node.Element.(Box); ok {
		return node, true
	}
	for _, child := range node.Children {
		if found, ok := findRootPanelNode(child); ok {
			return found, true
		}
	}
	return element.Node{}, false
}
