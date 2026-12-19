package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
)

func drawInputField(t *testing.T, engine *Engine, field element.Input) {
	t.Helper()
	if err := engine.draw(func(Frame) element.Element { return field }); err != nil {
		t.Fatalf("draw() error = %v", err)
	}
}

func TestInputCursorNavigation(t *testing.T) {
	t.Run("should_move_left_right_home_and_end", func(t *testing.T) {
		var out strings.Builder
		cursor := element.InputCursor{X: 2, Y: 0}
		var moved []element.InputCursor
		engine := inputEngine(&out, Config{})
		drawInputField(t, engine, element.Input{
			Value:   "abc",
			Focused: true,
			Cursor:  &cursor,
			OnCursorChange: func(c element.InputCursor) {
				moved = append(moved, c)
			},
		})

		engine.dispatch(keyPress(input.KeyLeft, ""), Hooks{})
		if cursor != (element.InputCursor{X: 1, Y: 0}) {
			t.Fatalf("cursor after left = %v, want {1 0}", cursor)
		}
		engine.dispatch(keyPress(input.KeyHome, ""), Hooks{})
		if cursor != (element.InputCursor{X: 0, Y: 0}) {
			t.Fatalf("cursor after home = %v, want {0 0}", cursor)
		}
		engine.dispatch(keyPress(input.KeyEnd, ""), Hooks{})
		if cursor != (element.InputCursor{X: 3, Y: 0}) {
			t.Fatalf("cursor after end = %v, want {3 0}", cursor)
		}
		engine.dispatch(keyPress(input.KeyRight, ""), Hooks{})
		if cursor != (element.InputCursor{X: 3, Y: 0}) {
			t.Fatalf("cursor after right at end = %v, want {3 0}", cursor)
		}
		if len(moved) != 3 {
			t.Fatalf("OnCursorChange calls = %d, want 3", len(moved))
		}
	})

	t.Run("should_insert_and_delete_at_the_cursor", func(t *testing.T) {
		var out strings.Builder
		cursor := element.InputCursor{X: 1, Y: 0}
		value := "ac"
		var changed string
		var moved element.InputCursor
		engine := inputEngine(&out, Config{})
		draw := func() {
			drawInputField(t, engine, element.Input{
				Value:          value,
				Focused:        true,
				Cursor:         &cursor,
				OnChange:       func(v string) { changed = v },
				OnCursorChange: func(c element.InputCursor) { moved = c },
			})
		}

		draw()
		engine.dispatch(keyPress(input.KeyB, "b"), Hooks{})
		if changed != "abc" || cursor != (element.InputCursor{X: 2, Y: 0}) || moved != (element.InputCursor{X: 2, Y: 0}) {
			t.Fatalf("insert at cursor = %q cursor %v moved %v, want abc {2 0}", changed, cursor, moved)
		}

		value, changed = "abc", ""
		draw()
		engine.dispatch(keyPress(input.KeyBackspace, ""), Hooks{})
		if changed != "ac" || cursor != (element.InputCursor{X: 1, Y: 0}) {
			t.Fatalf("backspace at cursor = %q cursor %v, want ac {1 0}", changed, cursor)
		}

		value, changed = "ac", ""
		draw()
		engine.dispatch(keyPress(input.KeyDelete, ""), Hooks{})
		if changed != "a" || cursor != (element.InputCursor{X: 1, Y: 0}) {
			t.Fatalf("delete at cursor = %q cursor %v, want a {1 0}", changed, cursor)
		}
	})

	t.Run("should_leave_up_and_down_with_the_application_on_one_line", func(t *testing.T) {
		var out strings.Builder
		cursor := element.InputCursor{X: 1, Y: 0}
		reached := false
		engine := inputEngine(&out, Config{})
		drawInputField(t, engine, element.Input{Value: "abc", Focused: true, Cursor: &cursor})

		engine.dispatch(keyPress(input.KeyUp, ""), Hooks{KeyPress: func(input.Key) bool {
			reached = true
			return true
		}})

		if !reached {
			t.Fatalf("application KeyPress did not run for up on a single-line input")
		}
		if cursor != (element.InputCursor{X: 1, Y: 0}) {
			t.Fatalf("cursor after up = %v, want {1 0}", cursor)
		}
	})
}

