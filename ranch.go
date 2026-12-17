package ranch

import (
	"fmt"
	"io"
	"reflect"
	"sync/atomic"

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
	// MaxFPS caps scheduled frame draws per second. Input and resize draw
	// immediately. Zero and negative values draw at 30 frames per second; values
	// above 240 are clamped to 240.
	MaxFPS int
	// CtrlCExit makes Control-C stop the loop. It is off by default, and no
	// other key stops the loop unless the application binds it and calls Quit.
	CtrlCExit bool
	// ClearOnExit erases the last inline frame and deletes the images the run
	// transmitted when the loop ends. Without it, the last inline frame stays on
	// screen and transmitted images stay in the terminal so placeholder cells in
	// the visible frame or scrollback keep drawing. The alternate screen itself is
	// restored by the terminal, but transmitted images are still deleted when
	// ClearOnExit is set.
	ClearOnExit bool
	// Mouse asks the terminal to report pointer events so OnClick runs. It is off by
	// default because reporting takes the mouse from the terminal: while it is on,
	// dragging over text selects inside the application instead of in the terminal.
	Mouse bool
	// Hover asks the terminal to report pointer motion without a button, so the
	// engine can change the pointer shape while it hovers a resizable edge. It
	// requires Mouse. It is off by default because terminals send much more motion
	// input in this mode.
	Hover bool
	// WheelLines is how many rows one wheel event scrolls the alternate screen. Zero asks
	// for the accelerated behaviour: one row for an isolated notch, up to six for a fast
	// spin. A terminal that accelerates wheel input itself always moves one row.
	WheelLines int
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
}

// New prepares a runtime for opts.
//
// New returns ErrScreenMode when opts.ScreenMode carries a bit this build does
// not know. It does not change the terminal: Render does, and either the end of
// Render or Close restores it.
func New(opts Options) (*Runtime, error) {
	prepared, err := engine.New(engine.Config{
		Mode:          opts.ScreenMode,
		MaxFPS:        opts.MaxFPS,
		CtrlCExit:     opts.CtrlCExit,
		ClearOnExit:   opts.ClearOnExit,
		Mouse:         opts.Mouse,
		Hover:         opts.Hover,
		WheelLines:    opts.WheelLines,
		In:            opts.In,
		Out:           opts.Out,
		ImageProtocol: opts.ImageProtocol,
	})
	if err != nil {
		return nil, err
	}
	runtime := &Runtime{engine: prepared}
	runtime.motions = newMotionSet(prepared.Wake)
	runtime.nav = newNavigator(runtime)
	return runtime, nil
}

// Render draws frames until the user quits and then restores the terminal.
//
// The argument is a Component, a static Element, or a func() Element. A Component
// is the usual choice because its tree is rebuilt on every frame. A Component that
// implements Mounted or Unmounted gets its lifecycle driven by the loop, and
// every state registered through StateSet is bound and applied by the loop.
func (r *Runtime) Render(application any) error {
	component, err := asComponent(application)
	if err != nil {
		return err
	}
	appliers := r.bindUsedStates(component)
	hooks := hooksOf(component)
	hooks.Animating = r.animating
	hooks.Prepare = r.prepareFrame(applyStateUpdates(component), appliers)
	r.last = nil
	r.nav.begin()
	activeRuntime.Store(r)
	defer activeRuntime.CompareAndSwap(r, nil)
	err = r.engine.Run(r.frameOf(component), hooks)
	r.nav.shutdown(ErrNavigatorClosed)
	return err
}

// Quit asks the running loop to stop after the current frame, the same way
// Control-C does. Call it from a key handler, so an application binds its own
// quit key, or from any goroutine. It does nothing when no loop is running.
func Quit() {
	if r := activeRuntime.Load(); r != nil {
		r.Quit()
	}
}

// Quit asks this runtime's loop to stop after the current frame.
func (r *Runtime) Quit() {
	if r == nil || r.engine == nil {
		return
	}
	r.engine.RequestQuit()
}

// applyStateUpdates returns the component's state actor apply step, or a no-op
// for a component that does not implement Stateful.
func applyStateUpdates(component Component) func() {
	if stateful, ok := component.(Stateful); ok {
		return stateful.ApplyStateUpdates
	}
	return func() {}
}

