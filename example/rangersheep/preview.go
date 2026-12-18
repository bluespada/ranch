package main

import (
	"image"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bluespada/ranch"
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

// previewState is owned by the preview component. Result is a versioned field
// because a decoded image source holds an interface and unexported fields that
// UseState cannot snapshot, so reading it there would be volatile.
type previewState struct {
	ranch.State
	Path    string
	Result  ranch.Field[previewResult]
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

// previewComponent owns the preview state and its decode. It is separate from
// the browser: a heavy load only updates this component's state and does not
// make the browser's Render wait on a shared store.
//
// Loads are debounced and generation-stamped. Each load bumps the generation
// and clears the shown result at once; the decode starts only after the
// selection rests for previewDebounce, and a result whose generation is no
// longer current is dropped, so a decode superseded by cursor movement never
// reaches the render goroutine.
type previewComponent struct {
	state  previewState
	scope  *ranch.Scope
	seq    atomic.Uint64
	mu     sync.Mutex
	timer  *time.Timer
	closed bool
}

func newPreviewComponent() *previewComponent {
	p := &previewComponent{}
	p.scope = ranch.NewScope(p.Element)
	return p
}

// Bind installs the preview state with the runtime. The state is applied by
// Apply before each frame, just like a root component's StateSet state.
func (p *previewComponent) Bind(r *ranch.Runtime) {
	r.BindState(&p.state)
	r.BindState(&p.state.Result)
}

// Apply applies queued preview results on the render goroutine.
func (p *previewComponent) Apply() {
	p.state.Apply()
}

// Close stops any pending debounce timer and invalidates in-flight decodes.
func (p *previewComponent) Close() {
	p.mu.Lock()
	p.closed = true
	if p.timer != nil {
		p.timer.Stop()
	}
	p.mu.Unlock()
	p.seq.Add(1)
}

// load records the newest request and restarts the debounce timer. It shows
// the loading placeholder immediately; decoding starts only if the selection
// rests for the debounce window, so rapid navigation never starts a decode
// for a file the cursor already left.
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
	p.state.Update(func() {
		p.state.Path = request.path
		p.state.Result.Set(previewResult{})
		p.state.Pending = true
	})
}

// start launches one decode off the render goroutine, unless a newer request
// already superseded it. Decodes run in parallel, so a stale slow decode
// never queues ahead of the current file; its result is dropped instead.
func (p *previewComponent) start(seq uint64, request previewJob) {
	if seq != p.seq.Load() {
		return
	}
	go p.make(seq, request)
}

// make does the slow read or decode away from the render goroutine and queues
// the result through the component's own state actor. A result whose
// generation is stale is dropped before it can reach Paint.
func (p *previewComponent) make(seq uint64, job previewJob) {
	result := loadPreview(job.path, job.dir)
	if seq != p.seq.Load() {
		return
	}
	p.state.Update(func() {
		if seq != p.seq.Load() {
			return
		}
		p.state.Path = job.path
		p.state.Result.Set(result)
		p.state.Pending = false
	})
}

// Scope returns the stable subtree that renders the preview. Returning the
// scope from the browser's tree means a preview load rebuilds only the preview
// instead of the whole browser.
func (p *previewComponent) Scope() ranch.Element {
	return p.scope
}

// Element builds the preview content in the scope's hook session so frame
// skipping tracks the fields the preview shows.
func (p *previewComponent) Element() ranch.Element {
	result := ranch.UseField(&p.state.Result)
	pending := ranch.UseState(&p.state.Pending)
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
			Style:  ranch.ImageStyle{Alignment: ranch.AlignmentCenter | ranch.AlignmentMiddle},
		}
	}
	if result.Text == "" {
		return ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "(no preview)"}
	}
	return ranch.Text{Child: result.Text}
}