func TestInputDefaultCursor(t *testing.T) {
	t.Run("should_move_and_delete_without_a_cursor_field", func(t *testing.T) {
		var out strings.Builder
		var moved []element.InputCursor
		var changed string
		engine := inputEngine(&out, Config{})
		draw := func(value string) {
			drawInputField(t, engine, element.Input{
				Value:   value,
				Focused: true,
				OnChange: func(v string) {
					changed = v
				},
				OnCursorChange: func(cursor element.InputCursor) {
					moved = append(moved, cursor)
				},
			})
		}

		draw("abc")
		engine.dispatch(keyPress(input.KeyLeft, ""), Hooks{})
		engine.dispatch(keyPress(input.KeyLeft, ""), Hooks{})
		if len(moved) != 2 || moved[0] != (element.InputCursor{X: 2, Y: 0}) || moved[1] != (element.InputCursor{X: 1, Y: 0}) {
			t.Fatalf("cursor after left = %v, want [{2 0} {1 0}]", moved)
		}
		engine.dispatch(keyPress(input.KeyHome, ""), Hooks{})
		engine.dispatch(keyPress(input.KeyEnd, ""), Hooks{})
		if len(moved) != 4 || moved[2] != (element.InputCursor{X: 0, Y: 0}) || moved[3] != (element.InputCursor{X: 3, Y: 0}) {
			t.Fatalf("cursor after home/end = %v, want home {0 0} then end {3 0}", moved)
		}
		engine.dispatch(keyPress(input.KeyEnd, ""), Hooks{})
		if len(moved) != 4 {
			t.Fatalf("cursor events after right at end = %d, want 4", len(moved))
		}
		engine.dispatch(keyPress(input.KeyHome, ""), Hooks{})
		engine.dispatch(keyPress(input.KeyDelete, ""), Hooks{})
		if changed != "bc" {
			t.Fatalf("changed after delete = %q, want bc", changed)
		}

		draw("bc")
		engine.dispatch(keyPress(input.KeyRight, ""), Hooks{})
		if len(moved) == 0 || moved[len(moved)-1] != (element.InputCursor{X: 1, Y: 0}) {
			t.Fatalf("cursor after right = %v, want {1 0}", moved)
		}
		engine.dispatch(keyPress(input.KeyX, "x"), Hooks{})
		if changed != "bxc" {
			t.Fatalf("changed after insert = %q, want bxc", changed)
		}
	})

	t.Run("should_navigate_a_multiline_input_without_a_cursor_field", func(t *testing.T) {
		var out strings.Builder
		var moved []element.InputCursor
		engine := inputEngine(&out, Config{})
		drawInputField(t, engine, element.Input{
			Value:   "ab\ncd",
			Focused: true,
			Style:   element.InputStyle{InputType: element.InputTypeMultiLine},
			OnCursorChange: func(cursor element.InputCursor) {
				moved = append(moved, cursor)
			},
		})

		engine.dispatch(keyPress(input.KeyUp, ""), Hooks{})
		engine.dispatch(keyPress(input.KeyLeft, ""), Hooks{})
		if len(moved) != 2 ||
			moved[0] != (element.InputCursor{X: 2, Y: 0}) ||
			moved[1] != (element.InputCursor{X: 1, Y: 0}) {
			t.Fatalf("multiline cursor = %v, want up {2 0} then left {1 0}", moved)
		}
	})
}

