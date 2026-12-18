package input

type csiParam struct {
	subs []int
}

type csi struct {
	prefix byte
	params []csiParam
	inter  byte
	final  byte
}

// parseCSI splits the parameter, intermediate and final bytes of a CSI
// sequence. Each semicolon separates a field and each colon separates a
// subparameter; an empty value is stored as -1.
func parseCSI(raw []byte) (csi, bool) {
	var c csi
	if len(raw) < 3 || raw[0] != 0x1b || raw[1] != '[' {
		return c, false
	}
	i := 2
	if i < len(raw) && raw[i] >= 0x3c && raw[i] <= 0x3f {
		c.prefix = raw[i]
		i++
	}
	var cur []int
	var value int = -1
	inNumber := false
	flushSub := func() {
		if inNumber {
			cur = append(cur, value)
		} else {
			cur = append(cur, -1)
		}
		value = -1
		inNumber = false
	}
	flushField := func() {
		flushSub()
		c.params = append(c.params, csiParam{subs: cur})
		cur = nil
	}
	seen := false
	for ; i < len(raw); i++ {
		b := raw[i]
		switch {
		case b >= '0' && b <= '9':
			if value < 0 {
				value = 0
			}
			value = min(value*10+int(b-'0'), 1<<30)
			inNumber = true
			seen = true
		case b == ':':
			flushSub()
			seen = true
		case b == ';':
			flushField()
			seen = true
		case b >= 0x40 && b <= 0x7e:
			if seen || len(c.params) > 0 {
				flushField()
			}
			c.final = b
			return c, true
		case b >= 0x20 && b <= 0x2f:
			c.inter = b
		default:
			return c, false
		}
	}
	return c, false
}

// val reports the value of field and subparameter, or def when it is absent or
// empty.
func (c csi) val(field, sub, def int) int {
	if field < 0 || field >= len(c.params) {
		return def
	}
	subs := c.params[field].subs
	if sub < 0 || sub >= len(subs) || subs[sub] < 0 {
		return def
	}
	return subs[sub]
}

// hasField reports whether the semicolon-separated field is present.
func (c csi) hasField(field int) bool {
	return field >= 0 && field < len(c.params)
}

func (c csi) subCount(field int) int {
	if field < 0 || field >= len(c.params) {
		return 0
	}
	return len(c.params[field].subs)
}

func (c csi) has(field, sub int) bool {
	if field < 0 || field >= len(c.params) {
		return false
	}
	subs := c.params[field].subs
	return sub >= 0 && sub < len(subs) && subs[sub] >= 0
}

func (c csi) flatCount() int {
	total := 0
	for _, field := range c.params {
		total += len(field.subs)
	}
	return total
}
