package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

type cell struct {
	r    rune
	st   style.Style
	cont bool
}

type grid struct {
	w, h           int
	cells          []cell
	cx, cy         int
	savedX, savedY int
	pen            style.Style
	scrollTop      int
	scrollBottom   int
	pendingWrap    bool
	cursorVisible  bool
	// evict receives each row scrolled off the top by scrollUp. Only the main
	// screen's grid sets it, so alternate-screen scrolling keeps no history.
	evict func(row []cell)
}

type parseState uint8

const (
	stateGround parseState = iota
	stateEsc
	stateCSI
	stateOSC
	stateOSCEsc
	stateDCS
	stateDCSEsc
	stateCharset
)

// historyLimit bounds the scrollback rows kept above the main screen.
const historyLimit = 5000

// Screen is a small terminal emulator: output bytes become a cell grid the
// terminalView element paints. It also keeps the main screen's scrollback and
// the replies terminal queries expect.
type Screen struct {
	mu      sync.Mutex
	w, h    int
	main    grid
	alt     grid
	active  *grid
	history [][]cell
	state   parseState
	csi     []byte
	osc     []byte
	replies []byte
	utf8buf []byte
	lastR   rune
}

func newScreen(w, h int) *Screen {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	s := &Screen{w: w, h: h}
	s.main = *newGrid(w, h)
	s.alt = *newGrid(w, h)
	s.main.evict = s.pushHistory
	s.active = &s.main
	return s
}

func newGrid(w, h int) *grid {
	g := &grid{w: w, h: h}
	g.allocate()
	g.scrollTop = 0
	g.scrollBottom = h - 1
	g.cursorVisible = true
	return g
}

func (g *grid) allocate() {
	if g.w < 1 {
		g.w = 1
	}
	if g.h < 1 {
		g.h = 1
	}
	g.cells = make([]cell, g.w*g.h)
	for i := range g.cells {
		g.cells[i] = cell{r: ' '}
	}
	g.clampCursor()
}

func blankCell(st style.Style) cell {
	return cell{r: ' ', st: st}
}

func (g *grid) clampCursor() {
	g.cx = min(max(g.cx, 0), g.w-1)
	g.cy = min(max(g.cy, 0), g.h-1)
	g.scrollTop = min(max(g.scrollTop, 0), g.h-1)
	g.scrollBottom = min(max(g.scrollBottom, g.scrollTop), g.h-1)
}

func (g *grid) at(x, y int) *cell {
	if x < 0 || y < 0 || x >= g.w || y >= g.h {
		return nil
	}
	return &g.cells[y*g.w+x]
}

func (g *grid) clearRect(x0, y0, x1, y1 int, st style.Style) {
	for y := max(y0, 0); y <= min(y1, g.h-1); y++ {
		for x := max(x0, 0); x <= min(x1, g.w-1); x++ {
			*g.at(x, y) = blankCell(st)
		}
	}
}

func (g *grid) lineFeed() {
	g.pendingWrap = false
	if g.cy == g.scrollBottom {
		g.scrollUp(1)
		return
	}
	if g.cy < g.h-1 {
		g.cy++
	}
}

func (g *grid) reverseIndex() {
	g.pendingWrap = false
	if g.cy == g.scrollTop {
		g.scrollDown(1)
		return
	}
	if g.cy > 0 {
		g.cy--
	}
}

func (g *grid) scrollUp(n int) {
	top, bottom := g.scrollTop, g.scrollBottom
	if bottom < top {
		return
	}
	n = min(max(n, 1), bottom-top+1)
	if g.evict != nil && top == 0 && bottom == g.h-1 {
		for y := 0; y < n; y++ {
			row := make([]cell, g.w)
			copy(row, g.cells[y*g.w:(y+1)*g.w])
			g.evict(row)
		}
	}
	for y := top; y <= bottom-n; y++ {
		copy(g.cells[y*g.w:(y+1)*g.w], g.cells[(y+n)*g.w:(y+n+1)*g.w])
	}
	for y := bottom - n + 1; y <= bottom; y++ {
		for x := 0; x < g.w; x++ {
			*g.at(x, y) = blankCell(g.pen)
		}
	}
}