func TestInputCursorMultiLine(t *testing.T) {
	t.Run("should_cross_lines_and_clamp_vertical_movement", func(t *testing.T) {
		var out strings.Builder
		cursor := element.InputCursor{X: 2, Y: 0}
		engine := inputEngine(&out, Config{})
		drawInputField(t, engine, element.Input{
			Value:   "ab\ncd",
			Focused: true,
			Cursor:  &cursor,
			Style:   element.InputStyle{InputType: element.InputTypeMultiLine},
		})

		engine.dispatch(keyPress(input.KeyRight, ""), Hooks{})
		if cursor != (element.InputCursor{X: 0, Y: 1}) {
			t.Fatalf("cursor after right across lines = %v, want {0 1}", cursor)
		}
		engine.dispatch(keyPress(input.KeyLeft, ""), Hooks{})
		if cursor != (element.InputCursor{X: 2, Y: 0}) {
			t.Fatalf("cursor after left across lines = %v, want {2 0}", cursor)
		}

		cursor = element.InputCursor{X: 2, Y: 0}
		drawInputField(t, engine, element.Input{
			Value:   "ab\nc",
			Focused: true,
			Cursor:  &cursor,
			Style:   element.InputStyle{InputType: element.InputTypeMultiLine},
		})
		engine.dispatch(keyPress(input.KeyDown, ""), Hooks{})
		if cursor != (element.InputCursor{X: 1, Y: 1}) {
			t.Fatalf("cursor after down = %v, want clamped {1 1}", cursor)
		}
		engine.dispatch(keyPress(input.KeyUp, ""), Hooks{})
		if cursor != (element.InputCursor{X: 1, Y: 0}) {
			t.Fatalf("cursor after up = %v, want {1 0}", cursor)
		}
	})

	t.Run("should_move_home_end_and_document_bounds", func(t *testing.T) {
		var out strings.Builder
		cursor := element.InputCursor{X: 1, Y: 1}
		engine := inputEngine(&out, Config{})
		drawInputField(t, engine, element.Input{
			Value:   "ab\ncde",
			Focused: true,
			Cursor:  &cursor,
			Style:   element.InputStyle{InputType: element.InputTypeMultiLine},
		})

		engine.dispatch(keyPress(input.KeyHome, ""), Hooks{})
		if cursor != (element.InputCursor{X: 0, Y: 1}) {
			t.Fatalf("cursor after home = %v, want {0 1}", cursor)
		}
		engine.dispatch(keyPress(input.KeyEnd, ""), Hooks{})
		if cursor != (element.InputCursor{X: 3, Y: 1}) {
			t.Fatalf("cursor after end = %v, want {3 1}", cursor)
		}
		engine.dispatch(input.Key{Code: input.KeyHome, Mods: input.ModCtrl, Kind: input.KeyPress}, Hooks{})
		if cursor != (element.InputCursor{X: 0, Y: 0}) {
			t.Fatalf("cursor after ctrl+home = %v, want {0 0}", cursor)
		}
		engine.dispatch(input.Key{Code: input.KeyEnd, Mods: input.ModCtrl, Kind: input.KeyPress}, Hooks{})
		if cursor != (element.InputCursor{X: 3, Y: 1}) {
			t.Fatalf("cursor after ctrl+end = %v, want {3 1}", cursor)
		}
	})

	t.Run("should_insert_a_newline_on_enter", func(t *testing.T) {
		var out strings.Builder
		cursor := element.InputCursor{X: 1, Y: 0}
		var changed string
		engine := inputEngine(&out, Config{})
		drawInputField(t, engine, element.Input{
			Value:    "ab\ncd",
			Focused:  true,
			Cursor:   &cursor,
			OnChange: func(v string) { changed = v },
			Style:    element.InputStyle{InputType: element.InputTypeMultiLine},
		})

		engine.dispatch(keyPress(input.KeyEnter, ""), Hooks{})

		if changed != "a\nb\ncd" {
			t.Fatalf("changed value = %q, want %q", changed, "a\nb\ncd")
		}
		if cursor != (element.InputCursor{X: 0, Y: 1}) {
			t.Fatalf("cursor after enter = %v, want {0 1}", cursor)
		}
	})

	t.Run("should_reject_enter_in_a_multiline_number_input", func(t *testing.T) {
		var out strings.Builder
		cursor := element.InputCursor{X: 1, Y: 0}
		changes := 0
		engine := inputEngine(&out, Config{})
		drawInputField(t, engine, element.Input{
			Value:       "12",
			Focused:     true,
			Cursor:      &cursor,
			NumberInput: true,
			OnChange:    func(string) { changes++ },
			Style:       element.InputStyle{InputType: element.InputTypeMultiLine},
		})

		handled := engine.inputKey(keyPress(input.KeyEnter, ""))
		if !handled {
			t.Fatalf("inputKey(enter) = false, want the field to consume it")
		}
		if changes != 0 {
			t.Fatalf("OnChange calls = %d, want 0", changes)
		}
		if cursor != (element.InputCursor{X: 1, Y: 0}) {
			t.Fatalf("cursor after enter = %v, want {1 0}", cursor)
		}
	})

	t.Run("should_merge_lines_on_backspace_and_delete", func(t *testing.T) {
		var out strings.Builder
		cursor := element.InputCursor{X: 0, Y: 1}
		var changed string
		engine := inputEngine(&out, Config{})
		drawInputField(t, engine, element.Input{
			Value:    "ab\ncd",
			Focused:  true,
			Cursor:   &cursor,
			OnChange: func(v string) { changed = v },
			Style:    element.InputStyle{InputType: element.InputTypeMultiLine},
		})

		engine.dispatch(keyPress(input.KeyBackspace, ""), Hooks{})
		if changed != "abcd" || cursor != (element.InputCursor{X: 2, Y: 0}) {
			t.Fatalf("backspace merge = %q cursor %v, want abcd {2 0}", changed, cursor)
		}

		cursor = element.InputCursor{X: 2, Y: 0}
		changed = ""
		drawInputField(t, engine, element.Input{
			Value:    "ab\ncd",
			Focused:  true,
			Cursor:   &cursor,
			OnChange: func(v string) { changed = v },
			Style:    element.InputStyle{InputType: element.InputTypeMultiLine},
		})
		engine.dispatch(keyPress(input.KeyDelete, ""), Hooks{})
		if changed != "abcd" || cursor != (element.InputCursor{X: 2, Y: 0}) {
			t.Fatalf("delete merge = %q cursor %v, want abcd {2 0}", changed, cursor)
		}
	})
}

