// Package style describes the colors and text attributes used to draw cells.
package style

import (
	"strconv"
	"strings"
)

// Attrs is a set of text attributes. Combine values with |.
type Attrs uint16

// Text attributes. A terminal that does not support one ignores it.
const (
	Bold Attrs = 1 << iota
	Dim
	Italic
	Underline
	Blink
	Reverse
	Strike
	Hidden
	Overline
)

// Color identifies one terminal color. The zero value is Default, which leaves
// the terminal's own foreground or background untouched.
//
// Colors above the 16 basic ones are encoded in the value itself, so a Color
// stays comparable and cheap to copy inside a cell.
type Color uint32

// The 16 basic ANSI colors.
const (
	Default Color = 0

	Black   Color = 1
	Red     Color = 2
	Green   Color = 3
	Yellow  Color = 4
	Blue    Color = 5
	Magenta Color = 6
	Cyan    Color = 7
	White   Color = 8

	BrightBlack   Color = 9
	BrightRed     Color = 10
	BrightGreen   Color = 11
	BrightYellow  Color = 12
	BrightBlue    Color = 13
	BrightMagenta Color = 14
	BrightCyan    Color = 15
	BrightWhite   Color = 16
)

const (
	paletteFlag Color = 1 << 8
	rgbFlag     Color = 1 << 24
)

// ANSI returns the color at index of the 16 basic ANSI colors. Indexes above
// 15 select the brightest color.
func ANSI(index uint8) Color {
	if index > 15 {
		index = 15
	}
	return Color(index) + 1
}

// Palette returns the color at index of the 256 color palette.
func Palette(index uint8) Color {
	return paletteFlag | Color(index)
}

// Hex returns the 24 bit color packed as 0xRRGGBB.
func Hex(rgb uint32) Color {
	return rgbFlag | Color(rgb&0xFFFFFF)
}

// RGB returns the 24 bit color built from its channels.
func RGB(r, g, b uint8) Color {
	return Hex(uint32(r)<<16 | uint32(g)<<8 | uint32(b))
}

// ansiRGB is the RGB value of a basic or bright ANSI color.
var ansiRGB = [...][3]uint8{
	{0x00, 0x00, 0x00}, {0x80, 0x00, 0x00}, {0x00, 0x80, 0x00}, {0x80, 0x80, 0x00},
	{0x00, 0x00, 0x80}, {0x80, 0x00, 0x80}, {0x00, 0x80, 0x80}, {0xc0, 0xc0, 0xc0},
	{0x80, 0x80, 0x80}, {0xff, 0x00, 0x00}, {0x00, 0xff, 0x00}, {0xff, 0xff, 0x00},
	{0x00, 0x00, 0xff}, {0xff, 0x00, 0xff}, {0x00, 0xff, 0xff}, {0xff, 0xff, 0xff},
}

// RGB reports the 24 bit channels of c and whether c names a color. Palette
// entries use the standard xterm cube and grayscale ramp. Default and unknown
// encodings report false.
func (c Color) RGB() (r, g, b uint8, ok bool) {
	switch {
	case c == Default:
		return 0, 0, 0, false
	case c&rgbFlag != 0:
		rgb := uint32(c &^ rgbFlag)
		return uint8(rgb >> 16), uint8(rgb >> 8), uint8(rgb), true
	case c&paletteFlag != 0:
		index := int(c &^ paletteFlag)
		if index < 16 {
			entry := ansiRGB[index]
			return entry[0], entry[1], entry[2], true
		}
		if index >= 232 {
			level := uint8(8 + (index-232)*10)
			return level, level, level, true
		}
		index -= 16
		levels := [6]uint8{0, 95, 135, 175, 215, 255}
		return levels[index/36], levels[(index/6)%6], levels[index%6], true
	case c > 0 && c < paletteFlag:
		index := int(c) - 1
		if index < len(ansiRGB) {
			entry := ansiRGB[index]
			return entry[0], entry[1], entry[2], true
		}
	}
	return 0, 0, 0, false
}

// params returns the SGR parameters for c and whether c can be drawn.
func (c Color) params(foreground bool) string {
	selectCode := "38"
	base, bright := 30, 90
	if !foreground {
		selectCode = "48"
		base, bright = 40, 100
	}
	switch {
	case c&rgbFlag != 0:
		rgb := uint32(c &^ rgbFlag)
		return selectCode + ";2;" + strconv.Itoa(int(rgb>>16&0xFF)) + ";" +
			strconv.Itoa(int(rgb>>8&0xFF)) + ";" + strconv.Itoa(int(rgb&0xFF))
	case c&paletteFlag != 0:
		return selectCode + ";5;" + strconv.Itoa(int(uint32(c&^paletteFlag)))
	case c > 0 && c < paletteFlag:
		index := int(c) - 1
		if index < 8 {
			return strconv.Itoa(base + index)
		}
		return strconv.Itoa(bright + index - 8)
	default:
		return ""
	}
}

