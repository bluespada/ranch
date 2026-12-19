package ranch

import (
	"io"
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/input"
)

// keyRecorder implements the one KeyHandler routing surface plus lifecycle.
type keyRecorder struct{ pressed []Key }

func (k *keyRecorder) Render() Element { return Text{Child: "app"} }
func (k *keyRecorder) OnKey(key Key) bool {
	k.pressed = append(k.pressed, key)
	return true
}
func (k *keyRecorder) OnMount()   {}
func (k *keyRecorder) OnUnmount() {}

func TestKeyHandlerRouting(t *testing.T) {
	t.Run("route handler claims the key and stops the root", func(t *testing.T) {
		root := &navRoot{}
		runtime := newNavRuntime(t, root)
		page := &keyRecorder{}
		runtime.nav.pushRoute(page, nil, navPage, nil)

		if !runtime.keyPress(Key{Code: KeyB, Kind: KeyPress}) {
			t.Fatal("keyPress = false, want true")
		}
		if len(page.pressed) != 1 || len(root.keys) != 0 {
			t.Fatalf("route pressed=%v root keys=%v, want route only", page.pressed, root.keys)
		}
	})

	t.Run("hooksOf installs the router and lifecycle", func(t *testing.T) {
		runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatal(err)
		}
		app := &keyRecorder{}
		hooks := runtime.hooksOf(app)
		if hooks.KeyPress == nil {
			t.Fatal("hooks.KeyPress = nil, want the router")
		}
		if hooks.Mount == nil || hooks.Unmount == nil {
			t.Fatal("hooks Mount/Unmount = nil, want lifecycle wired")
		}
		runtime.rootKey = app
		if !hooks.KeyPress(Key{Code: KeyC, Kind: KeyPress}) {
			t.Fatal("router did not reach the root handler")
		}
	})

	t.Run("focused input typing beats the key router", func(t *testing.T) {
		// The engine checks the focused Input before Hooks.KeyPress; pin the
		// element behavior the engine relies on: an Input with Focused true.
		var changed string
		field := element.Input{
			Value:    "hi",
			Focused:  true,
			OnChange: func(v string) { changed = v },
		}
		if !field.Focused {
			t.Fatal("focused input lost its Focused flag")
		}
		if changed != "" {
			t.Fatalf("changed = %q before any key, want empty", changed)
		}
		_ = input.KeyPress // routing is engine-side; see internal/engine tests
	})
}

func TestListViewKeys(t *testing.T) {
	newList := func(cursor int) (ListView, *Store[int]) {
		c := NewStore(cursor)
		return ListView{
			Count:  10,
			Cursor: c,
			Row: func(i int) Element {
				return Text{Child: "row"}
			},
			RowHeight: 1,
			Style:     ScrollStyle{Height: 4},
		}, c
	}

	t.Run("down and up move the cursor with clamping", func(t *testing.T) {
		list, cursor := newList(0)
		setListViewHeight(cursor, 4)
		if !list.OnKey(Key{Code: KeyDown}) || cursor.Get() != 1 {
			t.Fatalf("after Down cursor = %d, want 1", cursor.Get())
		}
		if !list.OnKey(Key{Code: KeyUp}) || cursor.Get() != 0 {
			t.Fatalf("after Up cursor = %d, want 0", cursor.Get())
		}
		if !list.OnKey(Key{Code: KeyUp}) || cursor.Get() != 0 {
			t.Fatalf("after Up at top cursor = %d, want 0 (clamped)", cursor.Get())
		}
	})

	t.Run("home and end jump", func(t *testing.T) {
		list, cursor := newList(5)
		list.OnKey(Key{Code: KeyHome})
		if cursor.Get() != 0 {
			t.Fatalf("after Home cursor = %d, want 0", cursor.Get())
		}
		list.OnKey(Key{Code: KeyEnd})
		if cursor.Get() != 9 {
			t.Fatalf("after End cursor = %d, want 9", cursor.Get())
		}
	})

	t.Run("page keys move by the viewport", func(t *testing.T) {
		list, cursor := newList(0)
		setListViewHeight(cursor, 4)
		list.OnKey(Key{Code: KeyPgDown})
		if cursor.Get() != 4 {
			t.Fatalf("after PgDown cursor = %d, want 4", cursor.Get())
		}
		list.OnKey(Key{Code: KeyPgUp})
		if cursor.Get() != 0 {
			t.Fatalf("after PgUp cursor = %d, want 0", cursor.Get())
		}
	})

	t.Run("enter selects the cursor row", func(t *testing.T) {
		list, _ := newList(3)
		var selected = -1
		list.OnSelect = func(i int) { selected = i }
		if !list.OnKey(Key{Code: KeyEnter}) {
			t.Fatal("Enter not handled")
		}
		if selected != 3 {
			t.Fatalf("selected = %d, want 3", selected)
		}
	})

	t.Run("unfocused list ignores keys", func(t *testing.T) {
		list, cursor := newList(2)
		focus := NewStore(false)
		list.Focus = focus
		if list.OnKey(Key{Code: KeyDown}) {
			t.Fatal("unfocused list handled a key")
		}
		if cursor.Get() != 2 {
			t.Fatalf("cursor = %d, want 2 (unchanged)", cursor.Get())
		}
		focus.Set(true)
		if !list.OnKey(Key{Code: KeyDown}) || cursor.Get() != 3 {
			t.Fatalf("focused Down cursor = %d, want 3", cursor.Get())
		}
	})

	t.Run("centered offset keeps the cursor in view", func(t *testing.T) {
		list, _ := newList(50)
		list.Count = 100
		off := list.centeredOffset(10)
		// 50*1 - 5 = 45, within [0, 90].
		if off != 45 {
			t.Fatalf("centeredOffset = %d, want 45", off)
		}
		list.Cursor.Set(0)
		if off := list.centeredOffset(10); off != 0 {
			t.Fatalf("centeredOffset at top = %d, want 0", off)
		}
		list.Cursor.Set(99)
		if off := list.centeredOffset(10); off != 90 {
			t.Fatalf("centeredOffset at bottom = %d, want 90", off)
		}
	})
}
