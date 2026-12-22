package main

import (
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/rentest"
)

func TestKanbanBoard(t *testing.T) {
	t.Run("should_drag_a_card_from_todo_to_doing", func(t *testing.T) {
		app := NewApp()
		h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 24})
		defer h.Close()
		if !h.WaitText("write the drag test") {
			t.Fatalf("seed card missing:\n%s", h.Text())
		}

		h.Drag(rentest.Point{X: 10, Y: 5}, rentest.Point{X: 50, Y: 12})

		if !h.WaitFor(func() bool {
			state := app.Store.Get()
			return len(state.Columns[0].Cards) == 2 && len(state.Columns[1].Cards) == 3
		}) {
			t.Fatalf("card did not move to Doing: %+v\n%s", app.Store.Get(), h.Text())
		}
	})

	t.Run("should_click_a_card_to_advance_it", func(t *testing.T) {
		app := NewApp()
		h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 24})
		defer h.Close()
		if !h.WaitText("write the drag test") {
			t.Fatalf("seed card missing:\n%s", h.Text())
		}

		h.Click(10, 5)

		if !h.WaitFor(func() bool {
			state := app.Store.Get()
			return len(state.Columns[1].Cards) == 3
		}) {
			t.Fatalf("click did not advance the card:\n%s", h.Text())
		}
	})

	t.Run("should_add_a_card_with_n", func(t *testing.T) {
		app := NewApp()
		h := rentest.Render(t, app, rentest.Size{Width: 100, Height: 24})
		defer h.Close()
		if !h.WaitText("write the drag test") {
			t.Fatalf("seed card missing:\n%s", h.Text())
		}

		h.Key(ranch.KeyN)

		if !h.WaitFor(func() bool {
			return len(app.Store.Get().Columns[0].Cards) == 4
		}) {
			t.Fatalf("n did not add a card:\n%s", h.Text())
		}
	})
}
