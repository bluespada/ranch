package ranch

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch/pkg/element"
)

func TestScrollViewRootWrapper(t *testing.T) {
	t.Run("offset is clamped at paint and written back", func(t *testing.T) {
		offset := NewStore(999)
		view := ScrollView{
			Style:  ScrollStyle{Width: 10, Height: 3},
			Offset: offset,
			Child:  Column(Text{Child: "a"}, Text{Child: "b"}, Text{Child: "c"}, Text{Child: "d"}, Text{Child: "e"}),
		}
		lines := paintLines(t, view, 10, 3)
		if offset.Get() != 2 {
			t.Fatalf("offset = %d, want clamped to 2", offset.Get())
		}
		if strings.TrimSpace(lines[0]) != "c" {
			t.Fatalf("first line = %q, want c", lines[0])
		}
	})

	t.Run("nil offset store is safe", func(t *testing.T) {
		view := ScrollView{Style: ScrollStyle{Width: 5, Height: 2}, Child: Text{Child: "x"}}
		if got := view.ScrollOffsetValue(); got != 0 {
			t.Fatalf("ScrollOffsetValue with nil Offset = %d, want 0", got)
		}
		view.ScrollOffsetSet(3) // must not panic
		if _, ok := any(view).(element.Scrollable); !ok {
			t.Fatal("root ScrollView does not implement element.Scrollable")
		}
		if _, ok := any(view).(element.ScrollBarDraggable); !ok {
			t.Fatal("root ScrollView does not implement element.ScrollBarDraggable")
		}
	})

	t.Run("content extent measures the child", func(t *testing.T) {
		view := ScrollView{Child: Column(Text{Child: "a"}, Text{Child: "b"}, Text{Child: "c"})}
		if got := view.ContentExtent(10, Env{}); got != 3 {
			t.Fatalf("ContentExtent = %d, want 3", got)
		}
	})

	t.Run("physics never pins the offset", func(t *testing.T) {
		offset := NewStore(2)
		view := ScrollView{
			Style:  ScrollStyle{Width: 10, Height: 3, Physics: ScrollNever},
			Offset: offset,
			Child:  Column(Text{Child: "a"}, Text{Child: "b"}, Text{Child: "c"}, Text{Child: "d"}),
		}
		lines := paintLines(t, view, 10, 3)
		if offset.Get() != 0 {
			t.Fatalf("offset = %d, want 0 under ScrollNever", offset.Get())
		}
		if strings.TrimSpace(lines[0]) != "a" {
			t.Fatalf("first line = %q, want a", lines[0])
		}
	})
}

