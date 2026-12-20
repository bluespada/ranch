package element

import (
	"math"
	"strings"

	"github.com/bluespada/ranch/pkg/style"
)

// Span is one styled run of text inside Spans.
type Span struct {
	// Text is the run to draw. A newline starts a new line.
	Text string
	// Style overrides the base style of this run.
	Style TextStyle
}

// Spans draws styled runs of text.
type Spans struct {
	// Lines are the runs to draw, one slice per line when Wrap is false.
	Lines [][]Span
	// Wrap wraps runs to the width it is given instead of clipping them.
	Wrap bool
	// Style is the base appearance of every run.
	Style TextStyle
}

// WrapSpans breaks spans into lines no wider than width cells, keeping grapheme
// clusters whole. Runs are never split mid-cell, so a run that fills a line
// continues on the next one.
func WrapSpans(spans []Span, width int) [][]Span {
	if len(spans) == 0 {
		return nil
	}
	var lines [][]Span
	paragraph := make([]Span, 0, len(spans))
	for _, span := range spans {
		for {
			end := strings.IndexByte(span.Text, '\n')
			if end < 0 {
				if span.Text != "" {
					paragraph = append(paragraph, span)
				}
				break
			}
			if end > 0 {
				paragraph = append(paragraph, Span{Text: span.Text[:end], Style: span.Style})
			}
			lines = append(lines, wrapSpansParagraph(paragraph, width)...)
			paragraph = paragraph[:0]
			span = Span{Text: span.Text[end+1:], Style: span.Style}
		}
	}
	lines = append(lines, wrapSpansParagraph(paragraph, width)...)
	return lines
}

func wrapSpansParagraph(spans []Span, width int) [][]Span {
	if width <= 0 {
		return [][]Span{spanRuns(spans)}
	}
	var lines [][]Span
	line := make([]Span, 0, len(spans))
	var run []byte
	var runStyle TextStyle
	hasRun := false
	used := 0
	flushRun := func() {
		if !hasRun {
			return
		}
		line = append(line, Span{Text: string(run), Style: runStyle})
		run = run[:0]
		hasRun = false
	}
	flush := func() {
		flushRun()
		lines = append(lines, spanRuns(line))
		line = line[:0]
		used = 0
	}
	for _, span := range spans {
		for i := 0; i < len(span.Text); {
			cluster, rest, w := nextCluster(span.Text[i:])
			i = len(span.Text) - len(rest)
			if w == 0 {
				continue
			}
			if used > 0 && used+w > width {
				flush()
			}
			if used+w > width {
				used = w
			} else {
				used += w
			}
			if hasRun && runStyle != span.Style {
				flushRun()
			}
			if !hasRun {
				runStyle = span.Style
				hasRun = true
			}
			run = append(run, cluster...)
		}
	}
	if len(line) > 0 || hasRun || len(lines) == 0 {
		flush()
	}
	return lines
}

func spanRuns(spans []Span) []Span {
	return append([]Span(nil), spans...)
}

func clipSpansLine(spans []Span, width int) []Span {
	if width <= 0 {
		return nil
	}
	if spansLineWidth(spans) <= width {
		return spans
	}
	line := make([]Span, 0, len(spans))
	used := 0
	for _, span := range spans {
		if w := StringWidth(span.Text); used+w <= width {
			line = append(line, span)
			used += w
			continue
		}
		i, end := 0, 0
		for i < len(span.Text) {
			_, rest, w := nextCluster(span.Text[i:])
			i = len(span.Text) - len(rest)
			if w == 0 {
				continue
			}
			if used+w > width {
				break
			}
			used += w
			end = i
		}
		if end > 0 {
			line = append(line, Span{Text: span.Text[:end], Style: span.Style})
		}
		if used >= width {
			break
		}
	}
	return line
}

func spansLineWidth(line []Span) int {
	width := 0
	for _, span := range line {
		width += StringWidth(span.Text)
	}
	return width
}

// Measure implements Element. It reports the widest visible line and the number
// of visible lines.
func (s Spans) Measure(c Constraints) Size {
	lines := s.layout(c.MaxWidth)
	width := 0
	for _, line := range lines {
		width = max(width, spansLineWidth(line))
	}
	if c.MaxWidth > 0 {
		width = min(width, c.MaxWidth)
	}
	height := len(lines)
	if c.MaxHeight > 0 {
		height = min(height, c.MaxHeight)
	}
	return Size{Width: width, Height: height}
}

// Paint implements Element. Lines that do not fit in the rect are dropped.
func (s Spans) Paint(p *Painter) {
	size := p.Size()
	if size.Height <= 0 || size.Width <= 0 {
		return
	}
	lines := s.layout(size.Width)
	base := s.Style.appearance()
	for y, line := range lines {
		if y >= size.Height {
			return
		}
		x := s.Style.Alignment.horizontalOffset(spansLineWidth(line), size.Width)
		for _, span := range line {
			appearance := base
			mergeStyle(&appearance, span.Style.appearance())
			p.Text(x, y, span.Text, appearance)
			x += StringWidth(span.Text)
		}
	}
}

func (s Spans) layout(width int) [][]Span {
	if s.Wrap {
		if width <= 0 {
			width = math.MaxInt
		}
		return WrapSpans(flattenSpans(s.Lines), width)
	}
	if width <= 0 {
		return s.Lines
	}
	needsClip := false
	for _, line := range s.Lines {
		if spansLineWidth(line) > width {
			needsClip = true
			break
		}
	}
	if !needsClip {
		return s.Lines
	}
	lines := make([][]Span, len(s.Lines))
	for i, line := range s.Lines {
		lines[i] = clipSpansLine(line, width)
	}
	return lines
}

func flattenSpans(lines [][]Span) []Span {
	count := 0
	for _, line := range lines {
		count += len(line)
	}
	spans := make([]Span, 0, count+max(len(lines)-1, 0))
	for i, line := range lines {
		if i > 0 {
			style := TextStyle{}
			if previous := lines[i-1]; len(previous) > 0 {
				style = previous[len(previous)-1].Style
			}
			spans = append(spans, Span{Text: "\n", Style: style})
		}
		spans = append(spans, line...)
	}
	return spans
}

func mergeStyle(base *style.Style, over style.Style) {
	if over.Fg != style.Default {
		base.Fg = over.Fg
	}
	if over.Bg != style.Default {
		base.Bg = over.Bg
	}
	if over.Link != "" {
		base.Link = over.Link
	}
	base.Attrs |= over.Attrs
}
