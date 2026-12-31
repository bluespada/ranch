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
	// sized caches the frame's width-known cell interface, which skips recomputing
	// the cluster width the painter already knows.
	sized sizedFrame
	// quick caches the frame's unlinked style-cell interface, which passes the
	// style fields without copying a style.Style value through the interface.
	quick quickFrame
	// batch caches the frame's run-writing interface. The renderer buffer uses it
	// to damage cells in bulk; custom test frames keep the cell-by-cell path.
	batch batchFrame
	rect  Rect
	// clip is the box, in frame coordinates, cells may be written into. It is the
	// rect for an ordinary painter and a smaller visible window for a clipped child.
	clip Rect
	// fullClip reports that clip equals rect, so Set can skip the clip bounds test.
	fullClip bool
	// fastSet reports that Set can use the unlinked width-one fast path: the
	// painter has a quick frame, no damage window, no overlay, and no clip.
	fastSet bool
	// damage is the box, in frame coordinates, the current frame is repainting.
	// It suppresses cell writes outside it without changing layout geometry.
	// damageEnabled false means the full frame is being painted.
	damage        Rect
	damageEnabled bool
	// damageMiss reports a cell write outside the damage region. A caller can
	// repaint the full frame when the hint was too small.
	damageMiss bool
	env        Env
	children   []Node
	// ink is the box of the cells written through this painter, in frame coordinates.
	ink Rect
	// overlay fills a foreground or background a painted cell leaves at Default
	// and adds its attributes. hasOverlay avoids comparing the full struct, which
	// includes a string, for every cell.
	overlay    style.Style
	hasOverlay bool
	// arena hands out child painters for one frame without allocating each one.
	// Blocks are never reused within or between frames.
	arena *painterArena
	// parent and childIndex locate this painter in the painted node tree, so an
	// Input can resolve its engine-owned caret by painted child index. The path
	// list is built lazily and doubles as the painted path for scroll offsets.
	parent          *Painter
	childIndex      int
	cachedInputPath []int
	// self is the element interface this painter was created for, when it was
	// reached through Child or ChildClipped. Elements that register themselves
	// for replay reuse it instead of boxing their value again.
	self Element
	// scrollStore is the application-owned offset store attached to this
	// painter by SetScrollOffsetStore. Child painters start without it, so a
	// nested view never inherits the outer store.
	scrollStore ScrollOffsetStore
	// widthKeys and widthVals cache non-ASCII rune widths for repeated paints.
	widthKeys [8]rune
	widthVals [8]int8
	// flusher is the frame's pending-run hook, when the frame supports one,
	// and flushHook materializes the coalesced run before the frame is read.
	flusher   flushFrame
	flushHook func()
	hookFrame Frame
	// pendingRun coalesces adjacent identical width-one cells into one batch
	// write. Any frame read or non-fast write flushes it first. pendingX is the
	// next expected column of the run, pendingY its row, and a negative pendingX
	// means there is no pending run. The keys hold the rune and foreground, and
	// the background and attributes.
	pendingX     int
	pendingY     int
	pendingCount int
	pendingK0    uint64
	pendingK1    uint64
}

const painterBlockSize = 32

// painterArena allocates child painters in small blocks. Each block stays alive
// for the frame, so a custom element may keep the pointer it was painted with
// without it being overwritten by a later sibling.
type painterArena struct {
	blocks []*[painterBlockSize]Painter
	block  int
	next   int
}

func (a *painterArena) alloc() *Painter {
	if a == nil {
		return &Painter{}
	}
	if a.next >= painterBlockSize {
		a.block++
		a.next = 0
	}
	if a.block >= len(a.blocks) {
		a.blocks = append(a.blocks, new([painterBlockSize]Painter))
	}
	painter := &a.blocks[a.block][a.next]
	a.next++
	children := painter.children[:cap(painter.children)]
	clear(children)
	hook := painter.flushHook
	*painter = Painter{}
	painter.children = children[:0]
	painter.flushHook = hook
	painter.pendingX = -1
	return painter
}

// Reset returns the arena's painters to the frame's root without dropping the
// blocks. A caller that owns the whole frame can reuse the storage; a retained
// scope must keep its own arena because cached nodes may still point into it.
func (a *painterArena) Reset() {
	if a == nil {
		return
	}
	a.block = 0
	a.next = 0
}

// PainterAdvanced exposes frame-wide painter operations.
type PainterAdvanced struct{ p *Painter }

