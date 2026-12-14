// Command loops-chat-style is a small ranch application: a chat that speaks only
// lorem ipsum, written out a step at a time at the pace of a fast model. A
// background goroutine starts a message, reveals it at rate, pauses, and starts the
// next; the script wraps around at its end so the conversation never stops, and the
// conversation grows without a bound: every message goes into the frame and the
// terminal scrolls the rows that no longer fit.
//
// The default is inline drawing, which keeps the shell history above the frame.
// Run it with --alt to draw on the alternate screen buffer instead.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/bluespada/ranch"
)

const (
	// rate is how fast a message is written out, in tokens per second, the pace a
	// fast model answers at.
	rate = 300
	// tokenRunes is the average number of runes one token covers. Tokenizers vary;
	// four characters is the usual rule of thumb for English.
	tokenRunes = 4
	// tick is how often a message reveals its next runes, and step is how many it
	// reveals each time, so the text arrives at rate.
	tick = 25 * time.Millisecond
	step = int(max(rate*tokenRunes/(time.Second/tick), 1))
	// pause is the quiet moment between two messages.
	pause = 50 * time.Millisecond
	// gap is the number of empty rows between two blocks of the frame.
	gap = 1
)

// Speaker is one side of the conversation.
type Speaker struct {
	Name  string
	Color ranch.Color
}

// speakers alternate in this order: the first message comes from the user, the
// second from the assistant, and so on.
var speakers = [...]Speaker{
	{Name: "you", Color: ranch.ColorBrightCyan},
	{Name: "ranch", Color: ranch.ColorBrightMagenta},
}

// script is the lorem ipsum the loop plays, one sentence per message. The loop
// index wraps around at len(script), so the conversation starts over at the first
// sentence every eight messages.
var script = [...]string{
	"lorem ipsum dolor sit amet, consectetur adipiscing elit",
	"sed do eiusmod tempor incididunt ut labore et dolore magna aliqua",
	"ut enim ad minim veniam, quis nostrud exercitation ullamco laboris",
	"nisi ut aliquip ex ea commodo consequat",
	"duis aute irure dolor in reprehenderit in voluptate velit esse",
	"cillum dolore eu fugiat nulla pariatur",
	"excepteur sint occaecat cupidatat non proident",
	"sunt in culpa qui officia deserunt mollit anim id est laborum",
}

// TextStream is one message of the chat being written out. Shown counts the runes
// the frame reveals and the rest waits for later frames.
//
// A TextStream is an element, so it goes into a tree like any other node. It is a
// value: a frame draws the part of the message that had arrived when the frame was
// built, and the goroutine feeding the chat moves Shown on through AppState.
type TextStream struct {
	Speaker Speaker
	Text    string
	Shown   int
}

// Measure implements ranch.Element.
func (stream TextStream) Measure(c ranch.Constraints) ranch.Size {
	return stream.block().Measure(c)
}

// Paint implements ranch.Element.
func (stream TextStream) Paint(p *ranch.Painter) {
	stream.block().Paint(p)
}

// Complete reports whether the whole text has been written out.
func (stream TextStream) Complete() bool {
	return stream.Shown >= len([]rune(stream.Text))
}

// block builds the message from the part of the text that has been written out so
// far, with a caret on the cell the next rune lands on.
func (stream TextStream) block() ranch.Element {
	runes := []rune(stream.Text)
	if stream.Complete() {
		return block(stream.Speaker, stream.Text, ranch.TextStyle{})
	}
	shown := min(max(stream.Shown, 0), len(runes))
	return block(stream.Speaker, string(runes[:shown])+"▌", ranch.TextStyle{})
}

// AppState is the application state. Embedding ranch.State turns it into an actor:
// mutations are queued and applied on the render goroutine before each frame.
type AppState struct {
	ranch.State
	Streams []TextStream
}

// App is the application component.
type App struct {
	ranch.Element
	State AppState
	done  chan struct{}
}

// NewApp returns the application.
func NewApp() *App {
	return &App{done: make(chan struct{})}
}

// OnMount starts the goroutine that writes the conversation out. It runs before the
// first frame.
func (app *App) OnMount() {
	go func() {
		ticker := time.NewTicker(tick)
		defer ticker.Stop()
		for sent := 0; ; sent++ {
			stream := TextStream{
				Speaker: speakers[sent%len(speakers)],
				Text:    script[sent%len(script)],
			}
			app.State.Update(func() {
				app.State.Streams = append(app.State.Streams, stream)
			})
			if !app.write(ticker, stream) {
				return
			}
			select {
			case <-time.After(pause):
			case <-app.done:
				return
			}
		}
	}()
}

// OnUnmount stops the goroutine started in OnMount.
func (app *App) OnUnmount() {
	close(app.done)
}

// ApplyStateUpdates applies the mutations the state actor queued.
func (app *App) ApplyStateUpdates() {
	app.State.Apply()
}

// write reveals the runes of stream a step per tick, so the text arrives at rate.
// It reports false when the application unmounted and the goroutine has to stop.
func (app *App) write(ticker *time.Ticker, stream TextStream) bool {
	total := len([]rune(stream.Text))
	for shown := 0; shown < total; shown += step {
		select {
		case <-ticker.C:
		case <-app.done:
			return false
		}
		app.State.Update(func() {
			app.State.Streams[len(app.State.Streams)-1].Shown = min(shown+step, total)
		})
	}
	return true
}

// Render implements ranch.Component. Every message the conversation holds goes into
// the frame, so the chat grows without a bound and the terminal scrolls it.
func (app *App) Render() ranch.Element {
	streams := ranch.UseState(&app.State.Streams)
	blocks := make([]ranch.Element, 0, len(streams)+1)
	for _, stream := range streams {
		blocks = append(blocks, stream)
	}
	if len(blocks) == 0 {
		blocks = append(blocks, ranch.Text{
			Style: ranch.TextStyle{Dim: true},
			Child: "waiting for the first message",
		})
	}

	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Gap:     gap,
			Padding: ranch.StylePadding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
			Color:   ranch.ColorBrightBlack,
		},
		Children: []ranch.Element{
			ranch.Box{
				Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: 2},
				Children: []ranch.Element{
					ranch.Text{Style: ranch.TextStyle{Bold: true}, Child: "lorem loop"},
					ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: fmt.Sprintf("streaming at %d tokens a second, q quits", rate)},
				},
			},
			ranch.Box{
				Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Gap: gap},
				Children: blocks,
			},
		},
	}
}

// block renders one message the way a chat does: the speaker name on a line of its
// own, the body below it. The name is not right padded into a column because text
// wrapping drops trailing spaces, so the column would collapse.
func block(speaker Speaker, text string, style ranch.TextStyle) ranch.Element {
	return ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Color: speaker.Color, Bold: true},
				Child: speaker.Name,
			},
			ranch.Text{Style: style, Child: text},
		},
	}
}

func main() {
	alt := flag.Bool("alt", false, "draw on the alternate screen buffer instead of inline")
	flag.Parse()

	mode := ranch.InlineRenderer
	if *alt {
		mode = ranch.AltRenderer
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode: mode,
		MaxFPS:     30,
		CtrlCExit:  true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "loops-chat-style:", err)
		os.Exit(1)
	}
	defer render.Close()

	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "loops-chat-style:", err)
		os.Exit(1)
	}
}
