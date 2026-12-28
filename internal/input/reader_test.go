package input

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

func TestReaderReadsEvents(t *testing.T) {
	reader, err := NewReader(strings.NewReader("ab\x1b[A"))
	if err != nil {
		t.Fatalf("NewReader() error = %v", err)
	}
	defer func() { _ = reader.Close() }()

	batch, err := reader.ReadBatch()
	if err != nil {
		t.Fatalf("ReadBatch() error = %v", err)
	}
	want := []pkginput.Event{
		pkginput.Key{Code: 'a', Text: "a", Kind: pkginput.KeyPress},
		pkginput.Key{Code: 'b', Text: "b", Kind: pkginput.KeyPress},
		pkginput.Key{Code: pkginput.KeyUp, Kind: pkginput.KeyPress},
	}
	if len(batch) != len(want) {
		t.Fatalf("batch = %#v, want %#v", batch, want)
	}
	for i := range want {
		if batch[i].Event != want[i] {
			t.Fatalf("batch[%d] = %#v, want %#v", i, batch[i].Event, want[i])
		}
	}
	if _, err := reader.ReadBatch(); !errors.Is(err, io.EOF) {
		t.Fatalf("second ReadBatch() error = %v, want io.EOF", err)
	}
}

func TestReaderCursorReportPending(t *testing.T) {
	reader, err := NewReader(strings.NewReader("\x1b[4;1R"))
	if err != nil {
		t.Fatalf("NewReader() error = %v", err)
	}
	defer func() { _ = reader.Close() }()
	reader.ExpectCursorReport(true)

	batch, err := reader.ReadBatch()
	if err != nil {
		t.Fatalf("ReadBatch() error = %v", err)
	}
	if len(batch) != 1 || batch[0].Reply == nil || batch[0].Reply.Kind != ReplyCursorPosition || batch[0].Reply.Row != 3 {
		t.Fatalf("batch = %#v, want cursor row 3", batch)
	}
}

func TestReaderDropsPaste(t *testing.T) {
	reader, err := NewReader(strings.NewReader("\x1b[200~pasted\x1b[201~"))
	if err != nil {
		t.Fatalf("NewReader() error = %v", err)
	}
	defer func() { _ = reader.Close() }()
	if batch, err := reader.ReadBatch(); !errors.Is(err, io.EOF) || len(batch) != 0 {
		t.Fatalf("ReadBatch() = %#v, %v, want no events then EOF", batch, err)
	}
}

func TestReaderCancelUnblocksFD(t *testing.T) {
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

	done := make(chan error, 1)
	go func() {
		_, err := reader.ReadBatch()
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("ReadBatch returned before cancel: %v", err)
	case <-time.After(10 * time.Millisecond):
	}
	reader.Cancel()
	select {
	case err := <-done:
		if !errors.Is(err, ErrCanceled) {
			t.Fatalf("ReadBatch() error = %v, want ErrCanceled", err)
		}
	case <-time.After(250 * time.Millisecond):
		t.Fatal("Cancel did not unblock the read within 250ms")
	}
}

func TestReaderCancelUnblocksGeneric(t *testing.T) {
	pipeR, pipeW := io.Pipe()
	defer func() { _ = pipeR.Close() }()
	defer func() { _ = pipeW.Close() }()
	reader, err := NewReader(pipeR)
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
		t.Fatalf("ReadBatch returned before cancel: %v", err)
	case <-time.After(10 * time.Millisecond):
	}
	reader.Cancel()
	select {
	case err := <-done:
		if !errors.Is(err, ErrCanceled) {
			t.Fatalf("ReadBatch() error = %v, want ErrCanceled", err)
		}
	case <-time.After(250 * time.Millisecond):
		t.Fatal("Cancel did not unblock the read within 250ms")
	}
}
