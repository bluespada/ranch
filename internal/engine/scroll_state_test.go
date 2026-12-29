package engine

import (
	"errors"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
	"github.com/bluespada/ranch/pkg/style"
)

func TestScrollStatePathOffsets(t *testing.T) {
	t.Run("should_report_zero_and_no_activity_for_an_empty_store", func(t *testing.T) {
		engine := &Engine{}

		if got := engine.OffsetAt([]int{1}); got != 0 {
			t.Fatalf("OffsetAt() = %d, want 0 on an empty store", got)
		}
		if got := engine.ActivityAt([]int{1}); !got.IsZero() {
			t.Fatalf("ActivityAt() = %v, want the zero time", got)
		}
		if got, ok := engine.ProgressPending([]int{1}); got != 0 || ok {
			t.Fatalf("ProgressPending() = %v, %v, want 0, false", got, ok)
		}
		if got := engine.ProgressAt([]int{1}); got != 0 {
			t.Fatalf("ProgressAt() = %v, want 0 without a pending fraction", got)
		}
	})

	t.Run("should_store_an_offset_per_path", func(t *testing.T) {
		engine := &Engine{}

		engine.SetOffset([]int{1, 2}, 7)

		if got := engine.OffsetAt([]int{1, 2}); got != 7 {
			t.Fatalf("OffsetAt([1 2]) = %d, want 7", got)
		}
		if got := engine.OffsetAt([]int{1, 3}); got != 0 {
			t.Fatalf("OffsetAt([1 3]) = %d, want 0 for an unset path", got)
		}
	})

	t.Run("should_report_nan_for_a_pending_zero_fraction", func(t *testing.T) {
		engine := &Engine{}
		engine.SetProgress([]int{2}, 0)

		if got := engine.ProgressAt([]int{2}); !math.IsNaN(got) {
			t.Fatalf("ProgressAt() = %v, want NaN for a pending zero", got)
		}
		if got, ok := engine.ProgressPending([]int{2}); got != 0 || !ok {
			t.Fatalf("ProgressPending() = %v, %v, want 0, true", got, ok)
		}
		engine.ClearProgress([]int{2})
		if got, ok := engine.ProgressPending([]int{2}); ok {
			t.Fatalf("ProgressPending() after ClearProgress = %v, %v, want absent", got, ok)
		}
	})

	t.Run("should_report_a_non_zero_pending_fraction_from_ProgressAt", func(t *testing.T) {
		engine := &Engine{}
		engine.SetProgress([]int{3}, 0.5)

		if got := engine.ProgressAt([]int{3}); got != 0.5 {
			t.Fatalf("ProgressAt() = %v, want 0.5", got)
		}
	})

	t.Run("should_record_activity_and_report_it_from_the_injected_clock", func(t *testing.T) {
		moment := time.Unix(500, 0)
		engine := &Engine{now: func() time.Time { return moment }}
		engine.scroll.recordActivity([]int{4}, moment)

		if got := engine.ActivityAt([]int{4}); !got.Equal(moment) {
			t.Fatalf("ActivityAt() = %v, want %v", got, moment)
		}
		if got := engine.NowAt(); !got.Equal(moment) {
			t.Fatalf("NowAt() = %v, want %v", got, moment)
		}
	})

	t.Run("should_report_time_now_without_an_injected_clock", func(t *testing.T) {
		engine := &Engine{}

		if got := engine.NowAt(); got.IsZero() {
			t.Fatal("NowAt() = zero, want time.Now()")
		}
	})

	t.Run("should_key_paths_with_their_index_bytes", func(t *testing.T) {
		if got := pathKey([]int{1, 2}); got != "\x00\x01,\x00\x02," {
			t.Fatalf("pathKey([1 2]) = %q, want the byte key", got)
		}
	})
}

