package engine

import (
	"errors"
	"strings"
	"testing"
	"time"

	internalinput "github.com/bluespada/ranch/internal/input"
	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
	"github.com/bluespada/ranch/pkg/style"
)

func TestFramePoint(t *testing.T) {
	t.Run("should_map_screen_cell_directly_when_drawing_on_alternate_screen", func(t *testing.T) {
		engine := &Engine{
			state: state.New(screen.Alt, 40, 12),
			frame: element.Rect{Width: 40, Height: 12},
		}

		got, inside := engine.framePoint(input.Mouse{X: 7, Y: 3})

		if !inside {
			t.Fatalf("framePoint({7,3}) = outside, want inside")
		}
		want := element.Point{X: 7, Y: 3}
		if got != want {
			t.Fatalf("framePoint({7,3}) = %v, want %v", got, want)
		}
	})

	t.Run("should_subtract_bottom_anchor_row_when_the_block_row_is_unknown", func(t *testing.T) {
		engine := &Engine{
			state:    state.New(screen.Inline, 40, 12),
			frame:    element.Rect{Width: 40, Height: 4},
			reserved: 4,
			blockTop: -1,
		}

		got, inside := engine.framePoint(input.Mouse{X: 2, Y: 10})

		if !inside {
			t.Fatalf("framePoint({2,10}) = outside, want inside")
		}
		want := element.Point{X: 2, Y: 2}
		if got != want {
			t.Fatalf("framePoint({2,10}) = %v, want %v", got, want)
		}
	})

	t.Run("should_subtract_the_reported_row_when_the_block_starts_above_the_bottom", func(t *testing.T) {
		engine := &Engine{
			state:    state.New(screen.Inline, 40, 12),
			frame:    element.Rect{Width: 40, Height: 4},
			reserved: 4,
			blockTop: 3,
		}

		got, inside := engine.framePoint(input.Mouse{X: 2, Y: 5})

		if !inside {
			t.Fatalf("framePoint({2,5}) = outside, want inside")
		}
		want := element.Point{X: 2, Y: 2}
		if got != want {
			t.Fatalf("framePoint({2,5}) = %v, want %v", got, want)
		}
	})

	t.Run("should_report_outside_when_the_row_is_above_the_inline_block", func(t *testing.T) {
		engine := &Engine{
			state:    state.New(screen.Inline, 40, 12),
			frame:    element.Rect{Width: 40, Height: 4},
			reserved: 4,
			blockTop: -1,
		}

		_, inside := engine.framePoint(input.Mouse{X: 2, Y: 3})

		if inside {
			t.Fatalf("framePoint({2,3}) = inside, want outside")
		}
	})

	t.Run("should_report_outside_when_the_column_is_past_the_frame", func(t *testing.T) {
		engine := &Engine{
			state: state.New(screen.Alt, 40, 12),
			frame: element.Rect{Width: 40, Height: 12},
		}

		_, inside := engine.framePoint(input.Mouse{X: 40, Y: 0})

		if inside {
			t.Fatalf("framePoint({40,0}) = inside, want outside")
		}
	})
}

