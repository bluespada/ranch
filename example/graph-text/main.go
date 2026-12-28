// Command graph-text shows a gallery of ANSI/box-drawing symbols, arrows,
// CJK wide runes, emoji, flags, and combining marks, then runs an interactive
// line that shifts runes like ANSI ICH and DCH.
//
// left/right move the cursor, i inserts the next glyph at the cursor (shifting
// the rest right), space inserts a blank cell, d or delete removes the glyph at
// the cursor (shifting the rest left), r resets the line, and q or esc quits.
//
// The default draws inline below the prompt. Pass -alt to draw on the alternate
// screen buffer; use PgUp/PgDn there to scroll the sample.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/bluespada/ranch"
)

// initialLine mixes one-cell ANSI glyphs and two-cell emoji/CJK runes so a
// shift moves both widths across the line.
var initialLine = []rune("A🦙日🚀─B")

// insertGlyphs cycles through symbols of both cell widths for the ICH insert
// check.
var insertGlyphs = []rune{'😀', '🦙', '日', '─', '◆', '🚀', '⭐', '✓', '⬛'}

// AppState is the state of the graph-text demo.
type AppState struct {
	Line   []rune
	Cursor int
	Next   int
}

// App is the graph-text component.
type App struct {
	Store *ranch.Store[AppState]
}

// NewApp returns the demo with its initial line.
func NewApp() *App {
	return &App{
		Store: ranch.NewStore(AppState{
			Line: append([]rune(nil), initialLine...),
		}),
	}
}

// moveCursor moves the insertion point by delta runes.
func (app *App) moveCursor(delta int) {
	app.Store.Update(func(state *AppState) {
		state.Cursor = min(max(state.Cursor+delta, 0), len(state.Line))
	})
}

// cursorStart moves the insertion point to the start of the line.
func (app *App) cursorStart() {
	app.Store.Update(func(state *AppState) {
		state.Cursor = 0
	})
}

// cursorEnd moves the insertion point to the end of the line.
func (app *App) cursorEnd() {
	app.Store.Update(func(state *AppState) {
		state.Cursor = len(state.Line)
	})
}

// insertGlyph inserts the next palette rune at the cursor, shifting the runes
// after it right like an ICH insert-character operation.
func (app *App) insertGlyph() {
	app.Store.Update(func(state *AppState) {
		glyph := insertGlyphs[state.Next%len(insertGlyphs)]
		state.Next = (state.Next + 1) % len(insertGlyphs)
		insertRune(state, glyph)
	})
}

// insertBlank inserts one blank cell at the cursor.
func (app *App) insertBlank() {
	app.Store.Update(func(state *AppState) {
		insertRune(state, ' ')
	})
}

// insertRune inserts glyph at the cursor and leaves the cursor after it.
func insertRune(state *AppState, glyph rune) {
	cursor := min(max(state.Cursor, 0), len(state.Line))
	line := make([]rune, len(state.Line)+1)
	copy(line, state.Line[:cursor])
	line[cursor] = glyph
	copy(line[cursor+1:], state.Line[cursor:])
	state.Line = line
	state.Cursor = cursor + 1
}

// deleteGlyph removes the rune at the cursor, shifting the runes after it left
// like a DCH delete-character operation. It leaves the line unchanged when the
// cursor is at the end.
func (app *App) deleteGlyph() {
	app.Store.Update(func(state *AppState) {
		cursor := min(max(state.Cursor, 0), len(state.Line))
		if cursor >= len(state.Line) {
			return
		}
		line := make([]rune, 0, len(state.Line)-1)
		line = append(line, state.Line[:cursor]...)
		line = append(line, state.Line[cursor+1:]...)
		state.Line = line
		state.Cursor = min(cursor, len(line))
	})
}

// resetLine restores the initial sample line.
func (app *App) resetLine() {
	app.Store.Update(func(state *AppState) {
		state.Line = append([]rune(nil), initialLine...)
		state.Cursor = 0
		state.Next = 0
	})
}

// OnKey implements ranch.KeyHandler.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyLeft, 'h':
		app.moveCursor(-1)
	case ranch.KeyRight, 'l':
		app.moveCursor(1)
	case ranch.KeyHome:
		app.cursorStart()
	case ranch.KeyEnd:
		app.cursorEnd()
	case ranch.KeyI:
		app.insertGlyph()
	case ranch.KeySpace:
		app.insertBlank()
	case ranch.KeyD, ranch.KeyDelete, ranch.KeyBackspace:
		app.deleteGlyph()
	case ranch.KeyR:
		app.resetLine()
	case ranch.KeyQ, ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

