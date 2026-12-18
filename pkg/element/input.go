package element

import (
	"strings"
	"unicode/utf8"

	pkginput "github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/style"
)

// InputCursor is a caret position in an Input value. X is the rune column on
// the line and Y is the zero-based line, counting lines split on '\n'.
type InputCursor struct {
	X int
	Y int
}

// InputCursorEnd reports the caret position at the end of value.
func InputCursorEnd(value string) InputCursor {
	return inputEndCursor(value)
}

// InputCursorHandler overrides built-in cursor movement. It receives the key
// and the current column and line. A nil error moves the cursor to (x, y),
// clamped to the value. A non-nil error leaves the key to built-in handling.
type InputCursorHandler func(key pkginput.Key, x, y int) (int, int, error)

// InputCursorSource reports the engine-owned caret for an Input with a nil
// Cursor. path is the painted node path from the root to the input and value is
// its Value. The boolean reports whether the path owns a default caret; false
// places the caret at the end of value.
type InputCursorSource func(path []int, value string) (InputCursor, bool)

// WithInputCursor returns env with source attached, which supplies the default
// caret to Inputs that do not set Cursor.
func WithInputCursor(env Env, source InputCursorSource) Env {
	env.inputCursor = source
	return env
}

// Input draws text that the application can edit while the input is focused.
//
// Value is controlled. A key press inserts or deletes at the caret, then
// OnChange receives the new value, and the next frame draws whatever Value the
// application returns. With a nil Cursor the engine owns a default caret for
// the focused input, starting at the end of Value, so navigation works without
// extra application state. Set Cursor to an application field to own the caret
// position yourself. The application owns Focused and usually sets it from
// OnClick.
type Input struct {
	// Style is the appearance of the input.
	Style InputStyle
	// Value is the current text. It is drawn as written when ObscureText is off.
	Value string
	// Placeholder is drawn when Value is empty.
	Placeholder string
	// OnChange runs with the whole new value after an edit. It is not called when
	// a key is rejected, such as a letter in a NumberInput.
	OnChange func(value string)
	// OnCursorChange runs after the caret moves, including after an edit that
	// moves it. It runs for both the engine default caret and a controlled
	// Cursor.
	OnCursorChange func(cursor InputCursor)
	// OnClick runs when the user clicks the input.
	OnClick func()
	// Cursor is the caret position. Nil lets the engine own a default caret for
	// the focused input. When non-nil the engine edits at the caret and writes
	// each new position through the pointer.
	Cursor *InputCursor
	// Focused reports whether keys go to this input. The application sets it.
	Focused bool
	// NumberInput accepts only the digits 0 through 9.
	NumberInput bool
	// ObscureText hides the value, for a password field.
	ObscureText bool
	// ObscureLabel is repeated once for every value rune when ObscureText is on.
	// An empty label uses "*".
	ObscureLabel string
}

// Measure implements Element. The width is the widest line and the placeholder
// plus one cell for the cursor, clipped to the parent's width. The height is
// one row for a single-line input and the visible line count, bounded by
// MaxLine and the parent's height, for a multi-line input.
func (i Input) Measure(c Constraints) Size {
	if i.Style.InputType == InputTypeMultiLine {
		lines := i.displayLines()
		width := StringWidth(i.Placeholder)
		for _, line := range lines {
			width = max(width, StringWidth(line))
		}
		width = max(width+1, 1)
		if c.MaxWidth > 0 {
			width = min(width, c.MaxWidth)
		}
		height := len(lines)
		if i.Style.MaxLine > 0 {
			height = min(height, i.Style.MaxLine)
		}
		height = max(height, 1)
		if c.MaxHeight > 0 {
			height = min(height, c.MaxHeight)
		}
		return Size{Width: width, Height: height}
	}
	width := max(StringWidth(i.display()), StringWidth(i.Placeholder)) + 1
	width = max(width, 1)
	if c.MaxWidth > 0 {
		width = min(width, c.MaxWidth)
	}
	return Size{Width: width, Height: 1}
}

