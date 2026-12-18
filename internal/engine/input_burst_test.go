package engine

import (
	"strings"
	"testing"
	"time"

	xinput "github.com/charmbracelet/x/input"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestReadEventsBurst(t *testing.T) {
	t.Run("should_deliver_every_event_when_the_channel_is_smaller_than_the_burst", func(t *testing.T) {
		const burst = 100
		reader, err := xinput.NewReader(strings.NewReader(strings.Repeat("a", burst)), "", 0)
		if err != nil {
			t.Fatalf("NewReader() error = %v, want nil", err)
		}
		events := make(chan input.Event, 4)
		reports := make(chan int, 1)
		done := make(chan struct{})
		go func() {
			defer close(done)
			readEvents(reader, events, reports)
		}()
		count := 0
		timer := time.After(2 * time.Second)
		for count < burst {
			select {
			case event, ok := <-events:
				if !ok {
					t.Fatalf("events closed after %d of %d", count, burst)
				}
				key, ok := event.(input.Key)
				if !ok || key.Code != input.KeyA {
					t.Fatalf("event = %#v, want a key press for a", event)
				}
				count++
			case <-timer:
				t.Fatalf("received %d of %d events", count, burst)
			}
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("readEvents did not return after the input ended")
		}
	})

	t.Run("should_deliver_the_cursor_report_when_the_event_channel_is_full", func(t *testing.T) {
		const burst = 100
		reader, err := xinput.NewReader(strings.NewReader(strings.Repeat("a", burst)+"\x1b[4;1R"), "", 0)
		if err != nil {
			t.Fatalf("NewReader() error = %v, want nil", err)
		}
		events := make(chan input.Event, 1)
		reports := make(chan int, 1)
		done := make(chan struct{})
		go func() {
			defer close(done)
			readEvents(reader, events, reports)
		}()
		select {
		case row := <-reports:
			if row != 3 {
				t.Fatalf("reported row = %d, want 3", row)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("cursor report did not arrive while the event channel was full")
		}
		count := 0
		timer := time.After(2 * time.Second)
		for count < burst {
			select {
			case _, ok := <-events:
				if !ok {
					t.Fatalf("events closed after %d of %d", count, burst)
				}
				count++
			case <-timer:
				t.Fatalf("received %d of %d events after the report", count, burst)
			}
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("readEvents did not return after the burst")
		}
	})

	t.Run("should_release_the_reader_when_stopped_mid_send", func(t *testing.T) {
		reader, err := xinput.NewReader(strings.NewReader(strings.Repeat("a", 10)), "", 0)
		if err != nil {
			t.Fatalf("NewReader() error = %v, want nil", err)
		}
		events := make(chan input.Event, 1)
		reports := make(chan int, 1)
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			readEventsWithSignals(reader, events, reports, nil, stop)
		}()
		select {
		case <-events:
		case <-time.After(time.Second):
			t.Fatal("no event arrived before stop")
		}
		close(stop)
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("reader did not stop while waiting to send an event")
		}
	})
}

func TestPlaceInlineWaiting(t *testing.T) {
	t.Run("should_dispatch_input_while_waiting_for_the_cursor_row", func(t *testing.T) {
		var out strings.Builder
		reports := make(chan int, 1)
		events := make(chan input.Event, 4)
		events <- input.Key{Code: input.KeyA}
		events <- input.Key{Code: input.KeyA}
		engine := &Engine{
			term:    renderer.OpenTerminal(nil, &out),
			state:   state.New(screen.Inline, 20, 5),
			reports: reports,
		}
		var seen int
		hooks := Hooks{KeyPress: func(input.Key) bool {
			seen++
			return false
		}}
		go func() {
			time.Sleep(5 * time.Millisecond)
			reports <- 4
		}()

		err := engine.placeInlineWaiting(events, hooks)

		if err != nil {
			t.Fatalf("placeInlineWaiting() error = %v, want nil", err)
		}
		if engine.blockTop != 4 {
			t.Fatalf("blockTop = %d, want 4", engine.blockTop)
		}
		if seen != 2 {
			t.Fatalf("dispatched %d keys while waiting, want 2", seen)
		}
	})
}

func TestDispatchQueued(t *testing.T) {
	t.Run("should_dispatch_every_queued_event_in_order", func(t *testing.T) {
		engine := &Engine{}
		events := make(chan input.Event, 4)
		for range 3 {
			events <- input.Key{Code: input.KeyA}
		}
		var seen []input.KeyCode
		hooks := Hooks{KeyPress: func(key input.Key) bool {
			seen = append(seen, key.Code)
			return false
		}}
		quit, closed := engine.dispatchQueued(events, input.Key{Code: input.KeyA}, hooks)
		if quit || closed {
			t.Fatalf("dispatchQueued() = quit %t closed %t, want false false", quit, closed)
		}
		if len(seen) != 4 {
			t.Fatalf("dispatched %d keys, want 4", len(seen))
		}
		for _, code := range seen {
			if code != input.KeyA {
				t.Fatalf("dispatched key %v, want %v", code, input.KeyA)
			}
		}
		if len(events) != 0 {
			t.Fatalf("%d events left queued, want 0", len(events))
		}
	})

	t.Run("should_stop_draining_after_a_quit_key", func(t *testing.T) {
		engine := &Engine{config: Config{CtrlCExit: true}}
		events := make(chan input.Event, 2)
		events <- input.Key{Code: input.KeyA}
		var seen int
		hooks := Hooks{KeyPress: func(input.Key) bool {
			seen++
			return false
		}}
		quit, closed := engine.dispatchQueued(events, input.Key{Code: input.KeyC, Mods: input.ModCtrl}, hooks)
		if !quit || closed {
			t.Fatalf("dispatchQueued() = quit %t closed %t, want true false", quit, closed)
		}
		if seen != 1 {
			t.Fatalf("dispatched %d keys, want only the quit key", seen)
		}
		if len(events) != 1 {
			t.Fatalf("%d events left queued, want 1", len(events))
		}
	})
}
