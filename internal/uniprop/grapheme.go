package uniprop

import "unicode/utf8"

// FirstCluster reports the byte length and cell width of the first extended
// grapheme cluster in s. It reports 0, 0 when s is empty.
func FirstCluster(s string) (size, width int) {
	if s == "" {
		return 0, 0
	}
	if c := s[0]; c < utf8.RuneSelf {
		if c >= 0x20 && c < 0x7F && (len(s) == 1 || s[1] < utf8.RuneSelf) {
			return 1, 1
		}
		if c == '\r' && len(s) > 1 && s[1] == '\n' {
			return 2, 0
		}
		if c < 0x20 || c == 0x7F {
			return 1, 0
		}
	}

	var (
		next       int
		first      rune
		firstClass uint8
		prevClass  uint8
		riRun      int
		riCount    int
		epExtend   bool
		epZWJ      bool
		linkExtend bool
		hasEmoji   bool
		hasEP      bool
		hasZWJ     bool
		vs         int8 = -1 // 0: VS15, 1: VS16
		sum        int
	)

	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			if i == 0 {
				return 1, 1
			}
			break
		}
		class := gcbOf(r)
		incb := incbOf(r)
		ep := isExtendedPictographic(r)

		if i > 0 && graphemeBreak(prevClass, class, incb, ep, riRun, epZWJ, linkExtend) {
			break
		}
		if i == 0 {
			first = r
			firstClass = class
		}

		epExtend, epZWJ = advanceGB11(epExtend, class, ep)
		linkExtend = incb == incbLinker || (linkExtend && incb == incbExtend)

		if class == gcbRegionalIndicator {
			riRun++
			riCount++
		} else {
			riRun = 0
		}
		if isEmojiPresentation(r) {
			hasEmoji = true
		}
		if ep {
			hasEP = true
		}
		if class == gcbZWJ {
			hasZWJ = true
		}
		switch r {
		case 0xFE0E:
			vs = 0
		case 0xFE0F:
			vs = 1
		}
		sum += RuneWidth(r)
		prevClass = class
		i += n
		next = i
	}

	return next, clusterWidth(first, firstClass, riCount, hasEmoji, hasEP, hasZWJ, vs, sum)
}

// advanceGB11 advances the state for the GB11 rule: Extended_Pictographic
// Extend* ZWJ x Extended_Pictographic.
func advanceGB11(epExtend bool, class uint8, ep bool) (nextExtend, nextZWJ bool) {
	nextZWJ = class == gcbZWJ && epExtend
	nextExtend = ep || (epExtend && class == gcbExtend)
	return nextExtend, nextZWJ
}

// graphemeBreak reports whether UAX #29 places a boundary between a rune of
// prevClass and the rune with curClass.
func graphemeBreak(prevClass, curClass, incb uint8, ep bool, riRun int, epZWJ, linkExtend bool) bool {
	if prevClass == gcbCR && curClass == gcbLF {
		return false
	}
	if prevClass == gcbControl || prevClass == gcbCR || prevClass == gcbLF {
		return true
	}
	if curClass == gcbControl || curClass == gcbCR || curClass == gcbLF {
		return true
	}
	switch prevClass {
	case gcbL:
		if curClass == gcbL || curClass == gcbV || curClass == gcbLV || curClass == gcbLVT {
			return false
		}
	case gcbLV, gcbV:
		if curClass == gcbV || curClass == gcbT {
			return false
		}
	case gcbLVT, gcbT:
		if curClass == gcbT {
			return false
		}
	}
	if curClass == gcbExtend || curClass == gcbZWJ {
		return false
	}
	if curClass == gcbSpacingMark {
		return false
	}
	if prevClass == gcbPrepend {
		return false
	}
	if incb == incbConsonant && linkExtend {
		return false
	}
	if ep && epZWJ {
		return false
	}
	if curClass == gcbRegionalIndicator && prevClass == gcbRegionalIndicator && riRun%2 == 1 {
		return false
	}
	return true
}
