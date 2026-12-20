package input

import (
	"reflect"
	"strings"
	"testing"
	"time"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

func decodeFrame(data string) Decoded {
	return NewDecoder().Decode(Frame{Kind: FrameSequence, Data: []byte(data)})
}

func TestDecodeLegacyCSIArms(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want pkginput.Event
	}{
		{"shift down", "\x1b[b", pkginput.Key{Code: pkginput.KeyDown, Mods: pkginput.ModShift}},
		{"shift right", "\x1b[c", pkginput.Key{Code: pkginput.KeyRight, Mods: pkginput.ModShift}},
		{"shift left", "\x1b[d", pkginput.Key{Code: pkginput.KeyLeft, Mods: pkginput.ModShift}},
		{"home E", "\x1b[E", pkginput.Key{Code: pkginput.KeyHome}},
		{"f1 P", "\x1b[P", pkginput.Key{Code: fKey(1)}},
		{"f2 Q", "\x1b[Q", pkginput.Key{Code: fKey(2)}},
		{"f4 S", "\x1b[S", pkginput.Key{Code: fKey(4)}},
		{"f3 bare R", "\x1b[R", pkginput.Key{Code: fKey(3)}},
		{"f3 zero mod", "\x1b[1;0R", pkginput.Key{Code: fKey(3)}},
		{"legacy id zero", "\x1b[0A", pkginput.Key{Code: pkginput.KeyUp}},
		{"legacy zero mod", "\x1b[1;0B", pkginput.Key{Code: pkginput.KeyDown}},
		{"legacy repeat kind", "\x1b[1;1:2A", pkginput.Key{Code: pkginput.KeyUp, Kind: pkginput.KeyRepeat}},
		{"legacy press kind", "\x1b[1;1:1A", pkginput.Key{Code: pkginput.KeyUp}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decodeFrame(tc.in)
			if !reflect.DeepEqual(got.Event, tc.want) {
				t.Fatalf("Decode(%q) = %#v, want %#v", tc.in, got.Event, tc.want)
			}
		})
	}
}

