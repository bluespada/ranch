package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/bluespada/ranch"
)

// entry is one item in a directory.
type entry struct {
	name string
	path string
	dir  bool
}

// AppState is the browser's own state. All fields rendered by Render are read
// through UseState so frame skipping tracks selection and navigation.
type AppState struct {
	ranch.State
	Path         string
	Selected     int
	Status       string
	Preview      int
	ParentWidth  int
	CurrentWidth int
}

// App is the browser component. The preview owns its own component and state.
type App struct {
	ranch.StateSet
	State     AppState
	Preview   *previewComponent
	mu        sync.Mutex
	entries   []entry
	parent    []entry
	walkToken uint64
}

// NewApp creates the browser and starts its preview worker. The directory is
// read before the first frame; later navigation reads only the filesystem and
// queues state updates.
func NewApp(root string, preview *previewComponent) (*App, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		abs = filepath.Dir(abs)
	}

	app := &App{Preview: preview}
	app.Use(&app.State)
	app.State.Path = abs
	app.State.ParentWidth = 22
	app.State.CurrentWidth = 30
	app.reload(abs, 0)
	return app, nil
}

// reload reads path and publishes it with the requested selection. The entries
// are kept outside state: they are rebuilt on navigation, while the state fields
// are the values Render records for frame skipping.
func (app *App) reload(path string, selected int) {
	parent, entries, err := readDirectory(path)
	if err != nil {
		app.updateStatus("cannot read " + path + ": " + err.Error())
		return
	}

	app.mu.Lock()
	app.parent = parent
	app.entries = entries
	app.walkToken++
	app.mu.Unlock()

	selected = min(max(selected, 0), max(len(entries)-1, 0))
	app.State.Update(func() {
		app.State.Path = path
		app.State.Selected = selected
		app.State.Status = fmt.Sprintf("%d items", len(entries))
		app.State.Preview = 0
	})
	app.requestPreview(selected)
}

// ApplyStateUpdates applies the preview component's queued results on the
// render goroutine. The preview state is bound to the runtime by main.
func (app *App) ApplyStateUpdates() {
	app.Preview.Apply()
}

// updateStatus publishes a short status message.
func (app *App) updateStatus(status string) {
	app.State.Update(func() { app.State.Status = status })
}

// readDirectory returns the entries of path and the entries of its parent. The
// parent pane shows where the current directory sits.
func readDirectory(path string) (parent, entries []entry, err error) {
	descriptor, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	names, err := descriptor.Readdirnames(-1)
	closeErr := descriptor.Close()
	if err != nil {
		return nil, nil, err
	}
	if closeErr != nil {
		return nil, nil, closeErr
	}
	slices.Sort(names)

	for _, name := range names {
		full := filepath.Join(path, name)
		info, statErr := os.Stat(full)
		if statErr != nil {
			continue
		}
		entries = append(entries, entry{name: name, path: full, dir: info.IsDir()})
	}

	parentPath := filepath.Dir(path)
	if parentPath == path {
		return parent, entries, nil
	}
	descriptor, err = os.Open(parentPath)
	if err != nil {
		return nil, entries, nil
	}
	parentNames, err := descriptor.Readdirnames(-1)
	_ = descriptor.Close()
	if err != nil {
		return nil, entries, nil
	}
	slices.Sort(parentNames)
	for _, name := range parentNames {
		parent = append(parent, entry{
			name: name,
			path: filepath.Join(parentPath, name),
			dir:  true,
		})
	}
	return parent, entries, nil
}

// requestPreview sends the selected entry to the preview component. The worker
// decodes it independently and only queues a state update when it finishes.
func (app *App) requestPreview(index int) {
	app.mu.Lock()
	if index < 0 || index >= len(app.entries) {
		app.mu.Unlock()
		return
	}
	item := app.entries[index]
	app.mu.Unlock()
	app.Preview.load(previewJob{path: item.path, dir: item.dir})
}
