package main

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// blockKind names the Markdown block a line group represents.
type blockKind uint8

const (
	blockParagraph blockKind = iota
	blockHeading
	blockCode
	blockList
	blockQuote
	blockRule
	blockTable
)

// listItem is one bullet or numbered item.
type listItem struct {
	marker string
	text   string
}

// tableData is a parsed pipe table.
type tableData struct {
	header []string
	rows   [][]string
}

// block is one parsed Markdown block.
type block struct {
	kind  blockKind
	level int
	text  string
	lang  string
	lines []string
	items []listItem
	table tableData
}

// parseMarkdown splits source into blocks. It is a small manual parser: enough
// for headings, paragraphs, lists, quotes, rules, fenced code, and pipe tables.
func parseMarkdown(source string) []block {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	lines := strings.Split(source, "\n")
	var blocks []block
	for i := 0; i < len(lines); {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			i++
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence := trimmed[:3]
			lang := strings.TrimSpace(trimmed[3:])
			i++
			var code []string
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence) {
				code = append(code, lines[i])
				i++
			}
			if i < len(lines) {
				i++
			}
			blocks = append(blocks, block{kind: blockCode, lang: lang, lines: code})
			continue
		}
		if level, text, ok := headingLine(trimmed); ok {
			blocks = append(blocks, block{kind: blockHeading, level: level, text: text})
			i++
			continue
		}
		if isRule(trimmed) {
			blocks = append(blocks, block{kind: blockRule})
			i++
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			var quote []string
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if !strings.HasPrefix(t, ">") {
					break
				}
				q := strings.TrimPrefix(t, ">")
				q = strings.TrimPrefix(q, " ")
				quote = append(quote, q)
				i++
			}
			blocks = append(blocks, block{kind: blockQuote, lines: quote})
			continue
		}
		if i+1 < len(lines) && isTableRow(line) && isTableSeparator(lines[i+1]) {
			header := splitTableRow(line)
			i += 2
			var rows [][]string
			for i < len(lines) && strings.TrimSpace(lines[i]) != "" && isTableRow(lines[i]) {
				rows = append(rows, splitTableRow(lines[i]))
				i++
			}
			blocks = append(blocks, block{kind: blockTable, table: tableData{header: header, rows: rows}})
			continue
		}
		if _, _, ok := listLine(trimmed); ok {
			var items []listItem
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				marker, text, ok := listLine(t)
				if !ok {
					break
				}
				items = append(items, listItem{marker: marker, text: text})
				i++
			}
			blocks = append(blocks, block{kind: blockList, items: items})
			continue
		}
		var para []string
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			if len(para) > 0 && startsBlock(lines, i) {
				break
			}
			para = append(para, strings.TrimSpace(lines[i]))
			i++
		}
		blocks = append(blocks, block{kind: blockParagraph, text: strings.Join(para, " ")})
	}
	return blocks
}

// startsBlock reports whether line i begins a non-paragraph block.
func startsBlock(lines []string, i int) bool {
	t := strings.TrimSpace(lines[i])
	if _, _, ok := headingLine(t); ok {
		return true
	}
	if _, _, ok := listLine(t); ok {
		return true
	}
	if strings.HasPrefix(t, ">") || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") || isRule(t) {
		return true
	}
	if i+1 < len(lines) && isTableRow(t) && isTableSeparator(lines[i+1]) {
		return true
	}
	return false
}

