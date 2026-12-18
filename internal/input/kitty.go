package input

import (
	"strings"
	"unicode"
	"unicode/utf8"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

const (
	keyExtended pkginput.KeyCode = 0x110000

	keyKpEnter    pkginput.KeyCode = 0x11000e
	keyKpEqual    pkginput.KeyCode = 0x11000f
	keyKpMultiply pkginput.KeyCode = 0x110010
	keyKpPlus     pkginput.KeyCode = 0x110011
	keyKpComma    pkginput.KeyCode = 0x110012
	keyKpMinus    pkginput.KeyCode = 0x110013
	keyKpDecimal  pkginput.KeyCode = 0x110014
	keyKpDivide   pkginput.KeyCode = 0x110015
	keyKp0        pkginput.KeyCode = 0x110016
	keyKpSep      pkginput.KeyCode = 0x110020
	keyKpUp       pkginput.KeyCode = 0x110021
	keyKpDown     pkginput.KeyCode = 0x110022
	keyKpLeft     pkginput.KeyCode = 0x110023
	keyKpRight    pkginput.KeyCode = 0x110024
	keyKpPgUp     pkginput.KeyCode = 0x110025
	keyKpPgDown   pkginput.KeyCode = 0x110026
	keyKpHome     pkginput.KeyCode = 0x110027
	keyKpEnd      pkginput.KeyCode = 0x110028
	keyKpInsert   pkginput.KeyCode = 0x110029
	keyKpDelete   pkginput.KeyCode = 0x11002a
	keyKpBegin    pkginput.KeyCode = 0x11002b

	keyF1 pkginput.KeyCode = 0x11002c

	keyCapsLock    pkginput.KeyCode = 0x11006b
	keyScrollLock  pkginput.KeyCode = 0x11006c
	keyNumLock     pkginput.KeyCode = 0x11006d
	keyPrintScreen pkginput.KeyCode = 0x11006e
	keyPause       pkginput.KeyCode = 0x11006f
	keyMenu        pkginput.KeyCode = 0x110070
	keyMediaPlay   pkginput.KeyCode = 0x110071
	keyLeftShift   pkginput.KeyCode = 0x11007e
	keyLeftAlt     pkginput.KeyCode = 0x11007f
	keyLeftCtrl    pkginput.KeyCode = 0x110080
	keyLeftSuper   pkginput.KeyCode = 0x110081
	keyLeftHyper   pkginput.KeyCode = 0x110082
	keyLeftMeta    pkginput.KeyCode = 0x110083
	keyRightShift  pkginput.KeyCode = 0x110084
	keyRightAlt    pkginput.KeyCode = 0x110085
	keyRightCtrl   pkginput.KeyCode = 0x110086
	keyRightSuper  pkginput.KeyCode = 0x110087
	keyRightHyper  pkginput.KeyCode = 0x110088
	keyRightMeta   pkginput.KeyCode = 0x110089
	keyIsoLevel3   pkginput.KeyCode = 0x11008a
	keyIsoLevel5   pkginput.KeyCode = 0x11008b
)

// XInput modifier bit layout: shift, alt, ctrl, meta, hyper, super, caps lock,
// num lock. The legacy CSI and modifyOtherKeys parameters use this layout, and
// kitty modifier bits are converted into it before the text rules are applied.
const (
	xModShift uint32 = 1 << 0
	xModAlt   uint32 = 1 << 1
	xModCtrl  uint32 = 1 << 2
	xModSuper uint32 = 1 << 5
	xModCaps  uint32 = 1 << 6
)

func pkgModsFromXInputBits(bits uint32) pkginput.Mods {
	var mods pkginput.Mods
	if bits&xModShift != 0 {
		mods |= pkginput.ModShift
	}
	if bits&xModAlt != 0 {
		mods |= pkginput.ModAlt
	}
	if bits&xModCtrl != 0 {
		mods |= pkginput.ModCtrl
	}
	if bits&xModSuper != 0 {
		mods |= pkginput.ModSuper
	}
	return mods
}

func toXInputMod(bits uint32) uint32 {
	var out uint32
	if bits&(1<<0) != 0 {
		out |= xModShift
	}
	if bits&(1<<1) != 0 {
		out |= xModAlt
	}
	if bits&(1<<2) != 0 {
		out |= xModCtrl
	}
	if bits&(1<<3) != 0 {
		out |= xModSuper
	}
	if bits&(1<<4) != 0 {
		out |= 1 << 4
	}
	if bits&(1<<5) != 0 {
		out |= 1 << 3
	}
	if bits&(1<<6) != 0 {
		out |= 1 << 6
	}
	if bits&(1<<7) != 0 {
		out |= 1 << 7
	}
	return out
}

func kittyKey(code int) (pkginput.KeyCode, uint32, bool) {
	switch code {
	case 0:
		return pkginput.KeySpace, xModCtrl, true
	case 0x08, 0x7f:
		return pkginput.KeyBackspace, 0, true
	case 0x09:
		return pkginput.KeyTab, 0, true
	case 0x0d:
		return pkginput.KeyEnter, 0, true
	case 0x1b:
		return pkginput.KeyEsc, 0, true
	case 57344:
		return pkginput.KeyEsc, 0, true
	case 57345:
		return pkginput.KeyEnter, 0, true
	case 57346:
		return pkginput.KeyTab, 0, true
	case 57347:
		return pkginput.KeyBackspace, 0, true
	case 57348:
		return pkginput.KeyInsert, 0, true
	case 57349:
		return pkginput.KeyDelete, 0, true
	case 57350:
		return pkginput.KeyLeft, 0, true
	case 57351:
		return pkginput.KeyRight, 0, true
	case 57352:
		return pkginput.KeyUp, 0, true
	case 57353:
		return pkginput.KeyDown, 0, true
	case 57354:
		return pkginput.KeyPgUp, 0, true
	case 57355:
		return pkginput.KeyPgDown, 0, true
	case 57356:
		return pkginput.KeyHome, 0, true
	case 57357:
		return pkginput.KeyEnd, 0, true
	case 57358:
		return keyCapsLock, 0, true
	case 57359:
		return keyScrollLock, 0, true
	case 57360:
		return keyNumLock, 0, true
	case 57361:
		return keyPrintScreen, 0, true
	case 57362:
		return keyPause, 0, true
	case 57363:
		return keyMenu, 0, true
	case 57399, 57400, 57401, 57402, 57403, 57404, 57405, 57406, 57407, 57408:
		return keyKp0 + pkginput.KeyCode(code-57399), 0, true
	case 57409:
		return keyKpDecimal, 0, true
	case 57410:
		return keyKpDivide, 0, true
	case 57411:
		return keyKpMultiply, 0, true
	case 57412:
		return keyKpMinus, 0, true
	case 57413:
		return keyKpPlus, 0, true
	case 57414:
		return keyKpEnter, 0, true
	case 57415:
		return keyKpEqual, 0, true
	case 57416:
		return keyKpSep, 0, true
	case 57417:
		return keyKpLeft, 0, true
	case 57418:
		return keyKpRight, 0, true
	case 57419:
		return keyKpUp, 0, true
	case 57420:
		return keyKpDown, 0, true
	case 57421:
		return keyKpPgUp, 0, true
	case 57422:
		return keyKpPgDown, 0, true
	case 57423:
		return keyKpHome, 0, true
	case 57424:
		return keyKpEnd, 0, true
	case 57425:
		return keyKpInsert, 0, true
	case 57426:
		return keyKpDelete, 0, true
	case 57427:
		return keyKpBegin, 0, true
	case 57428, 57429, 57430, 57431, 57432, 57433, 57434, 57435, 57436, 57437:
		return keyMediaPlay + pkginput.KeyCode(code-57428), 0, true
	case 57438, 57439, 57440:
		return keyMediaPlay + 10 + pkginput.KeyCode(code-57438), 0, true
	case 57441:
		return keyLeftShift, 0, true
	case 57442:
		return keyLeftCtrl, 0, true
	case 57443:
		return keyLeftAlt, 0, true
	case 57444:
		return keyLeftSuper, 0, true
	case 57445:
		return keyLeftHyper, 0, true
	case 57446:
		return keyLeftMeta, 0, true
	case 57447:
		return keyRightShift, 0, true
	case 57448:
		return keyRightCtrl, 0, true
	case 57449:
		return keyRightAlt, 0, true
	case 57450:
		return keyRightSuper, 0, true
	case 57451:
		return keyRightHyper, 0, true
	case 57452:
		return keyRightMeta, 0, true
	case 57453:
		return keyIsoLevel3, 0, true
	case 57454:
		return keyIsoLevel5, 0, true
	}
	if code >= 0x01 && code <= 0x1a {
		return pkginput.KeyCode(code + 0x60), xModCtrl, true
	}
	if code >= 0x1c && code <= 0x1f {
		return pkginput.KeyCode(code + 0x40), xModCtrl, true
	}
	if code >= 57364 && code <= 57398 {
		return keyF1 + pkginput.KeyCode(code-57364), 0, true
	}
	return 0, 0, false
}

// decodeKitty decodes the Kitty keyboard protocol CSI u form:
// codepoint[:shifted[:base]];modifiers[:event]u.
func decodeKitty(c csi) Decoded {
	if len(c.params) == 0 {
		return Decoded{}
	}
	codeParam := c.val(0, 0, 1)
	shiftedParam := c.val(0, 1, 0)
	code, implicit, mapped := kittyKey(codeParam)
	if !mapped {
		r := rune(codeParam)
		if !utf8.ValidRune(r) {
			r = utf8.RuneError
		}
		code = pkginput.KeyCode(r)
	}
	rawMod := c.val(1, 0, 1)
	xmod := implicit
	if rawMod > 1 {
		xmod = toXInputMod(uint32(rawMod - 1))
	}
	mods := pkgModsFromXInputBits(xmod)

	var builder strings.Builder
	for field := 2; field < len(c.params); field++ {
		for _, sub := range c.params[field].subs {
			if sub > 0 {
				builder.WriteRune(rune(sub))
			}
		}
	}
	text := builder.String()

	r := rune(code)
	allowedText := xmod <= xModShift || xmod == xModCaps || xmod == xModShift|xModCaps
	if text == "" && unicode.IsPrint(r) && allowedText {
		if xmod == 0 {
			text = string(r)
		} else if shiftedParam != 0 && unicode.IsPrint(rune(shiftedParam)) {
			text = string(rune(shiftedParam))
		} else {
			text = string(unicode.ToUpper(r))
		}
	}

	kind := pkginput.KeyPress
	switch c.val(1, 1, 1) {
	case 2:
		kind = pkginput.KeyRepeat
	case 3:
		kind = pkginput.KeyRelease
	}
	return keyDecoded(pkginput.Key{Code: code, Text: text, Mods: mods, Kind: kind})
}
