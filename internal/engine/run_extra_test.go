package engine

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestScrollKeysAndScrollBy(t *testing.T) {
	t.Run("should_scroll_a_page_down_back_to_the_tail", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		_ = engine.draw(tenRowFrame)
		engine.dispatch(wheelUp(), Hooks{})

		engine.dispatch(input.Key{Code: input.KeyPgDown, Kind: input.KeyPress}, Hooks{})

		if engine.scrollOffset != 0 {
			t.Fatalf("scrollOffset = %d, want 0 after paging down to the tail", engine.scrollOffset)
		}
	})

	t.Run("should_ignore_scroll_keys_when_drawing_inline", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Inline, 10, 3)

		if engine.scrollKey(input.Key{Code: input.KeyPgUp}) {
			t.Fatal("scrollKey(PgUp) = true, want false inline")
		}
		if engine.scrollKey(input.Key{Code: input.KeyA}) {
			t.Fatal("scrollKey(a) = true, want false for a non-scroll key")
		}
	})

	t.Run("should_apply_a_queued_scroll_on_the_loop_goroutine", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		engine.running.Store(true)

		engine.ScrollBy(2)
		engine.applyPendingScroll()

		if engine.scrollOffset != 2 {
			t.Fatalf("scrollOffset = %d, want 2", engine.scrollOffset)
		}
	})

	t.Run("should_ignore_a_zero_scroll_request", func(t *testing.T) {
		engine := &Engine{state: state.New(screen.Alt, 10, 3)}

		engine.ScrollBy(0)

		if engine.scrollOffset != 0 {
			t.Fatalf("scrollOffset = %d, want 0", engine.scrollOffset)
		}
	})

	t.Run("should_apply_a_scroll_directly_when_the_loop_is_not_running", func(t *testing.T) {
		engine := &Engine{state: state.New(screen.Alt, 10, 3)}

		engine.ScrollBy(3)

		if engine.scrollOffset != 3 {
			t.Fatalf("scrollOffset = %d, want 3", engine.scrollOffset)
		}
	})
}

func TestScrollWheelBlockedByLayer(t *testing.T) {
	t.Run("should_swallow_the_wheel_over_an_input_blocking_layer", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		_ = engine.draw(func(Frame) element.Element {
			return element.Box{Children: []element.Element{blockingLayer{}}}
		})

		handled := engine.scrollWheel(input.Mouse{Kind: input.MouseWheel, Button: input.ButtonWheelUp, X: 1, Y: 1})

		if !handled {
			t.Fatal("scrollWheel() = false, want true over a blocking layer")
		}
		if engine.scrollOffset != 0 {
			t.Fatalf("scrollOffset = %d, want 0 when the layer owns the wheel", engine.scrollOffset)
		}
	})

	t.Run("should_ignore_a_button_that_is_not_the_wheel", func(t *testing.T) {
		engine := &Engine{}

		if engine.scrollWheel(input.Mouse{Kind: input.MouseClick, Button: input.ButtonLeft}) {
			t.Fatal("scrollWheel(left click) = true, want false")
		}
	})
}

type blockingLayer struct{}

func (blockingLayer) Measure(element.Constraints) element.Size {
	return element.Size{Width: 10, Height: 3}
}
func (blockingLayer) Paint(*element.Painter) {}
func (blockingLayer) BlocksInput() bool      { return true }

func TestWheelAcceleratorArms(t *testing.T) {
	t.Run("should_average_a_second_gap_into_the_running_average", func(t *testing.T) {
		wheel := wheelScroll{accelerate: true}
		wheel.next(1, at(0))
		wheel.next(1, at(40))

		got := wheel.next(1, at(80))

		if got != 3 {
			t.Fatalf("next(80ms) = %d, want 3 for the averaged gap", got)
		}
	})

	t.Run("should_return_one_row_without_acceleration", func(t *testing.T) {
		wheel := wheelScroll{}

		if got := wheel.next(1, at(0)); got != 1 {
			t.Fatalf("next() = %d, want 1 without acceleration", got)
		}
	})
}