// prepareFrame builds the engine Prepare hook. It steps the motion values and
// applies queued state updates before the engine decides whether to draw, then
// reports whether the frame's recorded dependencies changed. It returns true
// while an animation is moving or the animation settled during this step, so
// the final frame is still drawn.
func (r *Runtime) prepareFrame(apply func(), appliers []func()) func(engine.Frame) bool {
	return func(frame engine.Frame) bool {
		animating := r.motions != nil && r.motions.active()
		if r.motions != nil {
			r.motions.step(frame.Delta)
		}
		for _, applier := range appliers {
			applier()
		}
		apply()
		r.nav.prepare()
		if animating || (r.motions != nil && r.motions.active()) {
			return true
		}
		if r.last == nil {
			return true
		}
		return r.last.needsFrame()
	}
}

// bindUsedStates binds every state a component registered through StateSet and
// returns the apply step of each one that can apply queued mutations. A state
// registered with StateSet.Use is applied by the runtime before every frame, so
// a component does not need an ApplyStateUpdates method.
func (r *Runtime) bindUsedStates(component Component) []func() {
	user, ok := component.(StateUser)
	if !ok {
		return nil
	}
	var appliers []func()
	for _, state := range user.UsedStates() {
		r.BindState(state)
		if applier, ok := state.(interface{ Apply() }); ok {
			appliers = append(appliers, applier.Apply)
		}
	}
	return appliers
}

// bindRouteComponent binds the states a pushed route component registered and
// returns the apply steps run before each frame.
func (r *Runtime) bindRouteComponent(component Component) (appliers []func()) {
	if user, ok := component.(StateUser); ok {
		for _, state := range user.UsedStates() {
			r.BindState(state)
			if applier, ok := state.(interface{ Apply() }); ok {
				appliers = append(appliers, applier.Apply)
			}
		}
	}
	if stateful, ok := component.(Stateful); ok {
		appliers = append(appliers, stateful.ApplyStateUpdates)
	}
	return appliers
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

// WakeBinder is state that can wake the frame loop. Embedding State promotes
// BindWake, so a struct that embeds State satisfies this interface.
type WakeBinder interface {
	BindWake(func())
}

// BindState makes updates to state ask the frame loop to check the frame's
// recorded dependencies, so a mutation queued from a goroutine draws without
// waiting for the next tick when it changes something the frame read. Bind every
// State the component reads, before Render.
//
// When at least one State is bound, an idle ticker skips drawing. An application
// that does not bind State wakes on every tick, and the frame is still skipped
// when its recorded dependencies did not change.
func (r *Runtime) BindState(state WakeBinder) {
	if r == nil || r.engine == nil || isNilBinder(state) {
		return
	}
	state.BindWake(r.engine.WakeState)
	r.engine.EnableWake()
}

// isNilBinder reports whether state is nil, including an interface holding a
// typed nil pointer.
func isNilBinder(state WakeBinder) bool {
	if state == nil {
		return true
	}
	value := reflect.ValueOf(state)
	return value.Kind() == reflect.Pointer && value.IsNil()
}

// Wake asks the frame loop to draw without waiting for the next tick and
// regardless of the frame's recorded dependencies. Call it for a polled value or
// a change the engine cannot see; bound state updates use the dependency check
// instead.
func (r *Runtime) Wake() {
	if r == nil || r.engine == nil {
		return
	}
	r.engine.Wake()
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

// frameOf wraps a component into the builder the engine calls once per frame. The
// builder opens the hook session Render reads the terminal size and state in, and
// keeps the session so the prepare hook can compare its recorded reads next time.
// Applying state updates and stepping motions happen in prepareFrame before the
// engine decides whether the frame has to be built at all.
func (r *Runtime) frameOf(component Component) func(engine.Frame) element.Element {
	var states StateLookup
	if lookup, ok := component.(StateLookup); ok {
		states = lookup
	}
	return func(frame engine.Frame) element.Element {
		session := beginFrame(Env{Terminal: frame.Viewport, Element: frame.Rect.Size()}, states)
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

// animating reports whether any registered motion value is still moving.
func (r *Runtime) animating() bool {
	return r.motions != nil && r.motions.active()
}

// hooksOf reports the lifecycle and input callbacks a component implements.
func hooksOf(component Component) engine.Hooks {
	hooks := engine.Hooks{KeyPress: keyPressHandler(component)}
	if focuser, ok := component.(InputFocuser); ok {
		hooks.FocusedInput = func(input element.Input, focused bool) {
			if focused {
				focuser.OnInputFocus(input)
				return
			}
			focuser.OnInputBlur(input)
		}
	}
	if mounted, ok := component.(Mounted); ok {
		hooks.Mount = mounted.OnMount
	}
	if unmounted, ok := component.(Unmounted); ok {
		hooks.Unmount = unmounted.OnUnmount
	}
	if releaser, ok := component.(KeyReleaser); ok {
		hooks.KeyRelease = releaser.OnKeyRelease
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