// Paint implements Element. It fills the rect so a click lands anywhere in the
// input, draws each visible line with an ellipsis on any hidden side, then
// draws the cursor cell when the input is focused.
func (i Input) Paint(p *Painter) {
	size := p.Size()
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	p.Fill(Rect{Width: size.Width, Height: size.Height}, ' ', style.Style{Bg: i.Style.Background})

	if i.Value == "" && i.Placeholder != "" {
		i.paintPlaceholder(p, size)
		return
	}

	lines := i.displayLines()
	originals := strings.Split(i.Value, "\n")
	cursor := i.cursor(p)
	textStyle := style.Style{Fg: i.Style.Color, Bg: i.Style.Background, Attrs: i.Style.Attrs}
	if i.Style.InputType == InputTypeMultiLine {
		i.paintMultiLine(p, size, lines, originals, cursor, textStyle)
		return
	}
	i.paintSingleLine(p, size, lines, originals, cursor, textStyle)
}

// paintPlaceholder draws the placeholder and, when focused, the cursor on its
// first rune.
func (i Input) paintPlaceholder(p *Painter, size Size) {
	base := style.Style{Fg: i.Style.Placeholder, Bg: i.Style.Background}
	offset := i.Style.Alignment.horizontalOffset(StringWidth(i.Placeholder), size.Width)
	p.Text(offset, 0, i.Placeholder, base)
	if !i.Focused {
		return
	}
	for _, r := range i.Placeholder {
		p.Set(offset, 0, r, i.cursorStyle(base))
		return
	}
}

func (i Input) paintSingleLine(p *Painter, size Size, lines, originals []string, cursor InputCursor, textStyle style.Style) {
	line := ""
	original := ""
	if len(lines) > 0 {
		line = lines[0]
	}
	if len(originals) > 0 {
		original = originals[0]
	}
	lineRunes := utf8.RuneCountInString(original)
	cursorX := min(max(cursor.X, 0), lineRunes)
	cursorRune := i.displayCursorIndex(original, cursorX)
	contentWidth := StringWidth(line)
	if i.Focused && cursorRune == utf8.RuneCountInString(line) {
		contentWidth++
	}
	offset := i.Style.Alignment.horizontalOffset(contentWidth, size.Width)
	avail := size.Width - offset
	if avail < 0 {
		avail = 0
	}
	view := inputLineWindow(line, cursorRune, avail, i.Focused)
	if view.text != "" {
		p.Text(offset, 0, view.text, textStyle)
	}
	if !i.Focused {
		return
	}
	i.paintCursorAt(p, offset, 0, view, textStyle)
}

func (i Input) paintMultiLine(p *Painter, size Size, lines, originals []string, cursor InputCursor, textStyle style.Style) {
	total := len(lines)
	top := 0
	if total > size.Height {
		top = cursor.Y - size.Height + 1
		top = min(max(top, 0), total-size.Height)
	}
	for row := 0; row < size.Height; row++ {
		idx := top + row
		if idx >= total {
			break
		}
		line := lines[idx]
		original := originals[idx]
		onCursorLine := idx == cursor.Y
		lineRunes := utf8.RuneCountInString(original)
		cursorX := min(max(cursor.X, 0), lineRunes)
		contentWidth := StringWidth(line)
		if onCursorLine && i.Focused {
			cursorRune := i.displayCursorIndex(original, cursorX)
			if cursorRune == utf8.RuneCountInString(line) {
				contentWidth++
			}
		}
		offset := i.Style.Alignment.horizontalOffset(contentWidth, size.Width)
		avail := max(size.Width-offset, 0)
		var view inputLineView
		if onCursorLine {
			cursorRune := i.displayCursorIndex(original, cursorX)
			view = inputLineWindow(line, cursorRune, avail, i.Focused)
		} else {
			view = inputLineView{text: clipInputLine(line, avail), cursorCol: -1}
		}
		if view.text != "" {
			p.Text(offset, row, view.text, textStyle)
		}
		if onCursorLine && i.Focused {
			i.paintCursorAt(p, offset, row, view, textStyle)
		}
	}
}

func (i Input) paintCursorAt(p *Painter, offset, row int, view inputLineView, base style.Style) {
	x := offset + view.cursorCol
	if r, marks, ok := clusterAtCell(view.text, view.cursorCol); ok {
		p.SetCluster(x, row, r, marks, i.cursorStyle(base))
		return
	}
	p.Set(x, row, ' ', i.cursorStyle(base))
}

// inputLineView is the visible slice of one display line and the column the
// cursor sits at inside it.
type inputLineView struct {
	text      string
	cursorCol int
}