func TestDecodeIgnoredInputs(t *testing.T) {
	t.Run("should_ignore_csi_with_an_invalid_parameter_byte", func(t *testing.T) {
		got := decodeFrame("\x1b[\x01A")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_unknown_final_bytes", func(t *testing.T) {
		got := decodeFrame("\x1b[1T")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_a_prefixed_csi_that_is_not_a_mouse_or_cursor_report", func(t *testing.T) {
		got := decodeFrame("\x1b[<5H")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_a_csi_m_with_a_length_other_than_six", func(t *testing.T) {
		got := decodeFrame("\x1b[1M")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_a_cursor_report_with_one_parameter", func(t *testing.T) {
		got := decodeFrame("\x1b[1R")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_a_stale_row_column_report", func(t *testing.T) {
		got := decodeFrame("\x1b[2;1R")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_a_tilde_with_no_parameter", func(t *testing.T) {
		got := decodeFrame("\x1b[~")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_a_tilde_with_an_empty_parameter", func(t *testing.T) {
		got := decodeFrame("\x1b[;5~")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_paste_markers_and_unknown_tilde_codes", func(t *testing.T) {
		for _, in := range []string{"\x1b[200~", "\x1b[201~", "\x1b[99~"} {
			got := decodeFrame(in)
			if got.Event != nil || got.Reply != nil {
				t.Fatalf("Decode(%q) = %#v, want ignored", in, got)
			}
		}
	})

	t.Run("should_ignore_modify_other_keys_with_missing_parameters", func(t *testing.T) {
		got := decodeFrame("\x1b[27;3~")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_malformed_osc_sequences", func(t *testing.T) {
		for _, in := range []string{"\x1b]17;abc", "\x1b]17\x07", "\x1b]xx;y\x07"} {
			got := decodeFrame(in)
			if got.Event != nil || got.Reply != nil {
				t.Fatalf("Decode(%q) = %#v, want ignored", in, got)
			}
		}
	})

	t.Run("should_ignore_a_short_osc_body_directly", func(t *testing.T) {
		if got := decodeOSC([]byte("\x1b]")); got.Event != nil || got.Reply != nil {
			t.Fatalf("decodeOSC() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_deeply_nested_alt_escapes", func(t *testing.T) {
		got := decodeFrame("\x1b\x1b\x1b\x1b\x1b\x1b[A")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_an_alt_prefix_over_a_terminal_reply", func(t *testing.T) {
		d := NewDecoder()
		d.ExpectCursorReport(true)
		got := d.Decode(Frame{Kind: FrameSequence, Data: []byte("\x1b\x1b[4;1R")})
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})
}

func TestDecodeTildeExtensions(t *testing.T) {
	cases := []struct {
		in   string
		want pkginput.Key
	}{
		{"\x1b[17~", pkginput.Key{Code: fKey(6)}},
		{"\x1b[21~", pkginput.Key{Code: fKey(10)}},
		{"\x1b[28~", pkginput.Key{Code: fKey(15)}},
		{"\x1b[31~", pkginput.Key{Code: fKey(17)}},
		{"\x1b[5;2~", pkginput.Key{Code: pkginput.KeyPgUp, Mods: pkginput.ModShift}},
	}
	for _, tc := range cases {
		got := decodeFrame(tc.in)
		if !reflect.DeepEqual(got.Event, tc.want) {
			t.Fatalf("Decode(%q) = %#v, want %#v", tc.in, got.Event, tc.want)
		}
	}
}

func TestDecodeModifyOtherKeysControlKeys(t *testing.T) {
	cases := []struct {
		in   string
		want pkginput.Key
	}{
		{"\x1b[27;1;9~", pkginput.Key{Code: pkginput.KeyTab, Text: "\t"}},
		{"\x1b[27;1;13~", pkginput.Key{Code: pkginput.KeyEnter, Text: "\r"}},
	}
	for _, tc := range cases {
		got := decodeFrame(tc.in)
		if !reflect.DeepEqual(got.Event, tc.want) {
			t.Fatalf("Decode(%q) = %#v, want %#v", tc.in, got.Event, tc.want)
		}
	}
}

func TestDecodeOSCReplyCursor(t *testing.T) {
	d := NewDecoder()
	d.ExpectCursorReport(true)
	got := d.Decode(Frame{Kind: FrameSequence, Data: []byte("\x1b[?4;1R")})
	if got.Reply == nil || got.Reply.Kind != ReplyCursorPosition || got.Reply.Row != 3 || got.Reply.Column != 0 {
		t.Fatalf("Decode(\\x1b[?4;1R) = %#v, want cursor reply row 3", got)
	}
}

func TestDecodeSS3Arms(t *testing.T) {
	if got := decodeSS3([]byte("\x1bX")); got.Event != nil {
		t.Fatalf("decodeSS3(\\x1bX) = %#v, want ignored", got)
	}
	if got := decodeSS3([]byte("\x1bO5")); got.Event != nil {
		t.Fatalf("decodeSS3(\\x1bO5) = %#v, want ignored", got)
	}
	if got := decodeSS3([]byte("\x1bO\\")); got.Event != nil {
		t.Fatalf("decodeSS3(\\x1bO\\\\) = %#v, want ignored", got)
	}
	cases := []struct {
		in   string
		want pkginput.Key
	}{
		{"\x1bOa", pkginput.Key{Code: pkginput.KeyUp, Mods: pkginput.ModCtrl}},
		{"\x1bOb", pkginput.Key{Code: pkginput.KeyDown, Mods: pkginput.ModCtrl}},
		{"\x1bOc", pkginput.Key{Code: pkginput.KeyRight, Mods: pkginput.ModCtrl}},
		{"\x1bOd", pkginput.Key{Code: pkginput.KeyLeft, Mods: pkginput.ModCtrl}},
		{"\x1bOB", pkginput.Key{Code: pkginput.KeyDown}},
		{"\x1bOC", pkginput.Key{Code: pkginput.KeyRight}},
		{"\x1bOD", pkginput.Key{Code: pkginput.KeyLeft}},
		{"\x1bOE", pkginput.Key{Code: pkginput.KeyHome}},
		{"\x1bOF", pkginput.Key{Code: pkginput.KeyEnd}},
		{"\x1bOH", pkginput.Key{Code: pkginput.KeyHome}},
		{"\x1bOR", pkginput.Key{Code: fKey(3)}},
		{"\x1bOS", pkginput.Key{Code: fKey(4)}},
		{"\x1bOM", pkginput.Key{Code: keyKpEnter}},
		{"\x1bOX", pkginput.Key{Code: keyKpEqual}},
		{"\x1bOj", pkginput.Key{Code: keyKpMultiply}},
		{"\x1bO2A", pkginput.Key{Code: pkginput.KeyUp, Mods: pkginput.ModShift}},
	}
	for _, tc := range cases {
		got := decodeFrame(tc.in)
		if !reflect.DeepEqual(got.Event, tc.want) {
			t.Fatalf("Decode(%q) = %#v, want %#v", tc.in, got.Event, tc.want)
		}
	}
}

func TestDecodePlainAndAltArms(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want pkginput.Event
	}{
		{"alt bracket alone", "\x1b]", pkginput.Key{Code: ']', Mods: pkginput.ModAlt}},
		{"alt O alone", "\x1bO", pkginput.Key{Code: 'o', Mods: pkginput.ModShift | pkginput.ModAlt}},
		{"alt P alone", "\x1bP", pkginput.Key{Code: 'p', Mods: pkginput.ModShift | pkginput.ModAlt}},
		{"alt high byte", "\x1b\xe1", pkginput.Key{Code: 'a', Mods: pkginput.ModAlt}},
		{"alt invalid pair", "\x1b\xe1\xe2", pkginput.Key{Code: pkginput.KeyEsc}},
		{"c1 space", "\xa0", pkginput.Key{Code: pkginput.KeySpace, Mods: pkginput.ModAlt}},
		{"c1 upper", "\xc1", pkginput.Key{Code: 'a', Mods: pkginput.ModShift | pkginput.ModAlt}},
		{"c1 del", "\xff", pkginput.Key{Code: pkginput.KeyBackspace, Mods: pkginput.ModAlt}},
		{"control fs", "\x1c", pkginput.Key{Code: '\\', Mods: pkginput.ModCtrl}},
		{"esc byte plain", "\x1b", pkginput.Key{Code: pkginput.KeyEsc}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decodeFrame(tc.in)
			if !reflect.DeepEqual(got.Event, tc.want) {
				t.Fatalf("Decode(%q) = %#v, want %#v", tc.in, got.Event, tc.want)
			}
		})
	}

	t.Run("should_decode_an_empty_alt_body", func(t *testing.T) {
		got := decodeAlt(nil)
		want := pkginput.Key{Code: pkginput.KeyEsc, Kind: pkginput.KeyPress}
		key, ok := got.Event.(pkginput.Key)
		if !ok || key != want {
			t.Fatalf("decodeAlt(nil) = %#v, want %#v", got.Event, want)
		}
	})

	t.Run("should_ignore_an_empty_plain_body", func(t *testing.T) {
		got := decodePlain(nil)
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("decodePlain(nil) = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_an_invalid_multi_byte_plain_body", func(t *testing.T) {
		got := decodePlain([]byte{0xe1, 0xe2})
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("decodePlain(invalid) = %#v, want ignored", got)
		}
	})

	t.Run("should_decode_a_lone_escape_as_escape", func(t *testing.T) {
		got := decodePlain([]byte("\x1b"))
		want := pkginput.Key{Code: pkginput.KeyEsc, Kind: pkginput.KeyPress}
		if !reflect.DeepEqual(got.Event, want) {
			t.Fatalf("decodePlain(ESC) = %#v, want %#v", got.Event, want)
		}
	})

	t.Run("should_decode_escape_through_control_key", func(t *testing.T) {
		if got := controlKey(0x1b); got != (pkginput.Key{Code: pkginput.KeyEsc}) {
			t.Fatalf("controlKey(ESC) = %#v, want Escape", got)
		}
	})
}

func TestDecodeMouseArms(t *testing.T) {
	cases := []struct {
		in   string
		want pkginput.Mouse
	}{
		{"\x1b[<8;1;1M", pkginput.Mouse{X: 0, Y: 0, Button: pkginput.ButtonLeft, Mods: pkginput.ModAlt, Kind: pkginput.MouseClick}},
		{"\x1b[<16;1;1M", pkginput.Mouse{X: 0, Y: 0, Button: pkginput.ButtonLeft, Mods: pkginput.ModCtrl, Kind: pkginput.MouseClick}},
		{"\x1b[<128;1;1M", pkginput.Mouse{X: 0, Y: 0, Button: pkginput.ButtonNone, Kind: pkginput.MouseClick}},
		{"\x1b[<66;1;1M", pkginput.Mouse{X: 0, Y: 0, Button: pkginput.ButtonWheelLeft, Kind: pkginput.MouseWheel}},
		{"\x1b[<67;1;1M", pkginput.Mouse{X: 0, Y: 0, Button: pkginput.ButtonWheelRight, Kind: pkginput.MouseWheel}},
		{"\x1b[<3;1;1M", pkginput.Mouse{X: 0, Y: 0, Button: pkginput.ButtonNone, Kind: pkginput.MouseClick}},
	}
	for _, tc := range cases {
		got := decodeFrame(tc.in)
		if !reflect.DeepEqual(got.Event, tc.want) {
			t.Fatalf("Decode(%q) = %#v, want %#v", tc.in, got.Event, tc.want)
		}
	}

	t.Run("should_ignore_sgr_mouse_with_wrong_parameter_count", func(t *testing.T) {
		got := decodeFrame("\x1b[<0;1M")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_sgr_mouse_with_an_empty_subparameter", func(t *testing.T) {
		got := decodeFrame("\x1b[<0;;1M")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode() = %#v, want ignored", got)
		}
	})

	t.Run("should_ignore_a_short_x10_mouse_sequence", func(t *testing.T) {
		got := decodeX10Mouse([]byte("\x1b[M"))
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("decodeX10Mouse() = %#v, want ignored", got)
		}
	})

	t.Run("should_decode_x10_motion_and_release", func(t *testing.T) {
		motion := string([]byte{'\x1b', '[', 'M', 32 + 32, 65, 49})
		got := decodeFrame(motion)
		want := pkginput.Mouse{X: 32, Y: 16, Button: pkginput.ButtonLeft, Kind: pkginput.MouseMotion}
		if !reflect.DeepEqual(got.Event, want) {
			t.Fatalf("Decode(X10 motion) = %#v, want %#v", got.Event, want)
		}
		release := string([]byte{'\x1b', '[', 'M', 32 + 3, 65, 49})
		got = decodeFrame(release)
		want = pkginput.Mouse{X: 32, Y: 16, Button: pkginput.ButtonNone, Kind: pkginput.MouseRelease}
		if !reflect.DeepEqual(got.Event, want) {
			t.Fatalf("Decode(X10 release) = %#v, want %#v", got.Event, want)
		}
	})
}

