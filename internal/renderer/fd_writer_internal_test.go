package renderer

import (
	"os"
	"strings"
	"testing"
)

type fdOnlyWriter struct {
	fd uintptr
}

func (w fdOnlyWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w fdOnlyWriter) Fd() uintptr                 { return w.fd }

func TestFileDescriptor(t *testing.T) {
	t.Run("should_use_the_fd_of_a_writer_when_detecting_a_terminal", func(t *testing.T) {
		fd, ok := fileDescriptor(fdOnlyWriter{fd: 7})

		if !ok || fd != 7 {
			t.Fatalf("fileDescriptor() = %d, %v, want 7, true", fd, ok)
		}
	})

	t.Run("should_use_the_fd_of_an_os_file_when_detecting_a_terminal", func(t *testing.T) {
		file, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatalf("os.Open() error = %v", err)
		}
		defer func() { _ = file.Close() }()

		fd, ok := fileDescriptor(file)

		if !ok || fd != int(file.Fd()) {
			t.Fatalf("fileDescriptor() = %d, %v, want %d, true", fd, ok, file.Fd())
		}
	})

	t.Run("should_reject_an_fd_writer_with_no_descriptor_when_detecting_a_terminal", func(t *testing.T) {
		fd, ok := fileDescriptor(fdOnlyWriter{fd: 0})

		if ok || fd != 0 {
			t.Fatalf("fileDescriptor() = %d, %v, want 0, false", fd, ok)
		}
	})

	t.Run("should_reject_a_writer_without_fd_when_detecting_a_terminal", func(t *testing.T) {
		var out strings.Builder

		fd, ok := fileDescriptor(&out)

		if ok || fd != 0 {
			t.Fatalf("fileDescriptor() = %d, %v, want 0, false", fd, ok)
		}
	})
}
