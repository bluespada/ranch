package uniprop

import "unicode/utf8"

// RuneWidth reports how many terminal cells r occupies in isolation. Control,
// format and combining characters report 0, East Asian wide and fullwidth
// characters and emoji with a wide presentation report 2, and everything else
// reports 1. A regional indicator reports 1 alone; its pair is measured by
// cluster width.
func RuneWidth(r rune) int {
	if r < utf8.RuneSelf {
		if r >= 0x20 && r < 0x7F {
			return 1
		}
		return 0
	}
	props := propOf(r)
	switch uint8(props & propGCBMask) {
	case gcbControl, gcbCR, gcbLF, gcbExtend, gcbZWJ, gcbPrepend:
		return 0
	case gcbRegionalIndicator:
		return 1
	}
	if props&(propEmojiPres|propWide) != 0 {
		return 2
	}
	return 1
}

func zeroWidth(r rune) bool {
	switch gcbOf(r) {
	case gcbControl, gcbCR, gcbLF, gcbExtend, gcbZWJ, gcbPrepend:
		return true
	}
	return false
}

// StringWidth reports how many terminal cells s occupies. Extended grapheme
// clusters are measured as a unit, so an emoji ZWJ sequence, a regional
// indicator pair and a text-presentation emoji promoted by VS16 each occupy two
// cells.
func StringWidth(s string) int {
	width := 0
	for len(s) > 0 {
		if c := s[0]; c >= 0x20 && c < 0x7F && (len(s) == 1 || s[1] < utf8.RuneSelf) {
			width++
			s = s[1:]
			continue
		}
		n, w := FirstCluster(s)
		if n == 0 {
			break
		}
		width += w
		s = s[n:]
	}
	return width
}

// clusterWidth reports the cell width of one grapheme cluster.
func clusterWidth(first rune, firstClass uint8, riCount int, hasEmojiPres, hasEP, hasZWJ bool, vs int8, sum int) int {
	if firstClass == gcbCR || firstClass == gcbLF || firstClass == gcbControl ||
		firstClass == gcbExtend || firstClass == gcbZWJ {
		return 0
	}
	if firstClass == gcbRegionalIndicator {
		if riCount >= 2 {
			return 2
		}
		return 1
	}
	switch firstClass {
	case gcbL, gcbV, gcbT, gcbLV, gcbLVT:
		return 2
	}
	if hasEmojiPres || (hasEP && hasZWJ) || (vs == 1 && (isExtendedPictographic(first) || isEmoji(first))) {
		if vs == 0 {
			return 1
		}
		return 2
	}
	return sum
}
