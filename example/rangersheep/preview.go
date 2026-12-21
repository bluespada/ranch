package main

import (
	"context"
	"image"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/element"
)

// previewJob is one load request. dir skips decoding for directories.
type previewJob struct {
	path string
	dir  bool
}

// previewDebounce is how long the selection must rest before a decode starts.
// Cursor movement inside this window skips the preview entirely, so files the
// user only passes through are never decoded.
const previewDebounce = 80 * time.Millisecond

// previewState is owned by the preview component.
type previewState struct {
	Path    string
	Result  previewResult
	Pending bool
}

// previewImageSource adapts a decoded image to ranch.ImageSource. A pointer to
// it gives the kitty cache a stable identity across frames.
type previewImageSource struct {
	picture image.Image
}

func (source *previewImageSource) Resolve() (image.Image, error) {
	return source.picture, nil
}

// previewComponent owns the preview state and its decode. Loads are debounced
// and generation-stamped, so a superseded decode never reaches the renderer.
type previewComponent struct {
	store  *ranch.Store[previewState]
	seq    atomic.Uint64
	mu     sync.Mutex
	timer  *time.Timer
	ctx    context.Context
	cancel context.CancelFunc
	closed bool
}

func newPreviewComponent() *previewComponent {
	ctx, cancel := context.WithCancel(context.Background())
	return &previewComponent{store: ranch.NewStore(previewState{}), ctx: ctx, cancel: cancel}
}

// Close stops any pending debounce timer and invalidates in-flight decodes.
func (p *previewComponent) Close() {
	p.mu.Lock()
	p.closed = true
	if p.timer != nil {
		p.timer.Stop()
	}
	p.mu.Unlock()
	p.cancel()
	p.seq.Add(1)
}

// load records the newest request, shows the placeholder, and restarts the
// debounce timer.
func (p *previewComponent) load(request previewJob) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	seq := p.seq.Add(1)
	if p.timer != nil {
		p.timer.Stop()
	}
	p.timer = time.AfterFunc(previewDebounce, func() { p.start(seq, request) })
	p.mu.Unlock()
	p.store.Update(func(state *previewState) {
		state.Path = request.path
		state.Result = previewResult{}
		state.Pending = true
	})
}

// start launches one decode unless a newer request already superseded it.
func (p *previewComponent) start(seq uint64, request previewJob) {
	if seq != p.seq.Load() || p.ctx.Err() != nil {
		return
	}
	ranch.Go(func() { p.make(seq, request) })
}

// make does the slow read or decode and drops stale results.
func (p *previewComponent) make(seq uint64, job previewJob) {
	select {
	case <-p.ctx.Done():
		return
	default:
	}
	result := loadPreview(job.path, job.dir)
	if seq != p.seq.Load() || p.ctx.Err() != nil {
		return
	}
	p.store.Update(func(state *previewState) {
		if seq != p.seq.Load() {
			return
		}
		state.Path = job.path
		state.Result = result
		state.Pending = false
	})
}

// Render implements ranch.Component and rebuilds only the preview.
func (p *previewComponent) Render() ranch.Element {
	result := ranch.Use(p.store, func(state *previewState) previewResult { return state.Result })
	pending := ranch.Use(p.store, func(state *previewState) bool { return state.Pending })
	return p.view(result, pending)
}

func (p *previewComponent) view(result previewResult, pending bool) ranch.Element {
	if pending {
		return ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "loading preview..."}
	}
	if result.Failure != "" {
		return ranch.Text{Style: ranch.TextStyle{Color: ranch.ColorRed}, Child: result.Failure}
	}
	if result.Source != nil {
		return ranch.Image{
			Source: result.Source,
			Height: 20,
			Style:  ranch.ImageStyle{Alignment: element.AlignmentCenter | element.AlignmentMiddle},
		}
	}
	if result.Text == "" {
		return ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "(no preview)"}
	}
	return ranch.Text{Child: result.Text}
}