func (g *grid) scrollDown(n int) {
	top, bottom := g.scrollTop, g.scrollBottom
	if bottom < top {
		return
	}
	n = min(max(n, 1), bottom-top+1)
	for y := bottom; y >= top+n; y-- {
		copy(g.cells[y*g.w:(y+1)*g.w], g.cells[(y-n)*g.w:(y-n+1)*g.w])
	}
	for y := top; y < top+n; y++ {
		for x := 0; x < g.w; x++ {
			*g.at(x, y) = blankCell(g.pen)
		}
	}
}

func (g *grid) writeRune(r rune, width int) {
	if g.pendingWrap {
		g.pendingWrap = false
		g.cx = 0
		g.lineFeed()
	}
	if width <= 0 {
		// Combining marks are dropped; the cell grid keeps the base rune.
		return
	}
	if width == 2 && g.cx == g.w-1 {
		if g.cx > 0 {
			*g.at(g.cx, g.cy) = blankCell(g.pen)
		}
		g.cx = 0
		g.lineFeed()
	}
	if g.cx+width > g.w {
		return
	}
	*g.at(g.cx, g.cy) = cell{r: r, st: g.pen}
	if width == 2 {
		*g.at(g.cx+1, g.cy) = cell{r: 0, st: g.pen, cont: true}
	}
	g.cx += width
	if g.cx >= g.w {
		g.cx = g.w - 1
		g.pendingWrap = true
	}
}

// Resize changes the screen size while keeping the rendered cells of both
// grids and the scrollback rows. It preserves which screen buffer is active,
// so resizing while an alternate-screen application runs keeps it on screen.
func (s *Screen) Resize(w, h int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w == s.w && h == s.h {
		return false
	}
	alt := s.active == &s.alt
	s.main.resize(w, h)
	s.alt.resize(w, h)
	s.resizeHistory(w)
	s.w, s.h = w, h
	if alt {
		s.active = &s.alt
	} else {
		s.active = &s.main
	}
	return true
}

// resize changes a grid to w by h cells, keeping the rendered cells. When the
// grid shrinks and the cursor would fall off the bottom, it drops top rows so
// the cursor stays visible. The scroll region resets to the whole grid.
func (g *grid) resize(w, h int) {
	if g.w == w && g.h == h {
		return
	}
	old := *g
	if old.w < 1 || old.h < 1 {
		g.w, g.h = w, h
		g.cells = make([]cell, w*h)
		for i := range g.cells {
			g.cells[i] = cell{r: ' '}
		}
		g.scrollBottom = h - 1
		g.cursorVisible = true
		return
	}
	drop := 0
	if old.h > h && old.cy >= h {
		drop = min(old.cy-h+1, old.h-h)
	}
	cells := make([]cell, w*h)
	for i := range cells {
		cells[i] = cell{r: ' '}
	}
	cols := min(old.w, w)
	rows := min(old.h-drop, h)
	for y := 0; y < rows; y++ {
		src := (y + drop) * old.w
		dst := y * w
		copy(cells[dst:dst+cols], old.cells[src:src+cols])
	}
	for y := 0; y < h; y++ {
		fixWide(cells[y*w : (y+1)*w])
	}
	g.w, g.h = w, h
	g.cells = cells
	g.cx = min(max(old.cx, 0), w-1)
	g.cy = min(max(old.cy-drop, 0), h-1)
	g.savedX = min(max(old.savedX, 0), w-1)
	g.savedY = min(max(old.savedY-drop, 0), h-1)
	g.pen = old.pen
	g.scrollTop = 0
	g.scrollBottom = h - 1
	g.pendingWrap = false
	g.cursorVisible = old.cursorVisible
	g.evict = old.evict
}

// fixWide clears half of a double-width rune whose pair cell was cropped away.
func fixWide(row []cell) {
	for x := range row {
		c := &row[x]
		if c.cont {
			if x == 0 || !wideBase(&row[x-1]) {
				*c = cell{r: ' '}
			}
			continue
		}
		if c.r != 0 && element.RuneWidth(c.r) == 2 {
			if x+1 >= len(row) || !row[x+1].cont {
				*c = cell{r: ' '}
			}
		}
	}
}