func TestPaintedScrollLookups(t *testing.T) {
	root := element.Node{
		Children: []element.Node{
			{Element: element.Text{Child: "a"}},
		},
	}
	engine := &Engine{root: root}

	t.Run("should_report_missing_for_out_of_range_paths", func(t *testing.T) {
		if _, ok := engine.paintedScrollNode([]int{5}); ok {
			t.Fatal("paintedScrollNode([5]) ok = true, want false")
		}
		if _, ok := engine.paintedScrollNode([]int{-1}); ok {
			t.Fatal("paintedScrollNode([-1]) ok = true, want false")
		}
	})

	t.Run("should_find_a_child_by_path", func(t *testing.T) {
		node, ok := engine.paintedScrollNode([]int{0})

		if !ok || node.Element.(element.Text).Child != "a" {
			t.Fatalf("paintedScrollNode([0]) = %+v, %v, want child a", node, ok)
		}
	})

	t.Run("should_report_no_offset_store_when_the_node_is_missing", func(t *testing.T) {
		if _, ok := engine.paintedOffsetStore([]int{9}); ok {
			t.Fatal("paintedOffsetStore([9]) ok = true, want false")
		}
	})

	t.Run("should_report_no_offset_store_when_the_wrapper_has_none", func(t *testing.T) {
		engine := &Engine{root: element.Node{Children: []element.Node{{Element: scrollViewWithoutStore{}}}}}

		if _, ok := engine.paintedOffsetStore([]int{0}); ok {
			t.Fatal("paintedOffsetStore() ok = true, want false when the wrapper has no store")
		}
	})

	t.Run("should_report_zero_extent_when_the_node_is_missing", func(t *testing.T) {
		extent, viewport := engine.paintedScrollExtent([]int{9})

		if extent != 0 || viewport != 0 {
			t.Fatalf("paintedScrollExtent([9]) = %d, %d, want 0, 0", extent, viewport)
		}
	})

	t.Run("should_report_the_node_height_when_the_element_has_no_extent_source", func(t *testing.T) {
		engine := &Engine{root: element.Node{Children: []element.Node{{Rect: element.Rect{Width: 10, Height: 4}}}}}

		extent, viewport := engine.paintedScrollExtent([]int{0})

		if extent != 0 || viewport != 4 {
			t.Fatalf("paintedScrollExtent([0]) = %d, %d, want 0, 4", extent, viewport)
		}
	})

	t.Run("should_keep_the_path_when_the_node_is_missing_or_not_a_target", func(t *testing.T) {
		if got := engine.scrollPath([]int{9}); len(got) != 1 || got[0] != 9 {
			t.Fatalf("scrollPath([9]) = %v, want the path unchanged", got)
		}
		if got := engine.scrollPath([]int{0}); len(got) != 1 || got[0] != 0 {
			t.Fatalf("scrollPath([0]) = %v, want the path unchanged", got)
		}
	})

	t.Run("should_redirect_the_path_when_the_node_is_a_target", func(t *testing.T) {
		engine := &Engine{root: element.Node{Children: []element.Node{{Element: scrollTarget{}}}}}

		got := engine.scrollPath([]int{0})

		if len(got) != 2 || got[0] != 0 || got[1] != 7 {
			t.Fatalf("scrollPath([0]) = %v, want [0 7]", got)
		}
	})
}