func TestStartAndRunSetup(t *testing.T) {
	t.Run("should_return_a_write_error_when_the_control_sequence_fails", func(t *testing.T) {
		engine := &Engine{config: Config{In: strings.NewReader(""), Out: failingVirtual{}, Mode: screen.Alt}}

		err := engine.start()

		if err == nil {
			t.Fatal("start() error = nil, want the terminal write error")
		}
	})

	t.Run("should_return_nil_for_a_nil_root", func(t *testing.T) {
		engine, err := New(Config{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}

		err = engine.Run(nil, Hooks{})

		if !errors.Is(err, ErrNilRoot) {
			t.Fatalf("Run(nil) error = %v, want ErrNilRoot", err)
		}
	})

	t.Run("should_enter_the_alternate_screen_and_write_the_key_sequence_for_a_terminal", func(t *testing.T) {
		virtual := &virtualOut{}
		engine := &Engine{config: Config{In: strings.NewReader(""), Out: virtual, Mode: screen.Alt, Mouse: true}}

		err := engine.start()
		_ = engine.Flush()

		if err != nil {
			t.Fatalf("start() error = %v, want nil", err)
		}
		if !strings.Contains(virtual.out.String(), "\x1b[?1049h") {
			t.Fatalf("output = %q, want the alternate screen sequence", virtual.out.String())
		}
		if !strings.Contains(virtual.out.String(), selectionColorQueries) {
			t.Fatalf("output = %q, want the selection color query", virtual.out.String())
		}
	})
}

func TestRunPanicsAndHooks(t *testing.T) {
	t.Run("should_recover_a_panic_in_the_render_function", func(t *testing.T) {
		engine, err := New(Config{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}

		err = engine.Run(func(Frame) element.Element { panic("boom") }, Hooks{})

		var panicErr *PanicError
		if !errors.As(err, &panicErr) || panicErr.Value != "boom" {
			t.Fatalf("Run() error = %v, want a PanicError carrying boom", err)
		}
	})

	t.Run("should_return_a_PanicError_when_the_mount_hook_panics", func(t *testing.T) {
		engine, err := New(Config{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}

		err = engine.Run(staticRoot, Hooks{Mount: func() { panic("mount failed") }})

		var panicErr *PanicError
		if !errors.As(err, &panicErr) || panicErr.Value != "mount failed" {
			t.Fatalf("Run() error = %v, want a PanicError carrying mount failed", err)
		}
	})

	t.Run("should_return_a_PanicError_when_the_unmount_hook_panics", func(t *testing.T) {
		engine, err := New(Config{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		harness := make(chan struct{})
		hooks := Hooks{Unmount: func() { panic("unmount failed") }}
		var renderErr error
		go func() {
			defer close(harness)
			renderErr = engine.Run(staticRoot, hooks)
		}()
		<-time.After(20 * time.Millisecond)
		engine.RequestQuit()
		engine.Wake()
		<-harness

		var panicErr *PanicError
		if !errors.As(renderErr, &panicErr) || panicErr.Value != "unmount failed" {
			t.Fatalf("Run() error = %v, want a PanicError carrying unmount failed", renderErr)
		}
	})

	t.Run("should_return_a_recovered_panic_when_debug_is_set", func(t *testing.T) {
		var out strings.Builder
		engine, err := New(Config{In: strings.NewReader(""), Out: &out, Debug: true})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}

		err = engine.Run(func(Frame) element.Element { panic("debug boom") }, Hooks{})

		var panicErr *PanicError
		if !errors.As(err, &panicErr) || panicErr.Value != "debug boom" {
			t.Fatalf("Run() error = %v, want a PanicError carrying debug boom", err)
		}
	})
}

func TestRunStopsOnInputEvents(t *testing.T) {
	t.Run("should_stop_on_a_ctrl_c_key_from_the_input_stream", func(t *testing.T) {
		reader, writer := io.Pipe()
		defer func() { _ = reader.Close() }()
		defer func() { _ = writer.Close() }()
		harness := startLoop(t, Config{MaxFPS: 100, CtrlCExit: true, In: reader}, true, staticRoot)
		if _, err := writer.Write([]byte("\x03")); err != nil {
			t.Fatalf("Write() error = %v", err)
		}
		select {
		case err := <-harness.done:
			if err != nil {
				t.Fatalf("Run() error = %v, want nil", err)
			}
		case <-time.After(time.Second):
			t.Fatal("Run did not stop on the ctrl+c key event")
		}
	})

	t.Run("should_resize_when_the_manual_resize_channel_fires", func(t *testing.T) {
		harness := startLoop(t, Config{MaxFPS: 100}, true, staticRoot)
		harness.engine.ResizeNotifier()
		waitRenders(t, harness, 2, 200*time.Millisecond)
		harness.stop(t)
	})
}

func TestDrawPlanBranches(t *testing.T) {
	t.Run("should_return_an_error_when_no_tree_is_returned", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)

		err := engine.drawPlan(func(Frame) element.Element { return nil }, Plan{}, true)

		if !errors.Is(err, ErrNoElement) {
			t.Fatalf("drawPlan() error = %v, want ErrNoElement", err)
		}
	})

	t.Run("should_draw_a_cached_tree_without_calling_the_root", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		calls := 0

		err := engine.drawPlan(func(Frame) element.Element { calls++; return element.Text{Child: "x"} }, Plan{Tree: element.Text{Child: "cached"}, Full: true}, false)

		if err != nil {
			t.Fatalf("drawPlan() error = %v, want nil", err)
		}
		if calls != 0 {
			t.Fatalf("root calls = %d, want 0 for a cached tree", calls)
		}
	})

	t.Run("should_run_the_completion_callback_after_a_frame", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 3)
		var got uint64
		engine.SetCompletion(func(n uint64) { got = n })

		if err := engine.draw(staticRoot); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}

		if got != 1 {
			t.Fatalf("completion got %d, want 1", got)
		}
	})

	t.Run("should_return_an_error_when_the_frame_write_fails", func(t *testing.T) {
		engine := &Engine{
			term:   renderer.OpenTerminal(nil, failingWriter{}),
			state:  state.New(screen.Alt, 10, 3),
			front:  renderer.NewBuffer(10, 3),
			back:   renderer.NewBuffer(10, 3),
			output: true,
		}
		engine.writer = renderer.NewWriter(engine.term.Writer(), false)

		err := engine.draw(staticRoot)

		if err == nil {
			t.Fatal("draw() error = nil, want the stream error")
		}
	})
}

