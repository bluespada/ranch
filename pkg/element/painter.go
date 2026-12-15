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
	rect  Rect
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
	return &Painter{frame: frame, rect: rect, clip: rect, env: env}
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
// Rect{Width: w, Height: h}. The child is clipped to the parent rect.
func (p *Painter) Child(child Element, rect Rect) {
	absolute := Rect{
		X:      p.rect.X + rect.X,
		Y:      p.rect.Y + rect.Y,
		Width:  rect.Width,
		Height: rect.Height,
	}.Intersect(p.rect)
	env := Env{
		Terminal: p.env.Terminal,
		Element:  absolute.Size(),
		Parent:   p.rect.Size(),
		Graphics: p.env.Graphics,
		layout:   p.env.layout,
		clock:    p.env.clock,
	}
	sub := &Painter{frame: p.frame, rect: absolute, clip: absolute.Intersect(p.clip), env: env, overlay: p.overlay}
	child.Paint(sub)
	p.children = append(p.children, Node{
		Element:  child,
		Rect:     absolute,
		Ink:      sub.ink,
		Env:      env,
		Children: sub.children,
	})
}

// ChildClipped paints child into rect and writes only the cells inside clip, both
// relative to this painter. The child is laid out at the full size of rect, so a
// scroll view can give its content its whole height while showing one window of it:
// the painter clips cells rather than shrinking the rect the child measures.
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
	env := Env{
		Terminal: p.env.Terminal,
		Element:  absolute.Size(),
		Parent:   p.rect.Size(),
		Graphics: p.env.Graphics,
		layout:   p.env.layout,
		clock:    p.env.clock,
	}
	sub := &Painter{frame: p.frame, rect: absolute, clip: clipAbsolute, env: env, overlay: p.overlay}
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
	appearance := applyOverlay(st, p.overlay)
	if frame, ok := p.frame.(clusterFrame); ok {
		frame.SetCluster(absX, absY, r, marks, appearance)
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
// A wide rune that does not fit before the right edge is dropped whole.
func (p *Painter) Text(x, y int, s string, st style.Style) {
	if y < 0 || y >= p.rect.Height || x >= p.rect.Width {
		return
	}
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			i++
			if c < 0x20 || c == 0x7F {
				continue
			}
			if x >= 0 && x+1 <= p.rect.Width {
				p.setWidth(x, y, rune(c), 1, st)
			}
			x++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		width := runeWidth(r)
		if width == 0 {
			continue
		}
		if x >= 0 && x+width <= p.rect.Width {
			p.setWidth(x, y, r, width, st)
		}
		x += width
	}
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
