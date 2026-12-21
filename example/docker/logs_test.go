package main

import (
	"encoding/binary"
	"testing"
)

func dockerFrame(stream byte, text string) []byte {
	out := make([]byte, 8+len(text))
	out[0] = stream
	binary.BigEndian.PutUint32(out[4:8], uint32(len(text)))
	copy(out[8:], text)
	return out
}

func TestSplitDockerLogs(t *testing.T) {
	t.Run("should_split_multiplexed_stdout_and_stderr_frames", func(t *testing.T) {
		data := append(dockerFrame(1, "hello\n"), dockerFrame(2, "oops\n")...)

		lines := splitDockerLogs(data)

		if len(lines) != 2 || lines[0] != "hello" || lines[1] != "oops" {
			t.Fatalf("splitDockerLogs() = %q, want [hello oops]", lines)
		}
	})

	t.Run("should_keep_raw_log_lines_when_no_header_is_present", func(t *testing.T) {
		lines := splitDockerLogs([]byte("one\ntwo\n"))

		if len(lines) != 2 || lines[0] != "one" || lines[1] != "two" {
			t.Fatalf("splitDockerLogs() = %q, want [one two]", lines)
		}
	})
}

func TestBraillePlot(t *testing.T) {
	t.Run("should_draw_a_full_column_when_the_only_value_is_the_maximum", func(t *testing.T) {
		lines := braillePlot([]float64{1}, 1, 1)

		if len(lines) != 1 || lines[0] != "\u28b8" {
			t.Fatalf("braillePlot() = %q, want a full braille column", lines)
		}
	})

	t.Run("should_draw_half_height_bar_when_value_is_half_the_maximum", func(t *testing.T) {
		lines := braillePlot([]float64{1, 0.5}, 1, 1)

		if len(lines) != 1 || lines[0] != "\u28e7" {
			t.Fatalf("braillePlot() = %q, want full column then half-height column", lines)
		}
	})
}