func TestPointerShapesAndMouseReset(t *testing.T) {
	t.Run("should_report_the_pointer_shape_for_each_edge", func(t *testing.T) {
		cases := []struct {
			edges element.ResizeEdges
			want  string
		}{
			{element.ResizeLeft, "ew-resize"},
			{element.ResizeTop, "ns-resize"},
			{element.ResizeLeft | element.ResizeTop, "nwse-resize"},
			{element.ResizeEdges(0), "default"},
		}
		for _, tc := range cases {
			if got := pointerShapeFor(tc.edges); got != tc.want {
				t.Fatalf("pointerShapeFor(%b) = %q, want %q", tc.edges, got, tc.want)
			}
		}
	})

	t.Run("should_not_write_a_pointer_without_output", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{term: renderer.OpenTerminal(nil, &out)}

		engine.setPointer("ns-resize")
		_ = engine.term.Flush()

		if out.String() != "" {
			t.Fatalf("output = %q, want nothing when output is not a terminal", out.String())
		}
	})

	t.Run("should_skip_disabling_mouse_when_it_was_never_enabled", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{term: renderer.OpenTerminal(nil, &out), output: true}

		if err := engine.disableMouse(); err != nil {
			t.Fatalf("disableMouse() error = %v, want nil", err)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want nothing", out.String())
		}
	})
}