// Advanced returns the frame-wide operations of p.
func (p *Painter) Advanced() *PainterAdvanced { return &PainterAdvanced{p: p} }

// ResetPainters releases the child-painter storage of p's frame so the next
// paint can reuse it. Nodes and elements keep their own data; callers must not
// retain a *Painter across this call.
func (a *PainterAdvanced) ResetPainters() {
	p := a.p
	if p == nil {
		return
	}
	root := p
	for root.parent != nil {
		root = root.parent
	}
	if root.arena == nil {
		root.arena = &painterArena{}
	}
	root.arena.Reset()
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
	p := &Painter{arena: &painterArena{}}
	return ResetPainter(p, frame, r, env)
}

// ResetPainter returns p ready to paint r inside frame with env, reusing its
// child-painter arena and node slices from the previous frame. It is the
// allocation-free form of NewPainterIn for a runtime that keeps one root
// painter across frames. A nil p starts a new painter.
func ResetPainter(p *Painter, frame Frame, r Rect, env Env) *Painter {
	if p == nil {
		return NewPainterIn(frame, r, env)
	}
	arena := p.arena
	if arena == nil {
		arena = &painterArena{}
	}
	arena.Reset()
	children := p.children[:cap(p.children)]
	clear(children)
	hook := p.flushHook
	bounds := Rect{Width: frame.Size().Width, Height: frame.Size().Height}
	rect := r.Intersect(bounds)
	cluster, _ := frame.(clusterFrame)
	sized, _ := frame.(sizedFrame)
	quick, _ := frame.(quickFrame)
	batch, _ := frame.(batchFrame)
	flusher, _ := frame.(flushFrame)
	*p = Painter{
		frame:     frame,
		cluster:   cluster,
		sized:     sized,
		quick:     quick,
		batch:     batch,
		flusher:   flusher,
		flushHook: hook,
		rect:      rect,
		clip:      rect,
		fullClip:  true,
		env:       env,
		children:  children[:0],
		arena:     arena,
	}
	p.updateFastSet()
	p.pendingX = -1
	return p
}

// animationOverlay reports the overlay a painter applies to its cells. Animate
// records it so the engine can replay the element into a fresh painter later.
func (p *Painter) animationOverlay() (style.Style, bool) {
	return p.overlay, p.hasOverlay
}

// updateFastSet refreshes the cached state the Set fast path depends on.
func (p *Painter) updateFastSet() {
	p.fastSet = p.quick != nil && p.fullClip && !p.damageEnabled && !p.hasOverlay
}

// SetDamage limits cell writes to rect, in frame coordinates. Layout, child
// nodes and ink are still recorded for the whole painter. A zero rect restores
// full-frame painting.
func (a *PainterAdvanced) SetDamage(rect Rect) {
	p := a.p
	p.flushPending()
	p.damage = rect
	p.damageEnabled = rect.Width > 0 && rect.Height > 0
	if !rect.Empty() && (rect.X < 0 || rect.Y < 0) {
		p.damageEnabled = false
	}
	p.updateFastSet()
}

// DamageMiss reports whether a cell write fell outside the damage region. A
// true result means the frame cannot be repaired by that region alone.
func (a *PainterAdvanced) DamageMiss() bool {
	a.p.flushPending()
	return a.p.damageMiss
}

// Rect reports the rect this painter owns in frame coordinates.
func (p *Painter) Rect() Rect {
	return p.rect
}

