package main

import (
	"math"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// barKind selects one of the progress bar styles.
type barKind int

const (
	barBraille barKind = iota
	barClaude
	barBlock
	barShade
	barLine
	barPacman
)

// barNames pairs each style with the label shown above it.
var barNames = [...]string{
	barBraille: "braille",
	barClaude:  "claude",
	barBlock:   "block",
	barShade:   "shade",
	barLine:    "line",
	barPacman:  "pacman",
}

// barColors is the accent color of each style.
var barColors = [...]ranch.Color{
	barBraille: ranch.ColorBrightCyan,
	barClaude:  ranch.ColorHex("#D97757"),
	barBlock:   ranch.ColorGreen,
	barShade:   ranch.ColorYellow,
	barLine:    ranch.ColorCyan,
	barPacman:  ranch.ColorBrightYellow,
}

// claudeEighths are the partial block glyphs used by the claude style.
var claudeEighths = [...]rune{' ', '▏', '▎', '▍', '▌', '▋', '▊', '▉', '█'}

// barView paints one progress bar, one row tall. fraction is 0 to 1.
type barView struct {
	kind     barKind
	width    int
	fraction float64
	forward  bool
	tick     int
}

// Measure implements element.Element.
func (b barView) Measure(c element.Constraints) element.Size {
	width := max(b.width, 1)
	if c.MaxWidth > 0 {
		width = min(width, c.MaxWidth)
	}
	return element.Size{Width: width, Height: 1}
}

// Paint implements element.Element.
func (b barView) Paint(p *element.Painter) {
	width := p.Size().Width
	if width <= 0 {
		return
	}
	fraction := math.Max(0, math.Min(b.fraction, 1))
	color := barColors[b.kind]
	filled := style.Style{Fg: color}
	empty := style.Style{Fg: style.Default, Attrs: style.Dim}
	switch b.kind {
	case barBraille:
		cut := int(fraction * float64(width))
		for x := 0; x < width; x++ {
			ch, st := '⣀', empty
			if x < cut {
				ch, st = '⣿', filled
			}
			p.Set(x, 0, ch, st)
		}
	case barClaude:
		exact := fraction * float64(width)
		full := min(int(exact), width)
		for x := 0; x < width; x++ {
			switch {
			case x < full:
				p.Set(x, 0, '█', filled)
			case x == full:
				part := int(math.Round((exact - float64(full)) * 8))
				part = min(max(part, 0), 8)
				if part == 0 {
					p.Set(x, 0, '░', empty)
				} else {
					p.Set(x, 0, claudeEighths[part], filled)
				}
			default:
				p.Set(x, 0, '░', empty)
			}
		}
	case barBlock:
		cut := int(fraction * float64(width))
		for x := 0; x < width; x++ {
			ch, st := '░', empty
			if x < cut {
				ch, st = '█', filled
			}
			p.Set(x, 0, ch, st)
		}
	case barShade:
		cut := int(fraction * float64(width))
		for x := 0; x < width; x++ {
			ch, st := '░', empty
			if x < cut {
				ch, st = '▓', filled
			}
			p.Set(x, 0, ch, st)
		}
	case barLine:
		cut := int(fraction * float64(width))
		for x := 0; x < width; x++ {
			ch, st := '─', empty
			if x < cut {
				ch, st = '━', filled
			}
			p.Set(x, 0, ch, st)
		}
	case barPacman:
		head := int(fraction * float64(width-1))
		head = min(max(head, 0), width-1)
		face := 'ᗧ'
		if !b.forward {
			face = 'ᗤ'
		}
		for x := 0; x < width; x++ {
			switch {
			case x == head:
				p.Set(x, 0, face, filled)
			case x > head:
				p.Set(x, 0, '•', style.Style{Fg: style.Default, Attrs: style.Dim})
			default:
				p.Set(x, 0, ' ', style.Style{})
			}
		}
	}
	_ = b.tick
}
