package element

import (
	"strconv"

	"github.com/bluespada/ranch/pkg/style"
)

// DragItem is the value a value drag carries from a Draggable to a DropZone.
type DragItem struct {
	// Kind groups items so a drop zone can accept only some of them.
	Kind string
	// ID identifies the item inside the application state.
	ID string
}

// dragState carries the state of an active pointer drag for one frame.
type DragState struct {
	// Active reports whether a drag has started and the button is still held.
	Active bool
	// Pending reports a press on a value drag that has not left its cell yet.
	Pending bool
	// Item is the value the drag carries.
	Item DragItem
	// Start is the frame cell where the press started and Point is the current
	// pointer cell.
	Start Point
	Point Point
	// HasTarget reports whether a drop zone accepts the item under the pointer.
	HasTarget bool
	// Target is the rect of the active drop zone, TargetID its ID, and Index the
	// insertion slot it reported.
	Target   Rect
	TargetID string
	Index    int
}

// Delta reports how far the pointer moved since the drag started.
func (s DragState) Delta() Point {
	return Point{X: s.Point.X - s.Start.X, Y: s.Point.Y - s.Start.Y}
}

// WithDrag returns env with the active drag state attached. The caller keeps
// state alive for the frame.
func WithDrag(env Env, state *DragState) Env {
	env.drag = state
	return env
}

// Draggable wraps a child and starts a value drag on a left-button press. A
// drag starts only after the pointer leaves the pressed cell, so a press that
// does not move runs OnClick instead. The item can be dropped on a DropZone.
type Draggable struct {
	Child Element
	// Item is the value drop zones receive.
	Item DragItem
	// OnClick runs when the press is released without moving.
	OnClick func()
	// OnDragStart runs when the pointer leaves the pressed cell and the drag
	// starts.
	OnDragStart func(DragEvent)
	// OnDrag runs on every pointer motion while the drag is active.
	OnDrag func(DragEvent)
	// OnDragEnd runs when the drag ends, including a cancel.
	OnDragEnd func(DragEvent)
}

// Measure implements Element.
func (d Draggable) Measure(c Constraints) Size {
	if d.Child == nil {
		return Size{}
	}
	return d.Child.Measure(c)
}

// Paint implements Element.
func (d Draggable) Paint(p *Painter) {
	if d.Child == nil {
		return
	}
	size := p.Size()
	p.Child(d.Child, Rect{Width: size.Width, Height: size.Height})
}

// childFlexGrow reports the flex grow weight of a wrapped child.
func childFlexGrow(child Element) int {
	if child == nil {
		return 0
	}
	weight, _ := flexWeights(child, true)
	return weight
}

// childFlexShrink reports the flex shrink weight of a wrapped child.
func childFlexShrink(child Element) int {
	if child == nil {
		return 0
	}
	weight, _ := flexWeights(child, false)
	return weight
}

// childFlexMinMax reports the flex bounds of a wrapped child.
func childFlexMinMax(row bool, child Element) (lower, upper int) {
	if child == nil {
		return 0, 0
	}
	return flexBounds(row, child)
}

func (d Draggable) flexGrow() int { return childFlexGrow(d.Child) }

func (d Draggable) flexShrink() int { return childFlexShrink(d.Child) }

func (d Draggable) flexMinMax(row bool) (lower, upper int) {
	return childFlexMinMax(row, d.Child)
}

// DragHandle implements DragSource.
func (d Draggable) DragHandle() DragCallbacks {
	return DragCallbacks{
		Start:   d.OnDragStart,
		Drag:    d.OnDrag,
		End:     d.OnDragEnd,
		Item:    d.Item,
		HasItem: true,
		Click:   d.OnClick,
	}
}

// DropCallbacks holds the callbacks of one drop zone.
type DropCallbacks struct {
	// ID names the zone so the active drag can identify it.
	ID string
	// Accepts reports whether the zone accepts the item. Nil accepts every item.
	Accepts func(DragItem) bool
	// Index reports the insertion slot for a point local to the zone. Nil
	// reports 0.
	Index func(Point, Size) int
	// Drop runs on release over the zone with the item and the resolved slot.
	Drop func(DragItem, int)
}

// Droppable is implemented by elements that accept a dragged DragItem.
type Droppable interface {
	DropHandle() DropCallbacks
}

// DropTarget is one drop zone under the pointer, resolved by Node.DropAt.
type DropTarget struct {
	// Rect is the zone rect in frame cells.
	Rect Rect
	// ID is the zone ID.
	ID string
	// Index is the insertion slot the zone reported.
	Index int
	drop  func(DragItem, int)
}

