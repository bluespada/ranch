package input

import (
	"testing"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

func TestKittyKeyMapping(t *testing.T) {
	cases := []struct {
		code int
		want pkginput.KeyCode
		mods uint32
	}{
		{0, pkginput.KeySpace, xModCtrl},
		{0x08, pkginput.KeyBackspace, 0},
		{0x7f, pkginput.KeyBackspace, 0},
		{0x09, pkginput.KeyTab, 0},
		{0x0d, pkginput.KeyEnter, 0},
		{0x1b, pkginput.KeyEsc, 0},
		{57344, pkginput.KeyEsc, 0},
		{57345, pkginput.KeyEnter, 0},
		{57346, pkginput.KeyTab, 0},
		{57347, pkginput.KeyBackspace, 0},
		{57348, pkginput.KeyInsert, 0},
		{57349, pkginput.KeyDelete, 0},
		{57350, pkginput.KeyLeft, 0},
		{57351, pkginput.KeyRight, 0},
		{57352, pkginput.KeyUp, 0},
		{57353, pkginput.KeyDown, 0},
		{57354, pkginput.KeyPgUp, 0},
		{57355, pkginput.KeyPgDown, 0},
		{57356, pkginput.KeyHome, 0},
		{57357, pkginput.KeyEnd, 0},
		{57358, keyCapsLock, 0},
		{57359, keyScrollLock, 0},
		{57360, keyNumLock, 0},
		{57361, keyPrintScreen, 0},
		{57362, keyPause, 0},
		{57363, keyMenu, 0},
		{57399, keyKp0, 0},
		{57408, keyKp0 + 9, 0},
		{57409, keyKpDecimal, 0},
		{57410, keyKpDivide, 0},
		{57411, keyKpMultiply, 0},
		{57412, keyKpMinus, 0},
		{57413, keyKpPlus, 0},
		{57414, keyKpEnter, 0},
		{57415, keyKpEqual, 0},
		{57416, keyKpSep, 0},
		{57417, keyKpLeft, 0},
		{57418, keyKpRight, 0},
		{57419, keyKpUp, 0},
		{57420, keyKpDown, 0},
		{57421, keyKpPgUp, 0},
		{57422, keyKpPgDown, 0},
		{57423, keyKpHome, 0},
		{57424, keyKpEnd, 0},
		{57425, keyKpInsert, 0},
		{57426, keyKpDelete, 0},
		{57427, keyKpBegin, 0},
		{57428, keyMediaPlay, 0},
		{57437, keyMediaPlay + 9, 0},
		{57438, keyMediaPlay + 10, 0},
		{57440, keyMediaPlay + 12, 0},
		{57441, keyLeftShift, 0},
		{57442, keyLeftCtrl, 0},
		{57443, keyLeftAlt, 0},
		{57444, keyLeftSuper, 0},
		{57445, keyLeftHyper, 0},
		{57446, keyLeftMeta, 0},
		{57447, keyRightShift, 0},
		{57448, keyRightCtrl, 0},
		{57449, keyRightAlt, 0},
		{57450, keyRightSuper, 0},
		{57451, keyRightHyper, 0},
		{57452, keyRightMeta, 0},
		{57453, keyIsoLevel3, 0},
		{57454, keyIsoLevel5, 0},
		{0x01, pkginput.KeyCode('a'), xModCtrl},
		{0x1a, pkginput.KeyCode('z'), xModCtrl},
		{0x1c, pkginput.KeyCode('\\'), xModCtrl},
		{0x1f, pkginput.KeyCode('_'), xModCtrl},
		{57364, keyF1, 0},
		{57398, keyF1 + 34, 0},
	}
	for _, tc := range cases {
		code, mods, ok := kittyKey(tc.code)
		if !ok {
			t.Fatalf("kittyKey(%d) ok = false, want mapped", tc.code)
		}
		if code != tc.want || mods != tc.mods {
			t.Fatalf("kittyKey(%d) = %v, %d, want %v, %d", tc.code, code, mods, tc.want, tc.mods)
		}
	}

	t.Run("should_report_unmapped_codes", func(t *testing.T) {
		if _, _, ok := kittyKey(0x61); ok {
			t.Fatal("kittyKey('a') ok = true, want unmapped")
		}
	})
}

func TestModifierConversion(t *testing.T) {
	t.Run("should_convert_xinput_bits_to_package_modifiers", func(t *testing.T) {
		got := pkgModsFromXInputBits(xModShift | xModAlt | xModCtrl | xModSuper)

		want := pkginput.ModShift | pkginput.ModAlt | pkginput.ModCtrl | pkginput.ModSuper
		if got != want {
			t.Fatalf("pkgModsFromXInputBits() = %v, want %v", got, want)
		}
	})

	t.Run("should_map_kitty_modifier_bits_to_xinput_bits", func(t *testing.T) {
		got := toXInputMod(0b1111111)

		want := uint32(xModShift | xModAlt | xModCtrl | xModSuper | xModCaps)
		if got&want != want {
			t.Fatalf("toXInputMod() = %b, want bits %b set", got, want)
		}
		if toXInputMod(1<<4) != 1<<4 {
			t.Fatalf("toXInputMod(bit 4) = %b, want bit 4 kept", toXInputMod(1<<4))
		}
		if toXInputMod(1<<5) != 1<<3 {
			t.Fatalf("toXInputMod(bit 5) = %b, want bit 3", toXInputMod(1<<5))
		}
	})
}

func TestCSIParams(t *testing.T) {
	t.Run("should_keep_the_intermediate_byte_and_reject_trailing_bytes", func(t *testing.T) {
		c, ok := parseCSI([]byte("\x1b[1 q"))

		if !ok || c.inter != ' ' || c.final != 'q' {
			t.Fatalf("parseCSI() = %+v, %v, want intermediate space and final q", c, ok)
		}
	})

	t.Run("should_reject_a_sequence_without_a_final_byte", func(t *testing.T) {
		if _, ok := parseCSI([]byte("\x1b[12")); ok {
			t.Fatal("parseCSI() ok = true for an unterminated sequence, want false")
		}
	})

	t.Run("should_reject_a_sequence_with_an_invalid_byte", func(t *testing.T) {
		if _, ok := parseCSI([]byte("\x1b[12\x01m")); ok {
			t.Fatal("parseCSI() ok = true for an invalid parameter byte, want false")
		}
	})

	t.Run("should_report_the_flat_parameter_count", func(t *testing.T) {
		c, _ := parseCSI([]byte("\x1b[1:2;3:4:5u"))

		if got := c.flatCount(); got != 5 {
			t.Fatalf("flatCount() = %d, want 5", got)
		}
	})

	t.Run("should_reject_non_csi_bytes", func(t *testing.T) {
		if _, ok := parseCSI([]byte("\x1b]12")); ok {
			t.Fatal("parseCSI() ok = true for non-CSI input, want false")
		}
	})
}
