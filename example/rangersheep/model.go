package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/bluespada/ranch"
)

// entry is one item in a directory.
type entry struct {
	name string
	path string
	dir  bool
}

// AppState is the browser's own state. All fields rendered by Render are read
// through ranch.Use so frame skipping tracks selection and navigation.
type AppState struct {
	Path         string
	Selected     int
	Status       string
	ParentWidth  int
	CurrentWidth int
	// Listing increments when a worker publishes a new directory snapshot.
	// Render reads the snapshot directly, so this is the dependency that
	// makes frame skipping notice the swap.
	Listing int
}

// dirSnapshot is one immutable directory listing pair, swapped atomically after
// a worker finishes reading a directory so Render can read it without copying.
type dirSnapshot struct {
	parent  []entry
	entries []entry
}

// App is the browser component. The preview owns its own component and state.
type App struct {
	Store   *ranch.Store[AppState]
	Scroll  *ranch.Store[int]
	Preview *previewComponent
	// mu guards walkToken ordering between reload workers and publishing.
	mu        sync.Mutex
	walkToken uint64
	snapshot  atomic.Pointer[dirSnapshot]
	ctx       context.Context
	cancel    context.CancelFunc
}

// NewApp resolves and validates root, leaving the directory read to the worker
// started by OnMount.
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

	app := &App{
		Store: ranch.NewStore(AppState{
			Path:         abs,
			Status:       "loading…",
			ParentWidth:  22,
			CurrentWidth: 30,
		}),
		Scroll:  ranch.NewStore(0),
		Preview: preview,
	}
	return app, nil
}

// OnMount starts the initial directory read off the render goroutine.
func (app *App) OnMount() {
	app.ctx, app.cancel = context.WithCancel(context.Background())
	app.reload(app.Store.Get().Path, 0)
}

// OnUnmount invalidates any in-flight directory read and stops the preview.
func (app *App) OnUnmount() {
	if app.cancel != nil {
		app.cancel()
	}
	if app.Preview != nil {
		app.Preview.Close()
	}
	app.mu.Lock()
	app.walkToken++
	app.mu.Unlock()
}

// entriesSnapshot returns the latest published listing pair, or an empty one
// before the first reload finishes. The returned slices are immutable.
func (app *App) entriesSnapshot() *dirSnapshot {
	if snapshot := app.snapshot.Load(); snapshot != nil {
		return snapshot
	}
	return &dirSnapshot{}
}

// reload reads path on a worker goroutine and publishes it with the requested
// selection. A newer navigation bumps walkToken so an older read is dropped
// instead of replacing a fresher listing or selection.
func (app *App) reload(path string, selected int) {
	app.mu.Lock()
	app.walkToken++
	token := app.walkToken
	app.mu.Unlock()

	ranch.Go(func() {
		ctx := app.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		select {
		case <-ctx.Done():
			return
		default:
		}
		parent, entries, err := readDirectory(path)
		select {
		case <-ctx.Done():
			return
		default:
		}
		app.mu.Lock()
		if app.walkToken != token {
			app.mu.Unlock()
			return
		}
		if err != nil {
			app.Store.Update(func(state *AppState) {
				state.Status = "cannot read " + path + ": " + err.Error()
			})
			app.mu.Unlock()
			return
		}
		app.snapshot.Store(&dirSnapshot{parent: parent, entries: entries})
		selected = min(max(selected, 0), max(len(entries)-1, 0))
		app.Scroll.Set(0)
		app.Store.Update(func(state *AppState) {
			state.Path = path
			state.Selected = selected
			state.Status = fmt.Sprintf("%d items", len(entries))
			state.Listing++
		})
		if selected < len(entries) {
			item := entries[selected]
			app.Preview.load(previewJob{path: item.path, dir: item.dir})
		}
		app.mu.Unlock()
	})
}

// updateStatus publishes a short status message.
func (app *App) updateStatus(status string) {
	app.Store.Update(func(state *AppState) { state.Status = status })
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
	entries := app.entriesSnapshot().entries
	if index < 0 || index >= len(entries) {
		return
	}
	item := entries[index]
	app.Preview.load(previewJob{path: item.path, dir: item.dir})
}