func wideBase(c *cell) bool {
	return !c.cont && c.r != 0 && element.RuneWidth(c.r) == 2
}

func (s *Screen) resizeHistory(w int) {
	for i, row := range s.history {
		s.history[i] = resizeRow(row, w)
	}
}

func resizeRow(row []cell, w int) []cell {
	if len(row) == w {
		return row
	}
	out := make([]cell, w)
	for i := range out {
		out[i] = cell{r: ' '}
	}
	copy(out, row)
	fixWide(out)
	return out
}

// pushHistory appends one row scrolled off the main screen and trims the oldest
// rows in batches when the scrollback grows past its limit.
func (s *Screen) pushHistory(row []cell) {
	s.history = append(s.history, row)
	if len(s.history) > historyLimit+512 {
		drop := len(s.history) - historyLimit
		copy(s.history, s.history[drop:])
		clear(s.history[len(s.history)-drop:])
		s.history = s.history[:len(s.history)-drop]
	}
}

// ScrollbackLen reports how many main-screen rows are in the scrollback.
func (s *Screen) ScrollbackLen() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.history)
}

// AltActive reports whether the alternate screen buffer is active.
func (s *Screen) AltActive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active == &s.alt
}

// Rows reports the screen height in cells.
func (s *Screen) Rows() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.h
}

// Feed parses pty output bytes into the screen and returns any terminal query
// replies the child is waiting for.
func (s *Screen) Feed(data []byte) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replies = s.replies[:0]
	for _, b := range data {
		s.feedByte(b)
	}
	if len(s.replies) == 0 {
		return nil
	}
	out := make([]byte, len(s.replies))
	copy(out, s.replies)
	return out
}

func (s *Screen) feedByte(b byte) {
	switch s.state {
	case stateGround:
		s.feedGround(b)
	case stateEsc:
		s.feedEsc(b)
	case stateCSI:
		s.feedCSI(b)
	case stateOSC:
		if b == 0x07 {
			s.finishOSC()
			s.state = stateGround
		} else if b == 0x1b {
			s.state = stateOSCEsc
		} else if len(s.osc) < 64 {
			s.osc = append(s.osc, b)
		}
	case stateOSCEsc:
		if b == '\\' {
			s.finishOSC()
			s.state = stateGround
		} else {
			s.state = stateOSC
		}
	case stateDCS:
		if b == 0x1b {
			s.state = stateDCSEsc
		}
	case stateDCSEsc:
		if b == '\\' {
			s.state = stateGround
		} else {
			s.state = stateDCS
		}
	case stateCharset:
		s.state = stateGround
	}
}

func (s *Screen) feedGround(b byte) {
	if b == 0x1b {
		s.state = stateEsc
		return
	}
	if b < 0x20 || b == 0x7f {
		s.control(b)
		return
	}
	if b < 0x80 {
		s.utf8buf = s.utf8buf[:0]
		s.active.writeRune(rune(b), 1)
		return
	}
	s.utf8buf = append(s.utf8buf, b)
	if !utf8.FullRune(s.utf8buf) {
		if len(s.utf8buf) > 4 {
			s.utf8buf = s.utf8buf[:0]
		}
		return
	}
	r, size := utf8.DecodeRune(s.utf8buf)
	if r == utf8.RuneError && size <= 1 {
		r = utf8.RuneError
	}
	s.utf8buf = s.utf8buf[:0]
	s.active.writeRune(r, element.RuneWidth(r))
}

func (s *Screen) control(b byte) {
	g := s.active
	switch b {
	case '\a':
	case '\b':
		if g.pendingWrap {
			g.pendingWrap = false
		} else if g.cx > 0 {
			g.cx--
		}
	case '\t':
		next := (g.cx/8 + 1) * 8
		g.cx = min(next, g.w-1)
		g.pendingWrap = false
	case '\n', '\v', '\f':
		g.lineFeed()
	case '\r':
		g.cx = 0
		g.pendingWrap = false
	}
}