// section returns a titled block of sample rows.
func section(title string, rows ...string) ranch.Element {
	children := make([]ranch.Element, 0, len(rows)+1)
	children = append(children, ranch.Text{
		Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
		Child: title,
	})
	for _, row := range rows {
		children = append(children, ranch.Text{
			Style: ranch.TextStyle{Wrap: ranch.WrapStyle{Overflow: ranch.TextOverflowClip}},
			Child: row,
		})
	}
	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
		Children: children,
	}
}

// withWidth appends the cell width ranch assigns to sample, so a terminal that
// draws a rune with a different width is easy to spot.
func withWidth(sample string) string {
	return fmt.Sprintf("%s   [%d cells]", sample, ranch.StringWidth(sample))
}

// gallerySections is the static sample gallery. It is measured once at startup
// instead of rebuilding and re-measuring every row on each frame.
var gallerySections = []ranch.Element{
	section("ANSI box drawing and block elements",
		withWidth("┌──────┬──────┐ ╔══════╦══════╗ ╭──────╮ ╰──────╯"),
		withWidth("│ ANSI │ ICH  │ ║ DCH  ║ text ║ ░▒▓█ ▁▂▃▄▅▆▇█"),
		withWidth("└──────┴──────┘ ╚══════╩══════╝ ◢◣◤◥ ◐◓◑◒ ◉◎○● ■□▪▫"),
	),
	section("Arrows and ANSI symbols",
		withWidth("←↑→↓ ↔↕ ↖↗↘↙ ⇐⇒ ⇦⇧⇨⇩ ✓✔✗✘ ★☆ ♠♣♥♦ ♪♫ §¶©®™±×÷"),
	),
	section("CJK, Hangul, and fullwidth runes",
		withWidth("日本語 漢字 한국어 カタカナ ひらがな ＡＢＣ １２３ ｱｲｳ"),
	),
	section("Emoji and flags",
		withWidth("😀 😃 😄 🚀 🎉 🦙 🐑 🔥 💡 📦 🧪 🌍 👍 ⭐ ✅ ❌ ⬛ 🇺🇸 🇮🇩"),
	),
	section("Combining marks (zero-width marks stay on their base)",
		withWidth("e\u0301 a\u0300 n\u0303 o\u0308 c\u0327 A\u030A x\u0301\u0302\u0303"),
	),
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	line := ranch.Use(app.Store, func(state *AppState) []rune { return state.Line })
	cursor := ranch.Use(app.Store, func(state *AppState) int { return state.Cursor })
	next := ranch.Use(app.Store, func(state *AppState) int { return state.Next })
	cursor = min(max(cursor, 0), len(line))
	text := string(line)
	totalWidth := ranch.StringWidth(text)
	cursorCell := ranch.StringWidth(string(line[:cursor]))
	glyph := insertGlyphs[next%len(insertGlyphs)]
	cursorRow := "cursor:  " + strings.Repeat(" ", cursorCell) + "^"

	children := make([]ranch.Element, 0, len(gallerySections)+3)
	children = append(children,
		ranch.Text{
			Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
			Child: "ranch graph-text",
		},
		ranch.Text{
			Style: ranch.TextStyle{Dim: true},
			Child: "glyph widths in cells · arrows move cursor · i insert · space blank · d delete · r reset · q quits",
		},
	)
	children = append(children, gallerySections...)
	children = append(children, ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightCyan},
				Child: "ICH / DCH shift check",
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: "ICH = CSI n @ insert n blank cells at cursor · DCH = CSI n P delete n cells at cursor",
			},
			ranch.Text{
				Style: ranch.TextStyle{Wrap: ranch.WrapStyle{Overflow: ranch.TextOverflowClip}},
				Child: "line:   |" + text + "|",
			},
			ranch.Text{
				Style: ranch.TextStyle{Wrap: ranch.WrapStyle{Overflow: ranch.TextOverflowClip}},
				Child: cursorRow,
			},
			ranch.Text{
				Child: fmt.Sprintf(
					"cursor cell %d · line width %d cells · %d runes · next insert %s (%d cells)",
					cursorCell, totalWidth, len(line), string(glyph), ranch.StringWidth(string(glyph)),
				),
			},
		},
	})
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     1,
			Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
			Color:   ranch.ColorBrightBlack,
		},
		Children: children,
	}
}

func main() {
	alt := flag.Bool("alt", false, "draw on the alternate screen buffer")
	flag.Parse()

	mode := ranch.InlineRenderer
	if *alt {
		mode = ranch.AltRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode: mode,
		MaxFPS:     30,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "graph-text:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "graph-text:", err)
		os.Exit(1)
	}
}
