package input

import (
	"reflect"
	"testing"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

func decodeOne(t *testing.T, d *Decoder, seq string) Decoded {
	t.Helper()
	framer := NewFramer(Policy{})
	frames := framer.Feed([]byte(seq))
	frames = append(frames, framer.FlushEOF()...)
	if len(frames) != 1 {
		t.Fatalf("decodeOne(%q): framer produced %d frames %q, want 1", seq, len(frames), frameBytes(frames))
	}
	return d.Decode(frames[0])
}

func TestDecodeKeys(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want pkginput.Key
	}{
		{"letter", "a", pkginput.Key{Code: 'a', Text: "a"}},
		{"upper letter", "A", pkginput.Key{Code: 'a', Text: "A", Mods: pkginput.ModShift}},
		{"space", " ", pkginput.Key{Code: pkginput.KeySpace, Text: " "}},
		{"enter", "\r", pkginput.Key{Code: pkginput.KeyEnter}},
		{"tab", "\t", pkginput.Key{Code: pkginput.KeyTab}},
		{"backspace", "\x7f", pkginput.Key{Code: pkginput.KeyBackspace}},
		{"ctrl space", "\x00", pkginput.Key{Code: pkginput.KeySpace, Mods: pkginput.ModCtrl}},
		{"ctrl a", "\x01", pkginput.Key{Code: 'a', Mods: pkginput.ModCtrl}},
		{"ctrl h", "\x08", pkginput.Key{Code: 'h', Mods: pkginput.ModCtrl}},
		{"esc", "\x1b", pkginput.Key{Code: pkginput.KeyEsc}},
		{"unicode", "☃", pkginput.Key{Code: '☃', Text: "☃"}},
		{"cluster", "👨‍👩", pkginput.Key{Code: keyExtended, Text: "👨‍👩"}},
		{"alt a", "\x1ba", pkginput.Key{Code: 'a', Mods: pkginput.ModAlt}},
		{"alt upper", "\x1bA", pkginput.Key{Code: 'a', Mods: pkginput.ModShift | pkginput.ModAlt}},
		{"alt enter", "\x1b\r", pkginput.Key{Code: pkginput.KeyEnter, Mods: pkginput.ModAlt}},
		{"ctrl alt a", "\x1b\x01", pkginput.Key{Code: 'a', Mods: pkginput.ModCtrl | pkginput.ModAlt}},
		{"alt esc", "\x1b\x1b", pkginput.Key{Code: pkginput.KeyEsc, Mods: pkginput.ModAlt}},
		{"c1", "\x80", pkginput.Key{Code: 0x40, Mods: pkginput.ModCtrl | pkginput.ModAlt}},
		{"raw high alt", "\xe1", pkginput.Key{Code: 'a', Mods: pkginput.ModAlt}},
		{"alt bracket", "\x1b[", pkginput.Key{Code: '[', Mods: pkginput.ModAlt}},
		{"alt brace", "\x1b]", pkginput.Key{Code: ']', Mods: pkginput.ModAlt}},
		{"alt up", "\x1b\x1b[A", pkginput.Key{Code: pkginput.KeyUp, Mods: pkginput.ModAlt}},
		{"alt ss3 up", "\x1b\x1bOA", pkginput.Key{Code: pkginput.KeyUp, Mods: pkginput.ModAlt}},
		{"alt csi u", "\x1b\x1b[97u", pkginput.Key{Code: 'a', Mods: pkginput.ModAlt}},
		{"alt shift tab", "\x1b\x1b[Z", pkginput.Key{Code: pkginput.KeyTab, Mods: pkginput.ModShift | pkginput.ModAlt}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := NewDecoder()
			got := decodeOne(t, d, tc.in)
			if !reflect.DeepEqual(got.Event, tc.want) {
				t.Fatalf("Decode(%q) = %#v, want %#v", tc.in, got.Event, tc.want)
			}
		})
	}
}