func TestMouseProtocol(t *testing.T) {
	t.Run("should_enable_mouse_on_the_first_frame_when_the_application_asks_for_it", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{
			term:   renderer.OpenTerminal(nil, &out),
			state:  state.New(screen.Alt, 12, 3),
			front:  renderer.NewBuffer(12, 3),
			back:   renderer.NewBuffer(12, 3),
			output: true,
			config: Config{Mouse: true},
		}
		engine.writer = renderer.NewWriter(engine.term.Writer(), false)
		root := func(Frame) element.Element { return element.Text{Child: "hi"} }

		firstErr := engine.draw(root)
		secondErr := engine.draw(root)
		_ = engine.term.Flush()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("draw errors = %v, %v, want nil", firstErr, secondErr)
		}
		const want = "\x1b[?1000h\x1b[?1002h\x1b[?1006h"
		if got := strings.Count(out.String(), want); got != 1 {
			t.Fatalf("mouse enable sequences = %d, want 1", got)
		}
		if !engine.mouse {
			t.Fatalf("mouse = false, want true")
		}
	})

	t.Run("should_keep_the_mouse_off_when_the_application_does_not_ask_for_it", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{
			term:   renderer.OpenTerminal(nil, &out),
			state:  state.New(screen.Alt, 12, 3),
			front:  renderer.NewBuffer(12, 3),
			back:   renderer.NewBuffer(12, 3),
			output: true,
		}
		engine.writer = renderer.NewWriter(engine.term.Writer(), false)
		root := func(Frame) element.Element {
			return element.Text{Child: "hi", OnClick: func() {}}
		}

		err := engine.draw(root)
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if strings.Contains(out.String(), "\x1b[?1000h") {
			t.Fatalf("output = %q, want no mouse reporting", out.String())
		}
		if engine.mouse {
			t.Fatalf("mouse = true, want false")
		}
	})

	t.Run("should_report_enabled_when_mouse_is_turned_on_once", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{term: renderer.OpenTerminal(nil, &out)}

		first := engine.enableMouse()
		second := engine.enableMouse()
		_ = engine.term.Flush()

		if first != nil || second != nil {
			t.Fatalf("enableMouse errors = %v, %v, want nil", first, second)
		}
		const want = "\x1b[?1000h\x1b[?1002h\x1b[?1006h"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_report_disabled_when_mouse_was_never_enabled", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{term: renderer.OpenTerminal(nil, &out)}

		err := engine.disableMouse()
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("disableMouse() error = %v, want nil", err)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want no output", out.String())
		}
	})

	t.Run("should_send_disable_sequence_when_mouse_was_enabled", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{term: renderer.OpenTerminal(nil, &out), mouse: true}

		err := engine.disableMouse()
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("disableMouse() error = %v, want nil", err)
		}
		const want = "\x1b[?1000l\x1b[?1002l\x1b[?1006l"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})
}

func TestQuitKey(t *testing.T) {
	t.Run("should_not_stop_loop_when_key_is_q", func(t *testing.T) {
		if quitKey(input.Key{Code: input.KeyQ}, true) {
			t.Fatalf("quitKey(q) = true, want false")
		}
	})

	t.Run("should_not_stop_loop_when_key_is_escape", func(t *testing.T) {
		if quitKey(input.Key{Code: input.KeyEsc}, true) {
			t.Fatalf("quitKey(escape) = true, want false")
		}
	})

	t.Run("should_stop_loop_when_control_c_is_enabled", func(t *testing.T) {
		key := input.Key{Code: input.KeyC, Mods: input.ModCtrl}
		if !quitKey(key, true) {
			t.Fatalf("quitKey(control-c, true) = false, want true")
		}
	})

	t.Run("should_keep_loop_running_when_control_c_is_disabled", func(t *testing.T) {
		key := input.Key{Code: input.KeyC, Mods: input.ModCtrl}
		if quitKey(key, false) {
			t.Fatalf("quitKey(control-c, false) = true, want false")
		}
	})

	t.Run("should_keep_loop_running_for_the_legacy_control_c_byte_when_disabled", func(t *testing.T) {
		if quitKey(input.Key{Code: 0x03}, false) {
			t.Fatalf("quitKey(0x03, false) = true, want false")
		}
	})

	t.Run("should_keep_loop_running_when_key_is_not_a_quit_key", func(t *testing.T) {
		if quitKey(input.Key{Code: input.KeyA}, true) {
			t.Fatalf("quitKey(a) = true, want false")
		}
	})
}

