package element

import (
	"unicode"
	"unicode/utf8"
)

// RuneWidth reports how many terminal cells r occupies. Combining marks,
// control characters and other zero width runes report 0, East Asian wide runes
// and emoji report 2, everything else reports 1.
func RuneWidth(r rune) int {
	if r >= 0x20 && r < 0x7F {
		return 1
	}
	if r == 0 || r < 0x20 || (r >= 0x7F && r < 0xA0) {
		return 0
	}
	if r < 0x300 {
		if r == 0xAD {
			return 0
		}
		return 1
	}
	// Narrow punctuation and box drawing take the fast path.
	if r >= 0x2010 && r <= 0x2029 ||
		r >= 0x202F && r <= 0x205F ||
		r >= 0x2070 && r <= 0x20CF ||
		r >= 0x20F1 && r <= 0x2307 ||
		r >= 0x2500 && r <= 0x257F {
		return 1
	}
	if isWide(r) {
		// Combining marks inside a wide block.
		switch r {
		case 0x302A, 0x302B, 0x302C, 0x302D, 0x3099, 0x309A:
			return 0
		}
		return 2
	}
	if r >= 0x2010 && r <= 0x2029 ||
		r >= 0x202F && r <= 0x205F ||
		r >= 0x2070 && r <= 0x20CF ||
		r >= 0x20F1 && r <= 0x2CEE ||
		r >= 0x2CF2 && r <= 0x2D7E ||
		r >= 0x2D80 && r <= 0x2DDF ||
		r >= 0x2E00 && r <= 0x2E7F {
		return 1
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	return 1
}

// runeWidth reports the cell width of r, with an inlinable path for printable
// ASCII, which is most of the text a terminal frame holds.
func runeWidth(r rune) int {
	if r >= 0x20 && r < 0x7F {
		return 1
	}
	return RuneWidth(r)
}

// StringWidth reports how many terminal cells s occupies when drawn.
func StringWidth(s string) int {
	width := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c >= 0x20 && c < 0x7F {
			width++
			i++
			continue
		}
		if c < utf8.RuneSelf {
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		width += RuneWidth(r)
		i += size
	}
	return width
}

// wideRanges lists the code point ranges terminals draw in two cells. It covers
// the East Asian Wide and Fullwidth blocks plus the emoji characters with a wide
// default presentation; a rune outside it is assumed to be one cell wide.
// Variation selectors and emoji modifiers are zero-width marks attached to their
// base rune instead of ranges here.
var wideRanges = [...][2]rune{
	{0x1100, 0x115F},   // Hangul Jamo
	{0x231A, 0x231B},   // watch, hourglass
	{0x2329, 0x232A},   // angle brackets, East Asian wide
	{0x23E9, 0x23EC},   // media control emoji
	{0x23F0, 0x23F0},   // alarm clock
	{0x23F3, 0x23F3},   // hourglass flowing
	{0x25FD, 0x25FE},   // medium small squares
	{0x2614, 0x2615},   // umbrella with rain, hot beverage
	{0x2648, 0x2653},   // zodiac signs
	{0x267F, 0x267F},   // wheelchair
	{0x2693, 0x2693},   // anchor
	{0x26A1, 0x26A1},   // high voltage
	{0x26AA, 0x26AB},   // circles
	{0x26BD, 0x26BE},   // soccer, baseball
	{0x26C4, 0x26C5},   // snowman, sun behind cloud
	{0x26CE, 0x26CE},   // ophiuchus
	{0x26D4, 0x26D4},   // no entry
	{0x26EA, 0x26EA},   // church
	{0x26F2, 0x26F3},   // fountain, golf
	{0x26F5, 0x26F5},   // sailboat
	{0x26FA, 0x26FA},   // tent
	{0x26FD, 0x26FD},   // fuel pump
	{0x2705, 0x2705},   // check mark button
	{0x270A, 0x270B},   // raised fist, hand
	{0x2728, 0x2728},   // sparkles
	{0x274C, 0x274C},   // cross mark
	{0x274E, 0x274E},   // cross mark button
	{0x2753, 0x2755},   // question and exclamation marks
	{0x2757, 0x2757},   // exclamation mark
	{0x2795, 0x2797},   // plus, minus, divide
	{0x27B0, 0x27B0},   // curly loop
	{0x27BF, 0x27BF},   // double curly loop
	{0x2B1B, 0x2B1C},   // large squares
	{0x2B50, 0x2B50},   // star
	{0x2B55, 0x2B55},   // heavy large circle
	{0x2E80, 0x303E},   // CJK radicals, Kangxi, CJK symbols and punctuation
	{0x3041, 0x33FF},   // Hiragana through CJK compatibility
	{0x3400, 0x4DBF},   // CJK unified ideographs extension A
	{0x4E00, 0x9FFF},   // CJK unified ideographs
	{0xA000, 0xA4CF},   // Yi
	{0xA960, 0xA97F},   // Hangul Jamo extended A
	{0xAC00, 0xD7A3},   // Hangul syllables
	{0xF900, 0xFAFF},   // CJK compatibility ideographs
	{0xFE10, 0xFE19},   // vertical forms
	{0xFE30, 0xFE6F},   // CJK compatibility forms
	{0xFF00, 0xFF60},   // fullwidth forms
	{0xFFE0, 0xFFE6},   // fullwidth signs
	{0x1F004, 0x1F004}, // mahjong tile red dragon
	{0x1F0CF, 0x1F0CF}, // playing card black joker
	{0x1F18E, 0x1F18E}, // negative squared AB
	{0x1F191, 0x1F19A}, // squared CL through VS
	{0x1F200, 0x1F251}, // enclosed ideographic supplement and squared CJK
	{0x1F300, 0x1F64F}, // pictographs, emoticons, enclosed symbols
	{0x1F680, 0x1F6FF}, // transport and map symbols
	{0x1F7E0, 0x1F7EB}, // colored circles and squares
	{0x1F7F0, 0x1F7F0}, // heavy equals sign
	{0x1F900, 0x1F9FF}, // supplemental symbols and pictographs
	{0x1FA70, 0x1FAFF}, // symbols and pictographs extended-A
	{0x20000, 0x3FFFD}, // CJK unified ideographs extension B and beyond
}

func isWide(r rune) bool {
	lo, hi := 0, len(wideRanges)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		span := wideRanges[mid]
		if r < span[0] {
			hi = mid
		} else if r > span[1] {
			lo = mid + 1
		} else {
			return true
		}
	}
	return false
}
