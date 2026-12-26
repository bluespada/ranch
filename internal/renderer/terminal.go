package renderer

import (
	"bufio"
	"io"
	"os"

	"golang.org/x/term"

	"github.com/bluespada/ranch/pkg/element"
)

// Control sequences that change how the terminal behaves.
const (
	enterAltScreen = "\x1b[?1049h"
	leaveAltScreen = "\x1b[?1049l"
	hideCursor     = "\x1b[?25l"
	showCursor     = "\x1b[?25h"
)

// fallbackSize is the viewport used when the output is not a terminal, so a pipe
// and a test see the same code path as a real terminal.
var fallbackSize = element.Size{Width: 80, Height: 24}

// VirtualTerminal describes a terminal an in-memory writer emulates. A writer
// implementing it is treated as a terminal with the size it reports.
type VirtualTerminal interface {
	TerminalSize() (width, height int)
}

// Terminal is the terminal the engine draws to and reads keys from.
type Terminal struct {
	in      io.Reader
	out     io.Writer
	buffer  *bufio.Writer
	saved   *term.State
	virtual VirtualTerminal
	alt     bool
	hidden  bool
}

// OpenTerminal wraps the streams the engine works with. Neither stream has to be
// a terminal: raw mode and the alternate screen are then skipped, and the size
// falls back to 80x24.
func OpenTerminal(in io.Reader, out io.Writer) *Terminal {
	virtual, _ := out.(VirtualTerminal)
	return &Terminal{in: in, out: out, buffer: bufio.NewWriter(out), virtual: virtual}
}

// In reports the stream keys are read from.
func (t *Terminal) In() io.Reader {
	return t.in
}

// Writer reports the buffered stream frames are encoded into.
func (t *Terminal) Writer() *bufio.Writer {
	return t.buffer
}

// Flush sends buffered output to the terminal.
func (t *Terminal) Flush() error {
	return t.buffer.Flush()
}

// IsTerminal reports whether the output stream is a terminal.
func (t *Terminal) IsTerminal() bool {
	if t.virtual != nil {
		return true
	}
	fd, ok := fileDescriptor(t.out)
	return ok && term.IsTerminal(fd)
}

// Size reports the terminal size and whether it is a real size. A stream that is
// not a terminal reports the fallback size.
func (t *Terminal) Size() (element.Size, bool) {
	if t.virtual != nil {
		width, height := t.virtual.TerminalSize()
		if width > 0 && height > 0 {
			return element.Size{Width: width, Height: height}, true
		}
		return fallbackSize, false
	}
	fd, ok := fileDescriptor(t.out)
	if !ok {
		return fallbackSize, false
	}
	width, height, err := term.GetSize(fd)
	if err != nil || width <= 0 || height <= 0 {
		return fallbackSize, false
	}
	return element.Size{Width: width, Height: height}, true
}

// EnableRaw stops the terminal from echoing and buffering input, so the engine
// sees each key press as it happens. It does nothing on a stream that is not a
// terminal.
func (t *Terminal) EnableRaw() error {
	fd, ok := fileDescriptor(t.in)
	if !ok || !term.IsTerminal(fd) {
		return nil
	}
	saved, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	t.saved = saved
	return nil
}

// DisableRaw restores the input state saved by EnableRaw.
func (t *Terminal) DisableRaw() error {
	fd, ok := fileDescriptor(t.in)
	if !ok || t.saved == nil {
		return nil
	}
	saved := t.saved
	t.saved = nil
	return term.Restore(fd, saved)
}

// EnterAltScreen switches the terminal to the alternate screen buffer.
func (t *Terminal) EnterAltScreen() error {
	if t.alt {
		return nil
	}
	if err := t.writeControl(enterAltScreen); err != nil {
		return err
	}
	t.alt = true
	return nil
}

// LeaveAltScreen switches the terminal back to the normal screen buffer.
func (t *Terminal) LeaveAltScreen() error {
	if !t.alt {
		return nil
	}
	if err := t.writeControl(leaveAltScreen); err != nil {
		return err
	}
	t.alt = false
	return nil
}

// HideCursor removes the cursor from the frame.
func (t *Terminal) HideCursor() error {
	if t.hidden {
		return nil
	}
	if err := t.writeControl(hideCursor); err != nil {
		return err
	}
	t.hidden = true
	return nil
}

// ShowCursor brings the cursor back.
func (t *Terminal) ShowCursor() error {
	if !t.hidden {
		return nil
	}
	if err := t.writeControl(showCursor); err != nil {
		return err
	}
	t.hidden = false
	return nil
}

// MarkCursorVisible records the cursor visibility without writing a sequence.
// It keeps the hidden state in step when the engine shows or hides the cursor
// through its frame writer instead of writeControl.
func (t *Terminal) MarkCursorVisible(visible bool) {
	t.hidden = !visible
}

// Close restores everything the engine changed: the cursor, the screen buffer and
// the input mode. It is safe to call more than once.
func (t *Terminal) Close() error {
	if err := t.ShowCursor(); err != nil {
		return err
	}
	if err := t.LeaveAltScreen(); err != nil {
		return err
	}
	if err := t.Flush(); err != nil {
		return err
	}
	return t.DisableRaw()
}

// writeControl sends a control sequence ahead of any buffered frame bytes, so the
// sequence and the frame keep their order.
func (t *Terminal) writeControl(sequence string) error {
	if err := t.buffer.Flush(); err != nil {
		return err
	}
	_, err := io.WriteString(t.out, sequence)
	return err
}

func fileDescriptor(stream any) (int, bool) {
	if file, ok := stream.(*os.File); ok {
		return int(file.Fd()), true
	}
	if fd, ok := stream.(interface{ Fd() uintptr }); ok {
		if descriptor := fd.Fd(); descriptor > 0 {
			return int(descriptor), true
		}
	}
	return 0, false
}
