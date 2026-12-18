package element

import (
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// RuneWidth reports how many terminal cells r occupies on its own. Combining
// marks, control characters, emoji modifiers and other zero width runes report
// 0, East Asian wide runes and emoji with emoji presentation report 2, and
// everything else reports 1. A rune inside a grapheme cluster takes the width
// of its cluster instead.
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
	var buf [utf8.UTFMax]byte
	n := len(utf8.AppendRune(buf[:0], r))
	_, _, width, _ := uniseg.FirstGraphemeCluster(buf[:n], -1)
	return min(width, 2)
}

// runeWidth reports the cell width of r, with an inlinable path for printable
// ASCII, which is most of the text a terminal frame holds.
func runeWidth(r rune) int {
	if r >= 0x20 && r < 0x7F {
		return 1
	}
	return RuneWidth(r)
}

// nextCluster returns the first grapheme cluster of s, the rest of s, and the
// cluster's cell width. Width is clamped to two cells, the widest a terminal
// cell grid holds.
func nextCluster(s string) (cluster, rest string, width int) {
	if len(s) > 0 && s[0] >= 0x20 && s[0] < 0x7F && (len(s) == 1 || s[1] < utf8.RuneSelf) {
		return s[:1], s[1:], 1
	}
	cluster, rest, width, _ = uniseg.FirstGraphemeClusterInString(s, -1)
	return cluster, rest, min(width, 2)
}

// ClusterWidth reports how many terminal cells the cluster made of base rune r
// followed by marks occupies. A variation selector or another mark can change
// the width of the cluster it attaches to.
func ClusterWidth(r rune, marks string) int {
	if marks == "" {
		return RuneWidth(r)
	}
	var buf [utf8.UTFMax + 32]byte
	base := utf8.AppendRune(buf[:0], r)
	if len(marks) <= len(buf)-len(base) {
		n := len(base)
		n += copy(buf[n:], marks)
		_, _, width, _ := uniseg.FirstGraphemeCluster(buf[:n], -1)
		return min(width, 2)
	}
	_, _, width, _ := uniseg.FirstGraphemeClusterInString(string(r)+marks, -1)
	return min(width, 2)
}

// StringWidth reports how many terminal cells s occupies when drawn. Grapheme
// clusters count by their own width, so a ZWJ emoji sequence or a skin tone
// modifier adds no cells beyond the cluster it belongs to.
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
		_, rest, w := nextCluster(s[i:])
		i = len(s) - len(rest)
		width += w
	}
	return width
}
