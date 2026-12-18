//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly

package input

import (
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// newReadSource returns a poll-based source for an *os.File so Cancel can
// unblock a terminal read without closing stdin, and a goroutine reader for
// any other stream.
func newReadSource(r io.Reader) (readSource, error) {
	if file, ok := r.(*os.File); ok {
		return newFDSource(file)
	}
	return newGenericSource(r), nil
}

type fdSource struct {
	fd        int
	cancelR   int
	cancelW   int
	cancelOne sync.Once
	closeOne  sync.Once
	closeErr  error
}

func newFDSource(file *os.File) (*fdSource, error) {
	var pipe [2]int
	if err := unix.Pipe(pipe[:]); err != nil {
		return nil, err
	}
	return &fdSource{
		fd:      int(file.Fd()),
		cancelR: pipe[0],
		cancelW: pipe[1],
	}, nil
}

func (s *fdSource) read(timeout time.Duration) ([]byte, bool, error) {
	timeoutMs := -1
	if timeout >= 0 {
		if timeout == 0 {
			timeoutMs = 0
		} else {
			timeoutMs = int(timeout / time.Millisecond)
			if timeoutMs == 0 {
				timeoutMs = 1
			}
		}
	}
	for {
		fds := [2]unix.PollFd{
			{Fd: int32(s.fd), Events: unix.POLLIN},
			{Fd: int32(s.cancelR), Events: unix.POLLIN},
		}
		n, err := unix.Poll(fds[:], timeoutMs)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		if n == 0 {
			return nil, true, nil
		}
		if fds[1].Revents&(unix.POLLIN|unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0 {
			return nil, false, ErrCanceled
		}
		if fds[0].Revents&(unix.POLLIN|unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) == 0 {
			continue
		}
		var buf [4096]byte
		read, rerr := unix.Read(s.fd, buf[:])
		if read > 0 {
			return append([]byte(nil), buf[:read]...), false, nil
		}
		if errors.Is(rerr, unix.EINTR) || errors.Is(rerr, unix.EAGAIN) {
			continue
		}
		if rerr != nil {
			return nil, false, rerr
		}
		return nil, false, io.EOF
	}
}

func (s *fdSource) cancel() {
	s.cancelOne.Do(func() {
		_, _ = unix.Write(s.cancelW, []byte{1})
	})
}

func (s *fdSource) close() error {
	s.cancel()
	s.closeOne.Do(func() {
		if err := unix.Close(s.cancelR); err != nil {
			s.closeErr = err
		}
		if err := unix.Close(s.cancelW); err != nil && s.closeErr == nil {
			s.closeErr = err
		}
	})
	return s.closeErr
}
