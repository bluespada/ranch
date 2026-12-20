// Package uniprop provides Unicode extended grapheme cluster segmentation and
// terminal cell width. The tables are generated from a pinned Unicode Character
// Database version by go generate ./internal/uniprop.
package uniprop

//go:generate go run ./gen

// classRange maps a code point range to a numeric property value.
type classRange struct {
	lo, hi rune
	class  uint8
}

// pairRange maps a code point range to a binary property.
type pairRange struct {
	lo, hi rune
}

const (
	gcbOther uint8 = iota
	gcbCR
	gcbLF
	gcbControl
	gcbExtend
	gcbZWJ
	gcbRegionalIndicator
	gcbPrepend
	gcbSpacingMark
	gcbL
	gcbV
	gcbT
	gcbLV
	gcbLVT
)

const (
	incbNone uint8 = iota
	incbConsonant
	incbExtend
	incbLinker
)

func classAt(r rune, ranges []classRange) uint8 {
	lo, hi := 0, len(ranges)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		span := ranges[mid]
		if r < span.lo {
			hi = mid
		} else if r > span.hi {
			lo = mid + 1
		} else {
			return span.class
		}
	}
	return 0
}

func inPairs(r rune, ranges []pairRange) bool {
	lo, hi := 0, len(ranges)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		span := ranges[mid]
		if r < span.lo {
			hi = mid
		} else if r > span.hi {
			lo = mid + 1
		} else {
			return true
		}
	}
	return false
}

func gcbOf(r rune) uint8 {
	if r < 0x80 {
		return asciiGCB(byte(r))
	}
	return uint8(propOf(r) & propGCBMask)
}

func asciiGCB(b byte) uint8 {
	switch b {
	case '\r':
		return gcbCR
	case '\n':
		return gcbLF
	}
	if b < 0x20 || b == 0x7F {
		return gcbControl
	}
	return gcbOther
}

func incbOf(r rune) uint8 {
	if r < 0x80 {
		return incbNone
	}
	return uint8((propOf(r) >> propINCBShift) & 0x3)
}

func isExtendedPictographic(r rune) bool {
	if r < 0x80 {
		return false
	}
	return propOf(r)&propEP != 0
}

func isEmojiPresentation(r rune) bool {
	if r < 0x80 {
		return false
	}
	return propOf(r)&propEmojiPres != 0
}

func isEmoji(r rune) bool {
	if r < 0x80 {
		return r == '#' || r == '*' || (r >= '0' && r <= '9')
	}
	return propOf(r)&propEmoji != 0
}

func isWide(r rune) bool {
	if r < 0x80 {
		return false
	}
	return propOf(r)&propWide != 0
}
