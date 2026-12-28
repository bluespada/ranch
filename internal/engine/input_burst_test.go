package engine

import (
	"io"
	"strings"
	"testing"
	"time"

	internalinput "github.com/bluespada/ranch/internal/input"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
)

func TestInputBurstAppliesAllKeysInOrder(t *testing.T) {
	source := strings.Repeat("abcdefghij", 10)
	reader, err := internalinput.NewReader(strings.NewReader(source))
	if err != nil {
		t.Fatalf("NewReader() error = %v", err)
	}
	defer func() { _ = reader.Close() }()
	queue := newEventQueue()
	readEventsWithColors(reader, queue, nil, nil)

	pending := queue.drain()
	if len(pending) != len(source) {
		t.Fatalf("queued events = %d, want %d", len(pending), len(source))
	}

	var out strings.Builder
	engine := inputEngine(&out, Config{})
	var got []rune
	for _, event := range pending {
		engine.dispatch(event, Hooks{KeyPress: func(key input.Key) bool {
			got = append(got, rune(key.Code))
			return true
		}})
	}
	if string(got) != source {
		t.Fatalf("applied keys = %q, want %q", string(got), source)
	}
}

func TestInputBurstThroughLoop(t *testing.T) {
	source := strings.Repeat("abcdefghij", 10)
	engine, err := New(Config{MaxFPS: 240, In: strings.NewReader(source), Out: io.Discard})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	var got []rune
	done := make(chan error, 1)
	go func() {
		done <- engine.Run(func(Frame) element.Element {
			return element.Text{Child: "x"}
		}, Hooks{KeyPress: func(key input.Key) bool {
			got = append(got, rune(key.Code))
			if len(got) == len(source) {
				engine.state.RequestQuit()
			}
			return true
		}})
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after the key burst")
	}
	if string(got) != source {
		t.Fatalf("applied keys = %q, want %q", string(got), source)
	}
}

func TestInputBurstThroughLoopIntoFocusedInput(t *testing.T) {
	source := strings.Repeat("abcdefghij", 10)
	engine, err := New(Config{MaxFPS: 240, In: strings.NewReader(source), Out: io.Discard})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	value := ""
	done := make(chan error, 1)
	go func() {
		done <- engine.Run(func(Frame) element.Element {
			return element.Input{
				Value:   value,
				Focused: true,
				OnChange: func(next string) {
					value = next
					if len(value) == len(source) {
						engine.state.RequestQuit()
					}
				},
			}
		}, Hooks{})
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after the key burst")
	}
	if value != source {
		t.Fatalf("input value = %q, want %q", value, source)
	}
}

func TestEventQueueCoalescesMotion(t *testing.T) {
	queue := newEventQueue()
	first := input.Mouse{X: 1, Y: 1, Kind: input.MouseMotion}
	second := input.Mouse{X: 2, Y: 2, Kind: input.MouseMotion}
	key := input.Key{Code: input.KeyA, Text: "a"}
	third := input.Mouse{X: 3, Y: 3, Kind: input.MouseMotion}
	fourth := input.Mouse{X: 4, Y: 4, Kind: input.MouseMotion}

	queue.push(first)
	queue.push(second)
	queue.push(key)
	queue.push(third)
	queue.push(fourth)

	got := queue.drain()
	want := []input.Event{second, key, fourth}
	if len(got) != len(want) {
		t.Fatalf("drain() = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("drain()[%d] = %#v, want %#v", i, got[i], want[i])
		}
	}
}

func TestEventQueueNeverDropsKeys(t *testing.T) {
	queue := newEventQueue()
	for i := 0; i < 100; i++ {
		queue.push(input.Key{Code: input.KeyCode('a' + rune(i%26)), Kind: input.KeyPress})
	}
	if got := len(queue.drain()); got != 100 {
		t.Fatalf("drained keys = %d, want 100", got)
	}
}
