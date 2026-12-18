package main

import (
	"path/filepath"

	"github.com/bluespada/ranch"
)

// Keybinds implements ranch.KeyBinder.
func (app *App) Keybinds() []ranch.Keybind {
	return []ranch.Keybind{
		{Keys: []ranch.KeyCode{ranch.KeyK, ranch.KeyUp}, Handler: func() { app.move(-1) }},
		{Keys: []ranch.KeyCode{ranch.KeyJ, ranch.KeyDown}, Handler: func() { app.move(1) }},
		{Keys: []ranch.KeyCode{ranch.KeyL, ranch.KeyRight, ranch.KeyEnter}, Handler: app.open},
		{Keys: []ranch.KeyCode{ranch.KeyH, ranch.KeyLeft, ranch.KeyBackspace}, Handler: app.parentDir},
		{Key: ranch.KeyG, Handler: func() { app.jump(0) }},
		{Mods: ranch.ModShift, Key: ranch.KeyG, Handler: func() { app.jump(1 << 30) }},
		{Keys: []ranch.KeyCode{ranch.KeyQ, 'Q', ranch.KeyEsc}, Handler: ranch.Quit},
	}
}

// move changes the selected row and queues its preview.
func (app *App) move(delta int) {
	count := len(app.entriesSnapshot().entries)
	if count == 0 {
		return
	}
	selected := min(max(app.State.Selected+delta, 0), count-1)
	app.State.Update(func() {
		app.State.Selected = selected
		app.State.Preview = 0
	})
	app.requestPreview(selected)
}

// jump moves to the first or last entry.
func (app *App) jump(destination int) {
	count := len(app.entriesSnapshot().entries)
	if count == 0 {
		return
	}
	if destination > count {
		destination = count - 1
	}
	app.requestPreview(destination)
	app.State.Update(func() {
		app.State.Selected = destination
		app.State.Preview = 0
	})
}

// open enters the selected directory.
func (app *App) open() {
	entries := app.entriesSnapshot().entries
	index := app.State.Selected
	if index < 0 || index >= len(entries) || !entries[index].dir {
		return
	}
	app.reload(entries[index].path, 0)
}

// parentDir goes up one directory, keeping the row that was entered selected.
func (app *App) parentDir() {
	path := app.State.Path
	name := filepath.Base(path)
	parent := filepath.Dir(path)
	if parent == path {
		return
	}
	index := indexByName(app.entriesSnapshot().parent, name)
	app.reload(parent, index)
}

// indexByName finds name in a directory listing.
func indexByName(items []entry, name string) int {
	for i, item := range items {
		if item.name == name {
			return i
		}
	}
	return 0
}

// selectIndex selects a row from a click. Clicking an already selected row
// opens it when it is a directory.
func (app *App) selectIndex(index int) {
	entries := app.entriesSnapshot().entries
	selected := app.State.Selected
	isDir := index >= 0 && index < len(entries) && entries[index].dir

	if index == selected && isDir {
		app.open()
		return
	}
	app.State.Update(func() {
		app.State.Selected = index
		app.State.Preview = 0
	})
	app.requestPreview(index)
}

