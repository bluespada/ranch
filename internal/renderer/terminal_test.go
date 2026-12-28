package renderer_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

type fakeVirtualTerminal struct {
	out    strings.Builder
	width  int
	height int
}

func (f *fakeVirtualTerminal) TerminalSize() (int, int) { return f.width, f.height }
func (f *fakeVirtualTerminal) Write(p []byte) (int, error) {
	return f.out.Write(p)
}

func TestTerminalAccessors(t *testing.T) {
	t.Run("should_report_stream_writer_and_flush_output", func(t *testing.T) {
		var out strings.Builder
		terminal := renderer.OpenTerminal(strings.NewReader("in"), &out)

		if terminal.In() == nil {
			t.Fatal("In() = nil, want the input stream")
		}
		if _, err := terminal.Writer().WriteString("hi"); err != nil {
			t.Fatalf("Writer().WriteString() error = %v", err)
		}
		if err := terminal.Flush(); err != nil {
			t.Fatalf("Flush() error = %v, want nil", err)
		}
		if out.String() != "hi" {
			t.Fatalf("output = %q, want %q", out.String(), "hi")
		}
	})

	t.Run("should_report_not_a_terminal_and_the_fallback_size_for_a_plain_writer", func(t *testing.T) {
		var out strings.Builder
		terminal := renderer.OpenTerminal(strings.NewReader(""), &out)

		if terminal.IsTerminal() {
			t.Fatal("IsTerminal() = true, want false for a plain writer")
		}
		got, ok := terminal.Size()
		if ok || got != (element.Size{Width: 80, Height: 24}) {
			t.Fatalf("Size() = %v, %v, want the 80x24 fallback", got, ok)
		}
	})

	t.Run("should_report_a_virtual_terminal_size", func(t *testing.T) {
		virtual := &fakeVirtualTerminal{width: 120, height: 40}
		terminal := renderer.OpenTerminal(strings.NewReader(""), virtual)

		if !terminal.IsTerminal() {
			t.Fatal("IsTerminal() = false, want true for a virtual terminal")
		}
		got, ok := terminal.Size()
		if !ok || got != (element.Size{Width: 120, Height: 40}) {
			t.Fatalf("Size() = %v, %v, want 120x40", got, ok)
		}
	})

	t.Run("should_fall_back_when_a_virtual_terminal_reports_no_size", func(t *testing.T) {
		virtual := &fakeVirtualTerminal{width: 0, height: 0}
		terminal := renderer.OpenTerminal(strings.NewReader(""), virtual)

		got, ok := terminal.Size()
		if ok || got != (element.Size{Width: 80, Height: 24}) {
			t.Fatalf("Size() = %v, %v, want the 80x24 fallback", got, ok)
		}
	})

	t.Run("should_treat_a_non_terminal_file_as_not_a_terminal", func(t *testing.T) {
		file, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatalf("os.Open() error = %v", err)
		}
		defer func() { _ = file.Close() }()
		terminal := renderer.OpenTerminal(file, file)

		if terminal.IsTerminal() {
			t.Fatal("IsTerminal() = true, want false for /dev/null")
		}
		got, ok := terminal.Size()
		if ok || got != (element.Size{Width: 80, Height: 24}) {
			t.Fatalf("Size() = %v, %v, want the 80x24 fallback", got, ok)
		}
		if err := terminal.EnableRaw(); err != nil {
			t.Fatalf("EnableRaw() error = %v, want nil on a non-terminal", err)
		}
		if err := terminal.DisableRaw(); err != nil {
			t.Fatalf("DisableRaw() error = %v, want nil with no saved state", err)
		}
	})
}

func TestTerminalControlSequences(t *testing.T) {
	t.Run("should_write_hide_show_cursor_and_alt_screen_once", func(t *testing.T) {
		var out strings.Builder
		terminal := renderer.OpenTerminal(strings.NewReader(""), &out)

		if err := terminal.HideCursor(); err != nil {
			t.Fatalf("HideCursor() error = %v", err)
		}
		if err := terminal.HideCursor(); err != nil {
			t.Fatalf("second HideCursor() error = %v", err)
		}
		if err := terminal.EnterAltScreen(); err != nil {
			t.Fatalf("EnterAltScreen() error = %v", err)
		}
		if err := terminal.EnterAltScreen(); err != nil {
			t.Fatalf("second EnterAltScreen() error = %v", err)
		}
		if err := terminal.ShowCursor(); err != nil {
			t.Fatalf("ShowCursor() error = %v", err)
		}
		if err := terminal.LeaveAltScreen(); err != nil {
			t.Fatalf("LeaveAltScreen() error = %v", err)
		}

		const want = "\x1b[?25l\x1b[?1049h\x1b[?25h\x1b[?1049l"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_do_nothing_when_already_in_the_default_state", func(t *testing.T) {
		var out strings.Builder
		terminal := renderer.OpenTerminal(strings.NewReader(""), &out)

		if err := terminal.ShowCursor(); err != nil {
			t.Fatalf("ShowCursor() error = %v", err)
		}
		if err := terminal.LeaveAltScreen(); err != nil {
			t.Fatalf("LeaveAltScreen() error = %v", err)
		}

		if out.String() != "" {
			t.Fatalf("output = %q, want no control sequences", out.String())
		}
	})

	t.Run("should_flush_buffered_frame_bytes_before_a_control_sequence", func(t *testing.T) {
		var out strings.Builder
		terminal := renderer.OpenTerminal(strings.NewReader(""), &out)
		if _, err := terminal.Writer().WriteString("frame"); err != nil {
			t.Fatalf("WriteString() error = %v", err)
		}

		if err := terminal.HideCursor(); err != nil {
			t.Fatalf("HideCursor() error = %v", err)
		}

		if out.String() != "frame\x1b[?25l" {
			t.Fatalf("output = %q, want the frame flushed before the control sequence", out.String())
		}
	})

	t.Run("should_restore_cursor_alt_screen_and_flush_on_close", func(t *testing.T) {
		var out strings.Builder
		terminal := renderer.OpenTerminal(strings.NewReader(""), &out)
		if err := terminal.HideCursor(); err != nil {
			t.Fatalf("HideCursor() error = %v", err)
		}
		if err := terminal.EnterAltScreen(); err != nil {
			t.Fatalf("EnterAltScreen() error = %v", err)
		}
		if _, err := terminal.Writer().WriteString("frame"); err != nil {
			t.Fatalf("WriteString() error = %v", err)
		}

		if err := terminal.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
		if err := terminal.Close(); err != nil {
			t.Fatalf("second Close() error = %v, want Close to be idempotent", err)
		}

		const want = "\x1b[?25l\x1b[?1049hframe\x1b[?25h\x1b[?1049l"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_return_the_stream_error_when_a_control_sequence_fails", func(t *testing.T) {
		terminal := renderer.OpenTerminal(strings.NewReader(""), refuseWriter{})

		err := terminal.EnterAltScreen()

		if !errors.Is(err, errRefused) {
			t.Fatalf("EnterAltScreen() error = %v, want %v", err, errRefused)
		}
	})
}