func TestApplyScrollCommand(t *testing.T) {
	t.Run("should_return_early_for_a_zero_delta", func(t *testing.T) {
		engine := &Engine{}

		engine.applyScrollCommand(element.ScrollCommand{Path: []int{0}}, time.Unix(1, 0))

		if got := engine.OffsetAt([]int{0}); got != 0 {
			t.Fatalf("OffsetAt() = %d, want 0", got)
		}
		if engine.viewRevision != 0 {
			t.Fatalf("viewRevision = %d, want 0 for a zero delta", engine.viewRevision)
		}
	})

	t.Run("should_add_the_delta_to_an_engine_owned_offset", func(t *testing.T) {
		engine := &Engine{}

		engine.applyScrollCommand(element.ScrollCommand{Path: []int{1}, Delta: 3}, time.Unix(1, 0))

		if got := engine.OffsetAt([]int{1}); got != 3 {
			t.Fatalf("OffsetAt() = %d, want 3", got)
		}
		if engine.viewRevision != 1 {
			t.Fatalf("viewRevision = %d, want 1", engine.viewRevision)
		}
	})

	t.Run("should_write_a_fraction_to_the_application_store_and_clear_the_progress", func(t *testing.T) {
		store := &countingScrollStore{}
		engine := &Engine{root: element.Node{Children: []element.Node{{Element: scrollExtentStore{store: store, extent: 10, viewport: 4}}}}}

		engine.applyScrollCommand(element.ScrollCommand{Path: []int{0}, UseFraction: true, Fraction: 0.5}, time.Unix(1, 0))

		if store.offset != 3 {
			t.Fatalf("store offset = %d, want 3", store.offset)
		}
		if got, ok := engine.ProgressPending([]int{0}); ok {
			t.Fatalf("ProgressPending() = %v, %v, want cleared after the store write", got, ok)
		}
	})

	t.Run("should_leave_the_store_untouched_when_the_offset_already_matches", func(t *testing.T) {
		store := &countingScrollStore{offset: 3, sets: 0}
		engine := &Engine{root: element.Node{Children: []element.Node{{Element: scrollExtentStore{store: store, extent: 10, viewport: 4}}}}}

		engine.applyScrollCommand(element.ScrollCommand{Path: []int{0}, UseFraction: true, Fraction: 0.5}, time.Unix(1, 0))

		if store.sets != 0 {
			t.Fatalf("store sets = %d, want 0 when the offset already matches", store.sets)
		}
	})

	t.Run("should_keep_a_fraction_pending_for_an_engine_owned_path", func(t *testing.T) {
		engine := &Engine{}

		engine.applyScrollCommand(element.ScrollCommand{Path: []int{2}, UseFraction: true, Fraction: 0.25}, time.Unix(1, 0))

		if got, ok := engine.ProgressPending([]int{2}); !ok || got != 0.25 {
			t.Fatalf("ProgressPending() = %v, %v, want 0.25, true", got, ok)
		}
	})

	t.Run("should_add_the_delta_to_the_application_store", func(t *testing.T) {
		store := &countingScrollStore{offset: 2}
		engine := &Engine{root: element.Node{Children: []element.Node{{Element: scrollStoreElement{store: store}}}}}

		engine.applyScrollCommand(element.ScrollCommand{Path: []int{0}, Delta: 4}, time.Unix(1, 0))

		if store.offset != 6 {
			t.Fatalf("store offset = %d, want 6", store.offset)
		}
	})
}