func TestInputCurPosHandler(t *testing.T) {
	var out strings.Builder
	cursor := element.InputCursor{X: 2, Y: 0}
	var changed string
	changes := 0
	var moved []element.InputCursor
	engine := inputEngine(&out, Config{})
	drawInputField(t, engine, element.Input{
		Value:   "abc",
		Focused: true,
		Cursor:  &cursor,
		Style: element.InputStyle{
			CurPosHandler: func(key input.Key, x, y int) (int, int, error) {
				if key.Code == input.KeyH {
					return 0, 0, nil
				}
				return x, y, errors.New("unhandled")
			},
		},
		OnChange: func(v string) {
			changed = v
			changes++
		},
		OnCursorChange: func(c element.InputCursor) { moved = append(moved, c) },
	})

	engine.dispatch(keyPress(input.KeyH, "h"), Hooks{})
	if cursor != (element.InputCursor{X: 0, Y: 0}) {
		t.Fatalf("cursor after handled key = %v, want {0 0}", cursor)
	}
	if changes != 0 {
		t.Fatalf("OnChange calls = %d, want 0 for a cursor move", changes)
	}
	if len(moved) != 1 || moved[0] != (element.InputCursor{X: 0, Y: 0}) {
		t.Fatalf("OnCursorChange = %v, want [{0 0}]", moved)
	}

	engine.dispatch(keyPress(input.KeyX, "x"), Hooks{})
	if changed != "xabc" || changes != 1 {
		t.Fatalf("fallback edit = %q calls %d, want xabc once", changed, changes)
	}
	if cursor != (element.InputCursor{X: 1, Y: 0}) {
		t.Fatalf("cursor after fallback = %v, want {1 0}", cursor)
	}

	t.Run("should_ignore_cur_pos_handler_without_a_tracked_cursor", func(t *testing.T) {
		var out strings.Builder
		calls := 0
		var changed string
		engine := inputEngine(&out, Config{})
		drawInputField(t, engine, element.Input{
			Value:   "ab",
			Focused: true,
			Style: element.InputStyle{CurPosHandler: func(input.Key, int, int) (int, int, error) {
				calls++
				return 0, 0, nil
			}},
			OnChange: func(v string) { changed = v },
		})

		engine.dispatch(keyPress(input.KeyX, "x"), Hooks{})
		if calls != 0 {
			t.Fatalf("CurPosHandler calls = %d, want 0 without a tracked cursor", calls)
		}
		if changed != "abx" {
			t.Fatalf("changed value = %q, want abx", changed)
		}
	})
}

