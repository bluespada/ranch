package element

import (
	"unicode/utf8"

	"github.com/bluespada/ranch/internal/uniprop"
)

// RuneWidth reports how many terminal cells r occupies. Combining marks,
// control characters and other zero width runes report 0, East Asian wide runes
// and emoji report 2, everything else reports 1.
func RuneWidth(r rune) int {
	return uniprop.RuneWidth(r)
}

// runeWidth reports the cell width of r, with an inlinable path for printable
// ASCII, which is most of the text a terminal frame holds.
func runeWidth(r rune) int {
	if r >= 0x20 && r < 0x7F {
		return 1
	}
	return uniprop.RuneWidth(r)
}

// StringWidth reports how many terminal cells s occupies when drawn.
func StringWidth(s string) int {
	return uniprop.StringWidth(s)
}

// nextCluster reports the byte length and cell width of the first extended
// grapheme cluster in s.
func nextCluster(s string) (size, width int) {
	return uniprop.FirstCluster(s)
}

// clusterBase splits a grapheme cluster into its base rune and trailing marks.
func clusterBase(cluster string) (rune, string) {
	r, size := utf8.DecodeRuneInString(cluster)
	return r, cluster[size:]
}

// clusterWidth reports the cell width of a base rune followed by marks.
func clusterWidth(r rune, marks string) int {
	if marks == "" {
		return runeWidth(r)
	}
	_, width := nextCluster(string(r) + marks)
	if width == 0 {
		return runeWidth(r)
	}
	return width
}
