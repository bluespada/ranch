package input

import (
	"bytes"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/bluespada/ranch/internal/uniprop"
)

// FrameKind tells a complete terminal sequence from accumulated bracketed
// paste content.
type FrameKind uint8

const (
	// FrameSequence is one complete escape sequence, control byte or grapheme
	// cluster.
	FrameSequence FrameKind = iota
	// FramePaste is the content between ESC[200~ and ESC[201~.
	FramePaste
)

// Frame is one complete unit the framer hands to the decoder.
type Frame struct {
	Kind FrameKind
	Data []byte
}

// Timeouts bounds how long an incomplete sequence may wait for another byte.
type Timeouts struct {
	// LoneEsc is how long a single ESC byte waits before it becomes Escape.
	LoneEsc time.Duration
	// Sequence is how long any other incomplete sequence waits.
	Sequence time.Duration
	// Reply is how long an incomplete terminal reply waits for its terminator.
	Reply time.Duration
}

// DefaultTimeouts are the framer timeouts used when a policy leaves them unset.
var DefaultTimeouts = Timeouts{
	LoneEsc:  10 * time.Millisecond,
	Sequence: 50 * time.Millisecond,
	Reply:    5 * time.Second,
}

// Policy configures a Framer. Now is injectable so tests do not need wall-clock
// sleeps.
type Policy struct {
	Timeouts Timeouts
	Now      func() time.Time
}

var (
	pasteStart = []byte("\x1b[200~")
	pasteEnd   = []byte("\x1b[201~")
)

// Framer splits a raw byte stream into complete terminal sequences. It holds
// only the bytes of an unfinished sequence, so a chunk may split anywhere.
type Framer struct {
	timeouts      Timeouts
	now           func() time.Time
	buf           []byte
	last          time.Time
	paste         bool
	pasteScan     int
	cursorPending atomic.Bool
}

// NewFramer returns a framer using policy. Unset timeouts and clock fields use
// DefaultTimeouts and time.Now.
func NewFramer(policy Policy) *Framer {
	timeouts := policy.Timeouts
	if timeouts.LoneEsc <= 0 {
		timeouts.LoneEsc = DefaultTimeouts.LoneEsc
	}
	if timeouts.Sequence <= 0 {
		timeouts.Sequence = DefaultTimeouts.Sequence
	}
	if timeouts.Reply <= 0 {
		timeouts.Reply = DefaultTimeouts.Reply
	}
	now := policy.Now
	if now == nil {
		now = time.Now
	}
	return &Framer{timeouts: timeouts, now: now}
}

// Feed adds data and returns every complete frame it unlocks.
// SetCursorReplyPending tells the framer whether the engine has an outstanding
// CSI 6n query, so only a pending cursor report gets the Reply timeout.
func (f *Framer) SetCursorReplyPending(pending bool) {
	f.cursorPending.Store(pending)
}

func (f *Framer) Feed(data []byte) []Frame {
	if len(data) == 0 {
		return nil
	}
	f.last = f.now()
	if len(f.buf) == 0 {
		f.buf = append(f.buf[:0], data...)
	} else {
		f.buf = append(f.buf, data...)
	}
	return f.drain()
}

// NextDeadline reports when pending bytes time out. Only an open bracketed
// paste waits without a deadline; terminal replies use the Reply timeout.
func (f *Framer) NextDeadline() (time.Time, bool) {
	if len(f.buf) == 0 || f.paste {
		return time.Time{}, false
	}
	return f.last.Add(f.pendingTimeout()), true
}

func (f *Framer) pendingTimeout() time.Duration {
	if f.knownReplyHeader(f.buf) {
		return f.timeouts.Reply
	}
	if len(f.buf) == 1 && f.buf[0] == 0x1b {
		return f.timeouts.LoneEsc
	}
	return f.timeouts.Sequence
}

// Expire flushes the pending bytes when their timeout has passed at now. An
// incomplete terminal reply is discarded; other input is recovered as keys.
func (f *Framer) Expire(now time.Time) []Frame {
	if len(f.buf) == 0 || f.paste {
		return nil
	}
	timeout := f.pendingTimeout()
	if now.Before(f.last.Add(timeout)) {
		return nil
	}
	f.last = now
	if f.knownReplyHeader(f.buf) {
		f.consume(len(f.buf))
		return nil
	}
	frames := f.recoverTimeout()
	return append(frames, f.drain()...)
}

// FlushEOF returns every remaining complete frame and resolves an incomplete
// tail as if it had timed out. An incomplete known reply is discarded rather
// than turned into keys.
func (f *Framer) FlushEOF() []Frame {
	out := f.drain()
	if len(f.buf) == 0 {
		return out
	}
	if f.paste {
		data := bytes.Clone(f.buf)
		f.buf = f.buf[:0]
		f.paste = false
		f.pasteScan = 0
		return append(out, Frame{Kind: FramePaste, Data: data})
	}
	if f.knownReplyHeader(f.buf) {
		f.buf = f.buf[:0]
		return out
	}
	for len(f.buf) > 0 {
		out = append(out, f.recoverTimeout()...)
		out = append(out, f.drain()...)
		if len(f.buf) > 0 && f.knownReplyHeader(f.buf) {
			f.buf = f.buf[:0]
			break
		}
	}
	return out
}

