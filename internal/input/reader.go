package input

import (
	"errors"
	"io"
	"strings"
	"sync"
	"time"
)

// ErrCanceled reports that a read source was canceled.
var (
	// ErrCanceled reports that a read source was canceled.
	ErrCanceled = errors.New("input: canceled")
	// ErrNoProgress reports that a generic reader repeatedly returned no data or error.
	ErrNoProgress = errors.New("input: reader made no progress")
)

const (
	zeroProgressLimit       = 8
	zeroProgressInitialWait = time.Millisecond
	zeroProgressMaxWait     = 100 * time.Millisecond
)

// readSource is the platform-specific byte source beneath a Reader.
type readSource interface {
	read(timeout time.Duration) (data []byte, timedOut bool, err error)
	cancel()
	close() error
}

// Reader reads framed, decoded terminal input in a loop-friendly way. It is
// used by one reader goroutine; Cancel may be called from another goroutine.
type Reader struct {
	src       readSource
	framer    *Framer
	decoder   *Decoder
	pending   error
	cancelOne sync.Once
}

// NewReader returns a reader over r. A file descriptor gets the cancellable
// platform path; any other io.Reader is read in a goroutine.
func NewReader(r io.Reader) (*Reader, error) {
	if r == nil {
		r = strings.NewReader("")
	}
	src, err := newReadSource(r)
	if err != nil {
		return nil, err
	}
	return &Reader{
		src:     src,
		framer:  NewFramer(Policy{}),
		decoder: NewDecoder(),
	}, nil
}

// ExpectCursorReport tells the decoder and framer whether a CSI 6n reply is
// pending.
func (r *Reader) ExpectCursorReport(pending bool) {
	r.decoder.ExpectCursorReport(pending)
	r.framer.SetCursorReplyPending(pending)
}

// Cancel unblocks a pending read without closing the underlying stdin. Bytes
// still buffered in the framer or source are discarded; no events are
// delivered after cancel.
func (r *Reader) Cancel() {
	r.cancelOne.Do(func() {
		r.src.cancel()
	})
}

// Close releases the resources the platform source created. Cancel and drain
// the reader first; Close does not wait for a concurrent read.
func (r *Reader) Close() error {
	return r.src.close()
}

// ReadBatch blocks until at least one event or reply is decoded and returns
// the whole batch. It returns io.EOF after the input ends and the framer has
// been flushed.
func (r *Reader) ReadBatch() ([]Decoded, error) {
	for {
		if r.pending != nil {
			err := r.pending
			r.pending = nil
			return nil, err
		}
		timeout := time.Duration(-1)
		if deadline, ok := r.framer.NextDeadline(); ok {
			timeout = time.Until(deadline)
			if timeout < 0 {
				timeout = 0
			}
		}
		data, timedOut, err := r.src.read(timeout)
		if timedOut {
			decoded := r.decodeFrames(r.framer.Expire(r.framer.now()))
			if len(decoded) > 0 {
				return decoded, nil
			}
			continue
		}
		if len(data) > 0 {
			decoded := r.decodeFrames(r.framer.Feed(data))
			if err != nil {
				r.pending = err
			}
			if len(decoded) > 0 {
				return decoded, nil
			}
			if r.pending != nil {
				err := r.pending
				r.pending = nil
				return nil, err
			}
			continue
		}
		if err == nil {
			continue
		}
		if errors.Is(err, ErrCanceled) {
			return nil, err
		}
		decoded := r.decodeFrames(r.framer.FlushEOF())
		if len(decoded) > 0 {
			r.pending = err
			return decoded, nil
		}
		return nil, err
	}
}

func (r *Reader) decodeFrames(frames []Frame) []Decoded {
	var out []Decoded
	for _, frame := range frames {
		decoded := r.decoder.Decode(frame)
		if decoded.Event == nil && decoded.Reply == nil {
			continue
		}
		out = append(out, decoded)
	}
	return out
}

type readResult struct {
	data []byte
	err  error
}

// genericSource reads an arbitrary io.Reader in a goroutine. A reader that
// blocks forever cannot be unblocked without closing it, so its goroutine can
// outlive the reader; real terminal input on Unix uses poll and a self-pipe
// instead.
type genericSource struct {
	chunks     chan readResult
	cancelCh   chan struct{}
	cancelOnce sync.Once
}

func newGenericSource(r io.Reader) *genericSource {
	s := &genericSource{
		chunks:   make(chan readResult, 1),
		cancelCh: make(chan struct{}),
	}
	go s.loop(r)
	return s
}

func (s *genericSource) loop(r io.Reader) {
	buf := make([]byte, 4096)
	zeroProgress := 0
	for {
		select {
		case <-s.cancelCh:
			return
		default:
		}

		n, err := r.Read(buf)
		if n == 0 && err == nil {
			zeroProgress++
			if zeroProgress >= zeroProgressLimit {
				s.send(readResult{err: ErrNoProgress})
				return
			}
			if !s.waitAfterZeroProgress(zeroProgress) {
				return
			}
			continue
		}
		zeroProgress = 0

		var data []byte
		if n > 0 {
			data = append([]byte(nil), buf[:n]...)
		}
		if data != nil || err != nil {
			if !s.send(readResult{data: data, err: err}) {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (s *genericSource) send(result readResult) bool {
	select {
	case s.chunks <- result:
		return true
	case <-s.cancelCh:
		return false
	}
}

func (s *genericSource) waitAfterZeroProgress(count int) bool {
	wait := zeroProgressInitialWait << (count - 1)
	if wait > zeroProgressMaxWait {
		wait = zeroProgressMaxWait
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-s.cancelCh:
		return false
	}
}

func (s *genericSource) read(timeout time.Duration) ([]byte, bool, error) {
	if timeout == 0 {
		select {
		case res := <-s.chunks:
			return res.data, false, res.err
		case <-s.cancelCh:
			return nil, false, ErrCanceled
		default:
			return nil, true, nil
		}
	}
	var timer *time.Timer
	var timerC <-chan time.Time
	if timeout > 0 {
		timer = time.NewTimer(timeout)
		defer timer.Stop()
		timerC = timer.C
	}
	select {
	case res := <-s.chunks:
		return res.data, false, res.err
	case <-s.cancelCh:
		return nil, false, ErrCanceled
	case <-timerC:
		return nil, true, nil
	}
}

func (s *genericSource) cancel() {
	s.cancelOnce.Do(func() { close(s.cancelCh) })
}

func (s *genericSource) close() error {
	s.cancel()
	return nil
}