func TestRunFocusCursorAndSelectionText(t *testing.T) {
	t.Run("should_report_the_empty_string_without_a_selection", func(t *testing.T) {
		engine := &Engine{}

		if got := engine.SelectedText(); got != "" {
			t.Fatalf("SelectedText() = %q, want empty", got)
		}
	})

	t.Run("should_report_no_caret_for_an_out_of_range_path", func(t *testing.T) {
		engine := &Engine{}

		if _, ok := engine.caretRect([]int{9}, element.InputCursor{}, ""); ok {
			t.Fatal("caretRect([9]) ok = true, want false")
		}
	})

	t.Run("should_clamp_a_negative_owned_cursor", func(t *testing.T) {
		engine := &Engine{root: element.Node{
			Children: []element.Node{{Element: element.Input{Value: "abc", Cursor: &element.InputCursor{X: -1, Y: -1}}, Rect: element.Rect{X: 2, Y: 3}}},
		}}

		rect, ok := engine.caretRect([]int{0}, element.InputCursor{}, "abc")

		if !ok || rect != (element.Rect{X: 2, Y: 3, Width: 1, Height: 1}) {
			t.Fatalf("caretRect() = %v, %v, want the clamped corner cell", rect, ok)
		}
	})

	t.Run("should_report_no_node_for_an_out_of_range_path", func(t *testing.T) {
		if _, ok := nodeAtPath(element.Node{}, []int{3}); ok {
			t.Fatal("nodeAtPath([3]) ok = true, want false")
		}
	})

	t.Run("should_store_the_edited_value_in_every_input_holder", func(t *testing.T) {
		engine := &Engine{}
		ptr := &element.Input{Value: "old"}
		engine.root = element.Node{Children: []element.Node{
			{Element: element.Input{Value: "old"}},
			{Element: ptr},
			{Element: &valueSetter{}},
		}}

		engine.storeInputValue([]int{0}, element.Input{Value: "new"})
		engine.storeInputValue([]int{1}, element.Input{Value: "new"})
		engine.storeInputValue([]int{2}, element.Input{Value: "new"})
		engine.storeInputValue([]int{9}, element.Input{Value: "new"})

		if got := engine.root.Children[0].Element.(element.Input).Value; got != "new" {
			t.Fatalf("value input = %q, want new", got)
		}
		if got := engine.root.Children[1].Element.(*element.Input).Value; got != "new" {
			t.Fatalf("pointer input = %q, want new", got)
		}
		if got := engine.root.Children[2].Element.(*valueSetter).set; got != "new" {
			t.Fatalf("setter input = %q, want new", got)
		}
	})

	t.Run("should_report_a_focused_input_inside_a_blocking_tree", func(t *testing.T) {
		root := element.Node{Children: []element.Node{
			{Element: blockingLayer{}},
			{Element: element.Input{Focused: true}},
		}}

		if _, _, ok := focusedInputPath(root, nil); !ok {
			t.Fatal("focusedInputPath() ok = false, want the focused input after the blocker")
		}
	})

	t.Run("should_report_a_focused_input_below_a_blocker", func(t *testing.T) {
		root := element.Node{Children: []element.Node{
			{Element: element.Input{Focused: true}},
			{Element: blockingLayer{}},
		}}

		if _, ok := focusedInput(root); ok {
			t.Fatal("focusedInput() ok = true, want the blocker to hide the input below it")
		}
	})

	t.Run("should_report_a_focused_input_before_a_blocker_when_the_blocker_has_none", func(t *testing.T) {
		root := element.Node{Children: []element.Node{
			{Element: element.Input{Focused: true}},
			{Element: blockingLayer{}},
		}}

		if _, _, ok := focusedInputPath(root, nil); ok {
			t.Fatal("focusedInputPath() ok = true, want the blocker to stop the search")
		}
	})
}

type valueSetter struct{ set string }

func (v *valueSetter) Measure(element.Constraints) element.Size { return element.Size{} }
func (v *valueSetter) Paint(*element.Painter)                   {}
func (v *valueSetter) SetBuiltinInput(in element.Input)         { v.set = in.Value }

type failingVirtual struct{}

func (failingVirtual) TerminalSize() (int, int) { return 20, 5 }
func (failingVirtual) Write([]byte) (int, error) {
	return 0, errors.New("terminal refused")
}

type virtualOut struct{ out strings.Builder }

func (v *virtualOut) TerminalSize() (int, int) { return 20, 5 }
func (v *virtualOut) Write(p []byte) (int, error) {
	return v.out.Write(p)
}