// headingLine parses "# Title" style headings.
func headingLine(t string) (int, string, bool) {
	n := 0
	for n < len(t) && t[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || n >= len(t) || (t[n] != ' ' && t[n] != '\t') {
		return 0, "", false
	}
	return n, strings.TrimSpace(t[n:]), true
}

// isRule reports whether t is a horizontal rule of three or more markers.
func isRule(t string) bool {
	if len(t) < 3 {
		return false
	}
	marker := t[0]
	if marker != '-' && marker != '*' && marker != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(t); i++ {
		if t[i] == ' ' || t[i] == '\t' {
			continue
		}
		if t[i] != marker {
			return false
		}
		count++
	}
	return count >= 3
}

// listLine parses a bullet or numbered list item.
func listLine(t string) (marker, text string, ok bool) {
	for _, prefix := range []string{"- ", "* ", "+ "} {
		if strings.HasPrefix(t, prefix) {
			return "•", strings.TrimSpace(t[len(prefix):]), true
		}
	}
	j := 0
	for j < len(t) && t[j] >= '0' && t[j] <= '9' {
		j++
	}
	if j > 0 && j+1 < len(t) && t[j] == '.' && t[j+1] == ' ' {
		return t[:j+1], strings.TrimSpace(t[j+2:]), true
	}
	return "", "", false
}

// isTableRow reports whether line looks like a pipe table row.
func isTableRow(line string) bool {
	return strings.Contains(line, "|")
}

// isTableSeparator reports whether line is the | --- | --- | row.
func isTableSeparator(line string) bool {
	if !strings.Contains(line, "-") || !strings.Contains(line, "|") {
		return false
	}
	for _, r := range line {
		if r != '|' && r != '-' && r != ':' && r != ' ' && r != '\t' {
			return false
		}
	}
	return true
}

// splitTableRow splits a pipe row and trims each cell.
func splitTableRow(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	parts := strings.Split(t, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// span is a run of text with one cell style.
type span struct {
	text  string
	style style.Style
}

// mdLine is one output row of the rendered Markdown.
type mdLine struct {
	spans []span
	bg    style.Color
}

// Appearance shared by block styles.
var (
	styleHeading1 = style.Style{Fg: style.BrightCyan, Attrs: style.Bold}
	styleHeading2 = style.Style{Fg: style.BrightBlue, Attrs: style.Bold}
	styleHeading3 = style.Style{Fg: style.BrightMagenta, Attrs: style.Bold}
	styleCode     = style.Style{Fg: style.BrightWhite, Bg: style.Hex(0x1E232C)}
	styleCodeBg   = style.Hex(0x1E232C)
	styleQuote    = style.Style{Fg: style.BrightBlack, Attrs: style.Dim}
	styleRule     = style.Style{Fg: style.BrightBlack, Attrs: style.Dim}
	styleBullet   = style.Style{Fg: style.BrightCyan}
	styleTable    = style.Style{Fg: style.BrightBlack, Attrs: style.Dim}
	styleTH       = style.Style{Fg: style.BrightWhite, Attrs: style.Bold}
)

// parseInline turns bold, italic, inline code, and links into styled spans.
func parseInline(source string, base style.Style) []span {
	var spans []span
	var buf strings.Builder
	flush := func() {
		if buf.Len() == 0 {
			return
		}
		text := buf.String()
		buf.Reset()
		if len(spans) > 0 && spans[len(spans)-1].style == base {
			spans[len(spans)-1].text += text
			return
		}
		spans = append(spans, span{text: text, style: base})
	}
	for i := 0; i < len(source); {
		rest := source[i:]
		switch {
		case strings.HasPrefix(rest, "**"):
			if end := strings.Index(rest[2:], "**"); end >= 0 {
				flush()
				spans = append(spans, parseInline(rest[2:2+end], withAttr(base, style.Bold))...)
				i += 2 + end + 2
				continue
			}
		case strings.HasPrefix(rest, "`"):
			if end := strings.Index(rest[1:], "`"); end >= 0 {
				flush()
				code := base
				code.Fg = style.BrightYellow
				spans = append(spans, span{text: rest[1 : 1+end], style: code})
				i += 1 + end + 1
				continue
			}
		case strings.HasPrefix(rest, "*"):
			if end := strings.Index(rest[1:], "*"); end > 0 {
				flush()
				spans = append(spans, parseInline(rest[1:1+end], withAttr(base, style.Italic))...)
				i += 1 + end + 1
				continue
			}
		case strings.HasPrefix(rest, "["):
			if mid := strings.Index(rest, "]("); mid > 1 {
				if end := strings.Index(rest[mid+2:], ")"); end >= 0 {
					flush()
					link := base
					link.Fg = style.BrightBlue
					link.Attrs |= style.Underline
					link.Link = rest[mid+2 : mid+2+end]
					spans = append(spans, parseInline(rest[1:mid], link)...)
					i += mid + 2 + end + 1
					continue
				}
			}
		}
		r, size := utf8.DecodeRuneInString(rest)
		buf.WriteRune(r)
		i += size
	}
	flush()
	return spans
}

// withAttr returns st with attr added.
func withAttr(st style.Style, attr style.Attrs) style.Style {
	st.Attrs |= attr
	return st
}

// headingStyle returns the style of a heading level.
func headingStyle(level int) style.Style {
	switch {
	case level == 1:
		return styleHeading1
	case level == 2:
		return styleHeading2
	default:
		return styleHeading3
	}
}

// spansWidth reports the display width of spans.
func spansWidth(spans []span) int {
	width := 0
	for _, s := range spans {
		width += ranch.StringWidth(s.text)
	}
	return width
}

// splitWords splits spans into words, dropping whitespace separators.
func splitWords(spans []span) [][]span {
	var words [][]span
	var current []span
	add := func(text string, st style.Style) {
		if text == "" {
			return
		}
		if len(current) > 0 && current[len(current)-1].style == st {
			current[len(current)-1].text += text
			return
		}
		current = append(current, span{text: text, style: st})
	}
	flush := func() {
		if len(current) > 0 {
			words = append(words, current)
			current = nil
		}
	}
	for _, sp := range spans {
		start := 0
		for i, r := range sp.text {
			if !unicode.IsSpace(r) {
				continue
			}
			add(sp.text[start:i], sp.style)
			flush()
			start = i + utf8.RuneLen(r)
		}
		add(sp.text[start:], sp.style)
	}
	flush()
	return words
}

// wrapSpans wraps styled spans to width, breaking between words and splitting
// a word wider than width across lines.
func wrapSpans(spans []span, width int) [][]span {
	words := splitWords(spans)
	if len(words) == 0 {
		return [][]span{nil}
	}
	if width <= 0 {
		var line []span
		for i, word := range words {
			if i > 0 {
				line = append(line, span{text: " "})
			}
			line = append(line, word...)
		}
		return [][]span{line}
	}
	var lines [][]span
	var line []span
	lineWidth := 0
	for _, word := range words {
		wordWidth := spansWidth(word)
		if lineWidth > 0 && lineWidth+1+wordWidth > width {
			lines = append(lines, line)
			line = nil
			lineWidth = 0
		}
		if lineWidth > 0 {
			line = append(line, span{text: " "})
			lineWidth++
		}
		if wordWidth > width {
			chunks := splitSpansByWidth(word, width)
			for i, chunk := range chunks {
				if i == len(chunks)-1 {
					line = append(line, chunk...)
					lineWidth += spansWidth(chunk)
					continue
				}
				lines = append(lines, chunk)
			}
			continue
		}
		line = append(line, word...)
		lineWidth += wordWidth
	}
	if len(line) > 0 || len(lines) == 0 {
		lines = append(lines, line)
	}
	return lines
}

// splitSpansByWidth hard-wraps one word at width cells.
func splitSpansByWidth(spans []span, width int) [][]span {
	if width <= 0 {
		return [][]span{spans}
	}
	var chunks [][]span
	var current []span
	used := 0
	add := func(text string, st style.Style) {
		if text == "" {
			return
		}
		if len(current) > 0 && current[len(current)-1].style == st {
			current[len(current)-1].text += text
			return
		}
		current = append(current, span{text: text, style: st})
	}
	flush := func() {
		if len(current) > 0 {
			chunks = append(chunks, current)
			current = nil
			used = 0
		}
	}
	for _, sp := range spans {
		for _, r := range sp.text {
			rw := element.RuneWidth(r)
			if rw == 0 {
				add(string(r), sp.style)
				continue
			}
			if used+rw > width && used > 0 {
				flush()
			}
			add(string(r), sp.style)
			used += rw
		}
	}
	flush()
	if len(chunks) == 0 {
		chunks = append(chunks, nil)
	}
	return chunks
}

// clipSpans truncates spans to width cells.
func clipSpans(spans []span, width int) []span {
	if width <= 0 {
		return nil
	}
	var out []span
	used := 0
	for _, sp := range spans {
		var b strings.Builder
		stop := false
		for _, r := range sp.text {
			rw := element.RuneWidth(r)
			if rw == 0 {
				b.WriteRune(r)
				continue
			}
			if used+rw > width {
				stop = true
				break
			}
			b.WriteRune(r)
			used += rw
		}
		if b.Len() > 0 {
			out = append(out, span{text: b.String(), style: sp.style})
		}
		if stop {
			break
		}
	}
	return out
}

// hardWrap breaks a code line at width cells without collapsing spaces.
func hardWrap(s string, width int) []string {
	if width <= 0 {
		return []string{s}
	}
	var chunks []string
	var b strings.Builder
	used := 0
	for _, r := range s {
		rw := element.RuneWidth(r)
		if rw == 0 {
			b.WriteRune(r)
			continue
		}
		if used+rw > width && used > 0 {
			chunks = append(chunks, b.String())
			b.Reset()
			used = 0
		}
		b.WriteRune(r)
		used += rw
	}
	chunks = append(chunks, b.String())
	return chunks
}

// layoutMarkdown lays blocks out into styled rows at width.
func layoutMarkdown(blocks []block, width int) []mdLine {
	var lines []mdLine
	for i, b := range blocks {
		if i > 0 {
			lines = append(lines, mdLine{})
		}
		lines = append(lines, layoutBlock(b, width)...)
	}
	return lines
}

// layoutBlock lays one block out into styled rows.
func layoutBlock(b block, width int) []mdLine {
	switch b.kind {
	case blockHeading:
		return linesFromSpans(wrapSpans(parseInline(b.text, headingStyle(b.level)), width))
	case blockParagraph:
		return linesFromSpans(wrapSpans(parseInline(b.text, style.Style{}), width))
	case blockQuote:
		innerWidth := width
		if width > 0 {
			innerWidth = max(width-2, 1)
		}
		inner := wrapSpans(parseInline(strings.Join(b.lines, " "), styleQuote), innerWidth)
		var out []mdLine
		for _, line := range inner {
			spans := []span{{text: "│ ", style: styleBullet}}
			spans = append(spans, line...)
			out = append(out, mdLine{spans: spans})
		}
		return out
	case blockList:
		return layoutList(b.items, width)
	case blockRule:
		count := width
		if count <= 0 {
			count = 40
		}
		return []mdLine{{spans: []span{{text: strings.Repeat("─", count), style: styleRule}}}}
	case blockCode:
		return layoutCode(b.lines, width)
	case blockTable:
		return layoutTable(b.table, width)
	}
	return nil
}

// linesFromSpans converts wrapped span lines into output rows.
func linesFromSpans(lines [][]span) []mdLine {
	out := make([]mdLine, len(lines))
	for i, line := range lines {
		out[i] = mdLine{spans: line}
	}
	return out
}

// layoutList lays out a bullet or numbered list.
func layoutList(items []listItem, width int) []mdLine {
	markerWidth := 0
	for _, item := range items {
		markerWidth = max(markerWidth, ranch.StringWidth(item.marker))
	}
	indent := markerWidth + 1
	var out []mdLine
	for _, item := range items {
		innerWidth := width
		if width > 0 {
			innerWidth = max(width-indent, 1)
		}
		wrapped := wrapSpans(parseInline(item.text, style.Style{}), innerWidth)
		for i, line := range wrapped {
			var spans []span
			if i == 0 {
				pad := strings.Repeat(" ", max(indent-1-ranch.StringWidth(item.marker), 0))
				spans = append(spans, span{text: item.marker + pad + " ", style: styleBullet})
			} else {
				spans = append(spans, span{text: strings.Repeat(" ", indent)})
			}
			spans = append(spans, line...)
			out = append(out, mdLine{spans: spans})
		}
	}
	return out
}

// layoutCode lays out fenced code, preserving spaces and filling the row with
// the code background.
func layoutCode(lines []string, width int) []mdLine {
	var out []mdLine
	for _, line := range lines {
		for _, chunk := range hardWrap(line, width) {
			out = append(out, mdLine{
				spans: []span{{text: chunk, style: styleCode}},
				bg:    styleCodeBg,
			})
		}
	}
	if len(out) == 0 {
		out = append(out, mdLine{bg: styleCodeBg})
	}
	return out
}

// cellWidth reports the visible width of a table cell.
func cellWidth(source string) int {
	return spansWidth(parseInline(source, style.Style{}))
}

// padCells pads a row to cols cells.
func padCells(cells []string, cols int) []string {
	if len(cells) >= cols {
		return cells
	}
	padded := make([]string, cols)
	copy(padded, cells)
	return padded
}

// layoutTable lays out a pipe table with box drawing borders.
func layoutTable(t tableData, width int) []mdLine {
	cols := len(t.header)
	for _, row := range t.rows {
		cols = max(cols, len(row))
	}
	if cols == 0 {
		return nil
	}
	header := padCells(t.header, cols)
	rows := make([][]string, len(t.rows))
	for i, row := range t.rows {
		rows[i] = padCells(row, cols)
	}
	widths := make([]int, cols)
	for c := 0; c < cols; c++ {
		widths[c] = max(cellWidth(header[c]), 1)
		for _, row := range rows {
			widths[c] = max(widths[c], cellWidth(row[c]))
		}
		widths[c] = min(widths[c], 24)
	}
	total := 3*cols + 1
	for _, w := range widths {
		total += w
	}
	for width > 0 && total > width {
		widest := -1
		for c, w := range widths {
			if w > 1 && (widest == -1 || w > widths[widest]) {
				widest = c
			}
		}
		if widest == -1 {
			break
		}
		widths[widest]--
		total--
	}
	border := func(left, mid, right string) mdLine {
		var b strings.Builder
		b.WriteString(left)
		for c, w := range widths {
			if c > 0 {
				b.WriteString(mid)
			}
			b.WriteString(strings.Repeat("─", w+2))
		}
		b.WriteString(right)
		return mdLine{spans: []span{{text: b.String(), style: styleTable}}}
	}
	out := []mdLine{
		border("┌", "┬", "┐"),
		tableRow(header, widths, true),
		border("├", "┼", "┤"),
	}
	for _, row := range rows {
		out = append(out, tableRow(row, widths, false))
	}
	out = append(out, border("└", "┴", "┘"))
	return out
}

// tableRow renders one table row with padded cells.
func tableRow(cells []string, widths []int, header bool) mdLine {
	base := style.Style{}
	if header {
		base = styleTH
	}
	spans := []span{{text: "│ ", style: styleTable}}
	for c, cell := range cells {
		cellSpans := clipSpans(parseInline(cell, base), widths[c])
		spans = append(spans, cellSpans...)
		if pad := widths[c] - spansWidth(cellSpans); pad > 0 {
			spans = append(spans, span{text: strings.Repeat(" ", pad), style: base})
		}
		if c == len(cells)-1 {
			spans = append(spans, span{text: " │", style: styleTable})
		} else {
			spans = append(spans, span{text: " │ ", style: styleTable})
		}
	}
	return mdLine{spans: spans}
}

// markdownContent is one parsed snapshot of the revealed source plus the
// layouts prepared for the widths the current terminal can ask for.
type markdownContent struct {
	blocks  []block
	mu      sync.RWMutex
	layouts map[int][]mdLine
}

// lines returns the layout for width, reusing the precomputed layout when the
// worker prepared it and computing a fallback only for an unseen width.
func (c *markdownContent) lines(width int) []mdLine {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	lines, ok := c.layouts[width]
	c.mu.RUnlock()
	if ok {
		return lines
	}
	lines = layoutMarkdown(c.blocks, width)
	c.mu.Lock()
	if existing, ok := c.layouts[width]; ok {
		lines = existing
	} else {
		if c.layouts == nil {
			c.layouts = make(map[int][]mdLine)
		}
		c.layouts[width] = lines
	}
	c.mu.Unlock()
	return lines
}

// markdownView is a custom element that draws prepared Markdown lines.
type markdownView struct {
	content *markdownContent
}

// height reports the number of rows the blocks occupy at width.
func (m markdownView) height(width int) int {
	return len(m.content.lines(width))
}

// Measure implements ranch.Element.
func (m markdownView) Measure(c ranch.Constraints) ranch.Size {
	lines := m.content.lines(c.MaxWidth)
	used := 0
	for _, line := range lines {
		used = max(used, spansWidth(line.spans))
	}
	height := len(lines)
	if c.MaxWidth > 0 {
		used = min(used, c.MaxWidth)
	}
	if c.MaxHeight > 0 {
		height = min(height, c.MaxHeight)
	}
	return ranch.Size{Width: used, Height: height}
}

// Paint implements ranch.Element.
func (m markdownView) Paint(p *ranch.Painter) {
	size := p.Size()
	lines := m.content.lines(size.Width)
	for y := 0; y < len(lines) && y < size.Height; y++ {
		line := lines[y]
		if line.bg != style.Default {
			p.Fill(ranch.Rect{X: 0, Y: y, Width: size.Width, Height: 1}, ' ', style.Style{Bg: line.bg})
		}
		x := 0
		for _, sp := range line.spans {
			if x >= size.Width {
				break
			}
			p.Text(x, y, sp.text, sp.style)
			x += ranch.StringWidth(sp.text)
		}
	}
}