func TestListViewRoot(t *testing.T) {
	t.Run("Row runs only near the viewport", func(t *testing.T) {
		var built []int
		offset := NewStore(20)
		view := ListView{
			Count:     100,
			RowHeight: 1,
			Offset:    offset,
			Style:     ScrollStyle{Height: 4},
			Row: func(i int) Element {
				built = append(built, i)
				return Text{Child: fmt.Sprintf("row%02d", i)}
			},
		}
		lines := paintLines(t, view, 10, 4)
		if len(built) == 0 || len(built) > 7 {
			t.Fatalf("built %d rows %v, want only near-viewport rows", len(built), built)
		}
		for _, i := range built {
			if i < 19 || i > 25 {
				t.Fatalf("built row %d far from offset 20", i)
			}
		}
		if !strings.Contains(strings.Join(lines, "\n"), "row20") {
			t.Fatalf("lines = %v, want row20 visible", lines)
		}
	})

	t.Run("cursor is clamped to the row count", func(t *testing.T) {
		cursor := NewStore(999)
		view := ListView{Count: 5, Cursor: cursor, RowHeight: 1, Row: func(int) Element { return Text{Child: "r"} }}
		view.clamp()
		if cursor.Get() != 4 {
			t.Fatalf("cursor = %d, want clamped to 4", cursor.Get())
		}
		empty := ListView{Count: 0, Cursor: cursor}
		empty.clamp()
		if cursor.Get() != 0 {
			t.Fatalf("cursor with no rows = %d, want 0", cursor.Get())
		}
	})

	t.Run("Limit keeps only the tail rows with OrderDesc", func(t *testing.T) {
		var built []int
		offset := NewStore(0)
		view := ListView{
			Count: 100, Limit: 3, Order: OrderDesc, RowHeight: 1, Offset: offset,
			Style: ScrollStyle{Height: 3},
			Row: func(i int) Element {
				built = append(built, i)
				return Text{Child: fmt.Sprintf("row%03d", i)}
			},
		}
		lines := paintLines(t, view, 10, 3)
		if len(built) == 0 {
			t.Fatal("built no rows")
		}
		for _, i := range built {
			if i < 97 {
				t.Fatalf("built row %d, want only the last three rows", i)
			}
		}
		joined := strings.Join(lines, "\n")
		if !strings.Contains(joined, "row097") || !strings.Contains(joined, "row099") {
			t.Fatalf("lines = %v, want the tail rows", lines)
		}
	})

	t.Run("OrderDesc keeps the tail rows under MaxHeight", func(t *testing.T) {
		var built []int
		offset := NewStore(0)
		view := ListView{
			Count: 500, MaxHeight: 4, Order: OrderDesc, RowHeight: 1, Offset: offset,
			Style: ScrollStyle{Height: 4},
			Row: func(i int) Element {
				built = append(built, i)
				return Text{Child: fmt.Sprintf("row%03d", i)}
			},
		}
		lines := paintLines(t, view, 10, 4)
		if len(built) == 0 || len(built) > 12 {
			t.Fatalf("built %d rows, want only the bounded tail window", len(built))
		}
		for _, i := range built {
			if i < 496 {
				t.Fatalf("built row %d, want only rows 496..499", i)
			}
		}
		if !strings.Contains(strings.Join(lines, "\n"), "row499") {
			t.Fatalf("lines = %v, want the newest row", lines)
		}
	})

	t.Run("OrderAsc keeps the head rows under MaxHeight", func(t *testing.T) {
		var built []int
		offset := NewStore(0)
		view := ListView{
			Count: 500, MaxHeight: 4, RowHeight: 1, Offset: offset,
			Style: ScrollStyle{Height: 4},
			Row: func(i int) Element {
				built = append(built, i)
				return Text{Child: fmt.Sprintf("row%03d", i)}
			},
		}
		lines := paintLines(t, view, 10, 4)
		for _, i := range built {
			if i > 3 {
				t.Fatalf("built row %d, want only rows 0..3", i)
			}
		}
		if !strings.Contains(strings.Join(lines, "\n"), "row000") {
			t.Fatalf("lines = %v, want the first row", lines)
		}
	})

	t.Run("Limit keeps the first rows with OrderAsc", func(t *testing.T) {
		var built []int
		offset := NewStore(0)
		view := ListView{
			Count: 100, Limit: 2, RowHeight: 1, Offset: offset,
			Style: ScrollStyle{Height: 2},
			Row: func(i int) Element {
				built = append(built, i)
				return Text{Child: fmt.Sprintf("row%03d", i)}
			},
		}
		lines := paintLines(t, view, 10, 2)
		for _, i := range built {
			if i > 1 {
				t.Fatalf("built row %d, want only the first two rows", i)
			}
		}
		if !strings.Contains(strings.Join(lines, "\n"), "row000") {
			t.Fatalf("lines = %v, want the head rows", lines)
		}
	})

	t.Run("center-cursor paint recenters the offset", func(t *testing.T) {
		offset := NewStore(0)
		cursor := NewStore(50)
		view := ListView{
			Count: 100, RowHeight: 1, Offset: offset, Cursor: cursor,
			CenterCursor: true,
			Style:        ScrollStyle{Height: 10},
			Row:          func(i int) Element { return Text{Child: fmt.Sprintf("r%02d", i)} },
		}
		lines := paintLines(t, view, 10, 10)
		if offset.Get() != 45 {
			t.Fatalf("offset = %d, want 45 (cursor centered in 10)", offset.Get())
		}
		if !strings.Contains(strings.Join(lines, "\n"), "r50") {
			t.Fatalf("lines = %v, want the cursor row visible", lines)
		}
	})
}

// TestScrollStyleHideAfterUnit notes the hide predicate itself is unexported
// on element.ScrollStyle; the observable behavior (bar disappears after
// inactivity) is covered end-to-end in internal/engine's HideAfter test.
func TestScrollStyleHideAfterUnit(t *testing.T) {
	style := ScrollStyle{HideAfter: time.Second}
	if style.HideAfter != time.Second {
		t.Fatalf("HideAfter = %v, want 1s", style.HideAfter)
	}
	zero := ScrollStyle{}
	if zero.HideAfter != 0 {
		t.Fatalf("zero HideAfter = %v, want 0 (never hides)", zero.HideAfter)
	}
}

func TestTableVirtualRows(t *testing.T) {
	t.Run("only the visible window is painted at the offset", func(t *testing.T) {
		offset := NewStore(10)
		table := Table[int]{
			Columns: []element.Column[int]{{
				Title: "N",
				Width: 4,
				Cell: func(row int, index int) Element {
					return Text{Child: fmt.Sprint(row)}
				},
			}},
			Rows:   makeRange(100),
			Height: 8,
			Scroll: ScrollStyle{Height: 4},
			Offset: offset,
		}
		lines := paintLines(t, table, 12, 8)
		joined := strings.Join(lines, "\n")
		if !strings.Contains(joined, "10") {
			t.Fatalf("table paint = %q, want row 10 visible at offset 10", joined)
		}
		if strings.Contains(joined, "99") {
			t.Fatalf("table paint = %q, want far rows outside the viewport", joined)
		}
		if offset.Get() != 10 {
			t.Fatalf("offset = %d, want 10 retained after paint", offset.Get())
		}
	})

	t.Run("alias measure still works", func(t *testing.T) {
		type row struct{ name string }
		table := Table[row]{
			Columns: []element.Column[row]{{
				Title: "NAME",
				Width: 4,
				Cell:  func(r row, _ int) Element { return Text{Child: r.name} },
			}},
			Rows:  []row{{name: "ab"}},
			Style: TableStyle{Padding: -1},
		}
		got := table.Measure(Constraints{MaxWidth: 20})
		if got.Width != 4 || got.Height != 2 {
			t.Fatalf("Measure() = %v, want {4 2}", got)
		}
	})
}

func makeRange(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}
