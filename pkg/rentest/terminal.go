package rentest

import (
	"bytes"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/bluespada/ranch/internal/uniprop"
)

const syncEnd = "\x1b[?2026l"

type cell struct {
	text string
	cont bool
}

const (
	ground = iota
	escape
	csi
	osc
	oscEscape
	stringState
	stringEscape
	dcs
	dcsEscape
)

// fakeTerminal receives frames and decodes them into a screen grid. It also
// reports a viewport size to the renderer and carries the control bytes the
// engine sends for terminal queries.
type fakeTerminal struct {
	mu       sync.Mutex
	width    int
	height   int
	cells    []cell
	primary  []cell
	inAlt    bool
	row      int
	col      int
	wrap     bool
	state    int
	params   []byte
	pending  string
	tailUTF8 []byte
	lastText string
	lastWide int
	syncing  bool
	syncBuf  []byte
}

func newFakeTerminal(width, height int) *fakeTerminal {
	term := &fakeTerminal{width: width, height: height}
	term.cells = make([]cell, width*height)
	return term
}

func (t *fakeTerminal) TerminalSize() (int, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.width, t.height
}

func (t *fakeTerminal) Write(data []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.write(data)
	return len(data), nil
}

func (t *fakeTerminal) resize(width, height int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	cells := make([]cell, width*height)
	for y := 0; y < min(height, t.height); y++ {
		for x := 0; x < min(width, t.width); x++ {
			cells[y*width+x] = t.cells[y*t.width+x]
		}
	}
	t.width, t.height, t.cells = width, height, cells
	t.primary = nil
	t.row = min(max(t.row, 0), height-1)
	t.col = min(max(t.col, 0), width-1)
	t.wrap = false
}

func (t *fakeTerminal) lines() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	cells := append([]cell(nil), t.cells...)
	shadow := &fakeTerminal{
		width: t.width, height: t.height, cells: cells,
		row: t.row, col: t.col, wrap: t.wrap,
		pending: t.pending,
	}
	shadow.flushPending()
	lines := make([]string, t.height)
	for y := 0; y < t.height; y++ {
		var b strings.Builder
		for x := 0; x < t.width; x++ {
			c := cells[y*t.width+x]
			if c.cont {
				continue
			}
			if c.text == "" {
				b.WriteByte(' ')
				continue
			}
			b.WriteString(c.text)
		}
		lines[y] = b.String()
	}
	return lines
}

func (t *fakeTerminal) cellText(x, y int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if x < 0 || y < 0 || x >= t.width || y >= t.height {
		return ""
	}
	c := t.cells[y*t.width+x]
	if c.cont || c.text == "" {
		return " "
	}
	return c.text
}

func (t *fakeTerminal) text() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	cells := append([]cell(nil), t.cells...)
	shadow := &fakeTerminal{
		width: t.width, height: t.height, cells: cells,
		row: t.row, col: t.col, wrap: t.wrap,
		pending: t.pending,
	}
	shadow.flushPending()
	lines := make([]string, t.height)
	for y := 0; y < t.height; y++ {
		var b strings.Builder
		for x := 0; x < t.width; x++ {
			c := cells[y*t.width+x]
			if c.cont {
				continue
			}
			if c.text == "" {
				b.WriteByte(' ')
				continue
			}
			b.WriteString(c.text)
		}
		lines[y] = strings.TrimRight(b.String(), " ")
	}
	return strings.Join(lines, "\n")
}