func TestFramerEdgeCases(t *testing.T) {
	t.Run("should_return_nothing_for_empty_feed", func(t *testing.T) {
		if frames := NewFramer(Policy{}).Feed(nil); len(frames) != 0 {
			t.Fatalf("Feed(nil) = %v, want none", frameBytes(frames))
		}
	})

	t.Run("should_expire_nothing_with_an_empty_buffer", func(t *testing.T) {
		framer := NewFramer(Policy{})
		if frames := framer.Expire(framer.now().Add(time.Hour)); len(frames) != 0 {
			t.Fatalf("Expire(empty) = %v, want none", frameBytes(frames))
		}
	})

	t.Run("should_flush_an_open_paste_on_eof", func(t *testing.T) {
		framer := NewFramer(Policy{})
		if frames := framer.Feed([]byte("\x1b[200~data")); len(frames) != 0 {
			t.Fatalf("Feed(paste) = %v, want none before EOF", frameBytes(frames))
		}
		frames := framer.FlushEOF()
		if len(frames) != 1 || frames[0].Kind != FramePaste || string(frames[0].Data) != "data" {
			t.Fatalf("FlushEOF() = %#v, want one paste frame with data", frames)
		}
	})

	t.Run("should_discard_a_known_reply_header_left_by_recovery_eof", func(t *testing.T) {
		framer := NewFramer(Policy{})
		framer.Feed([]byte("\x1b\x1b]17;"))
		frames := framer.FlushEOF()
		if len(frames) != 1 || string(frames[0].Data) != "\x1b" {
			t.Fatalf("FlushEOF() = %q, want just the lone escape", frameBytes(frames))
		}
	})

	t.Run("should_recover_an_escape_before_an_introducer_on_timeout", func(t *testing.T) {
		start := time.Unix(100, 0)
		now, policy := fakeClock(start)
		framer := NewFramer(policy)
		framer.Feed([]byte("\x1b\x1b["))
		*now = start.Add(DefaultTimeouts.Sequence)
		frames := framer.Expire(*now)
		if len(frames) != 1 || string(frames[0].Data) != "\x1b" {
			t.Fatalf("Expire() = %q, want the first escape", frameBytes(frames))
		}
	})

	t.Run("should_recover_an_escape_before_another_byte_on_timeout", func(t *testing.T) {
		start := time.Unix(100, 0)
		now, policy := fakeClock(start)
		framer := NewFramer(policy)
		framer.Feed([]byte("\x1b\xc3"))
		*now = start.Add(DefaultTimeouts.Sequence)
		frames := framer.Expire(*now)
		if len(frames) != 1 || string(frames[0].Data) != "\x1b" {
			t.Fatalf("Expire() = %q, want the escape", frameBytes(frames))
		}
	})

	t.Run("should_release_a_large_buffer_after_it_is_consumed", func(t *testing.T) {
		framer := NewFramer(Policy{})
		frames := framer.Feed([]byte(strings.Repeat("a", 70000)))
		if len(frames) != 70000 {
			t.Fatalf("Feed(70000) = %d frames, want 70000", len(frames))
		}
		if framer.buf != nil {
			t.Fatalf("buf = %v, want nil after releasing a large buffer", framer.buf)
		}
	})

	t.Run("should_recover_an_empty_buffer", func(t *testing.T) {
		if frames := NewFramer(Policy{}).recoverTimeout(); len(frames) != 0 {
			t.Fatalf("recoverTimeout(empty) = %v, want none", frameBytes(frames))
		}
	})

	t.Run("should_recognize_only_introducer_bytes", func(t *testing.T) {
		if isIntroducer('a') {
			t.Fatal("isIntroducer('a') = true, want false")
		}
	})
}