// attributeCodes lists every attribute with its SGR parameter, ascending, so the
// sequence a Style produces does not depend on the order the bits were set.
var attributeCodes = [...]struct {
	attr Attrs
	code string
}{
	{Bold, "1"},
	{Dim, "2"},
	{Italic, "3"},
	{Underline, "4"},
	{Blink, "5"},
	{Reverse, "7"},
	{Hidden, "8"},
	{Strike, "9"},
	{Overline, "53"},
}

// Style is the foreground color, background color, attributes, and hyperlink
// target of a cell.
type Style struct {
	// Fg is the foreground color.
	Fg Color
	// Bg is the background color.
	Bg Color
	// Attrs is the set of text attributes.
	Attrs Attrs
	// Link is the OSC 8 hyperlink target. Empty draws no hyperlink; the
	// renderer wraps cells carrying it in the OSC 8 escape sequences.
	Link string
}

// IsDefault reports whether s changes nothing, so a cell carrying it inherits
// the terminal's own appearance and has no hyperlink.
func (s Style) IsDefault() bool {
	return s.Fg == Default && s.Bg == Default && s.Attrs == 0 && s.Link == ""
}

// SGR returns the escape sequence that turns s on, or "" when s is default.
//
// The sequence starts with a reset so a cell always looks the way its Style
// says, whatever the previously drawn cell left behind.
func (s Style) SGR() string {
	if s.IsDefault() {
		return ""
	}
	var b strings.Builder
	b.WriteString("\x1b[0")
	for _, entry := range attributeCodes {
		if s.Attrs&entry.attr != 0 {
			b.WriteByte(';')
			b.WriteString(entry.code)
		}
	}
	if s.Fg != Default {
		b.WriteByte(';')
		b.WriteString(s.Fg.params(true))
	}
	if s.Bg != Default {
		b.WriteByte(';')
		b.WriteString(s.Bg.params(false))
	}
	b.WriteByte('m')
	return b.String()
}

// attributeToggles lists each independent attribute with the SGR codes that
// turn it on and off, ascending by the on code. Bold and Dim share the off code
// 22, so SGRFrom handles the two-intensity group separately.
var attributeToggles = [...]struct {
	attr Attrs
	on   string
	off  string
}{
	{Italic, "3", "23"},
	{Underline, "4", "24"},
	{Blink, "5", "25"},
	{Reverse, "7", "27"},
	{Hidden, "8", "28"},
	{Strike, "9", "29"},
	{Overline, "53", "55"},
}

// SGRFrom returns the shortest SGR sequence that turns previous into s without
// touching attributes the two styles share. An equal pair returns "". A caller
// that starts from a reset terminal state can write s with SGRFrom(Style{}) and
// change it later with SGRFrom(previous), so only the changed attributes cross
// the wire.
//
// Link is not part of SGR: the renderer emits its OSC 8 sequence separately.
func (s Style) SGRFrom(previous Style) string {
	if s.Fg == previous.Fg && s.Bg == previous.Bg && s.Attrs == previous.Attrs {
		return ""
	}
	var params [16]string
	list := params[:0]
	add := func(param string) {
		if param != "" {
			list = append(list, param)
		}
	}
	previousIntensity := previous.Attrs & (Bold | Dim)
	nextIntensity := s.Attrs & (Bold | Dim)
	removedIntensity := previousIntensity &^ nextIntensity
	addedIntensity := nextIntensity &^ previousIntensity
	if removedIntensity != 0 {
		add("22")
		if nextIntensity&Bold != 0 {
			add("1")
		}
		if nextIntensity&Dim != 0 {
			add("2")
		}
	} else if addedIntensity != 0 {
		if addedIntensity&Bold != 0 {
			add("1")
		}
		if addedIntensity&Dim != 0 {
			add("2")
		}
	}
	for _, entry := range attributeToggles {
		was := previous.Attrs&entry.attr != 0
		is := s.Attrs&entry.attr != 0
		if was && !is {
			add(entry.off)
		} else if !was && is {
			add(entry.on)
		}
	}
	if s.Fg != previous.Fg {
		if s.Fg == Default {
			add("39")
		} else {
			add(s.Fg.params(true))
		}
	}
	if s.Bg != previous.Bg {
		if s.Bg == Default {
			add("49")
		} else {
			add(s.Bg.params(false))
		}
	}
	if len(list) == 0 {
		return ""
	}
	return "\x1b[" + strings.Join(list, ";") + "m"
}
