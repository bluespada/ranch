package input

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func fakeClock(start time.Time) (*time.Time, Policy) {
	now := start
	policy := Policy{
		Timeouts: Timeouts{LoneEsc: 10 * time.Millisecond, Sequence: 50 * time.Millisecond, Reply: 2 * time.Second},
		Now:      func() time.Time { return now },
	}
	return &now, policy
}

func frameBytes(frames []Frame) []string {
	out := make([]string, 0, len(frames))
	for _, frame := range frames {
		out = append(out, string(frame.Data))
	}
	return out
}

func TestFramerSplitsAnywhere(t *testing.T) {
	input := []byte("\x1b[A\x1b[1;5Cx\x1b]17;rgb:ffff/0000/8000\x07\x1bOP\x1b[<0;33;17M\xe6\x97\xa5")
	want := []string{
		"\x1b[A",
		"\x1b[1;5C",
		"x",
		"\x1b]17;rgb:ffff/0000/8000\x07",
		"\x1bOP",
		"\x1b[<0;33;17M",
		"日",
	}
	for chunkSize := 1; chunkSize <= len(input); chunkSize++ {
		framer := NewFramer(Policy{})
		var frames []Frame
		for start := 0; start < len(input); start += chunkSize {
			end := min(start+chunkSize, len(input))
			frames = append(frames, framer.Feed(input[start:end])...)
		}
		frames = append(frames, framer.FlushEOF()...)
		got := frameBytes(frames)
		if len(got) != len(want) {
			t.Fatalf("chunk size %d: got %q, want %q", chunkSize, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("chunk size %d frame %d = %q, want %q", chunkSize, i, got[i], want[i])
			}
		}
	}
}