// write decodes one chunk of terminal output. Synchronized output is committed
// only when its end marker arrives, so a partially written frame is not read.
func (t *fakeTerminal) write(data []byte) {
	if t.syncing {
		t.syncBuf = append(t.syncBuf, data...)
		if idx := bytes.Index(t.syncBuf, []byte(syncEnd)); idx >= 0 {
			body := append([]byte(nil), t.syncBuf[:idx]...)
			rest := append([]byte(nil), t.syncBuf[idx+len(syncEnd):]...)
			t.syncBuf = t.syncBuf[:0]
			t.syncing = false
			t.write(body)
			t.write([]byte(syncEnd))
			t.write(rest)
		}
		return
	}
	if len(t.tailUTF8) > 0 {
		data = append(append([]byte(nil), t.tailUTF8...), data...)
		t.tailUTF8 = t.tailUTF8[:0]
	}
	for i := 0; i < len(data); {
		b := data[i]
		switch t.state {
		case ground:
			t.ground(data, &i, b)
		case escape:
			i++
			switch b {
			case '[':
				t.state = csi
				t.params = t.params[:0]
			case ']':
				t.state = osc
			case 'P':
				t.state = dcs
			case 'X', '^', '_':
				t.state = stringState
			default:
				t.state = ground
			}
		case csi:
			i++
			if b >= 0x40 && b <= 0x7e {
				t.handleCSI(b)
				t.state = ground
			} else if b == 0x1b {
				t.state = escape
			} else if len(t.params) < 64 {
				t.params = append(t.params, b)
			}
		case osc:
			i++
			if b == 0x07 {
				t.state = ground
			} else if b == 0x1b {
				t.state = oscEscape
			}
		case oscEscape:
			i++
			if b == '\\' {
				t.state = ground
			} else {
				t.state = osc
			}
		case stringState:
			i++
			if b == 0x1b {
				t.state = stringEscape
			}
		case stringEscape:
			i++
			if b == '\\' {
				t.state = ground
			} else {
				t.state = stringState
			}
		case dcs:
			i++
			if b == 0x1b {
				t.state = dcsEscape
			}
		case dcsEscape:
			i++
			if b == '\\' {
				t.state = ground
			} else {
				t.state = dcs
			}
		}
	}
}

func (t *fakeTerminal) ground(data []byte, i *int, b byte) {
	if b == 0x1b {
		*i++
		t.flushPending()
		t.state = escape
		return
	}
	if b < 0x20 || b == 0x7f {
		*i++
		t.flushPending()
		switch b {
		case '\r':
			t.col = 0
			t.wrap = false
		case '\n':
			if t.wrap {
				t.wrap = false
				t.col = 0
			}
			t.newline()
		case '\b':
			t.wrap = false
			if t.col > 0 {
				t.col--
			}
		case '\t':
			t.wrap = false
			t.col = min((t.col/8+1)*8, t.width-1)
		}
		return
	}
	if b < 0x80 {
		*i++
		t.flushPending()
		t.putCluster(string(rune(b)), 1)
		return
	}
	if !utf8.FullRune(data[*i:]) {
		t.tailUTF8 = append(t.tailUTF8[:0], data[*i:]...)
		*i = len(data)
		return
	}
	r, size := utf8.DecodeRune(data[*i:])
	*i += size
	t.pending += string(r)
	for t.pending != "" {
		n, width := uniprop.FirstCluster(t.pending)
		if n <= 0 {
			break
		}
		rest := t.pending[n:]
		if rest == "" {
			break
		}
		t.putCluster(t.pending[:n], width)
		t.pending = rest
	}
}

func (t *fakeTerminal) flushPending() {
	for t.pending != "" {
		n, width := uniprop.FirstCluster(t.pending)
		if n <= 0 {
			break
		}
		t.putCluster(t.pending[:n], width)
		t.pending = t.pending[n:]
	}
}

func (t *fakeTerminal) putCluster(cluster string, width int) {
	if cluster == "" || t.width <= 0 || t.height <= 0 {
		return
	}
	if width <= 0 {
		x := t.col - 1
		if x < 0 {
			x = t.width - 1
		}
		if t.row >= 0 && t.row < t.height {
			idx := t.row*t.width + x
			if t.cells[idx].cont && x > 0 {
				x--
				idx--
			}
			t.cells[idx].text += cluster
		}
		return
	}
	width = min(width, 2)
	t.lastText = cluster
	t.lastWide = width
	if t.wrap {
		t.col = 0
		t.wrap = false
		t.newline()
	}
	if t.col+width > t.width {
		t.col = 0
		t.newline()
	}
	t.row = min(max(t.row, 0), t.height-1)
	idx := t.row*t.width + t.col
	t.clearWide(idx)
	if width == 2 && t.col+1 < t.width {
		t.clearWide(idx + 1)
	}
	t.cells[idx] = cell{text: cluster}
	if width == 2 && t.col+1 < t.width {
		t.cells[idx+1] = cell{cont: true}
	}
	if t.col+width >= t.width {
		t.col = t.width - 1
		t.wrap = true
		return
	}
	t.col += width
}

