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

// PasteContext is the input to InputPasteHandler. Text is sanitized, Value
// is the value before the paste, and Cursor is where the paste lands. Files
// holds the paths the payload named when it was a file paste or a drop.
type PasteContext struct {
	Text   string
	Value  string
	Cursor InputCursor
	Files  []pkginput.PasteFile
}

// InputPasteHandler transforms pasted text for one Input. The returned text
// still passes the field rules. A non-nil error falls back to the default.
type InputPasteHandler func(paste PasteContext) (string, error)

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

// nativeCursorSink records the caret cell of a focused Input that asked for the
// terminal's own cursor instead of a painted cursor cell.
type nativeCursorSink interface {
	SetNativeCursor(rect Rect)
}

// reportNativeCursor records the caret cell for the engine to place the
// terminal cursor at. It reports false when the frame cannot hold a native
// cursor, so the caller paints the cursor cell instead.
func (i Input) reportNativeCursor(p *Painter, x, row int) bool {
	sink, ok := p.Advanced().Frame().(nativeCursorSink)
	if !ok {
		return false
	}
	rect := Rect{X: p.Rect().X + x, Y: p.Rect().Y + row, Width: 1, Height: 1}
	if rect.Intersect(p.ClipRect()) == rect {
		sink.SetNativeCursor(rect)
	}
	return true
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
	// PasteHandler transforms bracketed paste before it is inserted. Nil
	// inserts the sanitized paste as-is.
	PasteHandler InputPasteHandler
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
	if i.Style.CursorNative && i.reportNativeCursor(p, offset, 0) {
		return
	}
	if r, marks, ok := runeAtCell(i.Placeholder, 0); ok {
		p.Advanced().SetCluster(offset, 0, r, marks, i.cursorStyle(base))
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
		i.paintValueText(p, offset, 0, view.text, textStyle)
	}
	if !i.Focused {
		return
	}
	i.paintCursorAt(p, offset, 0, view, i.cursorBase(view.text, view.cursorCol, textStyle))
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
			i.paintValueText(p, offset, row, view.text, textStyle)
		}
		if onCursorLine && i.Focused {
			i.paintCursorAt(p, offset, row, view, i.cursorBase(view.text, view.cursorCol, textStyle))
		}
	}
}

// paintValueText draws one displayed line with the highlight runs merged over
// the value style. A nil Highlight paints the line with base.
func (i Input) paintValueText(p *Painter, x, row int, line string, base style.Style) {
	if i.Style.Highlight == nil {
		p.Text(x, row, line, base)
		return
	}
	for _, span := range i.Style.Highlight(line) {
		if span.Text == "" {
			continue
		}
		merged := base
		mergeStyle(&merged, span.Style.appearance())
		p.Text(x, row, span.Text, merged)
		x += StringWidth(span.Text)
	}
}

// cursorBase returns base merged with the highlight run covering cell col on
// line, so a painted cursor cell keeps the token's colors and attributes.
func (i Input) cursorBase(line string, col int, base style.Style) style.Style {
	if i.Style.Highlight == nil {
		return base
	}
	x := 0
	for _, span := range i.Style.Highlight(line) {
		width := StringWidth(span.Text)
		if col >= x && col < x+width {
			merged := base
			mergeStyle(&merged, span.Style.appearance())
			return merged
		}
		x += width
	}
	return base
}