func TestDecodePlainCombiningFrame(t *testing.T) {
	got := NewDecoder().Decode(Frame{Kind: FrameSequence, Data: []byte("e\u0301")})
	want := pkginput.Key{Code: 'e', Text: "e"}
	if !reflect.DeepEqual(got.Event, want) {
		t.Fatalf("Decode(combining frame) = %#v, want %#v", got.Event, want)
	}
}

func TestDecodeLegacyCSI(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want pkginput.Key
	}{
		{"up", "\x1b[A", pkginput.Key{Code: pkginput.KeyUp}},
		{"down", "\x1b[B", pkginput.Key{Code: pkginput.KeyDown}},
		{"right", "\x1b[C", pkginput.Key{Code: pkginput.KeyRight}},
		{"left", "\x1b[D", pkginput.Key{Code: pkginput.KeyLeft}},
		{"shift up", "\x1b[a", pkginput.Key{Code: pkginput.KeyUp, Mods: pkginput.ModShift}},
		{"ctrl down", "\x1b[1;5B", pkginput.Key{Code: pkginput.KeyDown, Mods: pkginput.ModCtrl}},
		{"shift alt right", "\x1b[1;4C", pkginput.Key{Code: pkginput.KeyRight, Mods: pkginput.ModShift | pkginput.ModAlt}},
		{"repeat", "\x1b[1;4:2B", pkginput.Key{Code: pkginput.KeyDown, Mods: pkginput.ModShift | pkginput.ModAlt, Kind: pkginput.KeyRepeat}},
		{"release", "\x1b[1;4:3B", pkginput.Key{Code: pkginput.KeyDown, Mods: pkginput.ModShift | pkginput.ModAlt, Kind: pkginput.KeyRelease}},
		{"home", "\x1b[H", pkginput.Key{Code: pkginput.KeyHome}},
		{"end", "\x1b[F", pkginput.Key{Code: pkginput.KeyEnd}},
		{"shift tab", "\x1b[Z", pkginput.Key{Code: pkginput.KeyTab, Mods: pkginput.ModShift}},
		{"insert", "\x1b[2~", pkginput.Key{Code: pkginput.KeyInsert}},
		{"delete", "\x1b[3~", pkginput.Key{Code: pkginput.KeyDelete}},
		{"pgup", "\x1b[5~", pkginput.Key{Code: pkginput.KeyPgUp}},
		{"pgdown", "\x1b[6~", pkginput.Key{Code: pkginput.KeyPgDown}},
		{"home tilde", "\x1b[1~", pkginput.Key{Code: pkginput.KeyHome}},
		{"end tilde", "\x1b[4~", pkginput.Key{Code: pkginput.KeyEnd}},
		{"f1", "\x1bOP", pkginput.Key{Code: fKey(1)}},
		{"f1 csi", "\x1b[11~", pkginput.Key{Code: fKey(1)}},
		{"f5", "\x1b[15~", pkginput.Key{Code: fKey(5)}},
		{"f12", "\x1b[24~", pkginput.Key{Code: fKey(12)}},
		{"ss3 up", "\x1bOA", pkginput.Key{Code: pkginput.KeyUp}},
		{"ss3 ctrl up", "\x1bO5A", pkginput.Key{Code: pkginput.KeyUp, Mods: pkginput.ModCtrl}},
		{"ss3 f2", "\x1bOQ", pkginput.Key{Code: fKey(2)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decodeOne(t, NewDecoder(), tc.in)
			if !reflect.DeepEqual(got.Event, tc.want) {
				t.Fatalf("Decode(%q) = %#v, want %#v", tc.in, got.Event, tc.want)
			}
		})
	}
}

