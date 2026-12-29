package engine

import (
	"errors"
	"io"
	"testing"

	internalinput "github.com/bluespada/ranch/internal/input"
	"github.com/bluespada/ranch/pkg/element"
)

type zeroProgressInputReader struct{}

func (zeroProgressInputReader) Read([]byte) (int, error) { return 0, nil }

func TestReadEventsWithColorsReturnsReaderFailure(t *testing.T) {
	reader, err := internalinput.NewReader(zeroProgressInputReader{})
	if err != nil {
		t.Fatalf("NewReader() error = %v", err)
	}
	defer func() { _ = reader.Close() }()

	err = readEventsWithColors(reader, newEventQueue(), nil, nil)

	if !errors.Is(err, internalinput.ErrNoProgress) {
		t.Fatalf("readEventsWithColors() error = %v, want ErrNoProgress", err)
	}
}
func TestRunReturnsReaderFailure(t *testing.T) {
	engine, err := New(Config{In: zeroProgressInputReader{}, Out: io.Discard})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	err = engine.Run(func(Frame) element.Element {
		return element.Text{Child: "x"}
	}, Hooks{})

	if !errors.Is(err, internalinput.ErrNoProgress) {
		t.Fatalf("Run() error = %v, want ErrNoProgress", err)
	}
}
