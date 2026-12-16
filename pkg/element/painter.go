package element

import (
	"unicode/utf8"

	"github.com/bluespada/ranch/pkg/style"
)

// Painter draws into a Frame, clipped to the rect one element owns, and records
// the geometry of every child painted through it.
//
// Every coordinate a painter accepts is local to its own rect: an element draws at
// (0, 0) to reach the top left cell of the space it was given.
type Painter struct {
	frame Frame
	// cluster caches the frame's cluster-capable interface, so every painted cell
	// does not have to repeat the type assertion.
	cluster clusterFrame
	rect    Rect
	// clip is the box, in frame coordinates, cells may be written into. It is the
	// rect for an ordinary painter and a smaller visible window for a clipped child.
	clip     Rect
	env      Env
	children []Node
	// ink is the box of the cells written through this painter, in frame coordinates.
	ink Rect
	// overlay fills a foreground or background a painted cell leaves at Default
	// and adds its attributes.
	overlay style.Style
	// arena hands out child painters for one frame without allocating each one.
	// Blocks are never reused within or between frames.
	arena *painterArena
	// parent and childIndex locate this painter in the painted node tree, so an
	// Input can resolve its engine-owned caret by path.
	parent     *Painter
	childIndex int
}

const painterBlockSize = 8

// painterArena allocates child painters in small blocks. Each block stays alive
// for the frame, so a custom element may keep the pointer it was painted with
// without it being overwritten by a later sibling.
type painterArena struct {
	blocks []*[painterBlockSize]Painter
	next   int
}

func (a *painterArena) alloc() *Painter {
	if a == nil {
		return &Painter{}
	}
	if len(a.blocks) == 0 || a.next >= painterBlockSize {
		a.blocks = append(a.blocks, new([painterBlockSize]Painter))
		a.next = 0
	}
	painter := &a.blocks[len(a.blocks)-1][a.next]
	a.next++
	*painter = Painter{}
	return painter
}

// NewPainter returns a painter for r inside frame, clipped to the frame bounds.
// The environment is derived from the frame size and the rect.
func NewPainter(frame Frame, r Rect) *Painter {
	size := frame.Size()
	return NewPainterIn(frame, r, Env{Terminal: size, Element: r.Size()})
}

// NewPainterIn returns a painter for r inside frame with an explicit environment,
// which is how a nested element receives the viewport size and its parent box.
func NewPainterIn(frame Frame, r Rect, env Env) *Painter {
	bounds := Rect{Width: frame.Size().Width, Height: frame.Size().Height}
	rect := r.Intersect(bounds)
	cluster, _ := frame.(clusterFrame)
	return &Painter{frame: frame, cluster: cluster, rect: rect, clip: rect, env: env, arena: &painterArena{}}
}

// Rect reports the rect this painter owns in frame coordinates.
func (p *Painter) Rect() Rect {
	return p.rect
}

// Size reports the size of the rect this painter owns.
func (p *Painter) Size() Size {
	return p.rect.Size()
}

// Env reports the geometry this element is painted in.
func (p *Painter) Env() Env {
	return p.env
}

// Nodes reports the children painted so far, in painting order.
func (p *Painter) Nodes() []Node {
	return p.children
}

// inputPath reports the painted node path from the root painter to p.
func (p *Painter) inputPath() []int {
	depth := 0
	for q := p; q != nil && q.parent != nil; q = q.parent {
		depth++
	}
	if depth == 0 {
		return nil
	}
	path := make([]int, depth)
	for q, i := p, depth-1; i >= 0; i-- {
		path[i] = q.childIndex
		q = q.parent
	}
	return path
}

// Ink reports the box of the cells written through this painter, in frame
// coordinates. A painter that wrote nothing reports the zero rect, and a click is
// only reported inside ink, so an element answers where it drew.
func (p *Painter) Ink() Rect {
	return p.ink
}

// SetOverlay sets a style applied to every cell painted through this painter and
// its children. The overlay fills a foreground or background the cell leaves at
// style.Default and adds its attributes; a color the cell sets itself wins. A zero
// style clears the overlay.
//
// A container uses it to tint the cells of an element it did not write, such as
// the selected row of a Table.
func (p *Painter) SetOverlay(st style.Style) {
	p.overlay = st
}