func TestClick(t *testing.T) {
	t.Run("should_run_the_handler_when_the_click_lands_on_a_painted_cell", func(t *testing.T) {
		var out strings.Builder
		var clicks int
		engine := &Engine{
			term:  renderer.OpenTerminal(nil, &out),
			state: state.New(screen.Alt, 12, 3),
			front: renderer.NewBuffer(12, 3),
			back:  renderer.NewBuffer(12, 3),
		}
		engine.writer = renderer.NewWriter(engine.term.Writer(), false)
		root := func(Frame) element.Element {
			return element.Text{Child: "hit", OnClick: func() { clicks++ }}
		}

		drawErr := engine.draw(root)
		engine.dispatch(press(1, 0), Hooks{})
		engine.dispatch(release(1, 0), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if clicks != 1 {
			t.Fatalf("clicks = %d, want 1", clicks)
		}
	})

	t.Run("should_not_run_the_handler_when_the_cell_was_not_painted", func(t *testing.T) {
		var out strings.Builder
		var clicks int
		engine := &Engine{
			term:  renderer.OpenTerminal(nil, &out),
			state: state.New(screen.Alt, 12, 3),
			front: renderer.NewBuffer(12, 3),
			back:  renderer.NewBuffer(12, 3),
		}
		engine.writer = renderer.NewWriter(engine.term.Writer(), false)
		root := func(Frame) element.Element {
			return element.Text{Child: "hit", OnClick: func() { clicks++ }}
		}

		drawErr := engine.draw(root)
		engine.dispatch(press(9, 0), Hooks{})
		engine.dispatch(release(9, 0), Hooks{})

		if drawErr != nil {
			t.Fatalf("draw() error = %v, want nil", drawErr)
		}
		if clicks != 0 {
			t.Fatalf("clicks = %d, want 0", clicks)
		}
	})
}

func TestAwaitRow(t *testing.T) {
	t.Run("should_report_the_row_the_terminal_sent", func(t *testing.T) {
		reports := make(chan int, 1)
		reports <- 7

		if got := awaitRow(reports, time.Millisecond); got != 7 {
			t.Fatalf("awaitRow() = %d, want 7", got)
		}
	})

	t.Run("should_report_unknown_when_the_terminal_stays_silent", func(t *testing.T) {
		if got := awaitRow(make(chan int), time.Millisecond); got != -1 {
			t.Fatalf("awaitRow() = %d, want -1", got)
		}
	})
}

func TestPlaceInline(t *testing.T) {
	t.Run("should_start_block_on_the_row_the_terminal_reports", func(t *testing.T) {
		var out strings.Builder
		reports := make(chan int, 1)
		reports <- 5
		engine := &Engine{term: renderer.OpenTerminal(nil, &out), reports: reports}

		err := engine.placeInline()
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("placeInline() error = %v, want nil", err)
		}
		const want = "\x1b[6n"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
		if engine.blockTop != 5 {
			t.Fatalf("blockTop = %d, want 5", engine.blockTop)
		}
	})
}

func TestAskCursorRow(t *testing.T) {
	t.Run("should_report_the_row_the_terminal_sent", func(t *testing.T) {
		var out strings.Builder
		reports := make(chan int, 1)
		reports <- 6
		engine := &Engine{term: renderer.OpenTerminal(nil, &out), reports: reports}

		row, err := engine.askCursorRow(time.Millisecond)
		_ = engine.term.Flush()

		if err != nil {
			t.Fatalf("askCursorRow() error = %v, want nil", err)
		}
		if row != 6 {
			t.Fatalf("askCursorRow() = %d, want 6", row)
		}
		const want = "\x1b[6n"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_report_unknown_when_the_terminal_does_not_answer", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{term: renderer.OpenTerminal(nil, &out), reports: make(chan int)}

		row, err := engine.askCursorRow(time.Millisecond)

		if err != nil {
			t.Fatalf("askCursorRow() error = %v, want nil", err)
		}
		if row != -1 {
			t.Fatalf("askCursorRow() = %d, want -1", row)
		}
	})

	t.Run("should_report_the_write_error_when_the_terminal_is_gone", func(t *testing.T) {
		engine := &Engine{term: renderer.OpenTerminal(nil, failingWriter{}), reports: make(chan int, 1)}

		row, err := engine.askCursorRow(time.Millisecond)

		if err == nil {
			t.Fatalf("askCursorRow() error = nil, want a write error")
		}
		if row != -1 {
			t.Fatalf("askCursorRow() = %d, want -1", row)
		}
	})
}

func TestReadEvents(t *testing.T) {
	t.Run("should_forward_the_reported_cursor_row_when_the_terminal_answers", func(t *testing.T) {
		reader, err := internalinput.NewReader(strings.NewReader("\x1b[4;1R"))
		if err != nil {
			t.Fatalf("NewReader() error = %v, want nil", err)
		}
		defer func() { _ = reader.Close() }()
		reader.ExpectCursorReport(true)
		events := newEventQueue()
		reports := make(chan int, 1)

		readEventsWithColors(reader, events, reports, nil)

		got := <-reports
		if got != 3 {
			t.Fatalf("reported row = %d, want 3", got)
		}
		if pending := events.drain(); len(pending) != 0 {
			t.Fatalf("events = %d, want 0", len(pending))
		}
	})

	// A report nobody reads must not stall the reader: the key after it still has to
	// arrive. A blocking send hangs this test instead of failing it.
	t.Run("should_keep_reading_keys_when_nobody_reads_the_cursor_row", func(t *testing.T) {
		reader, err := internalinput.NewReader(strings.NewReader("\x1b[4;1Rq"))
		if err != nil {
			t.Fatalf("NewReader() error = %v, want nil", err)
		}
		defer func() { _ = reader.Close() }()
		reader.ExpectCursorReport(true)
		events := newEventQueue()
		reports := make(chan int)

		readEventsWithColors(reader, events, reports, nil)

		pending := events.drain()
		if len(pending) != 1 {
			t.Fatalf("events = %d, want 1", len(pending))
		}
		key, ok := pending[0].(input.Key)
		if !ok {
			t.Fatalf("event = %T, want input.Key", key)
		}
		if key.Code != input.KeyQ {
			t.Fatalf("key code = %v, want %v", key.Code, input.KeyQ)
		}
	})
}