func (f *Framer) drain() []Frame {
	var out []Frame
	for len(f.buf) > 0 {
		if f.paste {
			start := f.pasteScan
			if start > len(f.buf) {
				start = len(f.buf)
			}
			if idx := bytes.Index(f.buf[start:], pasteEnd); idx >= 0 {
				idx += start
				data := bytes.Clone(f.buf[:idx])
				f.consume(idx + len(pasteEnd))
				f.paste = false
				f.pasteScan = 0
				out = append(out, Frame{Kind: FramePaste, Data: data})
				continue
			}
			if n := len(f.buf) - (len(pasteEnd) - 1); n > 0 {
				f.pasteScan = n
			} else {
				f.pasteScan = 0
			}
			break
		}
		n, status := scanSequence(f.buf)
		switch status {
		case scanIncomplete:
			return out
		case scanCancel, scanDiscard:
			f.consume(n)
			continue
		case scanComplete:
			if bytes.Equal(f.buf[:n], pasteStart) {
				f.consume(n)
				f.paste = true
				f.pasteScan = 0
				continue
			}
			data := bytes.Clone(f.buf[:n])
			f.consume(n)
			out = append(out, Frame{Kind: FrameSequence, Data: data})
		}
	}
	return out
}

func (f *Framer) recoverTimeout() []Frame {
	if len(f.buf) == 0 {
		return nil
	}
	b := f.buf
	if b[0] == 0x1b && len(b) >= 2 {
		if b[1] == 0x1b {
			if len(b) >= 3 && isIntroducer(b[2]) {
				return f.takeSequence(1)
			}
			return f.takeSequence(2)
		}
		if isIntroducer(b[1]) {
			return f.takeSequence(2)
		}
		return f.takeSequence(1)
	}
	if b[0] == 0x1b {
		return f.takeSequence(1)
	}
	return f.takeSequence(len(b))
}

func (f *Framer) takeSequence(n int) []Frame {
	data := bytes.Clone(f.buf[:n])
	f.consume(n)
	return []Frame{{Kind: FrameSequence, Data: data}}
}

func (f *Framer) consume(n int) {
	if n >= len(f.buf) {
		if cap(f.buf) > 64<<10 {
			f.buf = nil
		} else {
			f.buf = f.buf[:0]
		}
		return
	}
	copy(f.buf, f.buf[n:])
	f.buf = f.buf[:len(f.buf)-n]
}

func isIntroducer(b byte) bool {
	switch b {
	case '[', ']', 'O', 'P', '_', '^', 'X':
		return true
	}
	return false
}

type scanStatus uint8

const (
	scanIncomplete scanStatus = iota
	scanComplete
	scanCancel
	scanDiscard
)

// scanSequence classifies the prefix of buf. A complete result returns the
// sequence length. scanDiscard returns the bytes before a new ESC or invalid
// byte, which stays in the buffer to be parsed again.
func scanSequence(buf []byte) (int, scanStatus) {
	if len(buf) == 0 {
		return 0, scanIncomplete
	}
	if buf[0] != 0x1b {
		return scanGround(buf)
	}
	if len(buf) == 1 {
		return 1, scanIncomplete
	}
	switch buf[1] {
	case 0x1b:
		if len(buf) == 2 {
			return 2, scanIncomplete
		}
		if isIntroducer(buf[2]) {
			n, status := scanSequence(buf[1:])
			if status == scanIncomplete {
				return len(buf), scanIncomplete
			}
			return 1 + n, status
		}
		if buf[2] < utf8.RuneSelf {
			return 3, scanComplete
		}
		if !utf8.FullRune(buf[2:]) {
			return len(buf), scanIncomplete
		}
		n, _ := firstClusterLen(buf[2:])
		return 2 + n, scanComplete
	case '[':
		return scanCSI(buf)
	case ']':
		return scanOSC(buf)
	case 'O':
		return scanSS3(buf)
	case 'P', '_', '^', 'X':
		return scanST(buf)
	default:
		if buf[1] < utf8.RuneSelf {
			return 2, scanComplete
		}
		if !utf8.FullRune(buf[1:]) {
			return len(buf), scanIncomplete
		}
		n, _ := firstClusterLen(buf[1:])
		return 1 + n, scanComplete
	}
}

func scanGround(buf []byte) (int, scanStatus) {
	c := buf[0]
	if c < utf8.RuneSelf {
		return 1, scanComplete
	}
	if !utf8.FullRune(buf) {
		return len(buf), scanIncomplete
	}
	n, _ := firstClusterLen(buf)
	if n <= 0 {
		return 1, scanComplete
	}
	return n, scanComplete
}