// Overlay reports the style SetOverlay installed.
func (p *Painter) Overlay() style.Style {
	return p.overlay
}

// applyOverlay merges an overlay into the style of one cell.
func applyOverlay(st, overlay style.Style) style.Style {
	if overlay.Fg != style.Default && st.Fg == style.Default {
		st.Fg = overlay.Fg
	}
	if overlay.Bg != style.Default && st.Bg == style.Default {
		st.Bg = overlay.Bg
	}
	st.Attrs |= overlay.Attrs
	return st
}

// Child paints child into rect and records the geometry it occupied. rect is
// relative to this painter, so a child at the origin of the space uses
// Rect{Width: w, Height: h}. The child is clipped to the parent rect; a child
// whose visible clip is empty is skipped and records no node.
func (p *Painter) Child(child Element, rect Rect) {
	absolute := Rect{
		X:      p.rect.X + rect.X,
		Y:      p.rect.Y + rect.Y,
		Width:  rect.Width,
		Height: rect.Height,
	}.Intersect(p.rect)
	clip := absolute.Intersect(p.clip)
	if clip.Empty() {
		return
	}
	env := Env{
		Terminal:    p.env.Terminal,
		Element:     absolute.Size(),
		Parent:      p.rect.Size(),
		Graphics:    p.env.Graphics,
		layout:      p.env.layout,
		clock:       p.env.clock,
		inputCursor: p.env.inputCursor,
	}
	sub := p.newChild(absolute, clip, env)
	sub.parent = p
	sub.childIndex = len(p.children)
	child.Paint(sub)
	p.children = append(p.children, Node{
		Element:  child,
		Rect:     absolute,
		Ink:      sub.ink,
		Env:      env,
		Children: sub.children,
	})
}

// newChild returns a zeroed painter from the frame arena, initialized with the
// state every child of p shares.
func (p *Painter) newChild(absolute, clip Rect, env Env) *Painter {
	if p.arena == nil {
		p.arena = &painterArena{}
	}
	sub := p.arena.alloc()
	sub.frame = p.frame
	sub.cluster = p.cluster
	sub.rect = absolute
	sub.clip = clip
	sub.env = env
	sub.overlay = p.overlay
	sub.arena = p.arena
	return sub
}

// reserveChildren pre-sizes the node list so a box with many visible children
// does not grow and copy the slice repeatedly. It only reserves capacity, so it
// never changes what is painted.
func (p *Painter) reserveChildren(count int) {
	if count <= 0 || cap(p.children) >= count {
		return
	}
	children := make([]Node, len(p.children), count)
	copy(children, p.children)
	p.children = children
}

// ChildClipped paints child into rect and writes only the cells inside clip, both
// relative to this painter. The child is laid out at the full size of rect, so a
// scroll view can give its content its whole height while showing one window of it:
// the painter clips cells rather than shrinking the rect the child measures. A
// child whose visible clip is empty is skipped and records no node.
func (p *Painter) ChildClipped(child Element, rect, clip Rect) {
	absolute := Rect{
		X:      p.rect.X + rect.X,
		Y:      p.rect.Y + rect.Y,
		Width:  rect.Width,
		Height: rect.Height,
	}
	clipAbsolute := Rect{
		X:      p.rect.X + clip.X,
		Y:      p.rect.Y + clip.Y,
		Width:  clip.Width,
		Height: clip.Height,
	}.Intersect(p.clip).Intersect(absolute)
	if clipAbsolute.Empty() {
		return
	}
	env := Env{
		Terminal:    p.env.Terminal,
		Element:     absolute.Size(),
		Parent:      p.rect.Size(),
		Graphics:    p.env.Graphics,
		layout:      p.env.layout,
		clock:       p.env.clock,
		inputCursor: p.env.inputCursor,
	}
	sub := p.newChild(absolute, clipAbsolute, env)
	sub.parent = p
	sub.childIndex = len(p.children)
	child.Paint(sub)
	p.children = append(p.children, Node{
		Element:  child,
		Rect:     clipAbsolute,
		Ink:      sub.ink,
		Env:      env,
		Children: sub.children,
	})
}