func TestEngineAccessorsAndHooks(t *testing.T) {
	t.Run("should_report_the_frame_count", func(t *testing.T) {
		engine := &Engine{}
		engine.frames.Store(5)

		if got := engine.Frames(); got != 5 {
			t.Fatalf("Frames() = %d, want 5", got)
		}
	})

	t.Run("should_install_a_clock_and_time_source", func(t *testing.T) {
		engine := &Engine{}
		clock := element.NewAnimationClock()
		moment := time.Unix(7, 0)

		engine.SetClock(clock, func() time.Time { return moment })
		engine.SetClock(nil, nil)

		if engine.clock != clock {
			t.Fatal("SetClock() replaced the clock with nil, want the installed clock kept")
		}
		if engine.now != nil {
			t.Fatal("SetClock(nil, nil) left a time source, want nil")
		}
	})

	t.Run("should_flush_and_close_an_attached_terminal", func(t *testing.T) {
		var out strings.Builder
		engine := &Engine{term: renderer.OpenTerminal(nil, &out)}
		if _, err := engine.term.Writer().WriteString("x"); err != nil {
			t.Fatalf("WriteString() error = %v", err)
		}

		if err := engine.Flush(); err != nil {
			t.Fatalf("Flush() error = %v, want nil", err)
		}
		if err := engine.Close(); err != nil {
			t.Fatalf("Close() error = %v, want nil", err)
		}
		if out.String() != "x" {
			t.Fatalf("output = %q, want %q", out.String(), "x")
		}
	})

	t.Run("should_ignore_flush_and_close_without_a_terminal", func(t *testing.T) {
		engine := &Engine{}

		if err := engine.Flush(); err != nil {
			t.Fatalf("Flush() error = %v, want nil", err)
		}
		if err := engine.Close(); err != nil {
			t.Fatalf("Close() error = %v, want nil", err)
		}
	})

	t.Run("should_route_WakeState_to_Wake_without_a_state_channel", func(t *testing.T) {
		engine := &Engine{wake: make(chan struct{}, 1)}

		engine.WakeState()

		if !engine.forceDraw.Load() {
			t.Fatal("forceDraw = false, want Wake fallback to force a draw")
		}
	})

	t.Run("should_signal_the_state_channel_without_forcing_a_draw", func(t *testing.T) {
		engine := &Engine{wake: make(chan struct{}, 1), stateWake: make(chan struct{}, 1)}

		engine.WakeState()

		select {
		case <-engine.stateWake:
		default:
			t.Fatal("stateWake is empty, want one signal")
		}
		if engine.forceDraw.Load() {
			t.Fatal("forceDraw = true, want a state wake not to force a draw")
		}
	})

	t.Run("should_ignore_resize_notifications_without_a_notifier", func(t *testing.T) {
		engine := &Engine{}

		engine.ResizeNotifier()

		if len(engine.resize) != 0 {
			t.Fatal("ResizeNotifier() sent without a channel")
		}
	})

	t.Run("should_notify_resize_when_a_channel_exists", func(t *testing.T) {
		engine := &Engine{resize: make(chan struct{}, 1)}

		engine.ResizeNotifier()

		select {
		case <-engine.resize:
		default:
			t.Fatal("resize is empty, want one notification")
		}
	})

	t.Run("should_wake_only_when_a_wake_channel_exists", func(t *testing.T) {
		engine := &Engine{}
		engine.Wake()
		if engine.forceDraw.Load() {
			t.Fatal("forceDraw = true, want Wake to return early without a channel")
		}
	})

	t.Run("should_register_completion_callbacks", func(t *testing.T) {
		engine := &Engine{}
		got := uint64(0)
		engine.SetCompletion(func(n uint64) { got = n })
		engine.completion(9)

		if got != 9 {
			t.Fatalf("completion got %d, want 9", got)
		}
	})
}

func TestPanicError(t *testing.T) {
	t.Run("should_format_the_panic_value", func(t *testing.T) {
		err := &PanicError{Value: "boom"}

		if got := err.Error(); got != "ranch: recovered panic: boom" {
			t.Fatalf("Error() = %q, want %q", got, "ranch: recovered panic: boom")
		}
	})

	t.Run("should_unwrap_to_ErrPanic_and_the_inner_error", func(t *testing.T) {
		inner := errors.New("inner")
		err := &PanicError{Value: inner}

		if !errors.Is(err, ErrPanic) || !errors.Is(err, inner) {
			t.Fatalf("Unwrap() = %v, want ErrPanic and inner", err.Unwrap())
		}
	})

	t.Run("should_unwrap_to_only_ErrPanic_for_a_non_error_value", func(t *testing.T) {
		err := &PanicError{Value: 42}

		unwrapped := err.Unwrap()
		if len(unwrapped) != 1 || !errors.Is(unwrapped[0], ErrPanic) {
			t.Fatalf("Unwrap() = %v, want only ErrPanic", unwrapped)
		}
	})

	t.Run("should_convert_a_panic_into_a_PanicError_with_a_stack", func(t *testing.T) {
		err := guard(func() { panic("boom") })

		if err == nil || err.Value != "boom" {
			t.Fatalf("guard() = %+v, want Value boom", err)
		}
		if len(err.Stack) == 0 {
			t.Fatal("guard() Stack is empty, want the goroutine stack")
		}
	})

	t.Run("should_return_nil_when_no_panic_happens", func(t *testing.T) {
		if err := guard(func() {}); err != nil {
			t.Fatalf("guard() = %v, want nil", err)
		}
	})
}

func TestTerminalAcceleratesWheelOnDarwin(t *testing.T) {
	t.Run("should_report_false_on_other_systems", func(t *testing.T) {
		if terminalAcceleratesWheel() {
			t.Fatal("terminalAcceleratesWheel() = true, want false off darwin")
		}
	})
}