func (s *Screen) feedEsc(b byte) {
	switch b {
	case '[':
		s.csi = s.csi[:0]
		s.state = stateCSI
	case ']':
		s.osc = s.osc[:0]
		s.state = stateOSC
	case 'P', '_', '^', 'X':
		s.state = stateDCS
	case '(', ')', '*', '+':
		s.state = stateCharset
	case '7':
		s.active.savedX, s.active.savedY = s.active.cx, s.active.cy
		s.state = stateGround
	case '8':
		s.active.cx, s.active.cy = s.active.savedX, s.active.savedY
		s.active.clampCursor()
		s.state = stateGround
	case 'M':
		s.active.reverseIndex()
		s.state = stateGround
	case 'D':
		s.active.lineFeed()
		s.state = stateGround
	case 'E':
		s.active.cx = 0
		s.active.lineFeed()
		s.state = stateGround
	case 'c':
		s.alt = *newGrid(s.w, s.h)
		s.main = *newGrid(s.w, s.h)
		s.main.evict = s.pushHistory
		s.history = nil
		s.active = &s.main
		s.state = stateGround
	default:
		s.state = stateGround
	}
}

// finishOSC replies to the color queries a full-screen application sends to
// learn the terminal's colors, such as the background query nvim waits on.
func (s *Screen) finishOSC() {
	payload := string(s.osc)
	s.osc = s.osc[:0]
	switch payload {
	case "10;?":
		s.reply("\x1b]10;rgb:ffff/ffff/ffff\x1b\\")
	case "11;?":
		s.reply("\x1b]11;rgb:1e1e/2222/2828\x1b\\")
	case "12;?":
		s.reply("\x1b]12;rgb:ffff/ffff/ffff\x1b\\")
	}
}

// reply appends bytes the child reads as the answer to a terminal query.
func (s *Screen) reply(format string, args ...any) {
	s.replies = append(s.replies, fmt.Sprintf(format, args...)...)
}

func (s *Screen) feedCSI(b byte) {
	if b >= 0x40 && b <= 0x7e {
		s.finalCSI(b)
		s.state = stateGround
		return
	}
	if len(s.csi) < 64 {
		s.csi = append(s.csi, b)
	}
}

func parseParams(raw string) []int {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ";")
	out := make([]int, len(parts))
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil {
			n = 0
		}
		out[i] = n
	}
	return out
}

func paramAt(params []int, index, fallback int) int {
	if index >= len(params) || params[index] == 0 {
		return fallback
	}
	return params[index]
}