// ClipRect reports the rectangle cells may be written into, in frame
// coordinates. A container that clips its children uses it to bound cached
// scope geometry to the area that was actually painted.
func (p *Painter) ClipRect() Rect {
	return p.clip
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
func (a *PainterAdvanced) Nodes() []Node {
	a.p.flushPending()
	return a.p.children
}

// Frame reports the cell grid this painter writes into.
func (a *PainterAdvanced) Frame() Frame {
	a.p.flushPending()
	return a.p.frame
}

// RestoreNode adopts a cached painted node into this painter without calling its
// Element implementation. It is how a retained scope keeps its geometry available
// for hit testing. Painting into a freshly prepared buffer is handled by the
// runtime's retained-cell copy, not by replaying the node tree.
func (a *PainterAdvanced) RestoreNode(node Node) {
	p := a.p
	absolute := node.Rect.Intersect(p.rect)
	clip := absolute.Intersect(p.clip)
	if clip.Empty() {
		return
	}
	p.children = append(p.children, Node{
		Element:  node.Element,
		Rect:     node.Rect,
		Ink:      node.Ink.Intersect(clip),
		Env:      node.Env,
		Children: node.Children,
	})
}

// inputPath reports the painted node path from the root painter to p.
func (p *Painter) inputPath() []int {
	if len(p.cachedInputPath) > 0 {
		return p.cachedInputPath
	}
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
	p.cachedInputPath = path
	return path
}

// Ink reports the box of the cells written through this painter, in frame
// coordinates. A painter that wrote nothing reports the zero rect, and a click is
// only reported inside ink, so an element answers where it drew.
func (p *Painter) Ink() Rect {
	p.flushPending()
	return p.ink
}

// SetOverlay sets a style applied to every cell painted through this painter and
// its children. The overlay fills a foreground or background the cell leaves at
// style.Default and adds its attributes; a color the cell sets itself wins. A zero
// style clears the overlay.
//
// A container uses it to tint the cells of an element it did not write, such as
// the selected row of a Table.
func (a *PainterAdvanced) SetOverlay(st style.Style) {
	a.p.flushPending()
	a.p.overlay = st
	a.p.hasOverlay = st != (style.Style{})
	a.p.updateFastSet()
}

// Overlay reports the style SetOverlay installed.
func (a *PainterAdvanced) Overlay() style.Style {
	return a.p.overlay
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

// paintRecorder collects the cells one detached child paints so several pure
// leaf children can be painted on the worker pool and replayed in tree order.
type paintRecorder struct {
	width, height int
	cells         map[int]paintRecord
}

type paintRecord struct {
	x, y  int
	rune  rune
	marks string
	style style.Style
}

func (f *paintRecorder) Set(x, y int, r rune, st style.Style) {
	f.SetCluster(x, y, r, "", st)
}

func (f *paintRecorder) SetCluster(x, y int, r rune, marks string, st style.Style) {
	if f.cells == nil {
		f.cells = make(map[int]paintRecord)
	}
	f.cells[y*f.width+x] = paintRecord{x: x, y: y, rune: r, marks: marks, style: st}
}

func (f *paintRecorder) Size() Size {
	return Size{Width: f.width, Height: f.height}
}

type detachedPaint struct {
	cells []paintRecord
	node  Node
	miss  bool
}

// paintDetached paints child into a private recorder with the same rect, clip,
// overlay, and damage window its normal child painter would receive.
func (p *Painter) paintDetached(child Element, rect Rect) detachedPaint {
	absolute := Rect{
		X:      p.rect.X + rect.X,
		Y:      p.rect.Y + rect.Y,
		Width:  rect.Width,
		Height: rect.Height,
	}.Intersect(p.rect)
	clip := absolute.Intersect(p.clip)
	if clip.Empty() {
		return detachedPaint{}
	}
	env := Env{
		Terminal:     p.env.Terminal,
		Element:      absolute.Size(),
		Parent:       p.rect.Size(),
		Graphics:     p.env.Graphics,
		layout:       p.env.layout,
		clock:        p.env.clock,
		inputCursor:  p.env.inputCursor,
		scrollOffset: p.env.scrollOffset,
		drag:         p.env.drag,
	}
	size := p.frame.Size()
	recorder := &paintRecorder{width: size.Width, height: size.Height}
	sub := NewPainterIn(recorder, absolute, env)
	sub.self = child
	sub.clip = clip
	sub.fullClip = clip == absolute
	sub.damage = p.damage
	sub.damageEnabled = p.damageEnabled
	sub.overlay = p.overlay
	sub.hasOverlay = p.hasOverlay
	sub.updateFastSet()
	child.Paint(sub)
	cells := make([]paintRecord, 0, len(recorder.cells))
	for _, cell := range recorder.cells {
		cells = append(cells, cell)
	}
	return detachedPaint{
		cells: cells,
		miss:  sub.damageMiss,
		node: Node{
			Element:  child,
			Rect:     absolute,
			Ink:      sub.ink,
			Env:      env,
			Children: sub.children,
		},
	}
}

// paintEmpty reports whether a detached paint wrote nothing and recorded no node.
func (d detachedPaint) paintEmpty() bool {
	return len(d.cells) == 0 && d.node.Element == nil
}

func (p *Painter) replayDetached(d detachedPaint) {
	p.flushPending()
	if d.paintEmpty() {
		return
	}
	cluster, _ := p.frame.(clusterFrame)
	for _, cell := range d.cells {
		if cell.marks != "" && cluster != nil {
			cluster.SetCluster(cell.x, cell.y, cell.rune, cell.marks, cell.style)
		} else {
			p.frame.Set(cell.x, cell.y, cell.rune, cell.style)
		}
		p.addInk(cell.x, cell.y, max(ClusterWidth(cell.rune, cell.marks), 1))
	}
	if d.miss {
		p.damageMiss = true
	}
	p.children = append(p.children, d.node)
}

// parallelPaintPool reports the engine pool when every placement is a pure
// Text leaf and the frame has enough rows to benefit from parallel replay.
func (p *Painter) parallelPaintPool(placements []boxPlacement) WorkerPool {
	pool := p.env.layout.workerPool()
	if pool == nil || pool.Workers() <= 1 || len(placements) < 64 {
		return nil
	}
	for _, placement := range placements {
		if _, ok := placement.child.(Text); !ok {
			return nil
		}
	}
	return pool
}

// Child paints child into rect and records the geometry it occupied. rect is
// relative to this painter, so a child at the origin of the space uses
// Rect{Width: w, Height: h}. The child is clipped to the parent rect; a child
// whose visible clip is empty is skipped and records no node.
func (p *Painter) Child(child Element, rect Rect) {
	p.flushPending()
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
		Terminal:     p.env.Terminal,
		Element:      absolute.Size(),
		Parent:       p.rect.Size(),
		Graphics:     p.env.Graphics,
		layout:       p.env.layout,
		clock:        p.env.clock,
		inputCursor:  p.env.inputCursor,
		scrollOffset: p.env.scrollOffset,
		drag:         p.env.drag,
	}
	sub := p.newChild(absolute, clip, env)
	sub.self = child
	child.Paint(sub)
	sub.flushPending()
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
	sub.parent = p
	sub.childIndex = len(p.children)
	sub.frame = p.frame
	sub.cluster = p.cluster
	sub.sized = p.sized
	sub.quick = p.quick
	sub.rect = absolute
	sub.clip = clip
	sub.fullClip = clip == absolute
	sub.env = env
	sub.batch = p.batch
	sub.flusher = p.flusher
	sub.damage = p.damage
	sub.damageEnabled = p.damageEnabled
	sub.overlay = p.overlay
	sub.hasOverlay = p.hasOverlay
	sub.arena = p.arena
	sub.updateFastSet()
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
	p.flushPending()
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
		Terminal:     p.env.Terminal,
		Element:      absolute.Size(),
		Parent:       p.rect.Size(),
		Graphics:     p.env.Graphics,
		layout:       p.env.layout,
		clock:        p.env.clock,
		inputCursor:  p.env.inputCursor,
		scrollOffset: p.env.scrollOffset,
		drag:         p.env.drag,
	}
	sub := p.newChild(absolute, clipAbsolute, env)
	sub.self = child
	child.Paint(sub)
	sub.flushPending()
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
	if uint(x) < uint(p.rect.Width) && p.pendingX == x && p.pendingY == y &&
		len(st.Link) == 0 &&
		p.pendingK0 == uint64(uint32(r))<<32|uint64(uint32(st.Fg)) &&
		p.pendingK1 == uint64(uint32(st.Bg))<<32|uint64(uint16(st.Attrs)) {
		p.pendingX++
		p.pendingCount++
		return
	}
	p.setGeneral(x, y, r, st)
}

