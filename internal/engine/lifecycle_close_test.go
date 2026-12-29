package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestEngineCloseShouldReleaseItsFrameBuffers(t *testing.T) {
	engine, err := New(Config{In: strings.NewReader(""), Out: &virtualOut{}, Mode: screen.Alt})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := engine.start(); err != nil {
		t.Fatalf("start() error = %v", err)
	}
	if err := engine.draw(func(Frame) element.Element { return element.Text{Child: "hello"} }); err != nil {
		t.Fatalf("draw() error = %v", err)
	}
	front, back := engine.front, engine.back

	if err := engine.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if engine.front != nil || engine.back != nil || engine.frameCache != nil {
		t.Fatalf("buffers after Close = %v %v %v, want all nil", engine.front, engine.back, engine.frameCache)
	}
	if got := front.Size(); got.Width != 0 || got.Height != 0 {
		t.Fatalf("front Size() after Close = %v, want zero", got)
	}
	if got := back.Size(); got.Width != 0 || got.Height != 0 {
		t.Fatalf("back Size() after Close = %v, want zero", got)
	}
}

func TestEngineStartShouldReleasePreviousFrameBuffers(t *testing.T) {
	engine, err := New(Config{In: strings.NewReader(""), Out: &virtualOut{}, Mode: screen.Alt})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := engine.start(); err != nil {
		t.Fatalf("first start() error = %v", err)
	}
	oldFront, oldBack := engine.front, engine.back

	if err := engine.start(); err != nil {
		t.Fatalf("second start() error = %v", err)
	}

	if oldFront == engine.front || oldBack == engine.back {
		t.Fatal("start() reused the previous run's buffers, want fresh ones")
	}
	if got := oldFront.Size(); got.Width != 0 || got.Height != 0 {
		t.Fatalf("old front Size() after restart = %v, want zero", got)
	}
	if got := oldBack.Size(); got.Width != 0 || got.Height != 0 {
		t.Fatalf("old back Size() after restart = %v, want zero", got)
	}
	_ = engine.Close()
}

func TestCloseBuffersShouldIgnoreNilBuffers(t *testing.T) {
	engine := &Engine{front: renderer.NewBuffer(2, 2)}
	engine.closeBuffers()
	if engine.front != nil {
		t.Fatal("front after closeBuffers() = non-nil, want nil")
	}
}
