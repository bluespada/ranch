package ranch

import (
	"fmt"
	"io"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/bluespada/ranch/internal/engine"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

// activeRuntime is the runtime whose loop is running, so the package-level Quit
// can reach it from a key handler. One process normally runs one loop.
var activeRuntime atomic.Pointer[Runtime]

// ScreenMode selects the screen buffer frames are drawn into. Combine values
// with |.
//
// Requesting both modes draws on the alternate screen when the output is a
// terminal, because that leaves the scrollback untouched, and falls back to
// inline drawing otherwise.
type ScreenMode = screen.Mode

// Screen modes.
const (
	// InlineRenderer draws frames into the normal screen buffer, below whatever
	// the shell printed before. Its rows are reused on every frame and the last
	// frame stays on screen after the program exits.
	InlineRenderer ScreenMode = screen.Inline
	// AltRenderer draws frames into the alternate screen buffer, which the
	// terminal restores on exit. The whole viewport belongs to the frame.
	AltRenderer ScreenMode = screen.Alt
)

// ErrScreenMode reports a ScreenMode value that carries a bit this build does not
// know. It is kept in errors.go and aliases screen.ErrUnknownMode.

// Options configures a Runtime.
type Options struct {
	// ScreenMode selects where frames are drawn. The zero value asks for both:
	// the alternate screen on a terminal, inline drawing otherwise.
	ScreenMode ScreenMode
	// MaxFPS caps timer-scheduled frame draws per second, such as animations
	// and periodic repaints. Input, resize, bound state changes, and Wake draw
	// immediately. Zero and negative values draw at 60 frames per second;
	// values above 240 are clamped to 240.
	MaxFPS int
	// DisableCtrlCExit keeps Control-C from stopping the loop, which is the
	// default otherwise. An application can bind any other key itself and call
	// Quit.
	DisableCtrlCExit bool
	// ClearOnExit erases the last inline frame and deletes the images the run
	// transmitted when the loop ends. Without it, the last inline frame stays on
	// screen and transmitted images stay in the terminal so placeholder cells in
	// the visible frame or scrollback keep drawing. The alternate screen itself is
	// restored by the terminal, but transmitted images are still deleted when
	// ClearOnExit is set.
	ClearOnExit bool
	// Debug prints a report when the render loop recovers a panic from
	// application code. Render restores the terminal first, then writes the panic
	// message, the source line that raised it, and the call stack to Out, so the
	// report stays in the scrollback like ordinary command output. Nothing is
	// printed when Out is not a terminal, and Render returns the *PanicError as
	// usual either way.
	Debug bool
	// DisableMouse keeps the terminal from reporting pointer events, so OnClick
	// does not run. Mouse reporting is on by default and takes the mouse from the
	// terminal: dragging over text selects inside the application instead of in
	// the terminal.
	DisableMouse bool
	// DisableHover keeps the terminal from reporting pointer motion without a
	// button, so the pointer shape does not change over resizable edges. Hover
	// is on by default and requires Mouse.
	DisableHover bool
	// DisableBracketedPaste keeps the terminal from wrapping pasted text in
	// paste markers. Bracketed paste is on by default, so a paste reaches
	// a focused Input as one Paste event instead of a burst of keys.
	DisableBracketedPaste bool
	// WheelLines is how many rows one wheel event scrolls the alternate screen. Zero asks
	// for the accelerated behaviour: one row for an isolated notch, up to six for a fast
	// spin. A terminal that accelerates wheel input itself always moves one row.
	WheelLines int
	// DisableSmoothScroll keeps wheel scrolling from easing to its target, so
	// each wheel event moves the view immediately. Smoothing is on by default.
	DisableSmoothScroll bool
	// In is the stream keys are read from. It defaults to os.Stdin.
	In io.Reader
	// Out is the stream frames are written to. It defaults to os.Stdout.
	Out io.Writer
	// ImageProtocol overrides how Image elements draw. The zero value detects a
	// Kitty terminal with placeholder support from the environment and falls
	// back to half-block cells everywhere else. Set ImageProtocolKitty to force
	// the protocol, or ImageProtocolHalfBlock to force the portable path.
	ImageProtocol ImageProtocol
}

// Component is an application that draws itself. Render is called once per frame
// and its tree is discarded afterwards, so the tree is rebuilt from application
// state on every call.
type Component interface {
	Render() Element
}

// Runtime is a ranch application that owns the terminal.
type Runtime struct {
	engine  *engine.Engine
	motions *motionSet
	// nav is the route stack of the running loop. The root component's tree is
	// the base page the stack paints over.
	nav *navigator
	// last is the hook session of the last rendered frame. Prepare compares its
	// recorded reads against the current values to skip a frame that cannot change.
	last *session
	// component is the application whose Render builds the implicit root scope.
	component Component
	// rootKey is the application component the key router falls back to.
	rootKey Component
	// scopeRoot is the implicit root scope around Component.Render and nav layers.
	scopeRoot *Scope
	// cachedTree is the root element reused when no scope needs rebuilding.
	cachedTree Element
	// navRevision tracks pushed and popped layers.
	navRevision uint64
	// lastSize tracks a viewport change that invalidates every cached measure.
	lastSize element.Size
	// scopeGeneration distinguishes one scope tree walk from the next.
	scopeGeneration uint64
	// mountIdentities caches component identity strings for Mount. The render
	// goroutine owns it, so a plain map needs no lock.
	mountIdentities map[uintptr]string
	// preparedTree is the tree Prepare selected for the next frame.
	preparedTree Element
	// usesScopes reports that a retained scope was built and the runtime owns a graph.
	usesScopes bool
	// lastFrame is the frame context used to replay a full fallback build after
	// Prepare has already checked scope dependencies.
	lastFrame engine.Frame
	// forceRoot asks the next scope check to rebuild the root scope even when
	// no recorded dependency changed, which is what Wake promises. Wake is
	// called from other goroutines, so it is atomic.
	forceRoot atomic.Bool
	// lastMode tracks the screen mode the last frame was rendered with.
	lastMode ScreenMode
	// prevScopeRects reuses the rect snapshot between frames so scope damage
	// checking does not allocate a map per frame.
	prevScopeRects []scopeRect
	// frameSession is the reusable hook session of the frame being prepared.
	frameSession *session
	// frameState is the reusable scope check state of one frame.
	frameState scopeFrame
	// rectsScratch backs PrepareResult.Rects until the engine copies it.
	rectsScratch []element.Rect
	// wake is the engine's state-wake callback bound once, so preparing a frame
	// does not allocate a method value.
	wake *wakeBox
}

// New prepares a runtime for opts.
//
// New returns ErrScreenMode when opts.ScreenMode carries a bit this build does
// not know. It does not change the terminal: Render does, and either the end of
// Render or Close restores it.
func New(opts Options) (*Runtime, error) {
	prepared, err := engine.New(engine.Config{
		Mode:                opts.ScreenMode,
		MaxFPS:              opts.MaxFPS,
		CtrlCExit:           !opts.DisableCtrlCExit,
		ClearOnExit:         opts.ClearOnExit,
		Debug:               opts.Debug,
		Mouse:               !opts.DisableMouse,
		Hover:               !opts.DisableMouse && !opts.DisableHover,
		BracketedPaste:      !opts.DisableBracketedPaste,
		WheelLines:          opts.WheelLines,
		DisableSmoothScroll: opts.DisableSmoothScroll,
		In:                  opts.In,
		Out:                 opts.Out,
		ImageProtocol:       opts.ImageProtocol,
	})
	if err != nil {
		return nil, err
	}
	runtime := &Runtime{engine: prepared}
	runtime.wake = &wakeBox{fn: prepared.WakeState}
	runtime.motions = newMotionSet(prepared.Wake)
	runtime.nav = newNavigator(runtime)
	return runtime, nil
}

// Render draws frames until the user quits and then restores the terminal.
//
// A panic from application code on the render goroutine is recovered: the
// terminal is restored and Render returns a *PanicError that wraps ErrPanic with
// the panic value and stack. A panic on a goroutine the application started is
// not recovered.
//
// The argument is a Component, a static Element, or a func() Element. A Component
// is the usual choice because its tree is rebuilt on every frame. A Component that
// implements Mounted or Unmounted gets its lifecycle driven by the loop.
func (r *Runtime) Render(application any) error {
	component, err := asComponent(application)
	if err != nil {
		return err
	}
	hooks := r.hooksOf(component)
	hooks.Animating = r.animating
	hooks.Prepare = r.prepareFrame()
	r.component = component
	r.rootKey = component
	r.last = nil
	r.scopeRoot = &Scope{owner: r, implicit: true, dirty: true, build: r.rootBuild()}
	clear(r.mountIdentities)
	r.usesScopes = false
	r.forceRoot.Store(false)
	r.lastMode = 0
	r.preparedTree = nil
	r.cachedTree = nil
	r.navRevision = r.nav.revision()
	r.lastSize = element.Size{}
	r.nav.begin()
	activeRuntime.Store(r)
	defer activeRuntime.CompareAndSwap(r, nil)
	err = r.engine.Run(r.frameOf(component), hooks)
	r.nav.shutdown()
	return err
}

// Go runs fn on a new goroutine and reports a panic from it to the running
// runtime, which stops the loop and returns the panic from Render as a
// *PanicError with the worker's stack. Without a running runtime it behaves
// like a plain go statement.
func Go(fn func()) {
	if fn == nil {
		return
	}
	if r := activeRuntime.Load(); r != nil {
		r.Go(fn)
		return
	}
	go fn()
}

// Go starts a worker goroutine whose panic stops this runtime's loop and comes
// back from Render as a *PanicError. A panic that arrives when the loop is not
// running is re-raised so it is not swallowed.
func (r *Runtime) Go(fn func()) {
	if fn == nil {
		return
	}
	go func() {
		defer func() {
			value := recover()
			if value == nil {
				return
			}
			panicErr := &PanicError{Value: value, Stack: debug.Stack()}
			if r == nil || r.engine == nil || !r.engine.ReportPanic(panicErr) {
				panic(panicErr)
			}
		}()
		fn()
	}()
}

// Quit asks the running loop to stop after the current frame, the same way
// Control-C does. Call it from an OnKey handler, so an application handles its
// own quit key, or from any goroutine. It does nothing when no loop is running.
func Quit() {
	if r := activeRuntime.Load(); r != nil {
		r.Quit()
	}
}

// Revalidate asks the running loop to rebuild every scope with fresh measures
// and draw a full frame, the same way Runtime.Revalidate does. Call it after a
// key handler changes something cached trees or measures depend on. It does
// nothing when no loop is running.
func Revalidate() {
	if r := activeRuntime.Load(); r != nil {
		r.Revalidate()
	}
}

// Quit asks this runtime's loop to stop after the current frame.
func (r *Runtime) Quit() {
	if r == nil || r.engine == nil {
		return
	}
	r.engine.RequestQuit()
}

// prepareFrame builds the engine Prepare hook. It steps the motion values before
// the engine decides whether to draw, then reports whether the frame's recorded
// dependencies changed. It returns true
// while an animation is moving or the animation settled during this step, so
// the final frame is still drawn.
func (r *Runtime) prepareFrame() func(engine.Frame) engine.PrepareResult {
	return func(frame engine.Frame) engine.PrepareResult {
		animating := r.motions != nil && r.motions.active()
		if r.motions != nil {
			r.motions.step(frame.Delta)
		}
		r.lastFrame = frame
		r.nav.prepare()

		result := r.prepareScopes(frame)
		result.Frames = result.Frames || animating || (r.motions != nil && r.motions.active())
		return result
	}
}

// Flush sends buffered frame bytes to the terminal. Render flushes after every
// frame, so this is only needed for output written between frames.
func (r *Runtime) Flush() error {
	return r.engine.Flush()
}

// Close restores the terminal. It is safe to call after Render has returned and
// safe to call more than once.
func (r *Runtime) Close() error {
	return r.engine.Close()
}

// Frames reports how many frames the current or last run completed.
func (r *Runtime) Frames() uint64 {
	if r == nil || r.engine == nil {
		return 0
	}
	return r.engine.Frames()
}

// NotifyResize asks the running loop to reread the terminal size.
func (r *Runtime) NotifyResize() {
	if r == nil || r.engine == nil {
		return
	}
	r.engine.ResizeNotifier()
}

// SetFrameClock replaces the animation clock and time source before Render.
func (r *Runtime) SetFrameClock(clock *element.AnimationClock, now func() time.Time) {
	if r == nil || r.engine == nil {
		return
	}
	r.engine.SetClock(clock, now)
}

// SetFrameCompletion installs a callback run after each completed frame.
func (r *Runtime) SetFrameCompletion(fn func(uint64)) {
	if r == nil || r.engine == nil {
		return
	}
	r.engine.SetCompletion(fn)
}

// Wake asks the frame loop to draw without waiting for the next tick and
// regardless of the frame's recorded dependencies. Call it for a polled value or
// a change the engine cannot see; bound state updates use the dependency check
// instead.
func (r *Runtime) Wake() {
	if r == nil || r.engine == nil {
		return
	}
	r.forceRoot.Store(true)
	r.engine.Wake()
}

// Revalidate asks the loop to rebuild every scope with fresh measures and draw
// a full frame. Use it after changing state that cached scope trees, measures,
// or retained cells depend on when no store read recorded the change. It never
// blocks and repeated calls coalesce into one rebuild.
func (r *Runtime) Revalidate() {
	if r == nil || r.engine == nil {
		return
	}
	r.engine.RequestResize()
}

// SetScreenMode switches the screen buffer frames are drawn into. The mode is
// resolved against the output stream, so a stream that is not a terminal keeps
// drawing inline. It returns ErrScreenMode for a value with unknown bits.
// Without a running loop the mode becomes the mode Render starts with.
func (r *Runtime) SetScreenMode(mode ScreenMode) error {
	if err := mode.Validate(); err != nil {
		return err
	}
	if r == nil || r.engine == nil {
		return nil
	}
	return r.engine.SetMode(mode)
}

// ScreenMode reports the screen mode the loop draws with, or the mode Render
// will start with before a run starts.
func (r *Runtime) ScreenMode() ScreenMode {
	if r == nil || r.engine == nil {
		return 0
	}
	return r.engine.Mode()
}

// ScrollBy moves the viewport of the alternate screen by rows, positive towards older rows
// and negative back towards the tail. Inline drawing ignores it, because there the terminal
// owns the scrollback. An application that binds its own keys calls this; the engine already
// binds the wheel and the page keys.
func (r *Runtime) ScrollBy(rows int) {
	if r == nil || r.engine == nil {
		return
	}
	r.engine.ScrollBy(rows)
}

// SelectedText reports the text the current pointer selection covers, and the empty
// string when nothing is selected. A selection exists only while Mouse is on and the
// user is dragging or has just dragged.
func (r *Runtime) SelectedText() string {
	if r == nil || r.engine == nil {
		return ""
	}
	return r.engine.SelectedText()
}

// frameOf wraps a component into the builder the engine calls when a full frame
// is needed. prepareFrame builds the incremental scope plan first and fills the
// cached root tree; the engine calls this builder only on a full fallback.
func (r *Runtime) frameOf(component Component) func(engine.Frame) element.Element {
	return func(frame engine.Frame) element.Element {
		if r.preparedTree != nil {
			return r.preparedTree
		}
		session := beginFrame(element.WithKeys(element.WithDrag(Env{Terminal: frame.Viewport, Element: frame.Rect.Size()}, frame.Drag), frame.Keys))
		session.setWake(r.wake)
		session.motions = r.motions
		defer endFrame()
		if r.motions != nil {
			r.motions.beginFrame()
		}
		tree := component.Render()
		tree = r.nav.view(tree)
		if r.motions != nil {
			r.motions.endFrame()
		}
		r.last = session
		return tree
	}
}

// frameEnv returns the geometry environment for a frame built by Prepare.
func (r *Runtime) frameEnv() element.Env {
	return element.WithKeys(element.WithDrag(element.Env{Terminal: r.lastFrame.Viewport, Element: r.lastFrame.Rect.Size()}, r.lastFrame.Drag), r.lastFrame.Keys)
}

// navPayload reports the payload of the top route for a scope built outside a
// route callback. Component builders still set the exact payload on the frame
// session before calling their own Render.
func (r *Runtime) navPayload() any {
	if r == nil || r.nav == nil {
		return nil
	}
	entries := r.nav.snapshot()
	if len(entries) == 0 {
		return nil
	}
	return entries[len(entries)-1].payload
}

// animating reports whether any registered motion value is still moving.
func (r *Runtime) animating() bool {
	return r.motions != nil && r.motions.active()
}

// keyPress routes a key through the active routes and then the root component.
// The engine owns input typing and quit keys around this callback.
func (r *Runtime) paste(paste Paste) bool {
	for _, component := range r.nav.keyRoutes() {
		if handler, ok := component.(PasteHandler); ok && handler.OnPaste(paste) {
			return true
		}
	}
	if handler, ok := r.rootKey.(PasteHandler); ok {
		return handler.OnPaste(paste)
	}
	return false
}

func (r *Runtime) keyPress(key Key) bool {
	for _, component := range r.nav.keyRoutes() {
		if handler, ok := component.(KeyHandler); ok && handler.OnKey(key) {
			return true
		}
	}
	if handler, ok := r.rootKey.(KeyHandler); ok {
		return handler.OnKey(key)
	}
	return false
}

// hooksOf reports the lifecycle callbacks a component implements and installs
// the runtime's key router.
func (r *Runtime) hooksOf(component Component) engine.Hooks {
	hooks := engine.Hooks{KeyPress: r.keyPress, Paste: r.paste}
	if mounted, ok := component.(Mounted); ok {
		hooks.Mount = mounted.OnMount
	}
	if unmounted, ok := component.(Unmounted); ok {
		hooks.Unmount = unmounted.OnUnmount
	}
	return hooks
}

// asComponent adapts the values Render accepts.
func asComponent(application any) (Component, error) {
	switch value := application.(type) {
	case Component:
		return value, nil
	case func() Element:
		return componentFunc(value), nil
	case Element:
		return staticComponent{tree: value}, nil
	default:
		return nil, fmt.Errorf("%w %T", ErrApplicationType, application)
	}
}

// componentFunc adapts a plain function into a Component.
type componentFunc func() Element

// Render implements Component.
func (f componentFunc) Render() Element {
	return f()
}

// staticComponent draws one tree on every frame.
type staticComponent struct {
	tree Element
}

// Render implements Component.
func (c staticComponent) Render() Element {
	return c.tree
}