// inputLineWindow reports the visible slice of one display line and the column
// of the cursor inside it. When the cursor is at the end of the line and
// reserve is true, one cell is kept for the cursor itself. A hidden side is
// marked with "...".
func inputLineWindow(line string, cursor, width int, reserve bool) inputLineView {
	runes := []rune(line)
	n := len(runes)
	cursor = min(max(cursor, 0), n)
	starts := make([]int, n+1)
	runePos, bytePos := 0, 0
	for bytePos < len(line) && runePos < n {
		size, width := nextCluster(line[bytePos:])
		if size == 0 {
			break
		}
		count := utf8.RuneCountInString(line[bytePos : bytePos+size])
		for k := 0; k < count && runePos < n; k++ {
			if k == 0 {
				starts[runePos+1] = starts[runePos] + width
			} else {
				starts[runePos+1] = starts[runePos]
			}
			runePos++
		}
		bytePos += size
	}
	for runePos < n {
		starts[runePos+1] = starts[runePos]
		runePos++
	}
	lineWidth := starts[n]
	cursorAtEnd := cursor == n
	slot := 0
	if reserve && cursorAtEnd {
		slot = 1
	}
	if lineWidth+slot <= width {
		return inputLineView{text: line, cursorCol: starts[cursor]}
	}
	if width <= 0 {
		return inputLineView{}
	}
	const ellipsis = "..."
	const ellipsisWidth = 3

	prefixEnd := func(budget int) int {
		b := 0
		for b < n && starts[b+1] <= budget {
			b++
		}
		return b
	}
	suffixStart := func(budget int) int {
		a := n
		for a > 0 && lineWidth-starts[a-1] <= budget {
			a--
		}
		return a
	}

	if cursorAtEnd {
		budget := width - ellipsisWidth - slot
		if budget > 0 {
			a := suffixStart(budget)
			if a > 0 {
				return inputLineView{
					text:      ellipsis + string(runes[a:]),
					cursorCol: ellipsisWidth + lineWidth - starts[a],
				}
			}
			return inputLineView{text: line, cursorCol: lineWidth}
		}
		budget = max(width-slot, 0)
		a := suffixStart(budget)
		return inputLineView{text: string(runes[a:]), cursorCol: lineWidth - starts[a]}
	}

	budget := width - ellipsisWidth
	if budget > 0 {
		b := prefixEnd(budget)
		if b > cursor {
			return inputLineView{
				text:      string(runes[:b]) + ellipsis,
				cursorCol: starts[cursor],
			}
		}
		a := suffixStart(budget)
		if a <= cursor {
			return inputLineView{
				text:      ellipsis + string(runes[a:]),
				cursorCol: ellipsisWidth + starts[cursor] - starts[a],
			}
		}
	}

	budget = width - 2*ellipsisWidth
	if budget > 0 {
		target := starts[cursor] - budget/2
		a := 0
		for a < cursor && starts[a+1] <= target {
			a++
		}
		b := a
		for b < n && starts[b+1]-starts[a] <= budget {
			b++
		}
		if b <= cursor {
			a = cursor
			b = cursor + 1
			for a > 0 && starts[b]-starts[a-1] <= budget {
				a--
			}
			for b < n && starts[b+1]-starts[a] <= budget {
				b++
			}
		}
		if a <= cursor && cursor < b && starts[b]-starts[a] <= budget {
			var visible strings.Builder
			col := 0
			if a > 0 {
				visible.WriteString(ellipsis)
				col += ellipsisWidth
			}
			col += starts[cursor] - starts[a]
			visible.WriteString(string(runes[a:b]))
			if b < n {
				visible.WriteString(ellipsis)
			}
			return inputLineView{text: visible.String(), cursorCol: col}
		}
	}

	a, b := inputVisibleSpan(starts, cursor, width)
	return inputLineView{text: string(runes[a:b]), cursorCol: starts[cursor] - starts[a]}
}

// inputVisibleSpan reports the widest rune range around cursor that fits in
// width cells.
func inputVisibleSpan(starts []int, cursor, width int) (int, int) {
	n := len(starts) - 1
	a := min(max(cursor, 0), n)
	b := min(a+1, n)
	for {
		grew := false
		if a > 0 && starts[b]-starts[a-1] <= width {
			a--
			grew = true
		}
		if b < n && starts[b+1]-starts[a] <= width {
			b++
			grew = true
		}
		if !grew {
			return a, b
		}
	}
}

// clipInputLine trims one line to width cells and marks a hidden right side
// with "...". It is used for lines that do not carry the cursor.
func clipInputLine(line string, width int) string {
	if width <= 0 {
		return ""
	}
	if StringWidth(line) <= width {
		return line
	}
	if width <= 3 {
		return truncateWidth(line, width)
	}
	return truncateWidth(line, width-3) + "..."
}