// setGeneral handles the first cell of a run and every non-fast case.
func (p *Painter) setGeneral(x, y int, r rune, st style.Style) {
	if p.fastSet && st.Link == "" {
		if uint(x) >= uint(p.rect.Width) || uint(y) >= uint(p.rect.Height) {
			return
		}
		if (r >= 0x20 && r < 0x7F) || (r >= 0x2500 && r <= 0x257F) {
			p.startRun(x, y, uint64(uint32(r))<<32|uint64(uint32(st.Fg)),
				uint64(uint32(st.Bg))<<32|uint64(uint16(st.Attrs)))
			return
		}
		p.setFastRune(x, y, r, st)
		return
	}
	p.flushPending()
	p.setSlow(x, y, r, st)
}

// startRun flushes the previous pending run and begins a new one at x, y.
func (p *Painter) startRun(x, y int, k0, k1 uint64) {
	p.flushPending()
	p.pendingX = x + 1
	p.pendingY = y
	p.pendingCount = 1
	p.pendingK0 = k0
	p.pendingK1 = k1
	if p.flusher != nil && p.hookFrame != p.frame {
		if p.flushHook == nil {
			p.flushHook = func() { p.flushPending() }
		}
		p.hookFrame = p.frame
		p.flusher.SetFlushHook(p.flushHook)
	}
}

