package input

import (
	"bytes"
	"strconv"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

func (d *Decoder) decodeCSI(raw []byte) Decoded {
	c, ok := parseCSI(raw)
	if !ok {
		return Decoded{}
	}
	if c.prefix != 0 {
		switch c.prefix {
		case '<':
			if c.final == 'M' || c.final == 'm' {
				return decodeSGRMouse(c)
			}
		case '?':
			if c.final == 'R' && d.pendingCursor.Load() && c.flatCount() == 2 {
				return cursorReply(c)
			}
		}
		return Decoded{}
	}
	switch c.final {
	case 'u':
		return decodeKitty(c)
	case '~':
		return decodeTilde(c)
	case 'R':
		return d.decodeCursorOrF3(c)
	case 'M':
		if len(raw) == 6 && raw[2] == 'M' {
			return decodeX10Mouse(raw)
		}
		return Decoded{}
	case 'A':
		return legacyCSIKey(c, pkginput.Key{Code: pkginput.KeyUp})
	case 'B':
		return legacyCSIKey(c, pkginput.Key{Code: pkginput.KeyDown})
	case 'C':
		return legacyCSIKey(c, pkginput.Key{Code: pkginput.KeyRight})
	case 'D':
		return legacyCSIKey(c, pkginput.Key{Code: pkginput.KeyLeft})
	case 'a':
		return legacyCSIKey(c, pkginput.Key{Code: pkginput.KeyUp, Mods: pkginput.ModShift})
	case 'b':
		return legacyCSIKey(c, pkginput.Key{Code: pkginput.KeyDown, Mods: pkginput.ModShift})
	case 'c':
		return legacyCSIKey(c, pkginput.Key{Code: pkginput.KeyRight, Mods: pkginput.ModShift})
	case 'd':
		return legacyCSIKey(c, pkginput.Key{Code: pkginput.KeyLeft, Mods: pkginput.ModShift})
	case 'E':
		return legacyCSIKey(c, pkginput.Key{Code: pkginput.KeyHome})
	case 'F':
		return legacyCSIKey(c, pkginput.Key{Code: pkginput.KeyEnd})
	case 'H':
		return legacyCSIKey(c, pkginput.Key{Code: pkginput.KeyHome})
	case 'P':
		return legacyCSIKey(c, pkginput.Key{Code: fKey(1)})
	case 'Q':
		return legacyCSIKey(c, pkginput.Key{Code: fKey(2)})
	case 'S':
		return legacyCSIKey(c, pkginput.Key{Code: fKey(4)})
	case 'Z':
		return legacyCSIKey(c, pkginput.Key{Code: pkginput.KeyTab, Mods: pkginput.ModShift})
	}
	return Decoded{}
}

func (d *Decoder) decodeCursorOrF3(c csi) Decoded {
	if d.pendingCursor.Load() && c.flatCount() == 2 {
		return cursorReply(c)
	}
	if len(c.params) == 0 {
		return keyDecoded(pkginput.Key{Code: fKey(3)})
	}
	if c.flatCount() != 2 {
		return Decoded{}
	}
	if c.val(0, 0, 1) != 1 {
		// A stale row;col report with no pending query must not reach the
		// application as F3.
		return Decoded{}
	}
	mod := c.val(1, 0, 1)
	if mod == 0 {
		mod = 1
	}
	key := pkginput.Key{Code: fKey(3)}
	if mod > 1 {
		key.Mods |= pkgModsFromXInputBits(uint32(mod - 1))
	}
	key.Kind = kittyExtKind(c)
	return keyDecoded(key)
}

func cursorReply(c csi) Decoded {
	row := c.val(0, 0, 1)
	col := c.val(1, 0, 1)
	return Decoded{Reply: &Reply{
		Kind:   ReplyCursorPosition,
		Row:    row - 1,
		Column: col - 1,
	}}
}

func legacyCSIKey(c csi, key pkginput.Key) Decoded {
	id := c.val(0, 0, 1)
	if id == 0 {
		id = 1
	}
	mod := c.val(1, 0, 1)
	if mod == 0 {
		mod = 1
	}
	if len(c.params) > 1 && id == 1 && mod > 1 {
		key.Mods |= pkgModsFromXInputBits(uint32(mod - 1))
	}
	if id == 1 {
		key.Kind = kittyExtKind(c)
	}
	return keyDecoded(key)
}

// kittyExtKind reads the kitty keyboard event type from a legacy CSI or tilde
// sequence's modifier subparameter.
func kittyExtKind(c csi) pkginput.KeyKind {
	if c.val(0, 0, 1) != 1 || c.subCount(1) < 2 {
		return pkginput.KeyPress
	}
	switch c.val(1, 1, 1) {
	case 2:
		return pkginput.KeyRepeat
	case 3:
		return pkginput.KeyRelease
	}
	return pkginput.KeyPress
}

func fKey(n int) pkginput.KeyCode {
	return keyF1 + pkginput.KeyCode(n-1)
}

func decodeTilde(c csi) Decoded {
	if !c.hasField(0) {
		return Decoded{}
	}
	param := c.val(0, 0, -1)
	if param < 0 {
		return Decoded{}
	}
	if param == 27 {
		return decodeModifyOtherKeys(c)
	}
	if param == 200 || param == 201 {
		return Decoded{}
	}
	var key pkginput.Key
	switch {
	case param == 1 || param == 7:
		key.Code = pkginput.KeyHome
	case param == 2:
		key.Code = pkginput.KeyInsert
	case param == 3:
		key.Code = pkginput.KeyDelete
	case param == 4 || param == 8:
		key.Code = pkginput.KeyEnd
	case param == 5:
		key.Code = pkginput.KeyPgUp
	case param == 6:
		key.Code = pkginput.KeyPgDown
	case param >= 11 && param <= 15:
		key.Code = fKey(param - 10)
	case param >= 17 && param <= 21:
		key.Code = fKey(param - 11)
	case param >= 23 && param <= 26:
		key.Code = fKey(param - 12)
	case param == 28 || param == 29:
		key.Code = fKey(param - 13)
	case param >= 31 && param <= 34:
		key.Code = fKey(param - 14)
	default:
		return Decoded{}
	}
	mod := c.val(1, 0, -1)
	if len(c.params) > 1 && mod > 1 {
		key.Mods |= pkgModsFromXInputBits(uint32(mod - 1))
	}
	key.Kind = kittyExtKind(c)
	return keyDecoded(key)
}

func decodeModifyOtherKeys(c csi) Decoded {
	if len(c.params) != 3 {
		return Decoded{}
	}
	xmod := c.val(1, 0, 1)
	xrune := c.val(2, 0, 1)
	var bits uint32
	if xmod > 1 {
		bits = uint32(xmod - 1)
	}
	r := rune(xrune)
	var code pkginput.KeyCode
	switch r {
	case 0x08, 0x7f:
		code = pkginput.KeyBackspace
	case 0x09:
		code = pkginput.KeyTab
	case 0x0d:
		code = pkginput.KeyEnter
	case 0x1b:
		code = pkginput.KeyEsc
	default:
		code = pkginput.KeyCode(r)
	}
	key := pkginput.Key{Code: code, Mods: pkgModsFromXInputBits(bits)}
	if code == pkginput.KeyCode(r) && bits <= xModShift {
		key.Text = string(r)
	}
	return keyDecoded(key)
}

func decodeOSC(raw []byte) Decoded {
	if len(raw) < 3 || raw[0] != 0x1b || raw[1] != ']' {
		return Decoded{}
	}
	body := raw[2:]
	switch {
	case bytes.HasSuffix(body, []byte{0x07}):
		body = body[:len(body)-1]
	case bytes.HasSuffix(body, []byte{0x1b, '\\'}):
		body = body[:len(body)-2]
	default:
		return Decoded{}
	}
	command, data, ok := bytes.Cut(body, []byte{';'})
	if !ok {
		return Decoded{}
	}
	value, err := strconv.Atoi(string(command))
	if err != nil {
		return Decoded{}
	}
	switch value {
	case 17, 19:
		return Decoded{Reply: &Reply{
			Kind:    ReplySelectionColor,
			Command: value,
			Data:    string(data),
		}}
	}
	return Decoded{}
}

func decodeSS3(raw []byte) Decoded {
	if len(raw) < 3 || raw[0] != 0x1b || raw[1] != 'O' {
		return Decoded{}
	}
	i := 2
	mod := 0
	for i < len(raw) && raw[i] >= '0' && raw[i] <= '9' {
		mod = mod*10 + int(raw[i]-'0')
		i++
	}
	if i >= len(raw) {
		return Decoded{}
	}
	var key pkginput.Key
	switch raw[i] {
	case 'a':
		key = pkginput.Key{Code: pkginput.KeyUp, Mods: pkginput.ModCtrl}
	case 'b':
		key = pkginput.Key{Code: pkginput.KeyDown, Mods: pkginput.ModCtrl}
	case 'c':
		key = pkginput.Key{Code: pkginput.KeyRight, Mods: pkginput.ModCtrl}
	case 'd':
		key = pkginput.Key{Code: pkginput.KeyLeft, Mods: pkginput.ModCtrl}
	case 'A':
		key.Code = pkginput.KeyUp
	case 'B':
		key.Code = pkginput.KeyDown
	case 'C':
		key.Code = pkginput.KeyRight
	case 'D':
		key.Code = pkginput.KeyLeft
	case 'E':
		key.Code = pkginput.KeyHome
	case 'F':
		key.Code = pkginput.KeyEnd
	case 'H':
		key.Code = pkginput.KeyHome
	case 'P':
		key.Code = fKey(1)
	case 'Q':
		key.Code = fKey(2)
	case 'R':
		key.Code = fKey(3)
	case 'S':
		key.Code = fKey(4)
	case 'M':
		key.Code = keyKpEnter
	case 'X':
		key.Code = keyKpEqual
	default:
		if raw[i] >= 'j' && raw[i] <= 'y' {
			key.Code = keyKpMultiply + pkginput.KeyCode(raw[i]-'j')
		} else {
			return Decoded{}
		}
	}
	if mod > 0 {
		key.Mods |= pkgModsFromXInputBits(uint32(mod - 1))
	}
	return keyDecoded(key)
}
