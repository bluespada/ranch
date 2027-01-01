// Package element defines the nodes a ranch interface is built from.
//
// An application returns a tree of elements from its Render method on every
// frame. The engine measures the tree, paints it into a cell buffer, and records
// the rect every element occupied, so only the cells that changed reach the
// terminal and the geometry of the frame stays available for input and for
// element sizes.
//
// Element values are copied on every frame, so they must not hold mutable state.
// Application state belongs in the component that builds the tree.
package element

import (
	"github.com/bluespada/ranch/pkg/geometry"
	"github.com/bluespada/ranch/pkg/style"
)

// The cell geometry an interface is laid out with.
type (
	// Size is a width and a height in terminal cells.
	Size = geometry.Size
	// Rect is a rectangle in terminal cells.
	Rect = geometry.Rect
	// Point is a cell position.
	Point = geometry.Point
)

// Constraints bound one measure pass.
type Constraints struct {
	// MaxWidth is the width the parent can give the element. Zero means the
	// parent does not limit the width.
	MaxWidth int
	// MaxHeight is the height the parent can give the element. Zero means the
	// parent does not limit the height, so the element may report the height its
	// content needs.
	MaxHeight int
	// Env is the geometry the element is measured in, the same environment Paint
	// receives from its painter. An element that changes shape with the window
	// reads Env.Terminal here.
	Env Env
}

// Env is the geometry one element is laid out in.
type Env struct {
	// Terminal is the whole viewport, the size of the terminal window.
	Terminal Size
	// Element is the box this element was given: the space it may use. It is zero
	// while the element is measured and before the first frame.
	Element Size
	// Parent is the box of the parent element. It is zero at the root.
	Parent Size
	// Graphics is the image path the runtime resolved and the sink images are
	// transmitted through. A zero value draws half-block cells.
	Graphics ImageGraphics
	// layout caches wrapped text across frames.
	layout *LayoutCache
	// clock is the runtime frame clock for elements that animate.
	clock *AnimationClock
	// inputCursor supplies the engine-owned caret for Inputs without a Cursor.
	inputCursor InputCursorSource
	// scrollOffset supplies the engine-owned offset source for scrollable
	// elements that do not carry an application store.
	scrollOffset PathOffsetStore
	// drag is the active pointer drag of the frame being rendered.
	drag *DragState
	// keys is the held-key table of the frame being rendered.
	keys *KeyState
}

// DragState reports the active pointer drag of the frame an element is rendered
// in. Outside a frame it reports an inactive state.
func (e Env) DragState() DragState {
	if e.drag == nil {
		return DragState{}
	}
	return *e.drag
}

// KeyState reports the held-key table of the frame an element is rendered in,
// or nil outside a frame.
func (e Env) KeyState() *KeyState {
	return e.keys
}

// Element is one node of the interface tree.
//
// Measure reports the space the node wants and must not draw. Paint draws the
// node inside the rect of the painter it receives; the painter clips every cell to
// that rect, so a node never writes outside it. A node paints its children through
// Painter.Child, which records their geometry for the frame tree.
type Element interface {
	Measure(c Constraints) Size
	Paint(p *Painter)
}

// Frame is the cell grid a Painter writes into.
type Frame interface {
	// Set writes one cell at absolute frame coordinates.
	Set(x, y int, r rune, st style.Style)
	// Size reports the frame dimensions.
	Size() Size
}

// Node is one element of a painted frame together with the rect it occupied.
//
// The engine keeps the nodes of the last frame: hit testing walks them, and an
// element reads its own size from the node it was painted in.
type Node struct {
	// Element is the element painted in this node.
	Element Element
	// Rect is the box the element occupied, in frame coordinates.
	Rect Rect
	// Ink is the box of the cells the element itself painted, in frame coordinates.
	// A hit is reported on painted cells, so the blank tail of a row or a transparent
	// element is not a click target. A zero Ink means the element painted nothing.
	Ink Rect
	// Env is the geometry the element was painted in.
	Env Env
	// Children are the nodes the element painted, in painting order.
	Children []Node
}