// flushPending writes the coalesced run Set buffered, if any.
func (p *Painter) flushPending() {
	if p.pendingX < 0 {
		return
	}
	count := p.pendingCount
	x, y := p.rect.X+p.pendingX-count, p.rect.Y+p.pendingY
	p.pendingX = -1
	k0, k1 := p.pendingK0, p.pendingK1
	r := rune(k0 >> 32)
	fg, bg, attrs := uint32(k0), uint32(k1>>32), uint16(k1)
	if count < 4 {
		for i := 0; i < count; i++ {
			p.quick.SetCellFast(x+i, y, r, fg, bg, attrs)
		}
	} else if p.batch != nil {
		p.batch.SetRun(x, y, count, r, style.Style{
			Fg: style.Color(fg), Bg: style.Color(bg), Attrs: style.Attrs(attrs),
		})
	} else {
		for i := 0; i < count; i++ {
			p.quick.SetCellQuick(x+i, y, r, 1, fg, bg, attrs)
		}
	}
	p.expandInk(x, y, count)
}

// setFastRune handles a non-ASCII rune through the full-clip fast path.
func (p *Painter) setFastRune(x, y int, r rune, st style.Style) {
	width := p.cellWidth(r)
	if width != 1 {
		p.flushPending()
		p.setCluster(x, y, r, "", width, st)
		return
	}
	k0 := uint64(uint32(r))<<32 | uint64(uint32(st.Fg))
	k1 := uint64(uint32(st.Bg))<<32 | uint64(uint16(st.Attrs))
	if p.pendingX == x && p.pendingY == y && p.pendingK0 == k0 && p.pendingK1 == k1 {
		p.pendingX++
		p.pendingCount++
		return
	}
	p.startRun(x, y, k0, k1)
}

// expandInk widens the painter's ink for a run of width cells at x, y.
func (p *Painter) expandInk(x, y, width int) {
	ink := &p.ink
	if ink.Width == 0 || ink.Height == 0 {
		ink.X, ink.Y, ink.Width, ink.Height = x, y, width, 1
		return
	}
	right := x + width
	if x < ink.X || right > ink.X+ink.Width || y < ink.Y || y >= ink.Y+ink.Height {
		if x < ink.X {
			ink.Width += ink.X - x
			ink.X = x
		}
		if right > ink.X+ink.Width {
			ink.Width = right - ink.X
		}
		if y < ink.Y {
			ink.Height += ink.Y - y
			ink.Y = y
		}
		if y+1 > ink.Y+ink.Height {
			ink.Height = y + 1 - ink.Y
		}
	}
}

// setSlow is the general Set path for clipped, damaged, overlaid, or linked cells.
func (p *Painter) setSlow(x, y int, r rune, st style.Style) {
	if uint(x) >= uint(p.rect.Width) || uint(y) >= uint(p.rect.Height) {
		return
	}
	absX, absY := p.rect.X+x, p.rect.Y+y
	clipRight, clipBottom := p.clip.X+p.clip.Width, p.clip.Y+p.clip.Height
	if !p.fullClip && (absX < p.clip.X || absX >= clipRight || absY < p.clip.Y || absY >= clipBottom) {
		return
	}
	if p.damageEnabled {
		if absX < p.damage.X || absX >= p.damage.X+p.damage.Width ||
			absY < p.damage.Y || absY >= p.damage.Y+p.damage.Height {
			p.damageMiss = true
			return
		}
	}
	width := 1
	if r < 0x20 || r >= 0x7F {
		width = p.cellWidth(r)
	}
	if p.quick != nil && !p.hasOverlay && st.Link == "" {
		p.quick.SetCellQuick(absX, absY, r, width, uint32(st.Fg), uint32(st.Bg), uint16(st.Attrs))
	} else {
		appearance := st
		if p.hasOverlay {
			appearance = applyOverlay(st, p.overlay)
		}
		if p.sized != nil {
			p.sized.SetCellWidth(absX, absY, r, width, "", appearance)
		} else if p.cluster != nil {
			p.cluster.SetCluster(absX, absY, r, "", appearance)
		} else {
			p.frame.Set(absX, absY, r, appearance)
		}
	}
	count := width
	if count < 1 {
		count = 1
	}
	if limit := p.rect.Width - x; count > limit {
		count = limit
	}
	right := absX + count
	if right > clipRight {
		right = clipRight
	}
	if right > absX {
		ink := &p.ink
		if ink.Width == 0 || ink.Height == 0 {
			ink.X, ink.Y, ink.Width, ink.Height = absX, absY, right-absX, 1
		} else if absX < ink.X || right > ink.X+ink.Width || absY < ink.Y || absY >= ink.Y+ink.Height {
			if absX < ink.X {
				ink.Width += ink.X - absX
				ink.X = absX
			}
			if right > ink.X+ink.Width {
				ink.Width = right - ink.X
			}
			if absY < ink.Y {
				ink.Height += ink.Y - absY
				ink.Y = absY
			}
			if absY+1 > ink.Y+ink.Height {
				ink.Height = absY + 1 - ink.Y
			}
		}
	}
}

