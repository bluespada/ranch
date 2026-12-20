package uniprop

// Property bits packed into one uint16 per code point.
const (
	propGCBMask   = 0x000F
	propGCBShift  = 0
	propINCBShift = 4
	propINBCMask  = 0x0003 << propINCBShift
	propEP        = 1 << 6
	propEmojiPres = 1 << 7
	propEmoji     = 1 << 8
	propWide      = 1 << 9
	propPageBase  = 0x80
	propPageSize  = 256
	propMaxRune   = 0x10FFFF
	propPageCount = (propMaxRune - propPageBase + propPageSize) / propPageSize
)

// propPages holds the packed properties for every code point at or above
// propPageBase. Pages no range touches stay nil and read as all zero.
var propPages [propPageCount]*[propPageSize]uint16

func init() {
	for _, span := range gcbRanges {
		eachPropRune(span.lo, span.hi, func(r rune) {
			*propCell(r) |= uint16(span.class) << propGCBShift
		})
	}
	for _, span := range incbRanges {
		eachPropRune(span.lo, span.hi, func(r rune) {
			*propCell(r) |= uint16(span.class) << propINCBShift
		})
	}
	for _, span := range extPictRanges {
		eachPropRune(span.lo, span.hi, func(r rune) { *propCell(r) |= propEP })
	}
	for _, span := range emojiPresentationRanges {
		eachPropRune(span.lo, span.hi, func(r rune) { *propCell(r) |= propEmojiPres })
	}
	for _, span := range emojiRanges {
		eachPropRune(span.lo, span.hi, func(r rune) { *propCell(r) |= propEmoji })
	}
	for _, span := range wideRanges {
		eachPropRune(span.lo, span.hi, func(r rune) { *propCell(r) |= propWide })
	}
}

func eachPropRune(lo, hi rune, set func(rune)) {
	lo = max(lo, propPageBase)
	hi = min(hi, propMaxRune)
	for r := lo; r <= hi; r++ {
		set(r)
	}
}

// propCell returns the writable property word for r, allocating its page on
// first use.
func propCell(r rune) *uint16 {
	index := int(r-propPageBase) >> 8
	page := propPages[index]
	if page == nil {
		page = new([propPageSize]uint16)
		propPages[index] = page
	}
	return &page[int(r-propPageBase)&(propPageSize-1)]
}

// propOf reports the packed properties of r. ASCII and out-of-range runes
// report zero.
func propOf(r rune) uint16 {
	if r < propPageBase || r > propMaxRune {
		return 0
	}
	page := propPages[int(r-propPageBase)>>8]
	if page == nil {
		return 0
	}
	return page[int(r-propPageBase)&(propPageSize-1)]
}
