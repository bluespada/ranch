//go:build linux

package main

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/bluespada/ranch/internal/uniprop"
)

const syncEnd = "\x1b[?2026l"

// emuCell is one screen cell. A wide grapheme cluster holds its text in the
// left cell and marks the cell to its right as a continuation.
type emuCell struct {
	text string
	cont bool
}

const (
	emuGround = iota
	emuEsc
	emuCSI
	emuOSC
	emuOSCEsc
	emuString
	emuStringEsc
)

// emulator is the reference screen the harness decodes PTY output into. It
// models the cursor controls the ranch writer emits and segments printable text
// into Unicode grapheme clusters with their monospace width.
type emulator struct {
	width, height int
	cells         []emuCell
	primary       []emuCell
	inAlt         bool
	row, col      int
	wrap          bool
	state         int
	params        []byte
	pending       string
	tailUTF8      []byte
	lastCluster   string
	lastWidth     int
	clears        int
	sync          bool
	syncBuf       []byte
}

func newEmulator(width, height int) *emulator {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	return &emulator{width: width, height: height, cells: make([]emuCell, width*height)}
}

func (e *emulator) resize(width, height int) {
	width, height = max(width, 1), max(height, 1)
	cells := make([]emuCell, width*height)
	for y := 0; y < min(height, e.height); y++ {
		for x := 0; x < min(width, e.width); x++ {
			cells[y*width+x] = e.cells[y*e.width+x]
		}
	}
	e.width, e.height, e.cells = width, height, cells
	e.primary = nil
	e.row = min(max(e.row, 0), height-1)
	e.col = min(max(e.col, 0), width-1)
	e.wrap = false
}

// processSyncBuffer commits a complete synchronized update once its end marker
// is buffered, and leaves a partial one for the next chunk.
func (e *emulator) processSyncBuffer() {
	idx := bytes.Index(e.syncBuf, []byte(syncEnd))
	if idx < 0 {
		return
	}
	body := append([]byte(nil), e.syncBuf[:idx]...)
	rest := append([]byte(nil), e.syncBuf[idx+len(syncEnd):]...)
	e.syncBuf = e.syncBuf[:0]
	e.sync = false
	e.write(body)
	e.write([]byte(syncEnd))
	e.write(rest)
}

func (e *emulator) write(data []byte) {
	if e.sync {
		e.syncBuf = append(e.syncBuf, data...)
		e.processSyncBuffer()
		return
	}
	if len(e.tailUTF8) > 0 {
		data = append(append([]byte(nil), e.tailUTF8...), data...)
		e.tailUTF8 = e.tailUTF8[:0]
	}
	for i := 0; i < len(data); {
		b := data[i]
		switch e.state {
		case emuGround:
			e.groundByte(data, &i, b)
		case emuEsc:
			i++
			switch b {
			case '[':
				e.state = emuCSI
				e.params = e.params[:0]
			case ']':
				e.state = emuOSC
			case 'P', 'X', '^', '_':
				e.state = emuString
			default:
				e.state = emuGround
			}
		case emuCSI:
			i++
			if b >= 0x40 && b <= 0x7e {
				e.handleCSI(b)
				e.state = emuGround
				if e.sync {
					e.syncBuf = append(e.syncBuf, data[i:]...)
					e.processSyncBuffer()
					return
				}
			} else if b == 0x1b {
				e.state = emuEsc
			} else if len(e.params) < 64 {
				e.params = append(e.params, b)
			}
		case emuOSC:
			i++
			if b == 0x07 {
				e.state = emuGround
			} else if b == 0x1b {
				e.state = emuOSCEsc
			}
		case emuOSCEsc:
			i++
			if b == '\\' {
				e.state = emuGround
			} else {
				e.state = emuOSC
			}
		case emuString:
			i++
			if b == 0x1b {
				e.state = emuStringEsc
			}
		case emuStringEsc:
			i++
			if b == '\\' {
				e.state = emuGround
			} else {
				e.state = emuString
			}
		}
	}
}

func (e *emulator) groundByte(data []byte, i *int, b byte) {
	if b == 0x1b {
		*i++
		e.flushPending()
		e.state = emuEsc
		return
	}
	if b < 0x20 || b == 0x7f {
		*i++
		e.flushPending()
		e.control(b)
		return
	}
	if b < 0x80 {
		*i++
		e.flushPending()
		e.putCluster(string(rune(b)), 1)
		return
	}
	if !utf8.FullRune(data[*i:]) {
		e.tailUTF8 = append(e.tailUTF8[:0], data[*i:]...)
		*i = len(data)
		return
	}
	r, size := utf8.DecodeRune(data[*i:])
	*i += size
	e.pending += string(r)
	for e.pending != "" {
		n, width := uniprop.FirstCluster(e.pending)
		if n <= 0 {
			break
		}
		rest := e.pending[n:]
		if rest == "" {
			break
		}
		e.putCluster(e.pending[:n], width)
		e.pending = rest
	}
}

