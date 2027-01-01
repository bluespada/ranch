package input_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bluespada/ranch/pkg/input"
)

func TestParsePasteFiles(t *testing.T) {
	t.Run("should_parse_a_file_uri_line", func(t *testing.T) {
		got := input.ParsePasteFiles("file:///home/you/pic.png\n")

		if len(got) != 1 || got[0].Path != "/home/you/pic.png" || got[0].MIME != "image/png" {
			t.Fatalf("ParsePasteFiles() = %+v, want one png path", got)
		}
	})

	t.Run("should_percent_decode_a_uri_path", func(t *testing.T) {
		got := input.ParsePasteFiles("file:///home/you/my%20pic.png")

		if len(got) != 1 || got[0].Path != "/home/you/my pic.png" {
			t.Fatalf("ParsePasteFiles() = %+v, want a decoded space", got)
		}
	})

	t.Run("should_reject_a_remote_host_uri", func(t *testing.T) {
		got := input.ParsePasteFiles("file://otherhost/home/you/pic.png")

		if len(got) != 0 {
			t.Fatalf("ParsePasteFiles() = %+v, want no files", got)
		}
	})

	t.Run("should_parse_two_files_in_one_paste", func(t *testing.T) {
		got := input.ParsePasteFiles("file:///tmp/a.png\nfile:///tmp/b.pdf\n")

		if len(got) != 2 || got[1].Path != "/tmp/b.pdf" || got[1].MIME != "application/pdf" {
			t.Fatalf("ParsePasteFiles() = %+v, want two files", got)
		}
	})

	t.Run("should_parse_a_bare_path_that_exists", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "note.txt")
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}

		got := input.ParsePasteFiles(path)

		if len(got) != 1 || got[0].Path != path || got[0].MIME != "text/plain" {
			t.Fatalf("ParsePasteFiles() = %+v, want the bare path", got)
		}
	})

	t.Run("should_return_no_files_for_plain_text", func(t *testing.T) {
		got := input.ParsePasteFiles("hello world")

		if len(got) != 0 {
			t.Fatalf("ParsePasteFiles() = %+v, want no files", got)
		}
	})

	t.Run("should_keep_a_mixed_payload_as_text", func(t *testing.T) {
		got := input.ParsePasteFiles("quote this\nfile:///tmp/a.png")

		if len(got) != 0 {
			t.Fatalf("ParsePasteFiles() = %+v, want no files for a mixed payload", got)
		}
	})
}