func (s *Screen) finalCSI(final byte) {
	raw := string(s.csi)
	private := strings.HasPrefix(raw, "?")
	intermediate := strings.ContainsAny(raw, " >!")
	body := raw
	if private {
		body = raw[1:]
	}
	params := parseParams(body)
	g := s.active
	switch final {
	case 'c':
		switch {
		case strings.HasPrefix(raw, ">"):
			s.reply("\x1b[>0;10;1c")
		case raw == "" || raw == "0":
			s.reply("\x1b[?62;1;2;6;7;8;9c")
		}
	case 'n':
		if private {
			return
		}
		switch paramAt(params, 0, 0) {
		case 5:
			s.reply("\x1b[0n")
		case 6:
			s.reply("\x1b[%d;%dR", g.cy+1, g.cx+1)
		}
	case 'p':
		if strings.HasSuffix(raw, "$") {
			modeText := strings.TrimPrefix(strings.TrimSuffix(raw, "$"), "?")
			if mode, err := strconv.Atoi(modeText); err == nil {
				status := 0
				if private && mode == 25 {
					status = 2
					if g.cursorVisible {
						status = 1
					}
				}
				s.reply("\x1b[?%d;%d$y", mode, status)
			}
		}
	case 'm':
		s.sgr(params)
	case 'H', 'f':
		g.cy = min(max(paramAt(params, 0, 1)-1, 0), g.h-1)
		g.cx = min(max(paramAt(params, 1, 1)-1, 0), g.w-1)
		g.pendingWrap = false
	case 'A':
		g.cy = max(g.cy-paramAt(params, 0, 1), 0)
		g.pendingWrap = false
	case 'B':
		g.cy = min(g.cy+paramAt(params, 0, 1), g.h-1)
		g.pendingWrap = false
	case 'C':
		g.cx = min(g.cx+paramAt(params, 0, 1), g.w-1)
		g.pendingWrap = false
	case 'D':
		g.cx = max(g.cx-paramAt(params, 0, 1), 0)
		g.pendingWrap = false
	case 'E':
		g.cy = min(g.cy+paramAt(params, 0, 1), g.h-1)
		g.cx = 0
		g.pendingWrap = false
	case 'F':
		g.cy = max(g.cy-paramAt(params, 0, 1), 0)
		g.cx = 0
		g.pendingWrap = false
	case 'G':
		g.cx = min(max(paramAt(params, 0, 1)-1, 0), g.w-1)
		g.pendingWrap = false
	case 'd':
		g.cy = min(max(paramAt(params, 0, 1)-1, 0), g.h-1)
		g.pendingWrap = false
	case 'J':
		mode := paramAt(params, 0, 0)
		switch mode {
		case 2, 3:
			g.clearRect(0, 0, g.w-1, g.h-1, g.pen)
		case 1:
			g.clearRect(0, 0, g.w-1, g.cy-1, g.pen)
			g.clearRect(0, g.cy, g.cx, g.cy, g.pen)
		default:
			g.clearRect(g.cx, g.cy, g.w-1, g.cy, g.pen)
			g.clearRect(0, g.cy+1, g.w-1, g.h-1, g.pen)
		}
	case 'K':
		switch paramAt(params, 0, 0) {
		case 2:
			g.clearRect(0, g.cy, g.w-1, g.cy, g.pen)
		case 1:
			g.clearRect(0, g.cy, g.cx, g.cy, g.pen)
		default:
			g.clearRect(g.cx, g.cy, g.w-1, g.cy, g.pen)
		}
	case 'L':
		if g.cy >= g.scrollTop && g.cy <= g.scrollBottom {
			saved := g.cx
			g.scrollTop = g.cy
			g.scrollDown(paramAt(params, 0, 1))
			g.scrollTop = 0
			g.cx = saved
		}
	case 'M':
		if g.cy >= g.scrollTop && g.cy <= g.scrollBottom {
			g.scrollTop = g.cy
			g.scrollUp(paramAt(params, 0, 1))
			g.scrollTop = 0
		}
	case 'P':
		n := min(paramAt(params, 0, 1), g.w-g.cx)
		for x := g.cx; x < g.w; x++ {
			if x+n < g.w {
				*g.at(x, g.cy) = *g.at(x+n, g.cy)
			} else {
				*g.at(x, g.cy) = blankCell(g.pen)
			}
		}
	case '@':
		n := min(paramAt(params, 0, 1), g.w-g.cx)
		for x := g.w - 1; x >= g.cx; x-- {
			if x-n >= g.cx {
				*g.at(x, g.cy) = *g.at(x-n, g.cy)
			} else {
				*g.at(x, g.cy) = blankCell(g.pen)
			}
		}
	case 'X':
		g.clearRect(g.cx, g.cy, g.cx+paramAt(params, 0, 1)-1, g.cy, g.pen)
	case 'S':
		g.scrollUp(paramAt(params, 0, 1))
	case 'T':
		g.scrollDown(paramAt(params, 0, 1))
	case 'r':
		if !private && !intermediate {
			top := max(paramAt(params, 0, 1)-1, 0)
			bottom := min(paramAt(params, 1, g.h)-1, g.h-1)
			if bottom > top {
				g.scrollTop, g.scrollBottom = top, bottom
			}
			g.cx, g.cy = 0, 0
			g.pendingWrap = false
		}
	case 'h', 'l':
		if private {
			set := final == 'h'
			for _, p := range params {
				switch p {
				case 1049, 47, 1047:
					if set {
						if g == &s.main {
							s.main.savedX, s.main.savedY = s.main.cx, s.main.cy
							s.alt = *newGrid(s.w, s.h)
							s.active = &s.alt
						}
					} else if g == &s.alt {
						s.active = &s.main
						s.main.cx, s.main.cy = s.main.savedX, s.main.savedY
						s.main.clampCursor()
					}
				case 25:
					g.cursorVisible = set
				}
			}
		}
	}
}