// Render implements ranch.Component. The three panes share the viewport height;
// the preview pane scrolls its content with the wheel.
func (app *App) Render() ranch.Element {
	path := ranch.UseState(&app.State.Path)
	selected := ranch.UseState(&app.State.Selected)
	status := ranch.UseState(&app.State.Status)
	_ = ranch.UseState(&app.State.Listing)
	window := ranch.TerminalSize()
	height := max(window.Height-4, 8)

	snapshot := app.entriesSnapshot()
	entries, parent := snapshot.entries, snapshot.parent

	// Keep the selected row in view by re-slicing the list around the cursor.
	visible := max(height-4, 1)
	first := 0
	if selected >= visible {
		first = min(selected-visible+1, max(len(entries)-visible, 0))
	}
	// The pane's inner rows fit height-2 after its border; children beyond that
	// are clipped by the box anyway, so only build the visible slice.
	paneRows := max(height-2, 1)
	parentName := filepath.Base(path)
	parentRows := make([]ranch.Element, 0, min(len(parent), paneRows))
	for i, item := range parent {
		if i >= paneRows {
			break
		}
		style := ranch.TextStyle{
			Dim:  true,
			Wrap: ranch.WrapStyle{Overflow: ranch.TextOverflowEllipsis},
		}
		if item.name == parentName {
			style.Reverse = true
			style.Dim = false
			style.Bold = true
			style.Color = ranch.ColorBrightCyan
		}
		parentRows = append(parentRows, ranch.Text{Style: style, Child: item.name})
	}

	limit := min(len(entries), first+paneRows)
	rows := make([]ranch.Element, 0, max(limit-first, 0))
	for i := first; i < limit; i++ {
		index := i
		name := entries[index].name
		isDir := entries[index].dir
		style := ranch.TextStyle{Wrap: ranch.WrapStyle{Overflow: ranch.TextOverflowEllipsis}}
		if index == selected {
			style.Reverse = true
			style.Bold = true
			if isDir {
				style.Color = ranch.ColorBrightCyan
			} else {
				style.Color = ranch.ColorBrightYellow
			}
		} else if isDir {
			style.Color = ranch.ColorBrightBlue
		} else {
			style.Color = ranch.ColorDefault
		}
		rows = append(rows, ranch.Text{
			Style:   style,
			Child:   name,
			OnClick: func() { app.selectIndex(index) },
		})
	}

	previewOffset := ranch.UseState(&app.State.Preview)
	preview := app.previewPane(previewOffset)
	header := ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Justify: ranch.JustifySpaceBetween},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: ranch.ColorBrightGreen},
				Child: "rangersheep",
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: path,
			},
		},
	}

	parentWidth := ranch.UseState(&app.State.ParentWidth)
	currentWidth := ranch.UseState(&app.State.CurrentWidth)
	frameWidth := max(window.Width-2, 12)
	parentWidth = min(max(parentWidth, 10), max(frameWidth-12, 10))
	currentWidth = min(max(currentWidth, 10), max(frameWidth-parentWidth-10, 10))
	previewWidth := max(frameWidth-parentWidth-currentWidth, 10)
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexCol,
			Padding: ranch.StylePadding{Top: 1, Right: 1, Bottom: 1, Left: 1},
		},
		Children: []ranch.Element{
			header,
			ranch.Box{
				Style: ranch.BoxStyle{
					Flex:   ranch.StyleFlexRow,
					Height: height,
				},
				Children: []ranch.Element{
					app.pane("parent", filepath.Dir(path), parentRows, parentWidth, height, func(delta ranch.Size) {
						app.State.Update(func() { app.State.ParentWidth += delta.Width })
					}),
					app.pane("current", filepath.Base(path), rows, currentWidth, height, func(delta ranch.Size) {
						app.State.Update(func() { app.State.CurrentWidth += delta.Width })
					}),
					app.previewBox(preview, height, previewWidth),
				},
			},
			ranch.Text{
				Style: ranch.TextStyle{Dim: true, Wrap: ranch.WrapStyle{Overflow: ranch.TextOverflowEllipsis}},
				Child: status + " · j/k select · enter opens · h back · wheel scrolls · q quits",
			},
		},
	}
}

// pane builds one directory pane. Its right border is the resize handle, so
// the visible line is the grab target and hover shows the ew-resize cursor.
func (app *App) pane(title, path string, rows []ranch.Element, width, height int, onResize func(ranch.Size)) ranch.Element {
	return ranch.Box{
		Style: ranch.BoxStyle{
			Width:  width,
			Height: height,
			Border: ranch.BorderOutline{
				BorderLabel:    title,
				BorderLabelGap: 1,
			},
			Color: ranch.ColorBrightBlack,
		},
		Resize:   ranch.ResizeRight,
		OnResize: onResize,
		Children: []ranch.Element{
			ranch.Box{
				Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol},
				Children: rows,
			},
		},
	}
}

// previewBox frames the preview pane. It has no fixed width, so the row gives
// it all the columns left after the two resizable directory panes.
func (app *App) previewBox(child ranch.Element, height, width int) ranch.Element {
	return ranch.Box{
		Style: ranch.BoxStyle{
			Width:  width,
			Height: height,
			Border: ranch.BorderOutline{
				BorderLabel:    "preview",
				BorderLabelGap: 1,
			},
			Color: ranch.ColorBrightBlack,
		},
		Children: []ranch.Element{child},
	}
}

// previewPane wraps the preview component's page in a scroll view. The page
// reads the component's own state inside the frame, so worker results wake the
// preview without blocking the browser's Render.
func (app *App) previewPane(offset int) ranch.Element {
	return ranch.ScrollView{
		Style: ranch.ScrollStyle{
			ScrollBar:      ranch.ScrollBarThin,
			ScrollBarColor: ranch.ColorBrightCyan,
		},
		Offset: max(offset, 0),
		Child: ranch.Box{
			Style: ranch.BoxStyle{
				Flex:  ranch.StyleFlexCol,
				Width: max(ranch.ElementSize().Width-2, 1),
			},
			Children: []ranch.Element{app.Preview.Scope()},
		},
		OnScroll: func(delta int) { app.scrollPreview(delta) },
	}
}

// scrollPreview keeps the wheel offset in state so Render records it and the
// engine can skip frames where the offset did not change.
func (app *App) scrollPreview(delta int) {
	app.State.Update(func() {
		app.State.Preview = max(app.State.Preview+delta, 0)
	})
}