// cellWidth reports the cell width of r, caching non-ASCII lookups in a small
// direct-mapped table on the painter.
func (p *Painter) cellWidth(r rune) int {
	if r >= 0x20 && r < 0x7F {
		return 1
	}
	slot := (uint32(r) * 2654435761) >> 29
	if p.widthKeys[slot] == r {
		return int(p.widthVals[slot])
	}
	w := runeWidth(r)
	p.widthKeys[slot] = r
	p.widthVals[slot] = int8(w)
	return w
}

// SetCluster writes one cell whose base rune is followed by marks, such as a
// Kitty placeholder's diacritics or an emoji's variation selector. The cell
// spans the cluster width; a frame that cannot hold marks falls back to the
// base rune.
func (a *PainterAdvanced) SetCluster(x, y int, r rune, marks string, st style.Style) {
	p := a.p
	p.flushPending()
	if x < 0 || y < 0 || x >= p.rect.Width || y >= p.rect.Height {
		return
	}
	p.setCluster(x, y, r, marks, ClusterWidth(r, marks), st)
}

// clusterFrame is a Frame that can hold marks after a base rune.
type clusterFrame interface {
	SetCluster(x, y int, r rune, marks string, st style.Style)
}

// sizedFrame is an optional Frame interface for writing one cluster whose
// width the painter already computed. The renderer buffer uses it to skip the
// second width lookup on every painted cell.
type sizedFrame interface {
	SetCellWidth(x, y int, r rune, width int, marks string, st style.Style)
}

// quickFrame is an optional Frame interface for an unlinked, overlay-free cell.
// Passing the appearance as fields avoids copying a style.Style value through
// the interface for the common painted cell.
type quickFrame interface {
	SetCellQuick(x, y int, r rune, width int, fg, bg uint32, attrs uint16)
	// SetCellFast writes one width-one cell without coalescing or buffering.
	SetCellFast(x, y int, r rune, fg, bg uint32, attrs uint16)
}

// batchFrame is an optional Frame interface for writing horizontal runs in one
// call. Overlay and ink are applied once per run, before the frame sees it.
type batchFrame interface {
	// SetRun writes count cells starting at x, y. Every cell carries r and st and
	// no zero-width marks.
	SetRun(x, y int, count int, r rune, st style.Style)
	// SetText writes a run of printable ASCII cells starting at x, y with no
	// zero-width marks.
	SetText(x, y int, s string, st style.Style)
}

// flushFrame is an optional Frame interface for registering the painter's
// pending-run flush. A frame that buffers writes across calls to Set flushes
// that run before any read of its cells.
type flushFrame interface {
	SetFlushHook(func())
}

func (p *Painter) setWidth(x, y int, r rune, width int, st style.Style) {
	p.setCluster(x, y, r, "", width, st)
}

func (p *Painter) setCluster(x, y int, r rune, marks string, width int, st style.Style) {
	if x < 0 || y < 0 || x >= p.rect.Width || y >= p.rect.Height {
		return
	}
	p.paintCell(x, y, r, width, marks, st)
}

