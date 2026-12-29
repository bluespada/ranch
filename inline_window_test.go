package ranch_test

import (
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluespada/ranch"
)

type listTranscriptApp struct {
	rows *ranch.Store[[]string]
}

func (a listTranscriptApp) Render() ranch.Element {
	rows := ranch.Use(a.rows, func(v *[]string) []string { return *v })
	return ranch.ListView{
		Count: len(rows),
		Row: func(i int) ranch.Element {
			return ranch.Text{Child: rows[i]}
		},
	}
}

func startInlineTranscript(t *testing.T, rows []string, width, height int) (*ranch.Runtime, *ranch.Store[[]string], *recordingTerminal, <-chan error) {
	t.Helper()
	store := ranch.NewStore(rows)
	term := &recordingTerminal{width: width, height: height}
	in, _ := io.Pipe()
	rt, err := ranch.New(ranch.Options{In: in, Out: term, ScreenMode: ranch.InlineRenderer, DisableMouse: true})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- rt.Render(listTranscriptApp{rows: store}) }()
	waitFrames(t, rt, 0)
	return rt, store, term, done
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func TestInlineTranscriptWindow(t *testing.T) {
	t.Run("should_render_only_the_window_rows_of_a_long_transcript", func(t *testing.T) {
		const count = 4000
		rows := make([]string, count)
		for i := range rows {
			rows[i] = fmt.Sprintf("row %05d", i)
		}
		rt, store, term, done := startInlineTranscript(t, rows, 20, 10)
		plain := plainOutput(term.String())
		if !strings.Contains(plain, "row 03999") {
			rt.Quit()
			if err := <-done; err != nil {
				t.Fatalf("Render() error = %v", err)
			}
			t.Fatalf("output does not show the newest row; got tail %q", tail(plain, 200))
		}
		before := rt.Frames()
		store.Set(append(rows, "row 04000"))
		rt.Wake()
		waitFrames(t, rt, before)
		plain = plainOutput(term.String())
		if !strings.Contains(plain, "row 04000") {
			t.Fatalf("output = %q, want the appended row", tail(plain, 200))
		}
		rt.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
	})

	t.Run("should_reprint_the_whole_frame_and_clear_scrollback_on_revalidate_when_a_row_above_the_window_changes", func(t *testing.T) {
		const count = 200
		rows := make([]string, count)
		for i := range rows {
			rows[i] = fmt.Sprintf("row %05d", i)
		}
		rt, store, term, done := startInlineTranscript(t, rows, 20, 10)
		next := append([]string(nil), rows...)
		next[0] = "row 00000 EDITED"
		store.Set(next)
		ranch.Revalidate()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			plain := plainOutput(term.String())
			if strings.Contains(plain, "row 00000 EDITED") && strings.Contains(term.String(), "\x1b[3J") {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		plain := plainOutput(term.String())
		if !strings.Contains(plain, "row 00199") {
			t.Fatalf("output = %q, want the visible tail after revalidate", tail(plain, 400))
		}
		if !strings.Contains(plain, "row 00000 EDITED") {
			t.Fatalf("output = %q, want the edited above-window row reprinted after revalidate", tail(plain, 400))
		}
		if !strings.Contains(term.String(), "\x1b[3J") {
			t.Fatalf("output lacks erase scrollback, want the whole frame reprinted")
		}
		rt.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
	})

	t.Run("should_keep_the_window_rows_current_after_an_in_window_edit", func(t *testing.T) {
		const count = 200
		rows := make([]string, count)
		for i := range rows {
			rows[i] = fmt.Sprintf("row %05d", i)
		}
		rt, store, term, done := startInlineTranscript(t, rows, 20, 10)
		before := rt.Frames()
		next := append([]string(nil), rows...)
		next[count-1] = "row 00199 EDITED"
		store.Set(next)
		rt.Wake()
		waitFrames(t, rt, before)
		plain := plainOutput(term.String())
		if !strings.Contains(plain, "EDITED") {
			t.Fatalf("output = %q, want the edited tail row delta", tail(plain, 200))
		}
		rt.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
	})
}

func TestInlineTranscriptWindowInvariants(t *testing.T) {
	const count = 200
	numbered := func(n int) []string {
		rows := make([]string, n)
		for i := range rows {
			rows[i] = fmt.Sprintf("row %05d", i)
		}
		return rows
	}
	deltaAfter := func(t *testing.T, rt *ranch.Runtime, term *recordingTerminal, base uint64) string {
		t.Helper()
		waitFrames(t, rt, base)
		if rt.Frames() <= base {
			t.Fatal("no frame was drawn")
		}
		return term.String()
	}

	t.Run("should_write_only_the_appended_row_when_one_row_is_appended", func(t *testing.T) {
		rt, store, term, done := startInlineTranscript(t, numbered(count), 20, 10)
		mark := len(term.String())
		before := rt.Frames()
		store.Set(append(numbered(count), "row 00200"))
		rt.Wake()
		text := deltaAfter(t, rt, term, before)
		delta := plainOutput(text[mark:])
		if !strings.Contains(delta, "row 00200") {
			t.Fatalf("frame delta = %q, want the appended row", delta)
		}
		for _, older := range []int{count - 1, count - 5, count - 9} {
			if strings.Contains(delta, fmt.Sprintf("row %05d", older)) {
				t.Fatalf("frame delta = %q, want no rewrite of older window row %05d", delta, older)
			}
		}
		rt.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
	})

	t.Run("should_leave_a_change_above_the_window_invisible_until_revalidate", func(t *testing.T) {
		rt, store, term, done := startInlineTranscript(t, numbered(count), 20, 10)
		mark := len(term.String())
		before := rt.Frames()
		next := numbered(count)
		next[0] = "row 00000 EDITED"
		store.Set(next)
		rt.Wake()
		text := deltaAfter(t, rt, term, before)
		if strings.Contains(plainOutput(text[mark:]), "EDITED") {
			t.Fatalf("frame delta = %q, want the change above the window left alone", plainOutput(text[mark:]))
		}
		mark = len(term.String())
		before = rt.Frames()
		ranch.Revalidate()
		text = deltaAfter(t, rt, term, before)
		if !strings.Contains(plainOutput(text[mark:]), "row 00199") {
			t.Fatalf("revalidate delta = %q, want the visible tail reprinted", plainOutput(text[mark:]))
		}
		if !strings.Contains(plainOutput(text[mark:]), "row 00000 EDITED") {
			t.Fatalf("revalidate delta = %q, want the edited above-window row reprinted", plainOutput(text[mark:]))
		}
		if !strings.Contains(text[mark:], "\x1b[3J") {
			t.Fatalf("revalidate delta = %q, want the scrollback cleared and the frame reprinted", text[mark:])
		}
		rt.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
	})

	t.Run("should_write_only_the_edited_row_for_an_in_window_edit", func(t *testing.T) {
		rt, store, term, done := startInlineTranscript(t, numbered(count), 20, 10)
		mark := len(term.String())
		before := rt.Frames()
		next := numbered(count)
		next[count-1] = "row 00199 EDITED"
		store.Set(next)
		rt.Wake()
		text := deltaAfter(t, rt, term, before)
		delta := plainOutput(text[mark:])
		if !strings.Contains(delta, "EDITED") {
			t.Fatalf("frame delta = %q, want the edited row", delta)
		}
		for _, other := range []int{count - 2, count - 3} {
			if strings.Contains(delta, fmt.Sprintf("row %05d", other)) {
				t.Fatalf("frame delta = %q, want row %05d left untouched", delta, other)
			}
		}
		rt.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
	})

	t.Run("should_keep_row_counts_when_a_wide_rune_sits_at_the_right_edge", func(t *testing.T) {
		rows := make([]string, 40)
		for i := range rows {
			rows[i] = fmt.Sprintf("r%05d", i)
		}
		rows[35] = strings.Repeat("漢", 5)
		rows[36] = "12345678漢"
		rt, store, term, done := startInlineTranscript(t, rows, 10, 4)
		first := plainOutput(term.String())
		for _, want := range []string{rows[36], rows[37], rows[38], rows[39]} {
			if !strings.Contains(first, want) {
				t.Fatalf("first frame = %q, want row %q", tail(first, 200), want)
			}
		}
		mark := len(term.String())
		before := rt.Frames()
		store.Set(append(rows, "r00040"))
		rt.Wake()
		text := deltaAfter(t, rt, term, before)
		delta := plainOutput(text[mark:])
		if !strings.Contains(delta, "r00040") {
			t.Fatalf("frame delta = %q, want the appended row", delta)
		}
		if strings.Contains(delta, "r00039") {
			t.Fatalf("frame delta = %q, want the older window row left untouched", delta)
		}
		rt.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
	})
}

type countingTranscriptApp struct {
	rows  *ranch.Store[[]string]
	calls *atomic.Int64
}

func (a countingTranscriptApp) Render() ranch.Element {
	rows := ranch.Use(a.rows, func(v *[]string) []string { return *v })
	return ranch.ListView{
		Count: len(rows),
		Row: func(i int) ranch.Element {
			a.calls.Add(1)
			return ranch.Text{Child: rows[i]}
		},
	}
}

func TestInlineTranscriptBuildsOnlyWindowRows(t *testing.T) {
	const count = 4000
	rows := make([]string, count)
	for i := range rows {
		rows[i] = fmt.Sprintf("row %05d", i)
	}
	store := ranch.NewStore(rows)
	term := &recordingTerminal{width: 20, height: 10}
	in, _ := io.Pipe()
	rt, err := ranch.New(ranch.Options{In: in, Out: term, ScreenMode: ranch.InlineRenderer, DisableMouse: true})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	var calls atomic.Int64
	go func() { done <- rt.Render(countingTranscriptApp{rows: store, calls: &calls}) }()
	waitFrames(t, rt, 0)
	calls.Store(0)
	before := rt.Frames()
	store.Set(append(rows, "row 04000"))
	rt.Wake()
	waitFrames(t, rt, before)
	if got := calls.Load(); got > count/10 {
		rt.Quit()
		if err := <-done; err != nil {
			t.Fatalf("Render() error = %v", err)
		}
		t.Fatalf("Row calls = %d after the first frame, want a window-sized count, not the %d rows", got, count)
	}
	rt.Quit()
	if err := <-done; err != nil {
		t.Fatalf("Render() error = %v", err)
	}
}