// clusterAtCell reports the base rune and marks of the cluster that starts at
// cell x in s.
func clusterAtCell(s string, target int) (rune, string, bool) {
	x := 0
	for i := 0; i < len(s); {
		size, width := nextCluster(s[i:])
		if size == 0 {
			break
		}
		cluster := s[i : i+size]
		i += size
		if width == 0 {
			continue
		}
		if x == target {
			r, marks := clusterBase(cluster)
			return r, marks, true
		}
		if x+width > target {
			return 0, "", false
		}
		x += width
	}
	return 0, "", false
}

// displayLines reports the displayed text of each logical line. ObscureText
// replaces every value rune with ObscureLabel while preserving line breaks.
func (i Input) displayLines() []string {
	lines := strings.Split(i.Value, "\n")
	if !i.ObscureText {
		return lines
	}
	label := i.obscureLabel()
	out := make([]string, len(lines))
	for idx, line := range lines {
		var b strings.Builder
		for range line {
			b.WriteString(label)
		}
		out[idx] = b.String()
	}
	return out
}

// display reports the displayed text with its newlines preserved.
func (i Input) display() string {
	if !i.ObscureText {
		return i.Value
	}
	return strings.Join(i.displayLines(), "\n")
}

// obscureLabel reports the label repeated for each hidden value rune.
func (i Input) obscureLabel() string {
	if i.ObscureLabel == "" {
		return "*"
	}
	return i.ObscureLabel
}

// displayCursorIndex reports the rune index in a display line for x, the rune
// column in the matching original line.
func (i Input) displayCursorIndex(original string, x int) int {
	n := utf8.RuneCountInString(original)
	x = min(max(x, 0), n)
	if !i.ObscureText {
		return x
	}
	return x * utf8.RuneCountInString(i.obscureLabel())
}

// cursor reports the caret to draw for i. A non-nil Cursor wins; a focused input
// with a nil Cursor uses the engine default from the painter environment; other
// inputs put the caret at the end of Value.
func (i Input) cursor(p *Painter) InputCursor {
	if i.Cursor != nil {
		return clampInputCursor(i.Value, *i.Cursor)
	}
	if i.Focused && p != nil {
		if cursor, ok := p.defaultInputCursor(i); ok {
			return clampInputCursor(i.Value, cursor)
		}
	}
	return inputEndCursor(i.Value)
}

// defaultInputCursor asks the painter environment for the engine-owned caret.
func (p *Painter) defaultInputCursor(i Input) (InputCursor, bool) {
	if p == nil || p.env.inputCursor == nil || !i.Focused {
		return InputCursor{}, false
	}
	return p.env.inputCursor(p.inputPath(), i.Value)
}

func inputEndCursor(value string) InputCursor {
	y := 0
	lineStart := 0
	for i := 0; i < len(value); i++ {
		if value[i] == '\n' {
			y++
			lineStart = i + 1
		}
	}
	return InputCursor{X: utf8.RuneCountInString(value[lineStart:]), Y: y}
}

func clampInputCursor(value string, c InputCursor) InputCursor {
	lines := 1
	lastStart := 0
	for i := 0; i < len(value); i++ {
		if value[i] == '\n' {
			lines++
			lastStart = i + 1
		}
	}
	if c.Y < 0 {
		c = InputCursor{}
	}
	if c.Y >= lines {
		c.Y = lines - 1
		c.X = utf8.RuneCountInString(value[lastStart:])
	}
	c.X = max(c.X, 0)
	lineStart := lastStart
	if c.Y < lines-1 {
		lineStart = 0
		for i, n := 0, 0; i < len(value); i++ {
			if value[i] == '\n' {
				if n == c.Y {
					lineStart = i + 1
					break
				}
				n++
			}
		}
	}
	if n := utf8.RuneCountInString(value[lineStart:]); c.X > n {
		if c.Y < lines-1 {
			end := lineStart
			for end < len(value) && value[end] != '\n' {
				end++
			}
			n = utf8.RuneCountInString(value[lineStart:end])
		}
		c.X = n
	}
	return c
}

// cursorStyle reports the style of the cursor cell. A cursor color wins; without
// one the cell is reversed.
func (i Input) cursorStyle(base style.Style) style.Style {
	if i.Style.Cursor != style.Default {
		base.Bg = i.Style.Cursor
		return base
	}
	base.Attrs |= style.Reverse
	return base
}