func (e *emulator) flushPending() {
	for e.pending != "" {
		n, width := uniprop.FirstCluster(e.pending)
		if n <= 0 {
			break
		}
		e.putCluster(e.pending[:n], width)
		e.pending = e.pending[n:]
	}
}

func (e *emulator) putCluster(cluster string, width int) {
	if cluster == "" || e.width <= 0 || e.height <= 0 {
		return
	}
	if width <= 0 {
		x := e.col - 1
		if x < 0 && e.width > 0 {
			x = e.width - 1
		}
		if e.row >= 0 && e.row < e.height && x >= 0 {
			idx := e.row*e.width + x
			if e.cells[idx].cont && x > 0 {
				x--
				idx--
			}
			e.cells[idx].text += cluster
		}
		return
	}
	if width > 2 {
		width = 2
	}
	e.lastCluster = cluster
	e.lastWidth = width
	if e.wrap {
		e.col = 0
		e.wrap = false
		e.newline()
	}
	if e.col+width > e.width {
		e.col = 0
		e.newline()
	}
	if e.row < 0 {
		e.row = 0
	}
	if e.row >= e.height {
		e.row = e.height - 1
	}
	idx := e.row*e.width + e.col
	e.clearWideAt(idx)
	if width == 2 && e.col+1 < e.width {
		e.clearWideAt(idx + 1)
	}
	e.cells[idx] = emuCell{text: cluster}
	if width == 2 && e.col+1 < e.width {
		e.cells[idx+1] = emuCell{cont: true}
	}
	if e.col+width >= e.width {
		e.col = e.width - 1
		e.wrap = true
		return
	}
	e.col += width
}

func (e *emulator) clearWideAt(idx int) {
	if idx < 0 || idx >= len(e.cells) {
		return
	}
	col := idx % e.width
	if e.cells[idx].cont && col > 0 {
		e.cells[idx-1] = emuCell{}
	}
	if e.cells[idx].text != "" && col+1 < e.width && e.cells[idx+1].cont {
		e.cells[idx+1] = emuCell{}
	}
}

func (e *emulator) control(b byte) {
	switch b {
	case '\r':
		e.col = 0
		e.wrap = false
	case '\n':
		if e.wrap {
			e.wrap = false
			e.col = 0
		}
		e.newline()
	case '\b':
		e.wrap = false
		if e.col > 0 {
			e.col--
		}
	case '\t':
		e.wrap = false
		e.col = min((e.col/8+1)*8, e.width-1)
	}
}

func (e *emulator) newline() {
	e.row++
	if e.row >= e.height {
		e.scrollUp()
		e.row = e.height - 1
	}
}

func (e *emulator) scrollUp() {
	if e.height <= 1 || e.width <= 0 {
		return
	}
	copy(e.cells[:e.width*(e.height-1)], e.cells[e.width:])
	last := e.cells[e.width*(e.height-1):]
	for i := range last {
		last[i] = emuCell{}
	}
}

func (e *emulator) eraseCell(idx int) {
	e.cells[idx] = emuCell{}
}

func (e *emulator) eraseRange(y, from, to int) {
	if y < 0 || y >= e.height {
		return
	}
	from = min(max(from, 0), e.width)
	to = min(max(to, 0), e.width)
	for x := from; x < to; x++ {
		e.eraseCell(y*e.width + x)
	}
}

func (e *emulator) eraseAll() {
	for i := range e.cells {
		e.cells[i] = emuCell{}
	}
}

func parseCSIParams(raw string) []int {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ";")
	vals := make([]int, len(parts))
	for i, part := range parts {
		value := 0
		for j := 0; j < len(part); j++ {
			if part[j] >= '0' && part[j] <= '9' {
				value = value*10 + int(part[j]-'0')
			}
		}
		vals[i] = value
	}
	return vals
}