// paintCell writes one already-bounded cell. It is the common path for Set,
// setCluster, and the batch fallbacks.
func (p *Painter) paintCell(x, y int, r rune, width int, marks string, st style.Style) {
	absX, absY := p.rect.X+x, p.rect.Y+y
	clipRight, clipBottom := p.clip.X+p.clip.Width, p.clip.Y+p.clip.Height
	if !p.fullClip && (absX < p.clip.X || absX >= clipRight || absY < p.clip.Y || absY >= clipBottom) {
		return
	}
	if p.damageEnabled {
		if absX < p.damage.X || absX >= p.damage.X+p.damage.Width ||
			absY < p.damage.Y || absY >= p.damage.Y+p.damage.Height {
			p.damageMiss = true
			return
		}
	}
	appearance := st
	if p.hasOverlay {
		appearance = applyOverlay(st, p.overlay)
	}
	if p.sized != nil {
		p.sized.SetCellWidth(absX, absY, r, width, marks, appearance)
	} else if p.cluster != nil {
		p.cluster.SetCluster(absX, absY, r, marks, appearance)
	} else {
		p.frame.Set(absX, absY, r, appearance)
	}
	count := width
	if count < 1 {
		count = 1
	}
	if limit := p.rect.Width - x; count > limit {
		count = limit
	}
	p.addInkFast(absX, absY, count)
}

// addInkFast widens ink for a cell that is already inside the clip rectangle.
func (p *Painter) addInkFast(x, y, count int) {
	right := x + count
	if clipRight := p.clip.X + p.clip.Width; right > clipRight {
		right = clipRight
	}
	if right <= x {
		return
	}
	ink := &p.ink
	if ink.Width == 0 || ink.Height == 0 {
		ink.X, ink.Y, ink.Width, ink.Height = x, y, right-x, 1
		return
	}
	if x < ink.X {
		ink.Width += ink.X - x
		ink.X = x
	}
	if right > ink.X+ink.Width {
		ink.Width = right - ink.X
	}
	if y < ink.Y {
		ink.Height += ink.Y - y
		ink.Y = y
	}
	if y+1 > ink.Y+ink.Height {
		ink.Height = y + 1 - ink.Y
	}
}

// Text writes s starting at x, y and advances by the display width of each
// grapheme cluster. Marks that attach to a base rune stay on its cell, so a ZWJ
// sequence or an emoji modifier draws as one cluster. A wide cluster that does
// not fit before the right edge is dropped whole.
func (p *Painter) Text(x, y int, s string, st style.Style) {
	p.flushPending()
	if y < 0 || y >= p.rect.Height || x >= p.rect.Width {
		return
	}
	if p.batch != nil && isPlainASCII(s) && p.canBatchRun(y) && p.textDamage(y).Empty() {
		p.textASCII(x, y, s, st)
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
		if c >= 0x20 && c < 0x7F {
			i++
			flush()
			if x >= 0 && x+1 <= p.rect.Width {
				baseX, baseWidth, base, marks, hasBase = x, 1, rune(c), "", true
			}
			x++
			continue
		}
		if c < utf8.RuneSelf {
			i++
			continue
		}
		cluster, rest, width := nextCluster(s[i:])
		i = len(s) - len(rest)
		if width == 0 {
			if hasBase {
				marks += cluster
			}
			continue
		}
		flush()
		r, size := utf8.DecodeRuneInString(cluster)
		if x >= 0 && x+width <= p.rect.Width {
			baseX, baseWidth, base, marks, hasBase = x, width, r, cluster[size:], true
		}
		x += width
	}
	flush()
}

// Fill writes ch into every cell of r, in this painter's coordinates.
func (p *Painter) Fill(r Rect, ch rune, st style.Style) {
	p.flushPending()
	r = r.Intersect(Rect{Width: p.rect.Width, Height: p.rect.Height})
	if r.Empty() {
		return
	}
	if p.batch != nil && runeWidth(ch) == 1 {
		appearance := st
		if p.hasOverlay {
			appearance = applyOverlay(st, p.overlay)
		}
		for y := r.Y; y < r.Y+r.Height; y++ {
			p.batchRow(r.X, y, r.Width, ch, appearance)
		}
		return
	}
	width := runeWidth(ch)
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			p.setWidth(x, y, ch, width, st)
		}
	}
}

// canBatchRun reports whether row y can be painted with SetRun: the row must be
// fully inside the painter's clip, so no separate clipping check is needed.
func (p *Painter) canBatchRun(y int) bool {
	absY := p.rect.Y + y
	if p.damageEnabled && (absY < p.damage.Y || absY >= p.damage.Y+p.damage.Height) {
		return false
	}
	return absY >= p.clip.Y && absY < p.clip.Y+p.clip.Height &&
		(!p.damageEnabled || (absY >= p.damage.Y && absY < p.damage.Y+p.damage.Height))
}