func TestDecodeModifyOtherKeys(t *testing.T) {
	cases := []struct {
		in   string
		want pkginput.Key
	}{
		{"\x1b[27;3;20320~", pkginput.Key{Code: '你', Mods: pkginput.ModAlt}},
		{"\x1b[27;3;65~", pkginput.Key{Code: 'A', Mods: pkginput.ModAlt}},
		{"\x1b[27;3;8~", pkginput.Key{Code: pkginput.KeyBackspace, Mods: pkginput.ModAlt}},
		{"\x1b[27;3;27~", pkginput.Key{Code: pkginput.KeyEsc, Mods: pkginput.ModAlt}},
		{"\x1b[27;2;65~", pkginput.Key{Code: 'A', Text: "A", Mods: pkginput.ModShift}},
	}
	for _, tc := range cases {
		got := decodeOne(t, NewDecoder(), tc.in)
		if !reflect.DeepEqual(got.Event, tc.want) {
			t.Fatalf("Decode(%q) = %#v, want %#v", tc.in, got.Event, tc.want)
		}
	}
}

func TestDecodeKitty(t *testing.T) {
	cases := []struct {
		in   string
		want pkginput.Key
	}{
		{"\x1b[97u", pkginput.Key{Code: 'a', Text: "a"}},
		{"\x1b[97;2u", pkginput.Key{Code: 'a', Text: "A", Mods: pkginput.ModShift}},
		{"\x1b[97;5u", pkginput.Key{Code: 'a', Mods: pkginput.ModCtrl}},
		{"\x1b[97;1:2u", pkginput.Key{Code: 'a', Text: "a", Kind: pkginput.KeyRepeat}},
		{"\x1b[97;1:3u", pkginput.Key{Code: 'a', Text: "a", Kind: pkginput.KeyRelease}},
		{"\x1b[27;4u", pkginput.Key{Code: pkginput.KeyEsc, Mods: pkginput.ModShift | pkginput.ModAlt}},
		{"\x1b[127;4u", pkginput.Key{Code: pkginput.KeyBackspace, Mods: pkginput.ModShift | pkginput.ModAlt}},
		{"\x1b[9;2u", pkginput.Key{Code: pkginput.KeyTab, Mods: pkginput.ModShift}},
		{"\x1b[57350u", pkginput.Key{Code: pkginput.KeyLeft}},
		{"\x1b[57364u", pkginput.Key{Code: fKey(1)}},
		{"\x1b[20320;2u", pkginput.Key{Code: '你', Text: "你", Mods: pkginput.ModShift}},
		{"\x1b[195;u", pkginput.Key{Code: 'Ã', Text: "Ã"}},
		{"\x1b[97:65;2u", pkginput.Key{Code: 'a', Text: "A", Mods: pkginput.ModShift}},
		{"\x1b[57344;1u", pkginput.Key{Code: pkginput.KeyEsc}},
		{"\x1b[0u", pkginput.Key{Code: pkginput.KeySpace, Mods: pkginput.ModCtrl}},
	}
	for _, tc := range cases {
		got := decodeOne(t, NewDecoder(), tc.in)
		if !reflect.DeepEqual(got.Event, tc.want) {
			t.Fatalf("Decode(%q) = %#v, want %#v", tc.in, got.Event, tc.want)
		}
	}
}

func TestDecodeMouse(t *testing.T) {
	cases := []struct {
		in   string
		want pkginput.Mouse
	}{
		{"\x1b[<0;33;17M", pkginput.Mouse{X: 32, Y: 16, Button: pkginput.ButtonLeft, Kind: pkginput.MouseClick}},
		{"\x1b[<0;33;17m", pkginput.Mouse{X: 32, Y: 16, Button: pkginput.ButtonLeft, Kind: pkginput.MouseRelease}},
		{"\x1b[<32;33;17M", pkginput.Mouse{X: 32, Y: 16, Button: pkginput.ButtonLeft, Kind: pkginput.MouseMotion}},
		{"\x1b[<4;1;1M", pkginput.Mouse{X: 0, Y: 0, Button: pkginput.ButtonLeft, Mods: pkginput.ModShift, Kind: pkginput.MouseClick}},
		{"\x1b[<64;5;6M", pkginput.Mouse{X: 4, Y: 5, Button: pkginput.ButtonWheelUp, Kind: pkginput.MouseWheel}},
		{"\x1b[<65;5;6M", pkginput.Mouse{X: 4, Y: 5, Button: pkginput.ButtonWheelDown, Kind: pkginput.MouseWheel}},
		{"\x1b[<1;2;3M", pkginput.Mouse{X: 1, Y: 2, Button: pkginput.ButtonMiddle, Kind: pkginput.MouseClick}},
		{"\x1b[<2;2;3M", pkginput.Mouse{X: 1, Y: 2, Button: pkginput.ButtonRight, Kind: pkginput.MouseClick}},
	}
	for _, tc := range cases {
		got := decodeOne(t, NewDecoder(), tc.in)
		if !reflect.DeepEqual(got.Event, tc.want) {
			t.Fatalf("Decode(%q) = %#v, want %#v", tc.in, got.Event, tc.want)
		}
	}

	x10 := string([]byte{'\x1b', '[', 'M', 32 + 0b0100_0000, 65, 49})
	got := decodeOne(t, NewDecoder(), x10)
	want := pkginput.Mouse{X: 32, Y: 16, Button: pkginput.ButtonWheelUp, Kind: pkginput.MouseWheel}
	if !reflect.DeepEqual(got.Event, want) {
		t.Fatalf("Decode(X10 wheel) = %#v, want %#v", got.Event, want)
	}
}

