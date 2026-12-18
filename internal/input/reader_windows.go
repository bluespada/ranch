//go:build windows

package input

import (
	"io"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

// newReadSource enables virtual terminal input on a console and returns a
// cancellable console source for it. Other streams use the goroutine reader.
func newReadSource(r io.Reader) (readSource, error) {
	if file, ok := r.(*os.File); ok {
		handle := windows.Handle(file.Fd())
		var mode uint32
		if err := windows.GetConsoleMode(handle, &mode); err == nil {
			if mode&windows.ENABLE_VIRTUAL_TERMINAL_INPUT == 0 {
				mode |= windows.ENABLE_VIRTUAL_TERMINAL_INPUT
				if err := windows.SetConsoleMode(handle, mode); err != nil {
					return nil, err
				}
			}
			return newConsoleSource(handle)
		}
	}
	return newGenericSource(r), nil
}

type consoleSource struct {
	handle    windows.Handle
	cancelEv  windows.Handle
	cancelOne sync.Once
	closeOne  sync.Once
	closeErr  error
}

func newConsoleSource(handle windows.Handle) (*consoleSource, error) {
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, err
	}
	return &consoleSource{handle: handle, cancelEv: event}, nil
}

func (s *consoleSource) read(timeout time.Duration) ([]byte, bool, error) {
	waitMs := uint32(windows.INFINITE)
	if timeout >= 0 {
		if timeout == 0 {
			waitMs = 0
		} else {
			waitMs = uint32(timeout / time.Millisecond)
			if waitMs == 0 {
				waitMs = 1
			}
		}
	}
	event, err := windows.WaitForMultipleObjects([]windows.Handle{s.handle, s.cancelEv}, false, waitMs)
	if err != nil {
		return nil, false, err
	}
	const waitTimeout = 0x102
	switch {
	case event == waitTimeout:
		return nil, true, nil
	case event >= windows.WAIT_OBJECT_0+1:
		return nil, false, ErrCanceled
	}
	var buf [4096]byte
	var read uint32
	if err := windows.ReadFile(s.handle, buf[:], &read, nil); err != nil {
		return nil, false, err
	}
	if read == 0 {
		return nil, false, io.EOF
	}
	return append([]byte(nil), buf[:read]...), false, nil
}

func (s *consoleSource) cancel() {
	s.cancelOne.Do(func() {
		_ = windows.SetEvent(s.cancelEv)
	})
}

func (s *consoleSource) close() error {
	s.cancel()
	s.closeOne.Do(func() {
		s.closeErr = windows.CloseHandle(s.cancelEv)
	})
	return s.closeErr
}