func TestFramerScanArms(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"alt ascii", "\x1b\x1bA", []string{"\x1b\x1bA"}},
		{"esc inside csi discards prefix", "\x1b[1\x1b[A", []string{"\x1b[A"}},
		{"invalid byte inside csi discards prefix", "\x1b[1\x01]", []string{"\x01", "]"}},
		{"ss3 esc discards prefix", "\x1bO1\x1bOA", []string{"\x1bOA"}},
		{"ss3 cancel", "\x1bO\x18a", []string{"a"}},
		{"ss3 invalid byte", "\x1bO\x01a", []string{"\x01", "a"}},
		{"st cancel", "\x1bP1\x18a", []string{"a"}},
		{"st esc other discards prefix", "\x1bPabc\x1bXa", []string{"\x1bX", "a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			framer := NewFramer(Policy{})
			frames := framer.Feed([]byte(tc.in))
			frames = append(frames, framer.FlushEOF()...)
			got := frameBytes(frames)
			if len(got) != len(tc.want) {
				t.Fatalf("frames = %q, want %q", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("frame %d = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}

	t.Run("should_wait_for_the_rest_of_an_alt_utf8_cluster", func(t *testing.T) {
		framer := NewFramer(Policy{})
		if frames := framer.Feed([]byte("\x1b\x1b\xc3")); len(frames) != 0 {
			t.Fatalf("Feed(partial alt utf8) = %q, want none yet", frameBytes(frames))
		}
		frames := framer.Feed([]byte("\xa9"))
		if len(frames) != 1 || string(frames[0].Data) != "\x1b\x1b\xc3\xa9" {
			t.Fatalf("Feed(rest) = %q, want the complete alt sequence", frameBytes(frames))
		}
	})

	t.Run("should_wait_for_an_osc_terminator_split_after_esc", func(t *testing.T) {
		framer := NewFramer(Policy{})
		if frames := framer.Feed([]byte("\x1b]17;abc\x1b")); len(frames) != 0 {
			t.Fatalf("Feed(partial osc) = %q, want none yet", frameBytes(frames))
		}
		frames := framer.Feed([]byte("\\"))
		if len(frames) != 1 || string(frames[0].Data) != "\x1b]17;abc\x1b\\" {
			t.Fatalf("Feed(rest) = %q, want the complete osc", frameBytes(frames))
		}
	})

	t.Run("should_wait_for_an_st_terminator_split_after_esc", func(t *testing.T) {
		framer := NewFramer(Policy{})
		if frames := framer.Feed([]byte("\x1bPabc\x1b")); len(frames) != 0 {
			t.Fatalf("Feed(partial st) = %q, want none yet", frameBytes(frames))
		}
		frames := framer.Feed([]byte("\\"))
		if len(frames) != 1 || string(frames[0].Data) != "\x1bPabc\x1b\\" {
			t.Fatalf("Feed(rest) = %q, want the complete st", frameBytes(frames))
		}
	})

	t.Run("should_discard_an_overlong_csi", func(t *testing.T) {
		framer := NewFramer(Policy{})
		frames := framer.Feed([]byte("\x1b[" + strings.Repeat("1", 4100) + "m"))
		if len(frames) != 0 && len(frames[0].Data) > 4100 {
			t.Fatalf("Feed(overlong csi) = %d frames, want the csi discarded", len(frames))
		}
		if framer.buf != nil && len(framer.buf) > 0 {
			frames = framer.FlushEOF()
		}
	})

	t.Run("should_report_incomplete_for_short_scans", func(t *testing.T) {
		if n, status := scanSequence(nil); status != scanIncomplete || n != 0 {
			t.Fatalf("scanSequence(nil) = %d, %v, want incomplete", n, status)
		}
		if _, status := scanCSI([]byte{0x1b}); status != scanIncomplete {
			t.Fatalf("scanCSI(ESC) status = %v, want incomplete", status)
		}
		if _, status := scanOSC([]byte{0x1b}); status != scanIncomplete {
			t.Fatalf("scanOSC(ESC) status = %v, want incomplete", status)
		}
		if _, status := scanST([]byte{0x1b}); status != scanIncomplete {
			t.Fatalf("scanST(ESC) status = %v, want incomplete", status)
		}
	})

	t.Run("should_report_incomplete_for_open_ss3_and_st", func(t *testing.T) {
		if _, status := scanSS3([]byte("\x1bO1")); status != scanIncomplete {
			t.Fatalf("scanSS3(\\x1bO1) status = %v, want incomplete", status)
		}
		if _, status := scanST([]byte("\x1bPabc")); status != scanIncomplete {
			t.Fatalf("scanST(\\x1bPabc) status = %v, want incomplete", status)
		}
	})
}

func TestKnownReplyHeaderArms(t *testing.T) {
	if knownReplyHeader([]byte("\x1b[1"), true) {
		t.Fatal("knownReplyHeader short prefix = true, want false")
	}
	if knownReplyHeader([]byte("\x1b[a"), true) {
		t.Fatal("knownReplyHeader non-digit = true, want false")
	}
	if knownReplyHeader([]byte("\x1b[12a"), true) {
		t.Fatal("knownReplyHeader without semicolon = true, want false")
	}
	if n, w := firstClusterLen(nil); n != 0 || w != 0 {
		t.Fatalf("firstClusterLen(nil) = %d, %d, want 0, 0", n, w)
	}
}

func TestFirstClusterLenGrowsPastTheInitialWindow(t *testing.T) {
	cluster := []byte("e" + strings.Repeat("\u0301", 70))

	n, _ := firstClusterLen(cluster)

	if n != len(cluster) {
		t.Fatalf("firstClusterLen() = %d, want %d", n, len(cluster))
	}
}
