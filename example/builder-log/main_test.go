package main

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/rentest"
)

func newTestApp(viewport int) *App {
	app := NewApp()
	app.viewport = viewport
	return app
}

func TestOnKeyJumpsAndPagesThroughHugeLog(t *testing.T) {
	const viewport = 20
	app := newTestApp(viewport)
	bottom := totalLines - viewport

	press := func(key ranch.Key) {
		t.Helper()
		if !app.OnKey(key) {
			t.Fatalf("OnKey(%+v) = false, want true", key)
		}
	}

	press(ranch.Key{Code: ranch.KeyG, Text: "G", Mods: ranch.ModShift})
	if got := app.offset.Get(); got != bottom {
		t.Fatalf("G offset = %d, want %d", got, bottom)
	}
	press(ranch.Key{Code: ranch.KeyK})
	if got := app.offset.Get(); got != bottom-1 {
		t.Fatalf("k offset = %d, want %d", got, bottom-1)
	}
	press(ranch.Key{Code: ranch.KeyG})
	if got := app.offset.Get(); got != 0 {
		t.Fatalf("g offset = %d, want 0", got)
	}
	press(ranch.Key{Code: ranch.KeyPgDown})
	if got := app.offset.Get(); got != viewport-1 {
		t.Fatalf("PgDn offset = %d, want %d", got, viewport-1)
	}
	press(ranch.Key{Code: ranch.KeyPgUp})
	if got := app.offset.Get(); got != 0 {
		t.Fatalf("PgUp offset = %d, want 0", got)
	}
	press(ranch.Key{Code: ranch.KeyEnd})
	if got := app.offset.Get(); got != bottom {
		t.Fatalf("End offset = %d, want %d", got, bottom)
	}
	press(ranch.Key{Code: ranch.KeyHome})
	if got := app.offset.Get(); got != 0 {
		t.Fatalf("Home offset = %d, want 0", got)
	}
}

func TestLogViewRendersAndJumpsToTheBottom(t *testing.T) {
	app := NewApp()
	h := rentest.Render(t, app, rentest.Size{Width: 80, Height: 24})
	defer h.Close()
	if !h.WaitText("lines 1–19 of 1,000,000,000") {
		t.Fatalf("initial status missing:\n%s", h.Text())
	}
	h.Type("G")
	bottom := totalLines - 19
	if !h.WaitFor(func() bool { return app.offset.Get() == bottom }) {
		t.Fatalf("offset after G = %d, want %d", app.offset.Get(), bottom)
	}
	if !h.WaitText("lines 999,999,982–1,000,000,000 of 1,000,000,000") {
		t.Fatalf("bottom status missing:\n%s", h.Text())
	}
	h.Key(ranch.KeyHome)
	if !h.WaitFor(func() bool { return app.offset.Get() == 0 }) {
		t.Fatalf("offset after Home = %d, want 0", app.offset.Get())
	}
}

func TestMouseWheelScrollsTheLog(t *testing.T) {
	app := NewApp()
	h := rentest.Render(t, app, rentest.Size{Width: 80, Height: 24})
	defer h.Close()
	h.Wheel(1)
	if !h.WaitFor(func() bool { return app.offset.Get() > 0 }) {
		t.Fatalf("wheel offset = %d, want positive", app.offset.Get())
	}
}

func TestScrollbarDragScrollsTheLog(t *testing.T) {
	app := NewApp()
	h := rentest.Render(t, app, rentest.Size{Width: 80, Height: 24})
	defer h.Close()
	h.Drag(rentest.Point{X: 77, Y: 4}, rentest.Point{X: 77, Y: 16})
	if !h.WaitFor(func() bool { return app.offset.Get() > 0 }) {
		t.Fatalf("drag offset = %d, want positive", app.offset.Get())
	}
}

func TestGeneratedRowsCoverTheHugeLog(t *testing.T) {
	app := newTestApp(20)
	for _, i := range []int{0, 96, 1_000_000, totalLines - 1} {
		if app.row(i) == nil {
			t.Fatalf("row(%d) = nil", i)
		}
		if app.row(i) != nil && app.row(i).Measure(ranch.Constraints{MaxWidth: 120}).Height > 1 {
			t.Fatalf("row(%d) wrapped; rows must stay one line tall", i)
		}
	}
	if app.row(-1) != nil || app.row(totalLines) != nil {
		t.Fatal("out-of-range row must be nil")
	}
	if got := levelFor(96).name; got != "ERROR" {
		t.Fatalf("levelFor(96) = %q, want ERROR", got)
	}
	if got := formatCount(totalLines); got != "1,000,000,000" {
		t.Fatalf("formatCount(totalLines) = %q", got)
	}
	if msg := messageFor(levelError, 96); !strings.Contains(msg, "failed") {
		t.Fatalf("messageFor(error, 96) = %q, want a failed write message", msg)
	}
}