func scanCSI(buf []byte) (int, scanStatus) {
	if len(buf) < 2 {
		return len(buf), scanIncomplete
	}
	i := 2
	if i < len(buf) && buf[i] >= 0x3C && buf[i] <= 0x3F {
		i++
	}
	for i < len(buf) {
		c := buf[i]
		switch {
		case c == 0x1b:
			return i, scanDiscard
		case c == 0x18 || c == 0x1a:
			return i + 1, scanCancel
		case c >= 0x40 && c <= 0x7E:
			if i == 2 && c == 'M' {
				if len(buf) < 6 {
					return len(buf), scanIncomplete
				}
				return 6, scanComplete
			}
			return i + 1, scanComplete
		case c >= 0x20 && c <= 0x3F:
			i++
		default:
			return i, scanDiscard
		}
		if i > 4096 {
			return i, scanDiscard
		}
	}
	return len(buf), scanIncomplete
}

func scanOSC(buf []byte) (int, scanStatus) {
	if len(buf) < 2 {
		return len(buf), scanIncomplete
	}
	for i := 2; i < len(buf); i++ {
		c := buf[i]
		switch {
		case c == 0x07:
			return i + 1, scanComplete
		case c == 0x18 || c == 0x1a:
			return i + 1, scanCancel
		case c == 0x1b:
			if i+1 >= len(buf) {
				return len(buf), scanIncomplete
			}
			if buf[i+1] == '\\' {
				return i + 2, scanComplete
			}
			return i, scanDiscard
		}
	}
	return len(buf), scanIncomplete
}

func scanSS3(buf []byte) (int, scanStatus) {
	if len(buf) < 3 {
		return len(buf), scanIncomplete
	}
	for i := 2; i < len(buf); i++ {
		c := buf[i]
		switch {
		case c == 0x1b:
			return i, scanDiscard
		case c == 0x18 || c == 0x1a:
			return i + 1, scanCancel
		case c >= '0' && c <= '9':
			continue
		case c >= 0x21 && c <= 0x7E:
			return i + 1, scanComplete
		default:
			return i, scanDiscard
		}
	}
	return len(buf), scanIncomplete
}

func scanST(buf []byte) (int, scanStatus) {
	if len(buf) < 2 {
		return len(buf), scanIncomplete
	}
	for i := 2; i < len(buf); i++ {
		c := buf[i]
		switch {
		case c == 0x18 || c == 0x1a:
			return i + 1, scanCancel
		case c == 0x1b:
			if i+1 >= len(buf) {
				return len(buf), scanIncomplete
			}
			if buf[i+1] == '\\' {
				return i + 2, scanComplete
			}
			return i, scanDiscard
		}
	}
	return len(buf), scanIncomplete
}

var (
	osc17ReplyHeader = []byte("\x1b]17;")
	osc19ReplyHeader = []byte("\x1b]19;")
)

// knownReplyHeader reports whether buf begins with a reply to one of the
// queries the engine sends: the CSI cursor position report or the OSC 17/19
// selection color replies. A cursor reply prefix only counts while a query is
// pending, so Kitty sequences and malformed input keep the normal timeout.
func (f *Framer) knownReplyHeader(buf []byte) bool {
	return knownReplyHeader(buf, f.cursorPending.Load())
}

func knownReplyHeader(buf []byte, cursorPending bool) bool {
	if len(buf) < 2 || buf[0] != 0x1b {
		return false
	}
	switch buf[1] {
	case ']':
		return bytes.HasPrefix(buf, osc17ReplyHeader) || bytes.HasPrefix(buf, osc19ReplyHeader)
	case '[':
		return cursorPending && cursorReplyPrefix(buf)
	}
	return false
}

// cursorReplyPrefix reports whether buf is an incomplete prefix of a CSI row;col
// cursor position report.
func cursorReplyPrefix(buf []byte) bool {
	if len(buf) < 4 || buf[0] != 0x1b || buf[1] != '[' {
		return false
	}
	i := 2
	if buf[i] < '0' || buf[i] > '9' {
		return false
	}
	for i < len(buf) && buf[i] >= '0' && buf[i] <= '9' {
		i++
	}
	if i >= len(buf) || buf[i] != ';' {
		return false
	}
	i++
	for i < len(buf) && buf[i] >= '0' && buf[i] <= '9' {
		i++
	}
	return i == len(buf)
}

// firstClusterLen reports the length and width of the first grapheme cluster in
// b without copying the whole remaining chunk.
func firstClusterLen(b []byte) (int, int) {
	if len(b) == 0 {
		return 0, 0
	}
	limit := min(len(b), 64)
	for {
		n, w := uniprop.FirstCluster(string(b[:limit]))
		if limit < len(b) && (n == limit || !utf8.FullRune(b[n:limit])) {
			limit = min(len(b), limit*2)
			continue
		}
		return n, w
	}
}