func TestDecodeReplies(t *testing.T) {
	t.Run("should_report_a_cursor_row_only_when_a_query_is_pending", func(t *testing.T) {
		d := NewDecoder()
		got := decodeOne(t, d, "\x1b[4;1R")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("without pending query: %#v, want ignored", got)
		}
		d.ExpectCursorReport(true)
		got = decodeOne(t, d, "\x1b[4;1R")
		if got.Reply == nil || got.Reply.Kind != ReplyCursorPosition || got.Reply.Row != 3 || got.Reply.Column != 0 {
			t.Fatalf("cursor reply = %#v", got.Reply)
		}
	})

	t.Run("should_keep_modified_f3_without_a_pending_query", func(t *testing.T) {
		d := NewDecoder()
		got := decodeOne(t, d, "\x1b[1;2R")
		want := pkginput.Key{Code: fKey(3), Mods: pkginput.ModShift}
		if !reflect.DeepEqual(got.Event, want) {
			t.Fatalf("Decode(CSI 1;2R) = %#v, want %#v", got.Event, want)
		}
	})

	t.Run("should_decode_osc_selection_color_replies", func(t *testing.T) {
		d := NewDecoder()
		got := decodeOne(t, d, "\x1b]17;rgb:ffff/0000/8000\x07")
		if got.Reply == nil || got.Reply.Kind != ReplySelectionColor || got.Reply.Command != 17 || got.Reply.Data != "rgb:ffff/0000/8000" {
			t.Fatalf("OSC 17 reply = %#v", got.Reply)
		}
		got = decodeOne(t, d, "\x1b]19;#123456\x1b\\")
		if got.Reply == nil || got.Reply.Kind != ReplySelectionColor || got.Reply.Command != 19 || got.Reply.Data != "#123456" {
			t.Fatalf("OSC 19 reply = %#v", got.Reply)
		}
		got = decodeOne(t, d, "\x1b]11;rgb:0000/0000/0000\x07")
		if got.Reply != nil || got.Event != nil {
			t.Fatalf("unrelated OSC = %#v, want ignored", got)
		}
	})
}

func TestDecodeIgnore(t *testing.T) {
	inputs := []string{
		"\x1b[?1;2c",
		"\x1b[>0u",
		"\x1b[?62;22c",
		"\x1b_Ga=T;AAAA\x1b\\",
	}
	for _, in := range inputs {
		got := decodeOne(t, NewDecoder(), in)
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode(%q) = %#v, want ignored", in, got)
		}
	}

	d := NewDecoder()
	framer := NewFramer(Policy{})
	frames := framer.Feed([]byte("\x1b[200~pasted\x1b[201~"))
	if len(frames) != 1 || frames[0].Kind != FramePaste {
		t.Fatalf("paste frames = %#v", frames)
	}
	if got := d.Decode(frames[0]); got.Event == nil || got.Reply != nil {
		t.Fatalf("pasted content decoded to %#v, want Paste event", got)
	}
}