func (e *emulator) handleCSI(final byte) {
	raw := string(e.params)
	private := strings.HasPrefix(raw, "?")
	if private {
		raw = raw[1:]
	}
	vals := parseCSIParams(raw)
	arg := func(i, fallback int) int {
		if i < len(vals) && vals[i] > 0 {
			return vals[i]
		}
		return fallback
	}
	switch final {
	case 'H', 'f':
		if private {
			return
		}
		e.row = min(max(arg(0, 1)-1, 0), e.height-1)
		e.col = min(max(arg(1, 1)-1, 0), e.width-1)
		e.wrap = false
	case 'A':
		if !private {
			e.row = max(e.row-arg(0, 1), 0)
			e.wrap = false
		}
	case 'B':
		if !private {
			e.row = min(e.row+arg(0, 1), e.height-1)
			e.wrap = false
		}
	case 'C':
		if !private {
			e.col = min(e.col+arg(0, 1), e.width-1)
			e.wrap = false
		}
	case 'D':
		if !private {
			e.col = max(e.col-arg(0, 1), 0)
			e.wrap = false
		}
	case 'G':
		if !private {
			e.col = min(max(arg(0, 1)-1, 0), e.width-1)
			e.wrap = false
		}
	case 'K':
		if private {
			return
		}
		switch arg(0, 0) {
		case 0:
			e.eraseRange(e.row, e.col, e.width)
		case 1:
			e.eraseRange(e.row, 0, e.col+1)
		case 2:
			e.eraseRange(e.row, 0, e.width)
		}
	case 'J':
		if private {
			return
		}
		switch arg(0, 0) {
		case 0:
			e.eraseRange(e.row, e.col, e.width)
			for y := e.row + 1; y < e.height; y++ {
				e.eraseRange(y, 0, e.width)
			}
		case 1:
			for y := 0; y < e.row; y++ {
				e.eraseRange(y, 0, e.width)
			}
			e.eraseRange(e.row, 0, e.col+1)
		case 2, 3:
			e.eraseAll()
			e.clears++
		}
	case 'h', 'l':
		if !private {
			return
		}
		switch arg(0, 0) {
		case 1049:
			if final == 'h' {
				e.enterAlt()
			} else {
				e.leaveAlt()
			}
		case 2026:
			// Synchronized output commits a complete frame on the end marker.
			e.sync = final == 'h'
		}
	case 'b':
		if private || e.lastCluster == "" {
			return
		}
		for i := 0; i < arg(0, 1); i++ {
			e.putCluster(e.lastCluster, e.lastWidth)
		}
	case 'm':
		// SGR styles are not needed to model cells; the text and widths are.
	}
}

func (e *emulator) enterAlt() {
	if e.inAlt {
		return
	}
	e.primary = append(e.primary[:0], e.cells...)
	e.cells = make([]emuCell, e.width*e.height)
	e.inAlt = true
	e.row, e.col, e.wrap = 0, 0, false
}

func (e *emulator) leaveAlt() {
	if !e.inAlt {
		return
	}
	e.cells = make([]emuCell, e.width*e.height)
	copy(e.cells, e.primary)
	e.primary = nil
	e.inAlt = false
	e.row, e.col, e.wrap = 0, 0, false
}

// emuSnapshot is an immutable copy of the reference screen for comparisons.
type emuSnapshot struct {
	width, height int
	cells         []emuCell
}

func (e *emulator) snapshot() emuSnapshot {
	cells := make([]emuCell, len(e.cells))
	copy(cells, e.cells)
	shadow := *e
	shadow.cells = cells
	shadow.flushPending()
	return emuSnapshot{width: e.width, height: e.height, cells: shadow.cells}
}

func (s emuSnapshot) cell(x, y int) emuCell {
	if x < 0 || y < 0 || x >= s.width || y >= s.height {
		return emuCell{}
	}
	return s.cells[y*s.width+x]
}

// text builds the display string of row y with one byte per blank cell and the
// cluster text for filled cells.
func (s emuSnapshot) text(y int) string {
	if y < 0 || y >= s.height {
		return ""
	}
	var b strings.Builder
	for x := 0; x < s.width; x++ {
		cell := s.cells[y*s.width+x]
		if cell.cont {
			continue
		}
		if cell.text == "" {
			b.WriteByte(' ')
			continue
		}
		b.WriteString(cell.text)
	}
	return b.String()
}

func (s emuSnapshot) lines() []string {
	lines := make([]string, s.height)
	for y := 0; y < s.height; y++ {
		lines[y] = s.text(y)
	}
	return lines
}

// changedCells counts cells whose final text or continuation changed between
// two snapshots of the same size.
func changedCells(a, b emuSnapshot) int {
	if a.width != b.width || a.height != b.height {
		return max(a.width*a.height, b.width*b.height)
	}
	count := 0
	for i := range a.cells {
		if a.cells[i] != b.cells[i] {
			count++
		}
	}
	return count
}
