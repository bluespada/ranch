// Package input frames and decodes terminal input into the events ranch
// dispatches.
package input

import (
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

// ReplyKind identifies a terminal reply that is not an input event.
type ReplyKind uint8

const (
	// ReplyCursorPosition is the answer to the CSI 6n cursor position query.
	ReplyCursorPosition ReplyKind = iota
	// ReplySelectionColor is an OSC 17 or OSC 19 selection color reply.
	ReplySelectionColor
)

// Reply is a terminal answer separated from the events the application
// handles.
type Reply struct {
	Kind ReplyKind
	// Row and Column are zero-based cell coordinates for ReplyCursorPosition.
	Row    int
	Column int
	// Command and Data carry an OSC command number and its payload for
	// ReplySelectionColor.
	Command int
	Data    string
}

// Decoded is one framed sequence's outcome: either an input event, a terminal
// reply, or neither when the sequence is ignored.
type Decoded struct {
	Event pkginput.Event
	Reply *Reply
}

// Decoder maps one complete frame to a ranch event or terminal reply. It is
// not safe for concurrent use except for ExpectCursorReport, which is atomic so
// the engine loop can mark a pending query while the reader goroutine decodes.
type Decoder struct {
	pendingCursor atomic.Bool
}

// NewDecoder returns a decoder with no pending cursor query.
func NewDecoder() *Decoder {
	return &Decoder{}
}

// ExpectCursorReport records whether the engine has an outstanding CSI 6n query.
// Without one, CSI row;col R sequences stay F3 key events instead of being
// consumed as cursor reports.
func (d *Decoder) ExpectCursorReport(pending bool) {
	d.pendingCursor.Store(pending)
}

// Decode maps frame to its event or reply.
func (d *Decoder) Decode(frame Frame) Decoded {
	if frame.Kind == FramePaste {
		// Paste was dropped by the old translation layer and the engine does
		// not handle it yet; keep that observable behavior.
		return Decoded{}
	}
	return d.decodeSequence(frame.Data, 0)
}

func (d *Decoder) decodeSequence(raw []byte, depth int) Decoded {
	if len(raw) == 0 || depth > 2 {
		return Decoded{}
	}
	if raw[0] != 0x1b {
		return decodePlain(raw)
	}
	if len(raw) == 1 {
		return keyDecoded(pkginput.Key{Code: pkginput.KeyEsc})
	}
	if raw[1] == 0x1b {
		if len(raw) == 2 {
			return keyDecoded(pkginput.Key{Code: pkginput.KeyEsc, Mods: pkginput.ModAlt})
		}
		prefix := raw[2:]
		if isIntroducer(raw[2]) {
			prefix = raw[1:]
		}
		decoded := d.decodeSequence(prefix, depth+1)
		if key, ok := decoded.Event.(pkginput.Key); ok {
			key.Mods |= pkginput.ModAlt
			key.Text = ""
			return Decoded{Event: key}
		}
		return Decoded{}
	}
	switch raw[1] {
	case '[':
		if len(raw) == 2 {
			return decodeAlt(raw[1:])
		}
		return d.decodeCSI(raw)
	case ']':
		if len(raw) == 2 {
			return decodeAlt(raw[1:])
		}
		return decodeOSC(raw)
	case 'O':
		if len(raw) == 2 {
			return decodeAlt(raw[1:])
		}
		return decodeSS3(raw)
	case 'P', '_', '^', 'X':
		if len(raw) == 2 {
			return decodeAlt(raw[1:])
		}
		return Decoded{}
	default:
		return decodeAlt(raw[1:])
	}
}

func keyDecoded(key pkginput.Key) Decoded {
	if key.Kind == 0 {
		key.Kind = pkginput.KeyPress
	}
	return Decoded{Event: key}
}

func decodeAlt(rest []byte) Decoded {
	if len(rest) == 0 {
		return keyDecoded(pkginput.Key{Code: pkginput.KeyEsc})
	}
	if !utf8.Valid(rest) {
		if len(rest) == 1 {
			return decodeRawHighByte(rest[0])
		}
		return keyDecoded(pkginput.Key{Code: pkginput.KeyEsc})
	}
	decoded := decodePlain(rest)
	key, ok := decoded.Event.(pkginput.Key)
	if !ok {
		return Decoded{}
	}
	key.Mods |= pkginput.ModAlt
	key.Text = ""
	return Decoded{Event: key}
}

func decodePlain(raw []byte) Decoded {
	if len(raw) == 0 {
		return Decoded{}
	}
	b := raw[0]
	if b < 0x80 {
		if b == 0x1b {
			return keyDecoded(pkginput.Key{Code: pkginput.KeyEsc})
		}
		if b == 0x20 {
			return keyDecoded(pkginput.Key{Code: pkginput.KeySpace, Text: " "})
		}
		if b >= 0x21 && b <= 0x7e {
			code := pkginput.KeyCode(b)
			text := string(b)
			var mods pkginput.Mods
			if code >= 'A' && code <= 'Z' {
				code = pkginput.KeyCode(unicode.ToLower(rune(code)))
				mods |= pkginput.ModShift
			}
			return keyDecoded(pkginput.Key{Code: code, Text: text, Mods: mods})
		}
		return keyDecoded(controlKey(b))
	}
	if !utf8.Valid(raw) {
		if len(raw) == 1 {
			return decodeRawHighByte(raw[0])
		}
		return Decoded{}
	}
	r, size := utf8.DecodeRune(raw)
	if len(raw) > size {
		return keyDecoded(pkginput.Key{Code: keyExtended, Text: string(raw)})
	}
	return keyDecoded(pkginput.Key{Code: pkginput.KeyCode(r), Text: string(raw)})
}

func decodeRawHighByte(b byte) Decoded {
	if b >= 0x80 && b <= 0x9f {
		return keyDecoded(pkginput.Key{
			Code: pkginput.KeyCode(b - 0x40),
			Mods: pkginput.ModCtrl | pkginput.ModAlt,
		})
	}
	// Legacy 8-bit meta encoding sets the high bit on an ASCII key.
	low := b & 0x7f
	key := asciiKey(low)
	key.Mods |= pkginput.ModAlt
	key.Text = ""
	return keyDecoded(key)
}

func asciiKey(b byte) pkginput.Key {
	if b == 0x20 {
		return pkginput.Key{Code: pkginput.KeySpace, Text: " "}
	}
	if b >= 0x21 && b <= 0x7e {
		code := pkginput.KeyCode(b)
		text := string(b)
		var mods pkginput.Mods
		if code >= 'A' && code <= 'Z' {
			code = pkginput.KeyCode(unicode.ToLower(rune(code)))
			mods |= pkginput.ModShift
		}
		return pkginput.Key{Code: code, Text: text, Mods: mods}
	}
	return controlKey(b)
}

func controlKey(b byte) pkginput.Key {
	switch b {
	case 0x00:
		return pkginput.Key{Code: pkginput.KeySpace, Mods: pkginput.ModCtrl}
	case 0x08:
		return pkginput.Key{Code: 'h', Mods: pkginput.ModCtrl}
	case 0x09:
		return pkginput.Key{Code: pkginput.KeyTab}
	case 0x0d:
		return pkginput.Key{Code: pkginput.KeyEnter}
	case 0x1b:
		return pkginput.Key{Code: pkginput.KeyEsc}
	case 0x7f:
		return pkginput.Key{Code: pkginput.KeyBackspace}
	default:
		if b >= 0x01 && b <= 0x1a {
			return pkginput.Key{Code: pkginput.KeyCode(b + 0x60), Mods: pkginput.ModCtrl}
		}
		if b >= 0x1c && b <= 0x1f {
			return pkginput.Key{Code: pkginput.KeyCode(b + 0x40), Mods: pkginput.ModCtrl}
		}
		return pkginput.Key{Code: pkginput.KeyCode(b)}
	}
}
