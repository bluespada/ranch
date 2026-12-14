package ranch

import (
	"strconv"
	"strings"

	"github.com/bluespada/ranch/pkg/style"
)

// ColorHex returns the color written as "#RRGGBB" or "#RGB". The leading # is
// optional. Text that is not a color reports ColorDefault, so a typo in a theme
// leaves the cell in the terminal's own color instead of painting it black.
func ColorHex(hex string) Color {
	digits := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	switch len(digits) {
	case 3:
		digits = string([]byte{digits[0], digits[0], digits[1], digits[1], digits[2], digits[2]})
	case 6:
	default:
		return style.Default
	}
	value, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return style.Default
	}
	return style.Hex(uint32(value))
}
