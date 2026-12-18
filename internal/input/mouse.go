package input

import pkginput "github.com/bluespada/ranch/pkg/input"

const (
	mouseBitShift  = 0b0000_0100
	mouseBitAlt    = 0b0000_1000
	mouseBitCtrl   = 0b0001_0000
	mouseBitMotion = 0b0010_0000
	mouseBitWheel  = 0b0100_0000
	mouseBitAdd    = 0b1000_0000
	mouseBitsMask  = 0b0000_0011
)

type mouseParts struct {
	mods    pkginput.Mods
	button  pkginput.MouseButton
	wheel   bool
	motion  bool
	release bool
}

func parseMouseButton(b int) mouseParts {
	var parts mouseParts
	if b&mouseBitAlt != 0 {
		parts.mods |= pkginput.ModAlt
	}
	if b&mouseBitCtrl != 0 {
		parts.mods |= pkginput.ModCtrl
	}
	if b&mouseBitShift != 0 {
		parts.mods |= pkginput.ModShift
	}
	bits := b & mouseBitsMask
	switch {
	case b&mouseBitAdd != 0:
		// Buttons 8-11 have no ranch constant.
		parts.button = pkginput.ButtonNone
	case b&mouseBitWheel != 0:
		parts.wheel = true
		switch bits {
		case 0:
			parts.button = pkginput.ButtonWheelUp
		case 1:
			parts.button = pkginput.ButtonWheelDown
		case 2:
			parts.button = pkginput.ButtonWheelLeft
		case 3:
			parts.button = pkginput.ButtonWheelRight
		}
	default:
		switch bits {
		case 0:
			parts.button = pkginput.ButtonLeft
		case 1:
			parts.button = pkginput.ButtonMiddle
		case 2:
			parts.button = pkginput.ButtonRight
		case 3:
			parts.button = pkginput.ButtonNone
			parts.release = true
		}
	}
	if b&mouseBitMotion != 0 && !parts.wheel {
		parts.motion = true
	}
	return parts
}

// decodeSGRMouse decodes ESC[<b;x;yM/m. Coordinates are one-based in the
// sequence and become zero-based frame cells.
func decodeSGRMouse(c csi) Decoded {
	if len(c.params) != 3 {
		return Decoded{}
	}
	for _, field := range c.params {
		if len(field.subs) != 1 || field.subs[0] < 0 {
			return Decoded{}
		}
	}
	b := c.params[0].subs[0]
	x := c.params[1].subs[0] - 1
	y := c.params[2].subs[0] - 1
	parts := parseMouseButton(b)
	release := c.final == 'm'
	kind := pkginput.MouseClick
	switch {
	case parts.wheel:
		kind = pkginput.MouseWheel
	case parts.motion:
		kind = pkginput.MouseMotion
	case release:
		kind = pkginput.MouseRelease
	}
	return Decoded{Event: pkginput.Mouse{
		X:      x,
		Y:      y,
		Button: parts.button,
		Mods:   parts.mods,
		Kind:   kind,
	}}
}

// decodeX10Mouse decodes the six-byte ESC[M Cb Cx Cy sequence.
func decodeX10Mouse(raw []byte) Decoded {
	if len(raw) != 6 || raw[0] != 0x1b || raw[1] != '[' || raw[2] != 'M' {
		return Decoded{}
	}
	v := raw[3:6]
	b := int(v[0])
	if b >= 32 {
		b -= 32
	}
	parts := parseMouseButton(b)
	x := int(v[1]) - 32 - 1
	y := int(v[2]) - 32 - 1
	kind := pkginput.MouseClick
	switch {
	case parts.wheel:
		kind = pkginput.MouseWheel
	case parts.motion:
		kind = pkginput.MouseMotion
	case parts.release:
		kind = pkginput.MouseRelease
	}
	return Decoded{Event: pkginput.Mouse{
		X:      x,
		Y:      y,
		Button: parts.button,
		Mods:   parts.mods,
		Kind:   kind,
	}}
}