// Drop runs the zone's Drop callback with item and its Index. A user driving
// Node.DropAt directly calls this on release.
func (t DropTarget) Drop(item DragItem) {
	if t.drop != nil {
		t.drop(item, t.Index)
	}
}

// DropZone wraps a child and accepts value drags dropped over its rect. It
// draws nothing itself. Highlight is applied over the zone cells while the
// zone is the active drop target.
type DropZone struct {
	Child Element
	// ID names the zone in DragState.TargetID.
	ID string
	// Accepts reports whether the zone accepts the item. Nil accepts every item.
	Accepts func(DragItem) bool
	// Index reports the insertion slot for a point local to the zone.
	Index func(Point, Size) int
	// OnDrop runs on release over the zone with the item and the resolved slot.
	OnDrop func(DragItem, int)
	// Highlight is the overlay applied to the zone while it is the active target.
	// The zero value draws no highlight.
	Highlight style.Style
}

// Measure implements Element.
func (z DropZone) Measure(c Constraints) Size {
	if z.Child == nil {
		return Size{}
	}
	return z.Child.Measure(c)
}

// Paint implements Element.
func (z DropZone) Paint(p *Painter) {
	if z.Child == nil {
		return
	}
	if z.isActive(p.Env().DragState(), p.Rect()) && z.Highlight != (style.Style{}) {
		previous := p.Advanced().Overlay()
		next := previous
		if z.Highlight.Fg != style.Default && next.Fg == style.Default {
			next.Fg = z.Highlight.Fg
		}
		if z.Highlight.Bg != style.Default && next.Bg == style.Default {
			next.Bg = z.Highlight.Bg
		}
		next.Attrs |= z.Highlight.Attrs
		p.Advanced().SetOverlay(next)
		defer p.Advanced().SetOverlay(previous)
	}
	size := p.Size()
	p.Child(z.Child, Rect{Width: size.Width, Height: size.Height})
}

// isActive reports whether this zone is the drag state's active drop target.
func (z DropZone) isActive(drag DragState, rect Rect) bool {
	if !drag.Active || !drag.HasTarget {
		return false
	}
	if z.ID != "" || drag.TargetID != "" {
		return z.ID == drag.TargetID
	}
	return drag.Target == rect
}

func (z DropZone) flexGrow() int { return childFlexGrow(z.Child) }

func (z DropZone) flexShrink() int { return childFlexShrink(z.Child) }

func (z DropZone) flexMinMax(row bool) (lower, upper int) {
	return childFlexMinMax(row, z.Child)
}

// DropHandle implements Droppable.
func (z DropZone) DropHandle() DropCallbacks {
	return DropCallbacks{ID: z.ID, Accepts: z.Accepts, Index: z.Index, Drop: z.OnDrop}
}

// DropAt reports the deepest drop zone whose rect covers p and accepts item. A
// blocked child covering p stops the walk before the zone is considered.
func (n Node) DropAt(p Point, item DragItem) (DropTarget, bool) {
	if n.Rect.Width <= 0 || n.Rect.Height <= 0 || !n.Rect.Contains(p) {
		return DropTarget{}, false
	}
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		if !child.Rect.Contains(p) {
			continue
		}
		if target, ok := child.DropAt(p, item); ok {
			return target, true
		}
		if child.BlocksInput() {
			return DropTarget{}, false
		}
	}
	droppable, ok := n.Element.(Droppable)
	if !ok {
		return DropTarget{}, false
	}
	options := droppable.DropHandle()
	if options.Drop == nil {
		return DropTarget{}, false
	}
	if options.Accepts != nil && !options.Accepts(item) {
		return DropTarget{}, false
	}
	index := 0
	if options.Index != nil {
		index = options.Index(Point{X: p.X - n.Rect.X, Y: p.Y - n.Rect.Y}, n.Rect.Size())
	}
	return DropTarget{Rect: n.Rect, ID: options.ID, Index: index, drop: options.Drop}, true
}

// SortableItemKind is the DragItem.Kind of items dragged inside a SortableList.
const SortableItemKind = "sortable-item"

// SortableList stacks items and reorders them by dragging one item over another.
// Each item is a Draggable and a DropZone; a drop reports the final index after
// the move through OnMove.
type SortableList[T any] struct {
	Items []T
	// Key identifies an item across frames. Nil uses the item index.
	Key func(T) string
	// Render draws one item. Nil draws nothing for it.
	Render func(T) Element
	// Gap is the number of empty rows between items.
	Gap int
	// OnClick runs when an item is clicked without dragging.
	OnClick func(T)
	// OnMove runs with the source index and the final destination index.
	OnMove func(from, to int)
	// Highlight is applied to the item under the pointer while dragging.
	Highlight style.Style
}