// TestApplyFocusedInputTracksCaret pins the focus-tracking contract after the
// FocusedInput hook was removed: applyFocusedInput records the focused path,
// seeds the engine-owned caret, and reports no change to the caller.
func TestApplyFocusedInputTracksCaret(t *testing.T) {
	t.Run("tracks focus and seeds caret on focus", func(t *testing.T) {
		var out strings.Builder
		engine := inputEngine(&out, Config{})

		drawInputField(t, engine, element.Input{Value: "first", Focused: true})
		if changed := engine.applyFocusedInput(Hooks{}); changed {
			t.Fatalf("applyFocusedInput() = true, want false; the hook was removed")
		}
		if !engine.focusKnown || !engine.focusActive || !engine.defaultCursorActive {
			t.Fatalf("focus state = known %v active %v cursorActive %v, want all true",
				engine.focusKnown, engine.focusActive, engine.defaultCursorActive)
		}
		if engine.defaultCursorValue != "first" {
			t.Fatalf("defaultCursorValue = %q, want first", engine.defaultCursorValue)
		}
		if changed := engine.applyFocusedInput(Hooks{}); changed {
			t.Fatalf("unchanged focus: applyFocusedInput() = true, want false")
		}
	})

	t.Run("clears caret when focus is lost", func(t *testing.T) {
		var out strings.Builder
		engine := inputEngine(&out, Config{})

		drawInputField(t, engine, element.Input{Value: "first", Focused: true})
		engine.applyFocusedInput(Hooks{})
		drawInputField(t, engine, element.Input{Value: "first"})
		if changed := engine.applyFocusedInput(Hooks{}); changed {
			t.Fatalf("applyFocusedInput() = true, want false")
		}
		if engine.focusActive || engine.defaultCursorActive || engine.defaultCursorValue != "" {
			t.Fatalf("after blur: active %v cursorActive %v value %q, want false false empty",
				engine.focusActive, engine.defaultCursorActive, engine.defaultCursorValue)
		}
	})

	t.Run("moves focus between inputs", func(t *testing.T) {
		var out strings.Builder
		engine := inputEngine(&out, Config{})
		draw := func(firstFocused bool) {
			t.Helper()
			tree := element.Box{Children: []element.Element{
				element.Input{Value: "a", Focused: firstFocused},
				element.Input{Value: "b", Focused: !firstFocused},
			}}
			if err := engine.draw(func(Frame) element.Element { return tree }); err != nil {
				t.Fatalf("draw() error = %v", err)
			}
		}

		draw(true)
		engine.applyFocusedInput(Hooks{})
		firstPath := append([]int(nil), engine.focusPath...)
		if engine.defaultCursorValue != "a" {
			t.Fatalf("defaultCursorValue = %q, want a", engine.defaultCursorValue)
		}
		draw(false)
		engine.applyFocusedInput(Hooks{})
		if len(engine.focusPath) != len(firstPath) {
			t.Fatalf("focusPath = %v, want a switch to the sibling input", engine.focusPath)
		}
		same := true
		for i := range firstPath {
			if firstPath[i] != engine.focusPath[i] {
				same = false
			}
		}
		if same {
			t.Fatalf("focusPath %v did not change on switch", engine.focusPath)
		}
		if engine.defaultCursorValue != "b" {
			t.Fatalf("defaultCursorValue = %q, want b after switch", engine.defaultCursorValue)
		}
	})
}
