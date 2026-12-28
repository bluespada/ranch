// Command todo-kanban is a three-column kanban board built on the high-level
// drag API: ranch.Draggable cards and ranch.DropZone columns.
//
// Drag a card to another column or slot to move it. Click a card to move it to
// the next column, n adds a card to Todo, and q, Q, or Esc quits.
package main

import (
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

// Card is one task on the board.
type Card struct {
	ID    string
	Title string
}

// Column is one board column with its cards in display order.
type Column struct {
	Title string
	Cards []Card
}

// State is the board state.
type State struct {
	Columns []Column
	NextID  int
	// SplitLeft and SplitRight remember the two divider positions. Zero uses an
	// even split of the current width.
	SplitLeft  int
	SplitRight int
}

// App is the application component.
type App struct {
	Store *ranch.Store[State]
}

// NewApp returns the board with a few seed cards.
func NewApp() *App {
	return &App{Store: ranch.NewStore(State{
		NextID: 7,
		Columns: []Column{
			{Title: "Todo", Cards: []Card{
				{ID: "c1", Title: "write the drag test"},
				{ID: "c2", Title: "try the kanban example"},
				{ID: "c3", Title: "add a card"},
			}},
			{Title: "Doing", Cards: []Card{
				{ID: "c4", Title: "wire drop zones"},
				{ID: "c5", Title: "style the board"},
			}},
			{Title: "Done", Cards: []Card{
				{ID: "c6", Title: "drag regions"},
			}},
		},
	})}
}

// OnKey implements ranch.KeyHandler.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Kind == ranch.KeyRelease || key.Mods != 0 {
		return false
	}
	switch key.Code {
	case 'n', 'N':
		app.addCard()
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

// addCard appends a new card to the Todo column.
func (app *App) addCard() {
	app.Store.Update(func(s *State) {
		id := fmt.Sprintf("c%d", s.NextID)
		s.NextID++
		s.Columns[0].Cards = append(s.Columns[0].Cards, Card{ID: id, Title: "new task " + id})
	})
}

// advance moves a clicked card to the next column.
func (app *App) advance(id string) {
	state := app.Store.Get()
	for ci, column := range state.Columns {
		for _, card := range column.Cards {
			if card.ID != id {
				continue
			}
			target := state.Columns[(ci+1)%len(state.Columns)].Title
			app.moveCard(id, target, len(state.Columns[(ci+1)%len(state.Columns)].Cards))
			return
		}
	}
}

// moveCard removes the card from its column and inserts it into the target
// column at index.
func (app *App) moveCard(id, target string, index int) {
	app.Store.Update(func(s *State) {
		card := Card{}
		fromColumn, fromIndex := -1, -1
		for ci := range s.Columns {
			for i, candidate := range s.Columns[ci].Cards {
				if candidate.ID != id {
					continue
				}
				card = candidate
				fromColumn, fromIndex = ci, i
				s.Columns[ci].Cards = append(s.Columns[ci].Cards[:i], s.Columns[ci].Cards[i+1:]...)
				break
			}
			if fromColumn >= 0 {
				break
			}
		}
		if fromColumn < 0 {
			return
		}
		for ci := range s.Columns {
			if s.Columns[ci].Title != target {
				continue
			}
			if ci == fromColumn && index > fromIndex {
				index--
			}
			index = min(max(index, 0), len(s.Columns[ci].Cards))
			cards := s.Columns[ci].Cards
			cards = append(cards, Card{})
			copy(cards[index+1:], cards[index:])
			cards[index] = card
			s.Columns[ci].Cards = cards
			return
		}
	})
}

// Board colors are explicit truecolor values so the board keeps its contrast
// regardless of the terminal's 16-color theme.
var (
	columnBackground = ranch.RGB(0x24, 0x26, 0x3a)
	columnActive     = ranch.RGB(0x2e, 0x32, 0x4a)
	cardBackground   = ranch.RGB(0x32, 0x36, 0x50)
	cardActive       = ranch.RGB(0x3d, 0x42, 0x63)
	cardText         = ranch.RGB(0xe6, 0xe9, 0xf0)
	mutedText        = ranch.RGB(0x8b, 0x91, 0xb2)
	inkText          = ranch.RGB(0x1a, 0x1b, 0x26)
)

// columnAccent picks the accent color of a column by its position.
func columnAccent(index int) ranch.Color {
	switch index % 3 {
	case 0:
		return ranch.RGB(0x7d, 0xc9, 0xff)
	case 1:
		return ranch.RGB(0xff, 0xc8, 0x7a)
	default:
		return ranch.RGB(0x9a, 0xe6, 0x8a)
	}
}

// card renders one draggable card. A card is a rounded three-row box: the
// border carries the column accent and the body sits on a panel lighter than
// the column behind it. The dragged card brightens.
func (app *App) card(c Card, accent ranch.Color, dragging bool) ranch.Element {
	background := cardBackground
	border := accent
	text := ranch.TextStyle{Color: cardText}
	if dragging {
		background = cardActive
		border = cardText
		text.Bold = true
	}
	return ranch.Draggable{
		Item:    ranch.DragItem{Kind: "card", ID: c.ID},
		OnClick: func() { app.advance(c.ID) },
		Child: ranch.Box{
			Style: ranch.BoxStyle{
				Flex:       ranch.StyleFlexCol,
				Padding:    ranch.Padding{Left: 1, Right: 1},
				Border:     ranch.BorderOutline{Variant: ranch.BorderVariantRounded},
				Color:      border,
				Background: background,
			},
			Children: []ranch.Element{ranch.Text{Style: text, Child: c.Title}},
		},
	}
}

// column renders one column as a drop zone. The header is a colored badge when
// the column is the active drop target, and an empty column invites a drop.
func (app *App) column(index int, column Column, active string) ranch.Element {
	accent := columnAccent(index)
	isActive := active == column.Title
	background := columnBackground
	if isActive {
		background = columnActive
	}
	titleStyle := ranch.TextStyle{Bold: true, Color: accent, Background: background}
	countStyle := ranch.TextStyle{Color: mutedText, Background: background}
	if isActive {
		titleStyle = ranch.TextStyle{Bold: true, Color: inkText, Background: accent}
		countStyle = ranch.TextStyle{Bold: true, Color: inkText, Background: accent}
	}
	header := ranch.Spans{Lines: [][]ranch.Span{{
		{Text: column.Title, Style: titleStyle},
		{Text: "  " + fmt.Sprint(len(column.Cards)), Style: countStyle},
	}}}
	children := []ranch.Element{header}
	if len(column.Cards) == 0 {
		children = append(children, ranch.Text{
			Style: ranch.TextStyle{Color: mutedText, Background: background},
			Child: "drop a card here",
		})
	}
	drag := ranch.ActiveDrag()
	for _, card := range column.Cards {
		dragging := drag.Active && drag.Item.ID == card.ID
		children = append(children, app.card(card, accent, dragging))
	}
	// The column background is a Draw fill rather than BoxStyle.Background:
	// a Box Background installs a painter overlay that would override the
	// background of every card inside the column.
	box := ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Grow:    1,
			Shrink:  1,
			Gap:     1,
			Padding: ranch.Padding{Left: 1, Right: 1, Top: 1, Bottom: 1},
		},
		Draw: func(p *ranch.Painter, _ ranch.Rect) {
			p.Fill(ranch.Rect{Width: p.Size().Width, Height: p.Size().Height}, ' ', ranch.Style{Bg: background})
		},
		Children: children,
	}
	return ranch.DropZone{
		ID:      column.Title,
		Accepts: func(item ranch.DragItem) bool { return item.Kind == "card" },
		Index: func(p ranch.Point, size ranch.Size) int {
			// Padding takes row 0, the header sits on row 1, then a one-row gap.
			// Each card is three rows with a one-row gap after it.
			for i := range column.Cards {
				start := 3 + i*4
				if p.Y < start+2 {
					return i
				}
			}
			return len(column.Cards)
		},
		OnDrop: func(item ranch.DragItem, at int) {
			app.moveCard(item.ID, column.Title, at)
		},
		Child: box,
	}
}