// key reports the stable key of item at index i.
func (s SortableList[T]) key(i int, item T) string {
	if s.Key != nil {
		return s.Key(item)
	}
	return strconv.Itoa(i)
}

// indexOf reports the index of the item with key, or -1.
func (s SortableList[T]) indexOf(key string) int {
	for i, item := range s.Items {
		if s.key(i, item) == key {
			return i
		}
	}
	return -1
}

// box builds the list as a column of draggable drop zones.
func (s SortableList[T]) box() Box {
	children := make([]Element, len(s.Items))
	for i, item := range s.Items {
		key := s.key(i, item)
		var rendered Element
		if s.Render != nil {
			rendered = s.Render(item)
		}
		drag := Draggable{
			Child: rendered,
			Item:  DragItem{Kind: SortableItemKind, ID: key},
		}
		if s.OnClick != nil {
			clickItem := item
			drag.OnClick = func() { s.OnClick(clickItem) }
		}
		index := i
		zone := DropZone{
			Child: drag,
			Accepts: func(item DragItem) bool {
				return item.Kind == SortableItemKind
			},
			Index: func(p Point, size Size) int {
				if p.Y*2 < size.Height {
					return index
				}
				return index + 1
			},
			OnDrop: func(item DragItem, slot int) {
				from := s.indexOf(item.ID)
				if from < 0 {
					return
				}
				to := slot
				if slot > from {
					to--
				}
				to = min(max(to, 0), max(len(s.Items)-1, 0))
				if to != from && s.OnMove != nil {
					s.OnMove(from, to)
				}
			},
			Highlight: s.Highlight,
		}
		children[i] = zone
	}
	return Box{Style: BoxStyle{Flex: StyleFlexCol, Gap: s.Gap}, Children: children}
}

// Measure implements Element.
func (s SortableList[T]) Measure(c Constraints) Size {
	return s.box().Measure(c)
}

// Paint implements Element.
func (s SortableList[T]) Paint(p *Painter) {
	s.box().Paint(p)
}

// Movable places its child at Pos and drags it inside Bounds. Pos and Bounds are
// cells inside the rect Movable receives; a zero Bounds uses that whole rect.
// Movable fills the rect it receives, so put it in a Stack for a free-roam layer.
type Movable struct {
	Child Element
	// Pos is the child position inside the Movable rect.
	Pos Point
	// Bounds limits Pos inside the Movable rect. A zero width or height uses the
	// received size.
	Bounds Rect
	// OnMove receives the new clamped position on every drag motion.
	OnMove func(Point)
	// OnClick runs when the child is clicked without dragging.
	OnClick func()
}

// Measure implements Element: a Movable fills the constraints it receives.
func (m Movable) Measure(c Constraints) Size {
	if c.MaxWidth > 0 && c.MaxHeight > 0 {
		return Size{Width: c.MaxWidth, Height: c.MaxHeight}
	}
	if m.Child == nil {
		return Size{}
	}
	return m.Child.Measure(c)
}

// clampMovable bounds pos inside bounds for a child of size.
func clampMovable(pos Point, bounds Rect, size Size) Point {
	maxX := max(bounds.Width-size.Width, 0)
	maxY := max(bounds.Height-size.Height, 0)
	return Point{
		X: min(max(pos.X-bounds.X, 0), maxX) + bounds.X,
		Y: min(max(pos.Y-bounds.Y, 0), maxY) + bounds.Y,
	}
}

// Paint implements Element.
func (m Movable) Paint(p *Painter) {
	if m.Child == nil {
		return
	}
	size := p.Size()
	childSize := m.Child.Measure(Constraints{MaxWidth: size.Width, MaxHeight: size.Height, Env: p.Env()})
	bounds := m.Bounds
	if bounds.Width <= 0 || bounds.Height <= 0 {
		bounds = Rect{Width: size.Width, Height: size.Height}
	}
	pos := clampMovable(m.Pos, bounds, childSize)
	base := pos
	var origin Point
	last := pos
	drag := Draggable{
		Child:   m.Child,
		Item:    DragItem{Kind: "movable"},
		OnClick: m.OnClick,
		OnDragStart: func(event DragEvent) {
			origin = event.Start
		},
		OnDrag: func(event DragEvent) {
			delta := Point{X: event.Point.X - origin.X, Y: event.Point.Y - origin.Y}
			next := clampMovable(Point{X: base.X + delta.X, Y: base.Y + delta.Y}, bounds, childSize)
			if next != last && m.OnMove != nil {
				last = next
				m.OnMove(next)
			}
		},
	}
	p.Child(drag, Rect{X: pos.X, Y: pos.Y, Width: childSize.Width, Height: childSize.Height})
}
