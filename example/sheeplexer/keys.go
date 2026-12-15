package main

import "github.com/bluespada/ranch"

// encodeKey converts a ranch key event into bytes for a pty child.
func encodeKey(key ranch.Key) []byte {
	if key.Kind == ranch.KeyRelease {
		return nil
	}
	if key.Mods&ranch.ModCtrl != 0 && key.Code >= 'a' && key.Code <= 'z' {
		b := byte(key.Code - 'a' + 1)
		if key.Mods&ranch.ModAlt != 0 {
			return []byte{0x1b, b}
		}
		return []byte{b}
	}
	if key.Text != "" {
		return []byte(key.Text)
	}
	var sequence string
	switch key.Code {
	case ranch.KeyEsc:
		sequence = "\x1b"
	case ranch.KeyEnter:
		sequence = "\r"
	case ranch.KeyTab:
		sequence = "\t"
	case ranch.KeyBackspace:
		sequence = "\x7f"
	case ranch.KeySpace:
		sequence = " "
	case ranch.KeyUp:
		sequence = "\x1b[A"
	case ranch.KeyDown:
		sequence = "\x1b[B"
	case ranch.KeyRight:
		sequence = "\x1b[C"
	case ranch.KeyLeft:
		sequence = "\x1b[D"
	case ranch.KeyHome:
		sequence = "\x1b[H"
	case ranch.KeyEnd:
		sequence = "\x1b[F"
	case ranch.KeyPgUp:
		sequence = "\x1b[5~"
	case ranch.KeyPgDown:
		sequence = "\x1b[6~"
	case ranch.KeyInsert:
		sequence = "\x1b[2~"
	case ranch.KeyDelete:
		sequence = "\x1b[3~"
	default:
		if key.Code > 0 && key.Code < 0x110000 {
			sequence = string(rune(key.Code))
		}
	}
	if sequence == "" {
		return nil
	}
	if key.Mods&ranch.ModAlt != 0 && len(sequence) == 1 {
		return []byte{0x1b, sequence[0]}
	}
	return []byte(sequence)
}

// encodeCode converts a key code without text, such as one produced by a
// binding, into bytes.
func encodeCode(code ranch.KeyCode) []byte {
	return encodeKey(ranch.Key{Code: code})
}