func (s *Screen) sgr(params []int) {
	if len(params) == 0 {
		params = []int{0}
	}
	g := s.active
	for i := 0; i < len(params); i++ {
		p := params[i]
		switch {
		case p == 0:
			g.pen = style.Style{}
		case p == 1:
			g.pen.Attrs |= style.Bold
		case p == 2:
			g.pen.Attrs |= style.Dim
		case p == 3:
			g.pen.Attrs |= style.Italic
		case p == 4:
			g.pen.Attrs |= style.Underline
		case p == 7:
			g.pen.Attrs |= style.Reverse
		case p == 9:
			g.pen.Attrs |= style.Strike
		case p == 22:
			g.pen.Attrs &^= style.Bold | style.Dim
		case p == 23:
			g.pen.Attrs &^= style.Italic
		case p == 24:
			g.pen.Attrs &^= style.Underline
		case p == 27:
			g.pen.Attrs &^= style.Reverse
		case p == 29:
			g.pen.Attrs &^= style.Strike
		case p >= 30 && p <= 37:
			g.pen.Fg = style.Color(p - 29)
		case p == 39:
			g.pen.Fg = style.Default
		case p >= 40 && p <= 47:
			g.pen.Bg = style.Color(p - 39)
		case p == 49:
			g.pen.Bg = style.Default
		case p >= 90 && p <= 97:
			g.pen.Fg = style.Color(p - 90 + 9)
		case p >= 100 && p <= 107:
			g.pen.Bg = style.Color(p - 100 + 9)
		case p == 38 || p == 48:
			fg := p == 38
			if i+1 >= len(params) {
				continue
			}
			switch params[i+1] {
			case 5:
				if i+2 < len(params) {
					if fg {
						g.pen.Fg = style.Palette(uint8(params[i+2]))
					} else {
						g.pen.Bg = style.Palette(uint8(params[i+2]))
					}
					i += 2
				}
			case 2:
				if i+4 < len(params) {
					col := style.RGB(uint8(params[i+2]), uint8(params[i+3]), uint8(params[i+4]))
					if fg {
						g.pen.Fg = col
					} else {
						g.pen.Bg = col
					}
					i += 4
				}
			}
		}
	}
}

// Blit paints rows rows of the screen starting at content row top into p. The
// content is one reserved pad row, the scrollback history, then the active
// grid, so offset 1+history shows the live tail and offset 1 shows the oldest
// scrollback row.
func (s *Screen) Blit(p *element.Painter, top, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.active
	if g == nil {
		return
	}
	width := min(p.Size().Width, s.w)
	histLen := len(s.history)
	for v := 0; v < rows; v++ {
		idx := top + v
		y := idx
		switch {
		case idx <= 0:
			p.Fill(element.Rect{Width: width, Height: 1, Y: y}, ' ', style.Style{})
		case idx <= histLen:
			row := s.history[idx-1]
			drawRow(p, y, row, min(width, len(row)), -1)
		default:
			gridRow := idx - 1 - histLen
			if gridRow < 0 || gridRow >= g.h {
				continue
			}
			row := g.cells[gridRow*g.w : (gridRow+1)*g.w]
			cursorX := -1
			if g.cursorVisible && gridRow == g.cy {
				cursorX = g.cx
			}
			drawRow(p, y, row, min(width, len(row)), cursorX)
		}
	}
}

// drawRow paints one row of cells, reversing cursorX when it is not negative.
func drawRow(p *element.Painter, y int, row []cell, width, cursorX int) {
	for x := 0; x < width; x++ {
		c := row[x]
		if c.cont {
			continue
		}
		ch := c.r
		if ch == 0 {
			ch = ' '
		}
		st := c.st
		if cursorX >= 0 && x == cursorX {
			st.Attrs |= style.Reverse
		}
		p.Set(x, y, ch, st)
	}
}

// Title not tracked in this minimal emulator.
func (s *Screen) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("screen %dx%d", s.w, s.h)
}
