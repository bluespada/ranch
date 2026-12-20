package rentest

import (
	"os"
	"testing"

	"github.com/bluespada/ranch"
)

func TestKeyEventBytes(t *testing.T) {
	if got := string(keyEventBytes(ranch.Key{Code: ranch.KeyTab, Mods: ranch.ModShift})); got != "\x1b[Z" {
		t.Fatalf("Shift+Tab = %q, want CSI Z", got)
	}
	if got := string(keyEventBytes(ranch.Key{Code: ranch.KeyA, Mods: ranch.ModCtrl})); got != "\x01" {
		t.Fatalf("Ctrl+a = %q, want 0x01", got)
	}
	if got := string(keyEventBytes(ranch.Key{Code: ranch.KeyUp, Mods: ranch.ModShift})); got != "\x1b[1;2A" {
		t.Fatalf("Shift+Up = %q, want CSI 1;2A", got)
	}
	if got := string(keyEventBytes(ranch.Key{Code: ranch.KeyRight, Mods: ranch.ModAlt})); got != "\x1b[1;3C" {
		t.Fatalf("Alt+Right = %q, want CSI 1;3C", got)
	}
	if got := string(keyEventBytes(ranch.Key{Code: 'a'})); got != "a" {
		t.Fatalf("plain a = %q, want a", got)
	}
}

func TestTerminalLinesAndCellText(t *testing.T) {
	term := newFakeTerminal(3, 1)
	_, _ = term.Write([]byte("abc"))
	if got := term.lines()[0]; got != "abc" {
		t.Fatalf("lines()[0] = %q, want abc", got)
	}
	if got := term.cellText(0, 0); got != "a" {
		t.Fatalf("cellText(0,0) = %q, want a", got)
	}
	if got := term.cellText(2, 0); got != "c" {
		t.Fatalf("cellText(2,0) = %q, want c", got)
	}
	if got := term.cellText(9, 0); got != "" {
		t.Fatalf("cellText out of bounds = %q, want empty", got)
	}
	if got := term.cellText(-1, 0); got != "" {
		t.Fatalf("cellText negative = %q, want empty", got)
	}
}

func TestAssertGolden(t *testing.T) {
	t.Chdir(t.TempDir())
	previous := *updateGolden
	defer func() { *updateGolden = previous }()
	*updateGolden = true
	AssertGolden(t, "screen", "hello\n")
	*updateGolden = false
	data, err := os.ReadFile("testdata/screen.golden")
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if string(data) != "hello\n" {
		t.Fatalf("golden = %q, want hello", string(data))
	}
	AssertGolden(t, "screen", "hello\n")
}