// textDamage returns the part of row y the current damage region covers, in
// frame coordinates. A zero rect means the full row is being painted.
func (p *Painter) textDamage(y int) Rect {
	if !p.damageEnabled {
		return Rect{}
	}
	row := p.damage.Intersect(Rect{Y: p.rect.Y + y, Height: 1})
	return row
}

// textASCII paints the printable-ASCII fast path, clipping one contiguous run
// of cells at a time and allowing the frame to damage the whole run at once.
func (p *Painter) textASCII(x, y int, s string, st style.Style) {
	if x < 0 {
		s = s[min(-x, len(s)):]
		x = 0
	}
	if limit := p.rect.Width - x; limit < len(s) {
		s = s[:limit]
	}
	if s == "" {
		return
	}
	appearance := st
	if p.hasOverlay {
		appearance = applyOverlay(st, p.overlay)
	}
	absX := p.rect.X + x
	clipLeft, clipRight := p.clip.X, p.clip.X+p.clip.Width
	rowDamage := p.textDamage(y)
	damageLeft, damageRight := clipLeft, clipRight
	if p.damageEnabled && !rowDamage.Empty() {
		damageLeft = rowDamage.X
		damageRight = rowDamage.X + rowDamage.Width
	} else if p.damageEnabled {
		p.damageMiss = true
	}
	if absX < damageLeft {
		skip := damageLeft - absX
		s = s[min(skip, len(s)):]
		absX = damageLeft
	}
	if end := absX + len(s); end > damageRight {
		s = s[:max(damageRight-absX, 0)]
	}
	if s == "" {
		return
	}
	if !p.damageEnabled && p.batch != nil {
		p.batch.SetText(absX, p.rect.Y+y, s, appearance)
		p.addInk(absX, p.rect.Y+y, len(s))
		return
	}
	start, i := 0, 1
	for i <= len(s) {
		if i == len(s) || s[i] != s[start] {
			p.batchRow(absX-p.rect.X+start, y, i-start, rune(s[start]), appearance)
			start = i
		}
		i++
	}
}

// batchRow writes a horizontal run of identical cells, falling back to one
// cell at a time where a partial clip makes a second check necessary.
func (p *Painter) batchRow(x, y, count int, r rune, st style.Style) {
	if count <= 0 {
		return
	}
	if p.hasOverlay {
		st = applyOverlay(st, p.overlay)
	}
	absX, absY := p.rect.X+x, p.rect.Y+y
	rowDamage := p.textDamage(y)
	if rowDamage.Empty() {
		rowDamage = p.clip
	}
	clipLeft, clipRight := p.clip.X, p.clip.X+p.clip.Width
	if p.damageEnabled && !rowDamage.Empty() {
		clipLeft = rowDamage.X
		clipRight = rowDamage.X + rowDamage.Width
	}
	clipTop, clipBottom := p.clip.Y, p.clip.Y+p.clip.Height
	if p.damageEnabled && !rowDamage.Empty() {
		clipTop = max(clipTop, p.damage.Y)
		clipBottom = min(clipBottom, p.damage.Y+p.damage.Height)
	}
	if !p.damageEnabled && p.batch != nil && absX >= clipLeft && absX+count <= clipRight && absY >= clipTop && absY < clipBottom {
		p.batch.SetRun(absX, absY, count, r, st)
		p.addInk(absX, absY, count)
		return
	}
	if absX+count <= clipLeft || absX >= clipRight || absY < clipTop || absY >= clipBottom {
		if p.damageEnabled {
			p.damageMiss = true
		}
		return
	} else {
		from, to := max(absX, clipLeft), min(absX+count, clipRight)
		if p.damageEnabled {
			from, to = max(from, p.damage.X), min(to, p.damage.X+p.damage.Width)
			if absY < p.damage.Y || absY >= p.damage.Y+p.damage.Height {
				to = from
			}
		}
		if from < to && p.batch != nil {
			p.batch.SetRun(from, absY, to-from, r, st)
		} else {
			for cell := from; cell < to; cell++ {
				p.setWidth(cell-p.rect.X, y, r, 1, st)
			}
		}
	}
	// Layout ink still covers the whole run, even the cells the damage scissor
	// suppressed, so selection and click hit-testing keep the original geometry.
	p.addInk(absX, absY, count)
}

// addInk widens the painter's ink by a run of count cells at x, y.
func (p *Painter) addInk(x, y, count int) {
	cell := Rect{X: x, Y: y, Width: count, Height: 1}.Intersect(p.clip)
	if !cell.Empty() {
		p.ink = p.ink.Union(cell)
	}
}
