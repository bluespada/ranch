package input

import (
	"errors"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

func TestReaderNilAndPendingError(t *testing.T) {
	t.Run("should_read_from_an_empty_stream_when_given_nil", func(t *testing.T) {
		reader, err := NewReader(nil)
		if err != nil {
			t.Fatalf("NewReader(nil) error = %v", err)
		}
		if _, err := reader.ReadBatch(); !errors.Is(err, io.EOF) {
			t.Fatalf("ReadBatch() error = %v, want io.EOF", err)
		}
	})

	t.Run("should_return_flushed_events_then_report_the_pending_eof", func(t *testing.T) {
		reader, err := NewReader(strings.NewReader("\x1b["))
		if err != nil {
			t.Fatalf("NewReader() error = %v", err)
		}
		defer func() { _ = reader.Close() }()

		batch, err := reader.ReadBatch()
		if err != nil {
			t.Fatalf("first ReadBatch() error = %v, want the flushed frames", err)
		}
		if len(batch) == 0 {
			t.Fatal("first ReadBatch() = no events, want the flushed escape and bracket")
		}
		if _, err := reader.ReadBatch(); !errors.Is(err, io.EOF) {
			t.Fatalf("second ReadBatch() error = %v, want the pending io.EOF", err)
		}
	})

	t.Run("should_return_the_pending_error_before_reading", func(t *testing.T) {
		reader, err := NewReader(strings.NewReader(""))
		if err != nil {
			t.Fatalf("NewReader() error = %v", err)
		}
		reader.pending = errors.New("pending failure")

		_, err = reader.ReadBatch()

		if err == nil || err.Error() != "pending failure" {
			t.Fatalf("ReadBatch() error = %v, want the pending failure", err)
		}
	})
}

func TestReaderExpiresAPartialSequenceOnTheFD(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()
	reader, err := NewReader(r)
	if err != nil {
		t.Fatalf("NewReader() error = %v", err)
	}
	defer func() { _ = reader.Close() }()
	if _, err := w.Write([]byte("\x1b")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	start := time.Now()
	batch, err := reader.ReadBatch()

	if err != nil {
		t.Fatalf("ReadBatch() error = %v, want the expired escape", err)
	}
	if len(batch) != 1 || batch[0].Event != (pkginput.Key{Code: pkginput.KeyEsc, Kind: pkginput.KeyPress}) {
		t.Fatalf("ReadBatch() = %#v, want one Escape key", batch)
	}
	if time.Since(start) < 5*time.Millisecond {
		t.Fatal("ReadBatch() returned before the lone escape timeout")
	}
}

func TestGenericSourceReadTimeouts(t *testing.T) {
	t.Run("should_report_timed_out_with_a_zero_timeout_and_no_data", func(t *testing.T) {
		pipeR, pipeW := io.Pipe()
		defer func() { _ = pipeR.Close() }()
		defer func() { _ = pipeW.Close() }()
		source := newGenericSource(pipeR)

		data, timedOut, err := source.read(0)

		if data != nil || !timedOut || err != nil {
			t.Fatalf("read(0) = %v, %v, %v, want nil, timed out, nil", data, timedOut, err)
		}
		source.cancel()
	})

	t.Run("should_return_data_available_with_a_zero_timeout", func(t *testing.T) {
		source := newGenericSource(strings.NewReader("abc"))
		defer source.cancel()
		deadline := time.Now().Add(time.Second)
		var data []byte
		var timedOut bool
		for time.Now().Before(deadline) {
			data, timedOut, _ = source.read(0)
			if !timedOut {
				break
			}
			time.Sleep(time.Millisecond)
		}

		if string(data) != "abc" || timedOut {
			t.Fatalf("read(0) = %q, %v, want abc and not timed out", data, timedOut)
		}
	})

	t.Run("should_time_out_when_the_timer_expires", func(t *testing.T) {
		pipeR, pipeW := io.Pipe()
		defer func() { _ = pipeR.Close() }()
		defer func() { _ = pipeW.Close() }()
		source := newGenericSource(pipeR)
		defer source.cancel()

		_, timedOut, err := source.read(5 * time.Millisecond)

		if !timedOut || err != nil {
			t.Fatalf("read(5ms) = timedOut %v, err %v, want a timeout", timedOut, err)
		}
	})

	t.Run("should_report_canceled_when_already_canceled", func(t *testing.T) {
		source := newGenericSource(strings.NewReader(""))
		source.cancel()

		_, _, err := source.read(0)

		if !errors.Is(err, ErrCanceled) {
			t.Fatalf("read(0) error = %v, want ErrCanceled", err)
		}
	})
}

type zeroProgressReader struct {
	calls atomic.Uint64
}

func (r *zeroProgressReader) Read([]byte) (int, error) {
	r.calls.Add(1)
	return 0, nil
}

func TestGenericSourceStopsAZeroProgressReader(t *testing.T) {
	source := &zeroProgressReader{}
	reader, err := NewReader(source)
	if err != nil {
		t.Fatalf("NewReader() error = %v", err)
	}
	defer func() { _ = reader.Close() }()

	done := make(chan error, 1)
	go func() {
		_, err := reader.ReadBatch()
		done <- err
	}()

	select {
	case err := <-done:
		if !errors.Is(err, ErrNoProgress) {
			t.Fatalf("ReadBatch() error = %v, want ErrNoProgress", err)
		}
		if got := source.calls.Load(); got != 8 {
			t.Fatalf("Read calls = %d, want 8", got)
		}
	case <-time.After(500 * time.Millisecond):
		reader.Cancel()
		t.Fatal("zero-progress reader did not stop")
	}
}

func TestGenericSourceCancelStopsZeroProgressReader(t *testing.T) {
	source := &zeroProgressReader{}
	generic := newGenericSource(source)

	done := make(chan error, 1)
	go func() {
		_, _, err := generic.read(-1)
		done <- err
	}()
	reader := &Reader{src: generic}
	reader.Cancel()

	select {
	case err := <-done:
		if !errors.Is(err, ErrCanceled) {
			t.Fatalf("read() error = %v, want ErrCanceled", err)
		}
	case <-time.After(250 * time.Millisecond):
		t.Fatal("cancel did not unblock generic source")
	}
	calls := source.calls.Load()
	time.Sleep(10 * time.Millisecond)
	if got := source.calls.Load(); got != calls {
		t.Fatalf("Read calls after cancel = %d, want no further calls after %d", got, calls)
	}
}

func TestFDSourceTimeoutsAndClose(t *testing.T) {
	t.Run("should_report_timed_out_for_zero_and_sub_millisecond_timeouts", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe() error = %v", err)
		}
		defer func() { _ = r.Close() }()
		defer func() { _ = w.Close() }()
		source, err := newFDSource(r)
		if err != nil {
			t.Fatalf("newFDSource() error = %v", err)
		}
		defer func() { _ = source.close() }()

		if _, timedOut, err := source.read(0); !timedOut || err != nil {
			t.Fatalf("read(0) = timedOut %v, err %v, want a timeout", timedOut, err)
		}
		if _, timedOut, err := source.read(500 * time.Microsecond); !timedOut || err != nil {
			t.Fatalf("read(500us) = timedOut %v, err %v, want a timeout", timedOut, err)
		}
	})

	t.Run("should_return_data_written_to_the_pipe", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe() error = %v", err)
		}
		defer func() { _ = r.Close() }()
		defer func() { _ = w.Close() }()
		source, err := newFDSource(r)
		if err != nil {
			t.Fatalf("newFDSource() error = %v", err)
		}
		defer func() { _ = source.close() }()
		if _, err := w.Write([]byte("ok")); err != nil {
			t.Fatalf("Write() error = %v", err)
		}

		data, timedOut, err := source.read(100 * time.Millisecond)

		if string(data) != "ok" || timedOut || err != nil {
			t.Fatalf("read() = %q, %v, %v, want ok", data, timedOut, err)
		}
	})

	t.Run("should_report_eof_when_the_writer_closes", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe() error = %v", err)
		}
		defer func() { _ = r.Close() }()
		if err := w.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
		source, err := newFDSource(r)
		if err != nil {
			t.Fatalf("newFDSource() error = %v", err)
		}
		defer func() { _ = source.close() }()

		_, timedOut, err := source.read(100 * time.Millisecond)

		if timedOut || !errors.Is(err, io.EOF) {
			t.Fatalf("read() = timedOut %v, err %v, want io.EOF", timedOut, err)
		}
	})

	t.Run("should_keep_the_close_error_when_the_pipes_are_already_closed", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe() error = %v", err)
		}
		defer func() { _ = r.Close() }()
		defer func() { _ = w.Close() }()
		source, err := newFDSource(r)
		if err != nil {
			t.Fatalf("newFDSource() error = %v", err)
		}
		if err := unix.Close(source.cancelR); err != nil {
			t.Fatalf("unix.Close(cancelR) error = %v", err)
		}
		if err := unix.Close(source.cancelW); err != nil {
			t.Fatalf("unix.Close(cancelW) error = %v", err)
		}

		err = source.close()

		if err == nil {
			t.Fatal("close() error = nil, want the descriptor close error")
		}
	})
}