func (i Input) paintCursorAt(p *Painter, offset, row int, view inputLineView, base style.Style) {
	x := offset + view.cursorCol
	if i.Style.CursorNative && i.reportNativeCursor(p, x, row) {
		return
	}
	if r, marks, ok := runeAtCell(view.text, view.cursorCol); ok {
		p.Advanced().SetCluster(x, row, r, marks, i.cursorStyle(base))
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
	clusters := newClusterLine(line)
	count := clusters.count()
	cur := clusters.cursorBoundary(cursor)
	lineWidth := clusters.cols[count]
	cursorAtEnd := cursor == n
	slot := 0
	if reserve && cursorAtEnd {
		slot = 1
	}
	if lineWidth+slot <= width {
		return inputLineView{text: line, cursorCol: clusters.cols[cur]}
	}
	if width <= 0 {
		return inputLineView{}
	}
	const ellipsis = "..."
	const ellipsisWidth = 3

	prefixEnd := func(budget int) int {
		b := 0
		for b < count && clusters.cols[b+1] <= budget {
			b++
		}
		return b
	}
	suffixStart := func(budget int) int {
		a := count
		for a > 0 && lineWidth-clusters.cols[a-1] <= budget {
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
					text:      ellipsis + string(runes[clusters.bounds[a]:]),
					cursorCol: ellipsisWidth + lineWidth - clusters.cols[a],
				}
			}
			return inputLineView{text: line, cursorCol: lineWidth}
		}
		budget = max(width-slot, 0)
		a := suffixStart(budget)
		return inputLineView{text: string(runes[clusters.bounds[a]:]), cursorCol: lineWidth - clusters.cols[a]}
	}

	budget := width - ellipsisWidth
	if budget > 0 {
		b := prefixEnd(budget)
		if clusters.bounds[b] > cursor {
			return inputLineView{
				text:      string(runes[:clusters.bounds[b]]) + ellipsis,
				cursorCol: clusters.cols[cur],
			}
		}
		a := suffixStart(budget)
		if clusters.bounds[a] <= cursor {
			return inputLineView{
				text:      ellipsis + string(runes[clusters.bounds[a]:]),
				cursorCol: ellipsisWidth + clusters.cols[cur] - clusters.cols[a],
			}
		}
	}

	budget = width - 2*ellipsisWidth
	if budget > 0 {
		target := clusters.cols[cur] - budget/2
		a := 0
		for a < count && clusters.bounds[a] < cursor && clusters.cols[a+1] <= target {
			a++
		}
		b := a
		for b < count && clusters.cols[b+1]-clusters.cols[a] <= budget {
			b++
		}
		if clusters.bounds[b] <= cursor {
			a = clusters.floorBoundary(cursor)
			b = min(a+1, count)
			for a > 0 && clusters.cols[b]-clusters.cols[a-1] <= budget {
				a--
			}
			for b < count && clusters.cols[b+1]-clusters.cols[a] <= budget {
				b++
			}
		}
		if clusters.bounds[a] <= cursor && cursor < clusters.bounds[b] && clusters.cols[b]-clusters.cols[a] <= budget {
			var visible strings.Builder
			col := 0
			if a > 0 {
				visible.WriteString(ellipsis)
				col += ellipsisWidth
			}
			col += clusters.cols[cur] - clusters.cols[a]
			visible.WriteString(string(runes[clusters.bounds[a]:clusters.bounds[b]]))
			if b < count {
				visible.WriteString(ellipsis)
			}
			return inputLineView{text: visible.String(), cursorCol: col}
		}
	}

	a, b := inputVisibleSpan(clusters, cursor, width)
	return inputLineView{
		text:      string(runes[clusters.bounds[a]:clusters.bounds[b]]),
		cursorCol: clusters.cols[cur] - clusters.cols[a],
	}
}

// clusterLine maps rune offsets to cell columns at grapheme cluster boundaries.
type clusterLine struct {
	bounds []int
	cols   []int
}

func newClusterLine(line string) clusterLine {
	clusters := clusterLine{
		bounds: make([]int, 1, len(line)+1),
		cols:   make([]int, 1, len(line)+1),
	}
	runeIdx, col := 0, 0
	for i := 0; i < len(line); {
		cluster, rest, w := nextCluster(line[i:])
		i = len(line) - len(rest)
		runeIdx += utf8.RuneCountInString(cluster)
		col += w
		clusters.bounds = append(clusters.bounds, runeIdx)
		clusters.cols = append(clusters.cols, col)
	}
	return clusters
}

func (c clusterLine) count() int {
	return len(c.bounds) - 1
}

// cursorBoundary returns the first boundary at or after rune offset cursor.
func (c clusterLine) cursorBoundary(cursor int) int {
	b := 0
	for b < c.count() && c.bounds[b] < cursor {
		b++
	}
	return b
}

// floorBoundary returns the last boundary at or before rune offset cursor.
func (c clusterLine) floorBoundary(cursor int) int {
	b := c.cursorBoundary(cursor)
	if c.bounds[b] > cursor {
		b--
	}
	return b
}

// inputVisibleSpan reports the widest cluster range around cursor that fits in
// width cells.
func inputVisibleSpan(clusters clusterLine, cursor, width int) (int, int) {
	count := clusters.count()
	a := clusters.floorBoundary(cursor)
	b := min(a+1, count)
	for {
		grew := false
		if a > 0 && clusters.cols[b]-clusters.cols[a-1] <= width {
			a--
			grew = true
		}
		if b < count && clusters.cols[b+1]-clusters.cols[a] <= width {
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

// runeAtCell reports the base rune and marks of the cluster that starts at cell
// target in s.
func runeAtCell(s string, target int) (rune, string, bool) {
	x := 0
	for i := 0; i < len(s); {
		cluster, rest, width := nextCluster(s[i:])
		i = len(s) - len(rest)
		if width == 0 {
			continue
		}
		if x == target {
			r, size := utf8.DecodeRuneInString(cluster)
			return r, cluster[size:], true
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
	if c.Y < 0 {
		c = InputCursor{}
	}
	line := 0
	start := 0
	for i := 0; i <= len(value); i++ {
		if i != len(value) && value[i] != '\n' {
			continue
		}
		if line == c.Y {
			c.X = min(max(c.X, 0), utf8.RuneCountInString(value[start:i]))
			return c
		}
		if i == len(value) {
			break
		}
		line++
		start = i + 1
	}
	last := len(value)
	for last > 0 && value[last-1] != '\n' {
		last--
	}
	return InputCursor{X: utf8.RuneCountInString(value[last:]), Y: line}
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