func TestFramerTimeouts(t *testing.T) {
	start := time.Unix(1000, 0)
	now, policy := fakeClock(start)
	framer := NewFramer(policy)

	if frames := framer.Feed([]byte("\x1b")); len(frames) != 0 {
		t.Fatalf("lone ESC framed early: %q", frameBytes(frames))
	}
	deadline, ok := framer.NextDeadline()
	if !ok || !deadline.Equal(start.Add(10*time.Millisecond)) {
		t.Fatalf("lone ESC deadline = %v, %v, want +10ms", deadline, ok)
	}
	if frames := framer.Expire(start.Add(9 * time.Millisecond)); len(frames) != 0 {
		t.Fatalf("lone ESC expired early: %q", frameBytes(frames))
	}
	*now = start.Add(10 * time.Millisecond)
	frames := framer.Expire(*now)
	if len(frames) != 1 || string(frames[0].Data) != "\x1b" {
		t.Fatalf("expired lone ESC = %q, want ESC", frameBytes(frames))
	}

	*now = start
	framer = NewFramer(policy)
	framer.Feed([]byte("\x1b[?12"))
	deadline, ok = framer.NextDeadline()
	if !ok || !deadline.Equal(start.Add(50*time.Millisecond)) {
		t.Fatalf("incomplete CSI deadline = %v, %v, want +50ms", deadline, ok)
	}
	*now = start.Add(50 * time.Millisecond)
	frames = framer.Expire(*now)
	got := frameBytes(frames)
	want := []string{"\x1b[", "?", "1", "2"}
	if len(got) != len(want) {
		t.Fatalf("incomplete CSI recovery = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("recovery frame %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestFramerKnownRepliesWaitForTerminator(t *testing.T) {
	start := time.Unix(2000, 0)
	now, policy := fakeClock(start)
	framer := NewFramer(policy)

	framer.Feed([]byte("\x1b]17;rgb:ffff/0000/8000"))
	deadline, ok := framer.NextDeadline()
	if !ok || !deadline.Equal(start.Add(policy.Timeouts.Reply)) {
		t.Fatalf("OSC 17 reply deadline = %v, %v, want +Reply", deadline, ok)
	}
	*now = start.Add(policy.Timeouts.Reply - time.Millisecond)
	if frames := framer.Expire(*now); len(frames) != 0 {
		t.Fatalf("OSC 17 reply expired early into %q", frameBytes(frames))
	}
	frames := framer.Feed([]byte("\x07"))
	if len(frames) != 1 || !bytes.HasPrefix(frames[0].Data, []byte("\x1b]17;")) {
		t.Fatalf("OSC 17 reply = %q, want one complete reply", frameBytes(frames))
	}

	*now = start
	framer = NewFramer(policy)
	framer.SetCursorReplyPending(true)
	framer.Feed([]byte("\x1b[12;"))
	deadline, ok = framer.NextDeadline()
	if !ok || !deadline.Equal(start.Add(policy.Timeouts.Reply)) {
		t.Fatalf("cursor reply deadline = %v, %v, want +Reply", deadline, ok)
	}
	*now = start.Add(policy.Timeouts.Reply - time.Millisecond)
	if frames := framer.Expire(*now); len(frames) != 0 {
		t.Fatalf("cursor reply expired early into %q", frameBytes(frames))
	}
	frames = framer.Feed([]byte("34R"))
	if len(frames) != 1 || string(frames[0].Data) != "\x1b[12;34R" {
		t.Fatalf("cursor reply = %q, want complete reply", frameBytes(frames))
	}
}

func TestFramerReplyPrefixNeedsPendingAndTimesOut(t *testing.T) {
	start := time.Unix(3000, 0)
	now, policy := fakeClock(start)

	framer := NewFramer(policy)
	framer.Feed([]byte("\x1b[97;1"))
	deadline, ok := framer.NextDeadline()
	if !ok || !deadline.Equal(start.Add(policy.Timeouts.Sequence)) {
		t.Fatalf("unexpected CSI prefix deadline = %v, %v, want +Sequence", deadline, ok)
	}
	*now = start.Add(policy.Timeouts.Sequence)
	if frames := framer.Expire(*now); len(frames) == 0 {
		t.Fatal("unexpected CSI prefix wedged without a pending cursor query")
	}

	*now = start
	framer = NewFramer(policy)
	framer.SetCursorReplyPending(true)
	framer.Feed([]byte("\x1b[97;1"))
	deadline, ok = framer.NextDeadline()
	if !ok || !deadline.Equal(start.Add(policy.Timeouts.Reply)) {
		t.Fatalf("pending cursor prefix deadline = %v, %v, want +Reply", deadline, ok)
	}
	*now = start.Add(policy.Timeouts.Reply)
	if frames := framer.Expire(*now); len(frames) != 0 {
		t.Fatalf("expired cursor prefix = %q, want discarded", frameBytes(frames))
	}
	frames := framer.Feed([]byte("x"))
	if len(frames) != 1 || string(frames[0].Data) != "x" {
		t.Fatalf("after expired cursor prefix = %q, want x", frameBytes(frames))
	}
}

func TestFramerCancelAndAbort(t *testing.T) {
	framer := NewFramer(Policy{})
	frames := framer.Feed([]byte("\x1b]17;rgb:ff\x18a"))
	got := frameBytes(frames)
	if len(got) != 1 || got[0] != "a" {
		t.Fatalf("CAN cancel = %q, want just a", got)
	}

	framer = NewFramer(Policy{})
	frames = framer.Feed([]byte("\x1b]17;rgb:ff\x1b[A"))
	got = frameBytes(frames)
	if len(got) != 1 || got[0] != "\x1b[A" {
		t.Fatalf("new ESC abort = %q, want Up sequence", got)
	}

	framer = NewFramer(Policy{})
	frames = framer.Feed([]byte("\x1b[1;2\x1a"))
	if len(frames) != 0 {
		t.Fatalf("SUB cancel = %q, want nothing", frameBytes(frames))
	}
}

func TestFramerAltPrefixedCSI(t *testing.T) {
	for _, seq := range []string{"\x1b\x1b[A", "\x1b\x1b[Z", "\x1b\x1b[97u", "\x1b\x1bOA"} {
		for chunkSize := 1; chunkSize <= len(seq); chunkSize++ {
			framer := NewFramer(Policy{})
			var frames []Frame
			for start := 0; start < len(seq); start += chunkSize {
				frames = append(frames, framer.Feed([]byte(seq[start:min(start+chunkSize, len(seq))]))...)
			}
			got := frameBytes(frames)
			if len(got) != 1 || got[0] != seq {
				t.Fatalf("chunk %d %q = %q, want one frame", chunkSize, seq, got)
			}
		}
	}
}

func TestFramerBracketedPaste(t *testing.T) {
	framer := NewFramer(Policy{})
	var frames []Frame
	frames = append(frames, framer.Feed([]byte("\x1b[200~hello"))...)
	frames = append(frames, framer.Feed([]byte(" world\x1b[20"))...)
	frames = append(frames, framer.Feed([]byte("1~x"))...)
	frames = append(frames, framer.FlushEOF()...)
	if len(frames) != 2 {
		t.Fatalf("paste frames = %d, want 2", len(frames))
	}
	if frames[0].Kind != FramePaste || string(frames[0].Data) != "hello world" {
		t.Fatalf("paste = %d %q, want hello world", frames[0].Kind, frames[0].Data)
	}
	if frames[1].Kind != FrameSequence || string(frames[1].Data) != "x" {
		t.Fatalf("after paste = %d %q, want x", frames[1].Kind, frames[1].Data)
	}
}

func TestFramerX10Mouse(t *testing.T) {
	framer := NewFramer(Policy{})
	seq := []byte{'\x1b', '[', 'M', 32 + 32, 65, 49}
	frames := framer.Feed(seq[:4])
	if len(frames) != 0 {
		t.Fatalf("X10 mouse framed early: %q", frameBytes(frames))
	}
	frames = framer.Feed(seq[4:])
	if len(frames) != 1 || !bytes.Equal(frames[0].Data, seq) {
		t.Fatalf("X10 mouse = %q, want %q", frameBytes(frames), seq)
	}
}

func TestFramerAltAndUTF8(t *testing.T) {
	framer := NewFramer(Policy{})
	if frames := framer.Feed([]byte("\x1b")); len(frames) != 0 {
		t.Fatalf("ESC alone framed early")
	}
	frames := framer.Feed([]byte("\xe2\x98"))
	if len(frames) != 0 {
		t.Fatalf("alt UTF-8 framed mid-rune: %q", frameBytes(frames))
	}
	frames = framer.Feed([]byte("\x83"))
	if len(frames) != 1 || string(frames[0].Data) != "\x1b☃" {
		t.Fatalf("alt UTF-8 = %q, want ESC+snowman", frameBytes(frames))
	}
}

func TestFramerFlushEOF(t *testing.T) {
	framer := NewFramer(Policy{})
	framer.Feed([]byte("\x1b[?12"))
	frames := framer.FlushEOF()
	if len(frames) == 0 {
		t.Fatal("FlushEOF produced no frames")
	}
	got := strings.Join(frameBytes(frames), "")
	if got != "\x1b[?12" {
		t.Fatalf("FlushEOF bytes = %q, want %q", got, "\x1b[?12")
	}

	framer = NewFramer(Policy{})
	framer.SetCursorReplyPending(true)
	framer.Feed([]byte("\x1b[12;"))
	if frames := framer.FlushEOF(); len(frames) != 0 {
		t.Fatalf("incomplete cursor reply at EOF = %q, want discarded", frameBytes(frames))
	}
}
