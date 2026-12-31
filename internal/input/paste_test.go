package input

import (
	"strings"
	"testing"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

// Tier: standard. The decoder is a pure translator; a wrong mapping here
// silently drops or mangles pasted text for every focused Input downstream.

func TestDecodePaste(t *testing.T) {
	t.Run("should_emit_paste_event_when_frame_is_paste", func(t *testing.T) {
		decoder := NewDecoder()

		got := decoder.Decode(Frame{Kind: FramePaste, Data: []byte("pasted")})

		event, ok := got.Event.(pkginput.Paste)
		if !ok || event.Text != "pasted" || got.Reply != nil {
			t.Fatalf("Decode(paste) = %#v, want Paste{pasted}", got)
		}
	})

	t.Run("should_keep_payload_verbatim_when_decoding_paste", func(t *testing.T) {
		decoder := NewDecoder()

		got := decoder.Decode(Frame{Kind: FramePaste, Data: []byte("a\r\nb")})

		event, ok := got.Event.(pkginput.Paste)
		if !ok || event.Text != "a\r\nb" {
			t.Fatalf("Decode(paste) = %#v, want verbatim Paste", got)
		}
	})

	t.Run("should_not_emit_paste_when_frame_is_sequence", func(t *testing.T) {
		decoder := NewDecoder()

		got := decoder.Decode(Frame{Kind: FrameSequence, Data: []byte("a")})

		if _, isPaste := got.Event.(pkginput.Paste); isPaste {
			t.Fatalf("Decode(sequence) = %#v, want no Paste", got)
		}
	})
}

func TestReaderDeliversPaste(t *testing.T) {
	t.Run("should_deliver_paste_event_when_bracketed_paste_arrives", func(t *testing.T) {
		reader, err := NewReader(strings.NewReader("\x1b[200~pasted\x1b[201~"))
		if err != nil {
			t.Fatalf("NewReader() error = %v", err)
		}
		defer func() { _ = reader.Close() }()

		batch, err := reader.ReadBatch()

		if err != nil {
			t.Fatalf("ReadBatch() error = %v, want nil", err)
		}
		if len(batch) != 1 {
			t.Fatalf("ReadBatch() = %#v, want one decoded", batch)
		}
		event, ok := batch[0].Event.(pkginput.Paste)
		if !ok || event.Text != "pasted" {
			t.Fatalf("ReadBatch() event = %#v, want Paste{pasted}", batch[0].Event)
		}
	})
}