func TestRegionBoundsAndIntersectList(t *testing.T) {
	t.Run("should_report_an_empty_rect_when_no_region_survives_clipping", func(t *testing.T) {
		got := regionBounds([]element.Rect{{X: 20, Y: 20, Width: 2, Height: 2}}, element.Size{Width: 10, Height: 10})

		if !got.Empty() {
			t.Fatalf("regionBounds() = %v, want empty", got)
		}
	})

	t.Run("should_union_every_clipped_region", func(t *testing.T) {
		got := regionBounds([]element.Rect{
			{X: 1, Y: 1, Width: 2, Height: 2},
			{X: 5, Y: 5, Width: 10, Height: 10},
		}, element.Size{Width: 10, Height: 10})

		want := element.Rect{X: 1, Y: 1, Width: 9, Height: 9}
		if got != want {
			t.Fatalf("regionBounds() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_no_intersection_for_separate_rects", func(t *testing.T) {
		if rectsIntersectList([]element.Rect{{X: 0, Y: 0, Width: 2, Height: 2}}, element.Rect{X: 5, Y: 5, Width: 1, Height: 1}) {
			t.Fatal("rectsIntersectList() = true, want false")
		}
	})

	t.Run("should_report_intersection_for_overlapping_rects", func(t *testing.T) {
		if !rectsIntersectList([]element.Rect{{X: 0, Y: 0, Width: 4, Height: 4}}, element.Rect{X: 3, Y: 3, Width: 2, Height: 2}) {
			t.Fatal("rectsIntersectList() = false, want true")
		}
	})
}

func TestRestoreRetained(t *testing.T) {
	t.Run("should_return_early_when_nothing_is_retained", func(t *testing.T) {
		engine := &Engine{back: renderer.NewBuffer(4, 2)}

		engine.restoreRetained(&Plan{})

		if got := engine.back.Cell(0, 0).Rune; got != ' ' {
			t.Fatalf("Cell(0,0) = %q, want a blank candidate", got)
		}
	})

	t.Run("should_copy_retained_cells_and_marks_into_the_back_buffer", func(t *testing.T) {
		engine := &Engine{back: renderer.NewBuffer(4, 2)}
		engine.retained = []retainedCells{{
			rect:  element.Rect{X: 1, Y: 0, Width: 2, Height: 1},
			width: 2,
			cells: []renderer.Cell{{Rune: 'a'}, {Rune: 'b'}},
			marks: []string{"\u0305", ""},
		}}

		engine.restoreRetained(&Plan{Full: true})

		if got := engine.back.Cell(1, 0).Rune; got != 'a' {
			t.Fatalf("Cell(1,0) = %q, want a", got)
		}
		if got := engine.back.MarksAt(1, 0); got != "\u0305" {
			t.Fatalf("MarksAt(1,0) = %q, want the mark", got)
		}
		if got := engine.back.Cell(2, 0).Rune; got != 'b' {
			t.Fatalf("Cell(2,0) = %q, want b", got)
		}
	})

	t.Run("should_skip_a_rect_clipped_by_the_frame_or_outside_the_plan", func(t *testing.T) {
		engine := &Engine{back: renderer.NewBuffer(2, 1)}
		engine.retained = []retainedCells{
			{rect: element.Rect{X: 1, Y: 0, Width: 2, Height: 1}, width: 2, cells: []renderer.Cell{{Rune: 'x'}, {Rune: 'y'}}},
			{rect: element.Rect{X: 0, Y: 0, Width: 1, Height: 1}, width: 1, cells: []renderer.Cell{{Rune: 'z'}}},
		}

		engine.restoreRetained(&Plan{Regions: []element.Rect{{X: 1, Y: 1, Width: 1, Height: 1}}})

		if got := engine.back.Cell(0, 0).Rune; got != ' ' {
			t.Fatalf("Cell(0,0) = %q, want blank when the rect is outside the plan", got)
		}
	})

	t.Run("should_skip_a_rect_outside_every_plan_region", func(t *testing.T) {
		engine := &Engine{back: renderer.NewBuffer(3, 1)}
		engine.retained = []retainedCells{{
			rect:  element.Rect{X: 2, Y: 0, Width: 1, Height: 1},
			width: 1,
			cells: []renderer.Cell{{Rune: 'q'}},
		}}

		engine.restoreRetained(&Plan{Regions: []element.Rect{{X: 0, Y: 0, Width: 1, Height: 1}}})

		if got := engine.back.Cell(2, 0).Rune; got != ' ' {
			t.Fatalf("Cell(2,0) = %q, want blank outside the plan", got)
		}
	})
}

type countingScrollStore struct {
	offset int
	sets   int
}

func (s *countingScrollStore) ScrollOffsetValue() int { return s.offset }
func (s *countingScrollStore) ScrollOffsetSet(offset int) {
	s.offset = offset
	s.sets++
}

type scrollExtentStore struct {
	store            *countingScrollStore
	extent, viewport int
}

func (s scrollExtentStore) Measure(element.Constraints) element.Size { return element.Size{} }
func (s scrollExtentStore) Paint(*element.Painter)                   {}
func (s scrollExtentStore) ScrollOffsetValue() int                   { return s.store.ScrollOffsetValue() }
func (s scrollExtentStore) ScrollOffsetSet(offset int)               { s.store.ScrollOffsetSet(offset) }
func (s scrollExtentStore) ScrollExtent(element.Size, element.Env) (int, int) {
	return s.extent, s.viewport
}

type scrollStoreElement struct{ store *countingScrollStore }

func (s scrollStoreElement) Measure(element.Constraints) element.Size { return element.Size{} }
func (s scrollStoreElement) Paint(*element.Painter)                   {}
func (s scrollStoreElement) ScrollOffsetValue() int                   { return s.store.ScrollOffsetValue() }
func (s scrollStoreElement) ScrollOffsetSet(offset int)               { s.store.ScrollOffsetSet(offset) }

type scrollViewWithoutStore struct{}

func (scrollViewWithoutStore) Measure(element.Constraints) element.Size { return element.Size{} }
func (scrollViewWithoutStore) Paint(*element.Painter)                   {}
func (scrollViewWithoutStore) ScrollOffsetValue() int                   { return 0 }
func (scrollViewWithoutStore) ScrollOffsetSet(int)                      {}
func (scrollViewWithoutStore) HasScrollOffsetStore() bool               { return false }

type scrollTarget struct{}

func (scrollTarget) Measure(element.Constraints) element.Size { return element.Size{} }
func (scrollTarget) Paint(*element.Painter)                   {}
func (scrollTarget) ScrollTargetPath(path []int) []int        { return append(append([]int(nil), path...), 7) }

var (
	_ = io.Discard
	_ = input.KeyPress
	_ = screen.Alt
	_ = style.Style{}
)

func TestScrollStatePrune(t *testing.T) {
	t.Run("should_drop_entries_for_paths_the_tree_no_longer_has", func(t *testing.T) {
		state := &scrollState{
			offsets:  map[string]int{pathKey([]int{0}): 4, pathKey([]int{1}): 9},
			activity: map[string]time.Time{pathKey([]int{1}): time.Unix(1, 0)},
			progress: map[string]float64{pathKey([]int{2}): 0.5},
		}
		root := element.Node{Children: []element.Node{{Element: element.Text{Child: "a"}}}}

		state.prune(root)

		if got := state.offsets[pathKey([]int{0})]; got != 4 {
			t.Fatalf("offset of live path = %d, want 4", got)
		}
		if _, ok := state.offsets[pathKey([]int{1})]; ok {
			t.Fatal("offset of removed path survived prune")
		}
		if len(state.activity) != 0 {
			t.Fatalf("activity = %v, want removed path dropped", state.activity)
		}
		if len(state.progress) != 0 {
			t.Fatalf("progress = %v, want removed path dropped", state.progress)
		}
	})

	t.Run("should_keep_the_root_path", func(t *testing.T) {
		state := &scrollState{offsets: map[string]int{pathKey(nil): 7}}

		state.prune(element.Node{})

		if got := state.offsets[pathKey(nil)]; got != 7 {
			t.Fatalf("root offset = %d, want 7", got)
		}
	})

	t.Run("should_ignore_a_nil_state", func(t *testing.T) {
		var state *scrollState
		state.prune(element.Node{})
	})
}