// keyHint builds one footer hint with a colored key and a muted label.
func keyHint(key, label string) []ranch.Span {
	return []ranch.Span{
		{Text: key, Style: ranch.TextStyle{Bold: true, Color: columnAccent(0)}},
		{Text: " " + label + "   ", Style: ranch.TextStyle{Color: mutedText}},
	}
}

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	state := ranch.Use(app.Store, func(s *State) State { return *s })
	drag := ranch.ActiveDrag()
	active := ""
	if drag.Active && drag.HasTarget {
		active = drag.TargetID
	}
	size := ranch.TerminalSize()
	width := max(size.Width, 3*16+2)
	minColumn := 16
	left := state.SplitLeft
	if left < minColumn {
		left = max((width-2)/3, minColumn)
	}
	right := state.SplitRight
	if right < minColumn {
		right = max((width-left-2)/2, minColumn)
	}
	columns := make([]ranch.Element, len(state.Columns))
	for i, column := range state.Columns {
		columns[i] = app.column(i, column, active)
	}
	inner := ranch.Split{
		Axis:   ranch.SplitHorizontal,
		First:  columns[1],
		Second: columns[2],
		Size:   right,
		Min:    minColumn,
		Max:    max(width-left-minColumn-2, minColumn),
		OnResize: func(size int) {
			app.Store.Update(func(s *State) { s.SplitRight = size })
		},
	}
	board := ranch.Split{
		Axis:   ranch.SplitHorizontal,
		First:  columns[0],
		Second: inner,
		Size:   left,
		Min:    minColumn,
		Max:    max(width-2*minColumn-2, minColumn),
		OnResize: func(size int) {
			app.Store.Update(func(s *State) { s.SplitLeft = size })
		},
	}
	cards := 0
	for _, column := range state.Columns {
		cards += len(column.Cards)
	}
	title := ranch.Spans{Lines: [][]ranch.Span{{
		{Text: "kanban", Style: ranch.TextStyle{Bold: true, Color: cardText}},
		{Text: fmt.Sprintf("  %d cards in %d columns", cards, len(state.Columns)), Style: ranch.TextStyle{Color: mutedText}},
	}}}
	header := ranch.Box{
		Style:    ranch.BoxStyle{Height: 1, Padding: ranch.Padding{Left: 1, Right: 1}},
		Children: []ranch.Element{title},
	}
	hints := append([]ranch.Span{}, keyHint("drag", "move")...)
	hints = append(hints, keyHint("click", "advance")...)
	hints = append(hints, keyHint("n", "add card")...)
	hints = append(hints, keyHint("q", "quit")...)
	footer := ranch.Box{
		Style:    ranch.BoxStyle{Height: 1, Padding: ranch.Padding{Left: 1, Right: 1}},
		Children: []ranch.Element{ranch.Spans{Lines: [][]ranch.Span{hints}}},
	}
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:   ranch.StyleFlexCol,
			Width:  size.Width,
			Height: size.Height,
		},
		Children: []ranch.Element{header, board, footer},
	}
}

func main() {
	render, err := ranch.New(ranch.Options{ScreenMode: ranch.AltRenderer, MaxFPS: 30})
	if err != nil {
		fmt.Fprintln(os.Stderr, "todo-kanban:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()
	if err := render.Render(NewApp()); err != nil {
		fmt.Fprintln(os.Stderr, "todo-kanban:", err)
		os.Exit(1)
	}
}