func TestDecodeKittyAndControlArms(t *testing.T) {
	t.Run("should_ignore_a_kitty_sequence_without_parameters", func(t *testing.T) {
		got := decodeFrame("\x1b[u")
		if got.Event != nil || got.Reply != nil {
			t.Fatalf("Decode(\\x1b[u) = %#v, want ignored", got)
		}
	})

	t.Run("should_replace_an_invalid_kitty_rune_with_the_replacement_character", func(t *testing.T) {
		got := decodeFrame("\x1b[1114112u")

		want := pkginput.Key{Code: pkginput.KeyCode(0xfffd), Text: "\ufffd"}
		if got.Event != want {
			t.Fatalf("Decode() = %#v, want %#v", got.Event, want)
		}
	})

	t.Run("should_append_text_subparameters_after_the_modifiers", func(t *testing.T) {
		got := decodeFrame("\x1b[97;1;65;66u")

		want := pkginput.Key{Code: 'a', Text: "AB"}
		if got.Event != want {
			t.Fatalf("Decode() = %#v, want %#v", got.Event, want)
		}
	})

	t.Run("should_decode_a_control_byte_as_ctrl_letter", func(t *testing.T) {
		got := decodeFrame("\x0a")

		want := pkginput.Key{Code: 'j', Mods: pkginput.ModCtrl, Kind: pkginput.KeyPress}
		if got.Event != want {
			t.Fatalf("Decode(LF) = %#v, want %#v", got.Event, want)
		}
	})

	t.Run("should_decode_an_alt_prefix_over_invalid_utf8_as_escape", func(t *testing.T) {
		got := NewDecoder().Decode(Frame{Kind: FrameSequence, Data: []byte{0x1b, 0xff, 0xfe}})

		want := pkginput.Key{Code: pkginput.KeyEsc, Kind: pkginput.KeyPress}
		if got.Event != want {
			t.Fatalf("Decode() = %#v, want %#v", got.Event, want)
		}
	})
}

func TestFramerReplyPrefixRejectsNonDigit(t *testing.T) {
	start := time.Unix(300, 0)
	_, policy := fakeClock(start)
	framer := NewFramer(policy)
	framer.SetCursorReplyPending(true)
	framer.Feed([]byte("\x1b[?12"))

	deadline, ok := framer.NextDeadline()

	if !ok || !deadline.Equal(start.Add(50*time.Millisecond)) {
		t.Fatalf("NextDeadline() = %v, %v, want the normal sequence deadline", deadline, ok)
	}
}