// Set writes one cell at x, y in this painter's coordinates and drops cells
// outside the rect. The cell widens the painter's ink, by both columns when the rune
// is wide, and a wide rune at the right edge only claims the column that fits.
func (p *Painter) Set(x, y int, r rune, st style.Style) {
	if x < 0 || y < 0 || x >= p.rect.Width || y >= p.rect.Height {
		return
	}
	p.setWidth(x, y, r, runeWidth(r), st)
}

// SetCluster writes one cell whose base rune is followed by zero-width marks,
// such as the combining diacritics a Kitty placeholder cell carries. A frame
// that cannot hold marks falls back to the base rune.
func (p *Painter) SetCluster(x, y int, r rune, marks string, st style.Style) {
	if x < 0 || y < 0 || x >= p.rect.Width || y >= p.rect.Height {
		return
	}
	p.setCluster(x, y, r, marks, runeWidth(r), st)
}

// clusterFrame is a Frame that can hold zero-width marks after a base rune.
type clusterFrame interface {
	SetCluster(x, y int, r rune, marks string, st style.Style)
}

func (p *Painter) setWidth(x, y int, r rune, width int, st style.Style) {
	p.setCluster(x, y, r, "", width, st)
}

func (p *Painter) setCluster(x, y int, r rune, marks string, width int, st style.Style) {
	if x < 0 || y < 0 || x >= p.rect.Width || y >= p.rect.Height {
		return
	}
	absX, absY := p.rect.X+x, p.rect.Y+y
	if !p.clip.Contains(Point{X: absX, Y: absY}) {
		return
	}
	appearance := st
	if p.overlay != (style.Style{}) {
		appearance = applyOverlay(st, p.overlay)
	}
	if p.cluster != nil {
		p.cluster.SetCluster(absX, absY, r, marks, appearance)
	} else {
		p.frame.Set(absX, absY, r, appearance)
	}
	cell := Rect{
		X:      absX,
		Y:      absY,
		Width:  min(max(width, 1), p.rect.Width-x),
		Height: 1,
	}.Intersect(p.clip)
	if !cell.Empty() {
		p.ink = p.ink.Union(cell)
	}
}

// Text writes s starting at x, y and advances by the display width of each rune.
// Zero-width marks that follow a base rune stay attached to its cell. A wide
// rune that does not fit before the right edge is dropped whole.
func (p *Painter) Text(x, y int, s string, st style.Style) {
	if y < 0 || y >= p.rect.Height || x >= p.rect.Width {
		return
	}
	baseX, baseWidth := 0, 0
	var base rune
	marks := ""
	hasBase := false
	flush := func() {
		if !hasBase {
			return
		}
		if baseX >= 0 && baseX+baseWidth <= p.rect.Width {
			p.setCluster(baseX, y, base, marks, baseWidth, st)
		}
		baseX, baseWidth, base, marks, hasBase = 0, 0, 0, "", false
	}
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			i++
			if c < 0x20 || c == 0x7F {
				continue
			}
			flush()
			if x >= 0 && x+1 <= p.rect.Width {
				baseX, baseWidth, base, marks, hasBase = x, 1, rune(c), "", true
			}
			x++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		width := runeWidth(r)
		if width == 0 {
			if hasBase {
				marks += string(r)
			}
			continue
		}
		flush()
		if x >= 0 && x+width <= p.rect.Width {
			baseX, baseWidth, base, marks, hasBase = x, width, r, "", true
		}
		x += width
	}
	flush()
}

// Fill writes ch into every cell of r, in this painter's coordinates.
func (p *Painter) Fill(r Rect, ch rune, st style.Style) {
	r = r.Intersect(Rect{Width: p.rect.Width, Height: p.rect.Height})
	if r.Empty() {
		return
	}
	width := runeWidth(ch)
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			p.setWidth(x, y, ch, width, st)
		}
	}
}