func (t *fakeTerminal) clearWide(idx int) {
	if idx < 0 || idx >= len(t.cells) {
		return
	}
	col := idx % t.width
	if t.cells[idx].cont && col > 0 {
		t.cells[idx-1] = cell{}
	}
	if t.cells[idx].text != "" && col+1 < t.width && t.cells[idx+1].cont {
		t.cells[idx+1] = cell{}
	}
}

func (t *fakeTerminal) newline() {
	t.row++
	if t.row >= t.height {
		copy(t.cells[:t.width*(t.height-1)], t.cells[t.width:])
		last := t.cells[t.width*(t.height-1):]
		for i := range last {
			last[i] = cell{}
		}
		t.row = t.height - 1
	}
}

func (t *fakeTerminal) handleCSI(final byte) {
	raw := string(t.params)
	private := strings.HasPrefix(raw, "?")
	if private {
		raw = raw[1:]
	}
	vals := parseParams(raw)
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
		t.row = min(max(arg(0, 1)-1, 0), t.height-1)
		t.col = min(max(arg(1, 1)-1, 0), t.width-1)
		t.wrap = false
	case 'A':
		if !private {
			t.row = max(t.row-arg(0, 1), 0)
			t.wrap = false
		}
	case 'B':
		if !private {
			t.row = min(t.row+arg(0, 1), t.height-1)
			t.wrap = false
		}
	case 'C':
		if !private {
			t.col = min(t.col+arg(0, 1), t.width-1)
			t.wrap = false
		}
	case 'D':
		if !private {
			t.col = max(t.col-arg(0, 1), 0)
			t.wrap = false
		}
	case 'G':
		if !private {
			t.col = min(max(arg(0, 1)-1, 0), t.width-1)
			t.wrap = false
		}
	case 'b':
		if private || t.lastText == "" {
			return
		}
		for i := 0; i < arg(0, 1); i++ {
			t.putCluster(t.lastText, t.lastWide)
		}
	case 'K':
		if private {
			return
		}
		switch arg(0, 0) {
		case 0:
			t.erase(t.row, t.col, t.width)
		case 1:
			t.erase(t.row, 0, t.col+1)
		case 2:
			t.erase(t.row, 0, t.width)
		}
	case 'J':
		if private {
			return
		}
		switch arg(0, 0) {
		case 0:
			t.erase(t.row, t.col, t.width)
			for y := t.row + 1; y < t.height; y++ {
				t.erase(y, 0, t.width)
			}
		case 1:
			for y := 0; y < t.row; y++ {
				t.erase(y, 0, t.width)
			}
			t.erase(t.row, 0, t.col+1)
		case 2, 3:
			for i := range t.cells {
				t.cells[i] = cell{}
			}
		}
	case 'h', 'l':
		if !private {
			return
		}
		switch arg(0, 0) {
		case 1049:
			if final == 'h' {
				t.enterAlt()
			} else {
				t.leaveAlt()
			}
		case 2026:
			t.syncing = final == 'h'
		}
	}
}

func (t *fakeTerminal) erase(y, from, to int) {
	if y < 0 || y >= t.height {
		return
	}
	from = min(max(from, 0), t.width)
	to = min(max(to, 0), t.width)
	for x := from; x < to; x++ {
		t.cells[y*t.width+x] = cell{}
	}
}

func (t *fakeTerminal) enterAlt() {
	if t.inAlt {
		return
	}
	t.primary = append(t.primary[:0], t.cells...)
	t.cells = make([]cell, t.width*t.height)
	t.inAlt = true
	t.row, t.col, t.wrap = 0, 0, false
}

func (t *fakeTerminal) leaveAlt() {
	if !t.inAlt {
		return
	}
	t.cells = make([]cell, t.width*t.height)
	copy(t.cells, t.primary)
	t.primary = nil
	t.inAlt = false
	t.row, t.col, t.wrap = 0, 0, false
}

func parseParams(raw string) []int {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ";")
	vals := make([]int, len(parts))
	for i, part := range parts {
		value, err := strconv.Atoi(part)
		if err == nil {
			vals[i] = value
		}
	}
	return vals
}