func TestSelectionColorReports(t *testing.T) {
	t.Run("should_parse_osc_17_and_19_reports", func(t *testing.T) {
		background, ok := selectionColorReportFromReply(internalinput.Reply{
			Kind:    internalinput.ReplySelectionColor,
			Command: 17,
			Data:    "rgb:ffff/0000/8000",
		})
		if !ok {
			t.Fatalf("selectionColorReportFromReply(17) = false, want true")
		}
		if background.kind != selectionBackgroundColor || background.color != style.RGB(255, 0, 128) {
			t.Fatalf("background report = %+v, want background RGB(255,0,128)", background)
		}
		foreground, ok := selectionColorReportFromReply(internalinput.Reply{
			Kind:    internalinput.ReplySelectionColor,
			Command: 19,
			Data:    "#123456",
		})
		if !ok {
			t.Fatalf("selectionColorReportFromReply(19) = false, want true")
		}
		if foreground.kind != selectionForegroundColor || foreground.color != style.RGB(0x12, 0x34, 0x56) {
			t.Fatalf("foreground report = %+v, want foreground #123456", foreground)
		}
		if _, ok := selectionColorReportFromReply(internalinput.Reply{
			Kind:    internalinput.ReplySelectionColor,
			Command: 11,
			Data:    "rgb:0000/0000/0000",
		}); ok {
			t.Fatalf("selectionColorReportFromReply(11) = true, want false for an unrelated OSC")
		}
	})

	t.Run("should_forward_reported_colors_from_the_reader", func(t *testing.T) {
		reader, err := internalinput.NewReader(strings.NewReader("\x1b]17;rgb:ffff/0000/8000\x07\x1b]19;#123456\x1b\\q"))
		if err != nil {
			t.Fatalf("NewReader() error = %v, want nil", err)
		}
		defer func() { _ = reader.Close() }()
		events := newEventQueue()
		reports := make(chan int)
		colors := make(chan selectionColorReport, 4)

		readEventsWithColors(reader, events, reports, colors)

		if len(colors) != 2 {
			t.Fatalf("color reports = %d, want 2", len(colors))
		}
		first := <-colors
		second := <-colors
		if first.kind != selectionBackgroundColor || first.color != style.RGB(255, 0, 128) {
			t.Fatalf("first color = %+v, want background RGB(255,0,128)", first)
		}
		if second.kind != selectionForegroundColor || second.color != style.RGB(0x12, 0x34, 0x56) {
			t.Fatalf("second color = %+v, want foreground #123456", second)
		}
		if pending := events.drain(); len(pending) != 1 {
			t.Fatalf("events = %d, want the queued key to still arrive", len(pending))
		}
	})

	t.Run("should_update_the_active_selection_style_when_colors_arrive", func(t *testing.T) {
		engine := &Engine{}
		engine.selection = &renderer.Selection{}

		if !engine.applySelectionColor(selectionColorReport{kind: selectionBackgroundColor, color: style.Yellow}) {
			t.Fatalf("applySelectionColor(background) = false, want true")
		}
		if !engine.applySelectionColor(selectionColorReport{kind: selectionForegroundColor, color: style.Black}) {
			t.Fatalf("applySelectionColor(foreground) = false, want true")
		}
		want := renderer.SelectionStyle{Foreground: style.Black, Background: style.Yellow}
		if engine.selectionStyle != want || engine.selection.Style != want {
			t.Fatalf("selection style = %+v / %+v, want %+v", engine.selectionStyle, engine.selection.Style, want)
		}
		if engine.applySelectionColor(selectionColorReport{kind: selectionBackgroundColor, color: style.Yellow}) {
			t.Fatalf("applySelectionColor(duplicate) = true, want false")
		}
	})
}

// failingWriter is a stream that refuses every write, standing in for a terminal
// that has gone away.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("stream closed") }
