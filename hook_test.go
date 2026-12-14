package ranch

import "testing"

func TestUseState(t *testing.T) {
	t.Run("should_return_value_when_no_frame_is_open", func(t *testing.T) {
		count := 7

		got := UseState(&count)

		if got != 7 {
			t.Fatalf("UseState(&count) = %d, want 7", got)
		}
	})

	t.Run("should_record_read_when_frame_is_open", func(t *testing.T) {
		count := 3
		session := beginFrame(Env{Terminal: Size{Width: 80, Height: 24}})

		got := UseState(&count)
		endFrame()

		if got != 3 {
			t.Fatalf("UseState(&count) = %d, want 3", got)
		}
		if session.reads != 1 {
			t.Fatalf("session.reads = %d, want 1", session.reads)
		}
	})

	t.Run("should_count_each_read_when_a_frame_reads_state_twice", func(t *testing.T) {
		first := 1
		second := 2
		session := beginFrame(Env{})

		UseState(&first)
		UseState(&second)
		endFrame()

		if session.reads != 2 {
			t.Fatalf("session.reads = %d, want 2", session.reads)
		}
	})

	t.Run("should_clear_session_when_frame_ends", func(t *testing.T) {
		session := beginFrame(Env{})
		endFrame()

		count := 5
		UseState(&count)

		if session.reads != 0 {
			t.Fatalf("session.reads = %d, want 0 after endFrame", session.reads)
		}
	})
}

func TestTerminalSize(t *testing.T) {
	t.Run("should_report_viewport_when_frame_is_open", func(t *testing.T) {
		beginFrame(Env{Terminal: Size{Width: 120, Height: 40}})

		got := TerminalSize()
		endFrame()

		want := Size{Width: 120, Height: 40}
		if got != want {
			t.Fatalf("TerminalSize() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_zero_when_no_frame_is_open", func(t *testing.T) {
		got := TerminalSize()

		if got != (Size{}) {
			t.Fatalf("TerminalSize() = %v, want zero", got)
		}
	})

	t.Run("should_report_new_viewport_when_a_later_frame_is_open", func(t *testing.T) {
		beginFrame(Env{Terminal: Size{Width: 80, Height: 24}})
		endFrame()
		beginFrame(Env{Terminal: Size{Width: 60, Height: 20}})

		got := TerminalSize()
		endFrame()

		want := Size{Width: 60, Height: 20}
		if got != want {
			t.Fatalf("TerminalSize() = %v, want %v after resize", got, want)
		}
	})
}

func TestElementSize(t *testing.T) {
	t.Run("should_report_assigned_size_when_frame_is_open", func(t *testing.T) {
		beginFrame(Env{Element: Size{Width: 40, Height: 10}})

		got := ElementSize()
		endFrame()

		want := Size{Width: 40, Height: 10}
		if got != want {
			t.Fatalf("ElementSize() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_zero_when_no_frame_is_open", func(t *testing.T) {
		got := ElementSize()

		if got != (Size{}) {
			t.Fatalf("ElementSize() = %v, want zero", got)
		}
	})
}

func TestParentSize(t *testing.T) {
	t.Run("should_report_parent_size_when_frame_is_open", func(t *testing.T) {
		beginFrame(Env{Parent: Size{Width: 100, Height: 30}})

		got := ParentSize()
		endFrame()

		want := Size{Width: 100, Height: 30}
		if got != want {
			t.Fatalf("ParentSize() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_zero_when_no_frame_is_open", func(t *testing.T) {
		got := ParentSize()

		if got != (Size{}) {
			t.Fatalf("ParentSize() = %v, want zero", got)
		}
	})
}
