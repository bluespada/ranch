// Package engine, nicknamed the sheep render engine, runs the frame loop of a
// ranch application. It asks the application for an element tree, paints it into
// a cell buffer, and sends only the cells that changed to the terminal.
package engine

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	xinput "github.com/charmbracelet/x/input"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	pkginput "github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
)

// DefaultMaxFPS is the frame rate the engine draws at when the application does
// not ask for one.
const DefaultMaxFPS = 30

// maxFPS bounds a frame rate that would only burn CPU.
const maxFPS = 240

// quitKeys and control sequences the engine sends directly.
const (
	// eraseBelow clears from the cursor to the end of the screen.
	eraseBelow = "\x1b[J"
	// eraseScreen clears the whole screen.
	eraseScreen = "\x1b[2J"
	// cursorHome puts the cursor on the first row of the first column.
	cursorHome = "\x1b[H"
	// eraseScrollback drops the rows a terminal keeps above the screen, which a width
	// change needs because every row it holds is wrapped for the old width.
	eraseScrollback = "\x1b[3J"
	// beginSync and endSync bracket a redraw in synchronized output. A terminal that
	// supports it paints the whole block at once instead of showing the cleared screen
	// the redraw starts from; one that does not ignores both sequences.
	beginSync = "\x1b[?2026h"
	endSync   = "\x1b[?2026l"
)

// Hooks are the lifecycle and input callbacks the engine runs around the loop.
type Hooks struct {
	// Mount runs once before the first frame.
	Mount func()
	// Unmount runs once after the loop ends, before the terminal is restored.
	Unmount func()
	// KeyPress runs for every key press and repeat. It reports whether the
	// application handled the key, which keeps the engine from applying its own
	// quit keys.
	KeyPress func(key pkginput.Key) bool
	// KeyRelease runs for every key release a terminal reports.
	KeyRelease func(key pkginput.Key)
	// FocusedInput runs after a frame when the input that owns focus changes.
	// It receives the input that gained or lost focus and whether it gained it.
	// A switch from one input to another calls it for the old input and then
	// the new one.
	FocusedInput func(input element.Input, focused bool)
	// Animating reports whether an animation still needs frames. While it returns
	// true the loop keeps drawing at the frame rate instead of going idle.
	Animating func() bool
	// Prepare runs before each frame attempt. It applies queued state updates and
	// steps animations, and reports whether the frame has to be built. When it
	// returns false and the engine has no reason of its own to draw (the first
	// frame, a resize, a scroll or selection change, a forced Wake, or an active
	// animation), the loop skips the frame: the root builder, layout, paint, and
	// terminal writes do not run and the frame number does not advance.
	Prepare func(Frame) bool
}

// RequestQuit asks the loop to stop after the current frame, the same way a
// quit key does. It is safe to call from any goroutine.
func (e *Engine) RequestQuit() {
	if e == nil || e.state == nil {
		return
	}
	e.state.RequestQuit()
}

// Frame describes the frame the loop draws next.
type Frame struct {
	// Viewport is the terminal size.
	Viewport element.Size
	// Rect is the box the root element gets. On the alternate screen it is the
	// whole viewport; inline it is the height the content needed last frame, which
	// the engine measures again once the tree exists.
	Rect element.Rect
	// Number counts frames from 1.
	Number uint64
	// Delta is the time since the previous frame, which animations advance by.
	Delta time.Duration
}

// Config configures one engine run.
type Config struct {
	// Mode requests the screen mode. screen.Resolve decides which one is used.
	Mode screen.Mode
	// MaxFPS caps scheduled frame draws per second. Input and resize draw
	// immediately. Values that are not positive fall back to DefaultMaxFPS, values
	// above 240 are clamped.
	MaxFPS int
	// CtrlCExit makes Control-C stop the loop. When it is off, no key stops the
	// loop unless the application binds it and calls Runtime.Quit.
	CtrlCExit bool
	// ClearOnExit erases the inline block when the loop ends and deletes the images
	// the run transmitted. Without it, the block stays on screen and transmitted
	// images stay in the terminal so placeholder cells keep drawing from the
	// visible frame or scrollback.
	ClearOnExit bool
	// Mouse asks the terminal to report pointer events, which is what makes OnClick
	// run. It is off by default because reporting takes the mouse away from the
	// terminal: while it is on, dragging over text selects it inside the application
	// instead of in the terminal.
	Mouse bool
	// Hover asks the terminal to report pointer motion without a button, so the
	// engine can change the pointer shape over resizable box edges. It requires
	// Mouse.
	Hover bool
	// WheelLines is how many rows one wheel event scrolls the alternate screen. Zero asks
	// for the accelerated behaviour: one row for an isolated notch, up to six for a fast
	// spin. Terminals that already accelerate wheel input themselves always move one row.
	WheelLines int
	// In and Out are the streams keys are read from and frames are written to.
	// They default to os.Stdin and os.Stdout.
	In  io.Reader
	Out io.Writer
	// ImageProtocol overrides the detected image path. The zero value detects
	// Kitty placeholder support from the environment and falls back to
	// half-block cells.
	ImageProtocol element.ImageProtocol
}

// Engine owns the terminal, the pair of frame buffers and the frame loop.
type Engine struct {
	config Config
	term   *renderer.Terminal
	writer *renderer.Writer
	state  *state.Runtime
	reader *xinput.Reader
	// reports carries the cursor rows a terminal answers a position report with.
	reports chan int
	// colors carries the selection highlight colors a terminal reports when it
	// answers the OSC 17 and OSC 19 queries.
	colors   chan selectionColorReport
	front    *renderer.Buffer
	back     *renderer.Buffer
	root     element.Node
	frame    element.Rect
	nodes    []element.Node
	reserved int
	// blockTop is the screen row the inline block starts on, or -1 when it has not
	// been placed and has to be anchored to the bottom of the screen.
	blockTop      int
	contentHeight int
	// treeHeight is the height the tree asked for on the last frame, before the frame
	// clipped it, which is how an append tells the engine how far to scroll.
	treeHeight int
	// focusKnown reports whether a frame has recorded the focused input yet.
	focusKnown bool
	// focusActive reports whether the recorded frame had a focused input.
	focusActive bool
	// focusPath is the child-index path to the focused input on the last frame.
	focusPath []int
	// focusInput is the focused input on the last frame, passed to blur hooks.
	focusInput element.Input
	// defaultCursor is the caret the engine owns for a focused Input whose
	// Cursor is nil.
	defaultCursor element.InputCursor
	// defaultCursorPath is the painted path defaultCursor belongs to.
	defaultCursorPath []int
	// defaultCursorValue is the Value defaultCursor positions into.
	defaultCursorValue string
	// defaultCursorActive reports whether defaultCursor belongs to a focused
	// input.
	defaultCursorActive bool
	output              bool
	mouse               bool
	// syncing reports whether a synchronized output block is open.
	syncing bool
	// windowTop is the buffer row the first row of the screen holds. Everything above it
	// has scrolled into the terminal's scrollback and is never written again.
	windowTop int
	// reflow reports that the whole frame must be printed again, because a width change
	// made every row the terminal holds stale.
	reflow bool
	// scrollOffset counts the rows the alternate screen window sits above the tail, which is
	// the scrollback the application owns because a terminal keeps none there.
	scrollOffset int
	// prevWindowTop is the buffer row the screen started at on the last frame, so a window
	// that moved can be painted again.
	prevWindowTop int
	// wheel turns wheel events into a row count.
	wheel wheelScroll
	// now is the clock the wheel accelerator reads; nil means time.Now.
	now func() time.Time
	// printStart reports that the first inline frame still has to print its whole content,
	// so a first frame taller than the screen leaves its rows in the terminal.
	printStart bool
	// selection is the text selection the pointer is dragging, or nil when none is
	// active.
	selection *renderer.Selection
	// pressing reports whether the left button is down.
	pressing bool
	// pressPoint is the frame cell where the active left press landed.
	pressPoint element.Point
	// pressSelectable reports whether the press landed on a node or parent that
	// handles OnSelect, so a drag may start a selection.
	pressSelectable bool
	// selectBounds is the rect of the node whose OnSelect handler owns the
	// active press. The selection is clipped to it.
	selectBounds element.Rect
	// selectionStyle is the highlight colors the terminal reported, zero until a
	// terminal answers the selection color queries.
	selectionStyle renderer.SelectionStyle
	// dragged reports whether the press moved to another cell, which separates a
	// click from a drag.
	dragged bool
	// scrollDrag maps pointer points to the active scrollbar's OnScrollTo, or nil
	// when the press did not land on a scrollbar.
	scrollDrag func(element.Point)
	// resizing is the edge handler the pointer is dragging, or nil when no resize
	// is active.
	resizing func(element.Size)
	// resizeEdges are the box edges the active resize drag moves.
	resizeEdges element.ResizeEdges
	// resizeLast is the frame cell of the previous motion event of a resize drag.
	resizeLast element.Point
	// pointer is the mouse pointer shape last sent to the terminal, empty when
	// none has been sent.
	pointer string
	// wake carries a request to draw before the next tick. The channel holds at most
	// one signal, so a burst of state updates produces one frame.
	wake chan struct{}
	// stateWake carries a state update's request to check the recorded dependencies.
	// Unlike wake it does not force a frame: an update that changes nothing the last
	// frame read is skipped.
	stateWake chan struct{}
	// forceDraw records that Wake asked for a frame regardless of its dependencies.
	forceDraw atomic.Bool
	// pendingScroll collects ScrollBy requests made from other goroutines. The
	// loop drains it on its own goroutine, where scrollOffset is safe to change.
	pendingScroll atomic.Int64
	// running reports that the loop owns the engine fields, so ScrollBy queues
	// for the loop instead of changing them directly.
	running atomic.Bool
	// selectionText caches the selected text so SelectedText can be called from
	// another goroutine while the loop owns the selection and frame buffers.
	selectionText atomic.Pointer[string]
	// readerDone closes when the input reader goroutine exits, so stop can wait
	// for it before closing the reader it is using.
	readerDone chan struct{}
	// wakeBound reports that the application bound its state, which lets an idle
	// ticker skip drawing.
	wakeBound atomic.Bool
	// viewRevision counts changes to engine-owned view state that the element tree
	// does not describe, such as scrolling and the pointer selection. The loop draws
	// whenever it differs from drawnViewRevision.
	viewRevision uint64
	// drawnViewRevision is the viewRevision of the last completed frame.
	drawnViewRevision uint64
	// drawn reports that at least one frame has completed, so a skip cannot drop the
	// first frame.
	drawn bool
	// layout reuses wrapped text between frames.
	layout *element.LayoutCache
	// clock is the frame clock that element animations read and mark active.
	clock *element.AnimationClock
	// graphics owns the pictures the terminal holds and the transmissions the
	// next frame must write.
	graphics *imageSession
	// frameDelta is the time since the previous frame, handed to the frame builder.
	frameDelta time.Duration
}

// New prepares an engine for config. It rejects a screen mode that carries bits
// this build does not know and leaves the terminal untouched until Run.
func New(config Config) (*Engine, error) {
	if err := config.Mode.Validate(); err != nil {
		return nil, err
	}
	if config.In == nil {
		config.In = os.Stdin
	}
	if config.Out == nil {
		config.Out = os.Stdout
	}
	if config.MaxFPS <= 0 {
		config.MaxFPS = DefaultMaxFPS
	}
	config.MaxFPS = min(config.MaxFPS, maxFPS)
	return &Engine{
		config:    config,
		wake:      make(chan struct{}, 1),
		stateWake: make(chan struct{}, 1),
		layout:    element.NewLayoutCache(),
		clock:     element.NewAnimationClock(),
	}, nil
}

// Wake asks the loop to draw before the next tick regardless of the frame's
// recorded dependencies. It never blocks, and repeated calls coalesce into one
// frame.
func (e *Engine) Wake() {
	if e.wake == nil {
		return
	}
	e.forceDraw.Store(true)
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// WakeState asks the loop to check the frame's recorded dependencies without
// forcing a draw. A bound state update calls it so a mutation that changes what
// the last frame read draws a frame, and one that changes nothing is skipped.
func (e *Engine) WakeState() {
	if e.stateWake == nil {
		e.Wake()
		return
	}
	select {
	case e.stateWake <- struct{}{}:
	default:
	}
}

// EnableWake marks the loop as driven by state updates, so an idle ticker skips
// drawing.
func (e *Engine) EnableWake() {
	e.wakeBound.Store(true)
}

// Run draws the tree its argument returns on every frame until the user quits,
// then restores the terminal. hooks may be zero.
//
// Inline drawing asks the terminal where the cursor is before the first frame, so
// the block starts where the prompt left the cursor instead of on the bottom row. It
// asks again after a resize, so the block keeps its row. A terminal that does not
// answer gets the block on the bottom rows.
//
// Run reads keys on a goroutine for as long as the input stream blocks, so a
// stream that never returns leaves that goroutine behind when Run ends. A
// terminal returns as soon as the next key arrives.
func (e *Engine) Run(root func(Frame) element.Element, hooks Hooks) error {
	if root == nil {
		return ErrNilRoot
	}
	if err := e.start(); err != nil {
		e.stop()
		return err
	}
	defer e.stop()
	e.running.Store(true)
	defer e.running.Store(false)
	if hooks.Unmount != nil {
		defer hooks.Unmount()
	}
	if hooks.Mount != nil {
		hooks.Mount()
	}

	interval := frameInterval(e.config.MaxFPS)
	frames := time.NewTicker(interval)
	defer frames.Stop()
	events := make(chan pkginput.Event, 64)
	if e.reader != nil {
		done := make(chan struct{})
		e.readerDone = done
		go func() {
			defer close(done)
			readEventsWithColors(e.reader, events, e.reports, e.colors)
		}()
	}
	if e.state.Mode() == screen.Inline && e.output {
		if err := e.placeInline(); err != nil {
			return err
		}
	}
	resizes := make(chan os.Signal, 4)
	watchResize(resizes)
	defer watchResizeStop(resizes)

	var frameTimer *time.Timer
	var frameC <-chan time.Time
	stopTimer := func() {
		if frameTimer != nil && frameC != nil {
			if !frameTimer.Stop() {
				select {
				case <-frameTimer.C:
				default:
				}
			}
			frameC = nil
		}
	}
	defer func() {
		if frameTimer != nil {
			frameTimer.Stop()
		}
	}()
	var lastFrame time.Time
	dirty := true
	immediate := false
	for !e.state.Quitting() {
		e.applyPendingScroll()
		if dirty {
			wait := time.Until(lastFrame.Add(interval))
			if wait <= 0 || immediate {
				// Updates queued before this frame are about to be applied, so a wake
				// already waiting in the channel would only cause a duplicate frame.
				e.drainWake()
				now := time.Now()
				// The first frame has no previous frame to measure from, so its
				// delta is zero instead of now.Sub(zero), which overflows a
				// time.Duration.
				delta := time.Duration(0)
				if !lastFrame.IsZero() {
					delta = now.Sub(lastFrame)
				}
				forced := e.forceDraw.Swap(false)
				if hooks.Prepare != nil {
					frame := e.pendingFrame(delta)
					animating := e.animating(hooks)
					if !hooks.Prepare(frame) && !forced && !animating && !e.mustDraw() {
						// Keep lastFrame so the next real frame measures from the last drawn one.
						dirty = false
						immediate = false
						stopTimer()
						continue
					}
				}
				e.frameDelta = delta
				lastFrame = now
				if err := e.draw(root); err != nil {
					return err
				}
				focusChanged := e.applyFocusedInput(hooks)
				if focusChanged {
					e.forceDraw.Store(true)
				}
				dirty = e.animating(hooks) || focusChanged
				immediate = focusChanged
				stopTimer()
				continue
			}
			if frameC == nil {
				if frameTimer == nil {
					frameTimer = time.NewTimer(wait)
				} else {
					frameTimer.Reset(wait)
				}
				frameC = frameTimer.C
			}
		} else {
			stopTimer()
		}
		select {
		case <-frames.C:
			// Without a bound state the ticker triggers Prepare on every tick.
			if !e.wakeBound.Load() {
				dirty = true
			}
		case <-frameC:
			// The frame deadline passed. The loop top draws the pending frame.
			frameC = nil
		case event, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			if e.dispatch(event, hooks) {
				e.state.RequestQuit()
			}
			dirty = true
			immediate = true
		case <-resizes:
			// A dragged window delivers a burst of size signals. Coalesce them into
			// one resize, and always force a repaint so frame skipping cannot drop a
			// resize whose reported size did not change.
			drainResize(resizes)
			e.viewRevision++
			e.resize()
			dirty = true
			immediate = true
		case <-e.wake:
			dirty = true
		case <-e.stateWake:
			dirty = true
		case report := <-e.colors:
			if e.applySelectionColor(report) && e.selection != nil {
				e.viewRevision++
				dirty = true
			}
		}
	}
	return nil
}

// drainResize drops size signals already queued, so one repaint covers the whole
// burst a window drag produces.
func drainResize(signals <-chan os.Signal) {
	for {
		select {
		case <-signals:
		default:
			return
		}
	}
}

// drainWake drops wake signals queued before a frame that is about to apply them.
func (e *Engine) drainWake() {
	for {
		drained := false
		if e.wake != nil {
			select {
			case <-e.wake:
				drained = true
			default:
			}
		}
		if !drained && e.stateWake != nil {
			select {
			case <-e.stateWake:
				drained = true
			default:
			}
		}
		if !drained {
			return
		}
	}
}

// Flush sends buffered frame bytes to the terminal.
func (e *Engine) Flush() error {
	if e.term == nil {
		return nil
	}
	return e.term.Flush()
}

// Close restores the terminal if Run left it changed. It is safe to call more
// than once and safe to call before Run.
func (e *Engine) Close() error {
	if e.term == nil {
		return nil
	}
	return e.term.Close()
}

// start prepares the terminal and the frame buffers.
func (e *Engine) start() error {
	e.term = renderer.OpenTerminal(e.config.In, e.config.Out)
	e.output = e.term.IsTerminal()
	size, _ := e.term.Size()
	mode := screen.Resolve(e.config.Mode, e.output)
	e.state = state.New(mode, size.Width, size.Height)
	e.drawn = false
	e.viewRevision = 0
	e.drawnViewRevision = 0
	e.forceDraw.Store(false)
	e.focusKnown = false
	e.focusActive = false
	e.focusPath = nil
	e.focusInput = element.Input{}
	e.defaultCursor = element.InputCursor{}
	e.defaultCursorPath = nil
	e.defaultCursorValue = ""
	e.defaultCursorActive = false
	// The row the inline block starts on is unknown until the terminal reports its
	// cursor, which Run asks for before the first frame.
	e.blockTop = -1
	e.readerDone = nil
	e.pendingScroll.Store(0)
	e.selectionText.Store(nil)
	e.writer = renderer.NewWriter(e.term.Writer(), mode == screen.Inline)
	e.graphics = newImageSession(element.ResolveImageCapability(e.config.ImageProtocol, e.output))
	e.printStart = mode == screen.Inline
	e.wheel = wheelScroll{lines: e.config.WheelLines, accelerate: !terminalAcceleratesWheel()}
	e.front = renderer.NewBuffer(size.Width, size.Height)
	e.back = renderer.NewBuffer(size.Width, size.Height)
	reader, err := xinput.NewReader(e.term.In(), os.Getenv("TERM"), 0)
	if err != nil {
		return err
	}
	e.reader = reader
	e.reports = make(chan int, 1)
	e.colors = make(chan selectionColorReport, 4)
	if !e.output {
		return nil
	}
	if err := e.term.EnableRaw(); err != nil {
		return err
	}
	if err := e.term.HideCursor(); err != nil {
		return err
	}
	if mode == screen.Alt {
		if err := e.term.EnterAltScreen(); err != nil {
			return err
		}
	}
	sequence := enableKeyEvents
	if e.config.Mouse {
		sequence += selectionColorQueries
	}
	_, err = e.term.Writer().WriteString(sequence)
	return err
}

// stop restores the terminal and closes the inline block.
func (e *Engine) stop() {
	if e.term == nil {
		return
	}
	e.closeSync()
	e.stopReader()
	if e.state != nil && e.state.Mode() == screen.Inline && e.reserved > 0 {
		e.closeInlineBlock()
	}
	if e.output {
		e.setPointer(pointerDefault)
		_ = e.disableMouse()
		e.term.Writer().WriteString(disableKeyEvents)
	}
	if e.config.ClearOnExit {
		if sequences := e.graphics.Release(); len(sequences) > 0 {
			_, _ = e.term.Writer().WriteString(strings.Join(sequences, ""))
		}
	}
	_ = e.term.Close()
}

// readerStopTimeout bounds how long stop waits for the input reader goroutine to
// return after Cancel. A stream that cannot be canceled keeps its goroutine
// (documented on Run), and closing its reader underneath it would race.
const readerStopTimeout = 250 * time.Millisecond

// stopReader cancels the input reader, waits for its goroutine to exit, and then
// closes the reader. Closing without cancelling and joining raced the goroutine
// inside cancelreader, which reads the cancel pipe while Close destroys it.
func (e *Engine) stopReader() {
	if e.reader == nil {
		return
	}
	done := e.readerDone
	if done == nil {
		_ = e.reader.Close()
		return
	}
	e.reader.Cancel()
	select {
	case <-done:
		_ = e.reader.Close()
	case <-time.After(readerStopTimeout):
	}
}

// animating reports whether a motion value or an element animation still needs
// frames.
func (e *Engine) animating(hooks Hooks) bool {
	if hooks.Animating != nil && hooks.Animating() {
		return true
	}
	return e.clock != nil && e.clock.Active()
}

// applyFocusedInput calls the focus hook when the focused input changed since
// the last frame and records the focused input for the next frame.
func (e *Engine) applyFocusedInput(hooks Hooks) bool {
	field, path, ok := focusedInputPath(e.root, nil)
	if !ok {
		path = nil
	}
	if e.focusKnown && e.focusActive == ok && slices.Equal(e.focusPath, path) {
		return false
	}
	changed := false
	if hooks.FocusedInput != nil {
		if e.focusKnown && e.focusActive {
			hooks.FocusedInput(e.focusInput, false)
			changed = true
		}
		if ok {
			hooks.FocusedInput(field, true)
			changed = true
		}
	}
	e.focusKnown = true
	e.focusActive = ok
	e.focusPath = path
	if ok {
		e.focusInput = field
		e.defaultCursor = inputEndCursor(field.Value)
		e.defaultCursorPath = slices.Clone(path)
		e.defaultCursorValue = field.Value
		e.defaultCursorActive = true
	} else {
		e.focusInput = element.Input{}
		e.defaultCursor = element.InputCursor{}
		e.defaultCursorPath = nil
		e.defaultCursorValue = ""
		e.defaultCursorActive = false
	}
	return changed
}

// resolveDefaultInputCursor reports the engine-owned caret for the focused input
// at path, or false when path or value does not own one.
func (e *Engine) resolveDefaultInputCursor(path []int, value string) (element.InputCursor, bool) {
	if !e.defaultCursorActive || e.defaultCursorValue != value || !slices.Equal(e.defaultCursorPath, path) {
		return element.InputCursor{}, false
	}
	return e.defaultCursor, true
}

// draw paints one frame and sends the cells that changed since the last frame. The
// geometry of every painted element is kept as the frame tree.
func (e *Engine) draw(root func(Frame) element.Element) error {
	if e.clock != nil {
		e.clock.Advance(e.frameDelta)
		e.clock.Reset()
	}
	frame := e.frameContext()
	tree := root(frame)
	if tree == nil {
		return ErrNoElement
	}
	viewport := frame.Viewport
	// The alternate screen has no terminal-owned scrollback and the previous frame
	// may have painted more rows than this one needs. Remember how many rows the
	// screen showed so the rows left below a shorter frame can be erased.
	previousWindowRows := 0
	if e.state.Mode() == screen.Alt {
		previousWindowRows = min(e.treeHeight, viewport.Height)
	}
	// The tree is measured without a height limit: the buffers hold everything the frame
	// paints, and the terminal shows a window into them, so content above the window is
	// still ours and still on the terminal.
	frameEnv := element.WithAnimationClock(element.WithLayoutCache(element.Env{Terminal: viewport, Graphics: e.graphics.graphics()}, e.layout), e.clock)
	frameEnv = element.WithInputCursor(frameEnv, e.resolveDefaultInputCursor)
	measured := tree.Measure(element.Constraints{
		MaxWidth: viewport.Width,
		Env:      frameEnv,
	})
	treeHeight := max(measured.Height, 1)
	windowRows := min(treeHeight, viewport.Height)
	offset := treeHeight - windowRows
	if e.state.Mode() == screen.Alt {
		// The alternate screen has no scrollback for the terminal to own, so the engine
		// owns the viewport: scrollOffset counts the rows the window sits above the tail.
		if treeHeight > e.treeHeight && e.scrollOffset > 0 {
			// Rows that arrive while a reader is scrolled back must not move the view.
			e.scrollOffset += treeHeight - e.treeHeight
		}
		limit := treeHeight - windowRows
		e.scrollOffset = min(max(e.scrollOffset, 0), limit)
		offset = limit - e.scrollOffset
	}
	rect := frameRect(element.Size{Width: measured.Width, Height: treeHeight}, viewport, e.state.Mode())
	repaintWindow := false
	if e.state.Mode() == screen.Inline && !e.reflow && !e.printStart {
		fitsNow := treeHeight <= viewport.Height
		fitsBefore := e.treeHeight <= viewport.Height
		switch {
		case fitsNow && fitsBefore && windowRows > e.reserved && e.blockTop >= 0 && e.treeHeight > 0:
			// The block grows inside the viewport: reserve the new rows below it and keep
			// the rows already painted so the next diff updates only what changed.
			if err := e.extendInline(windowRows, viewport.Height); err != nil {
				return err
			}
		case fitsNow && fitsBefore && windowRows < e.reserved && e.blockTop >= 0 && e.treeHeight > 0:
			// The block shrinks inside the viewport: clear only the rows that left it.
			if err := e.shrinkInline(windowRows, viewport.Height); err != nil {
				return err
			}
		case windowRows != e.reserved:
			if err := e.reanchorInline(windowRows, viewport.Height); err != nil {
				return err
			}
			// A re-anchor erases the block, so the terminal holds nothing of the previous
			// frame and every cell of the window has to be written again.
			e.front.Clear()
		case treeHeight > e.treeHeight && e.treeHeight >= viewport.Height:
			// Every appended row moves the window down by one. Scrolling the terminal is what
			// hands the rows that leave the window to its scrollback.
			if err := e.scrollInline(treeHeight-e.treeHeight, viewport.Height); err != nil {
				return err
			}
		case treeHeight != e.treeHeight:
			// The frame stayed taller than the viewport and changed height without
			// appending at the tail: the window moved inside the frame. Re-anchoring
			// would erase the block and reprint it below the previous copy in
			// scrollback, so the visible window is repainted in place instead.
			repaintWindow = true
		}
	}
	e.treeHeight = treeHeight
	e.windowTop = offset
	e.contentHeight = rect.Height
	frameEnv.Element = rect.Size()
	env := frameEnv
	if e.front.Size().Width == viewport.Width {
		// The same width and a taller frame: the rows already painted stay, which is what
		// makes an appended row cost only that row. A shorter inline frame that still fits
		// the viewport keeps its remaining rows for the diff.
		if treeHeight > e.front.Size().Height {
			e.front.Grow(treeHeight)
		} else if e.state.Mode() == screen.Inline && treeHeight < e.front.Size().Height {
			e.front.Truncate(treeHeight)
		}
	}
	e.back.Prepare(e.front, viewport.Width, treeHeight)
	painter := element.NewPainterIn(e.back, element.Rect{Width: viewport.Width, Height: treeHeight}, env)
	tree.Paint(painter)
	e.back.FinishFrame(e.front)
	if e.selection != nil {
		e.selection.Highlight(e.back)
	}
	e.frame = element.Rect{Width: viewport.Width, Height: treeHeight}
	e.nodes = painter.Nodes()
	e.root = element.Node{Element: tree, Rect: e.frame, Ink: painter.Ink(), Env: env, Children: e.nodes}
	if e.config.Mouse && e.output && !e.mouse {
		if err := e.enableMouse(); err != nil {
			return err
		}
	}
	// The transmission has to reach the terminal before the placeholder cells
	// that reference it, so it is written to the same buffered stream first.
	if sequences := e.graphics.Frame(); len(sequences) > 0 {
		if _, err := e.term.Writer().WriteString(strings.Join(sequences, "")); err != nil {
			return err
		}
	}
	if e.reflow {
		if err := e.reflowInline(e.back); err != nil {
			return err
		}
		e.reflow = false
	} else if e.printStart && e.state.Mode() == screen.Inline {
		// The first inline frame prints every row from the cursor, so content that does not
		// fit stays above the block in the terminal instead of never being drawn.
		if err := e.printStartInline(e.back, viewport, windowRows); err != nil {
			return err
		}
	} else if repaintWindow {
		// The window moved inside an inline frame that still overflows the viewport.
		// Paint the visible rows from the buffer without touching scrollback.
		if err := e.writer.WriteRows(e.back, e.windowTop, windowRows); err != nil {
			return err
		}
	} else if e.state.Mode() == screen.Alt && e.windowTop != e.prevWindowTop {
		// The window moved inside the frame, so the screen rows hold different cells even
		// though the buffer did not change: the window is painted again from the buffer.
		if err := e.writer.WriteRows(e.back, e.windowTop, windowRows); err != nil {
			return err
		}
	} else if err := e.writer.WriteWindow(e.front, e.back, e.windowTop); err != nil {
		return err
	}
	if e.state.Mode() == screen.Alt && windowRows < previousWindowRows {
		// A shorter frame leaves the rows it no longer covers holding the previous
		// frame's cells. Inline drawing erases those rows through shrinkInline; the
		// alternate screen has no scrollback and needs the same erase here.
		if err := e.clearAltBelow(windowRows); err != nil {
			return err
		}
	}
	e.prevWindowTop = e.windowTop
	e.closeSync()
	if err := e.term.Flush(); err != nil {
		return err
	}
	e.front, e.back = e.back, e.front
	e.cacheSelectedText()
	e.drawn = true
	e.drawnViewRevision = e.viewRevision
	return nil
}

// clearAltBelow erases the alternate-screen rows from rows to the bottom of the
// screen. rows is the count of rows the new frame keeps, so the cursor moves to
// the row just below them and clears the rest.
func (e *Engine) clearAltBelow(rows int) error {
	_, err := fmt.Fprintf(e.term.Writer(), "\x1b[%d;1H%s", max(rows, 0)+1, eraseBelow)
	return err
}

// mustDraw reports whether the engine has a view change of its own that forces a
// frame regardless of the dependencies the root builder records.
func (e *Engine) mustDraw() bool {
	return !e.drawn || e.viewRevision != e.drawnViewRevision || e.reflow
}

// pendingFrame reports the frame the loop will draw next without advancing the frame
// count. The Prepare hook reads it to step animations for the elapsed delta before
// the engine decides whether to skip the frame.
func (e *Engine) pendingFrame(delta time.Duration) Frame {
	viewport := e.state.Size()
	rect := element.Rect{Width: viewport.Width, Height: viewport.Height}
	if e.state.Mode() == screen.Inline {
		rect.Height = min(max(e.contentHeight, 1), viewport.Height)
	}
	return Frame{
		Viewport: viewport,
		Rect:     rect,
		Number:   e.state.Frames() + 1,
		Delta:    delta,
	}
}

// frameContext reports the frame the loop draws next.
func (e *Engine) frameContext() Frame {
	viewport := e.state.Size()
	rect := element.Rect{Width: viewport.Width, Height: viewport.Height}
	if e.state.Mode() == screen.Inline {
		rect.Height = min(max(e.contentHeight, 1), viewport.Height)
	}
	return Frame{Viewport: viewport, Rect: rect, Number: e.state.NextFrame(), Delta: e.frameDelta}
}

// resize reacts to a terminal size change reported by the operating system.
func (e *Engine) resize() {
	size, _ := e.term.Size()
	e.resizeTo(size)
}

// resizeTo reacts to a new terminal size. The front buffer is dropped so the next
// frame repaints every row. Inline drawing clears the screen and draws from the first
// row, because the size change reflowed the block to a row that cannot be mapped; this
// is what pi's inline renderer does on every width or height change. The alternate
// screen is cleared for the same reason.
func (e *Engine) resizeTo(size element.Size) {
	previous := e.state.Size()
	if !e.state.Resize(size.Width, size.Height) {
		return
	}
	e.viewRevision++
	// Every cell is laid out again for the new size, so both buffers take the new
	// geometry and the previous frame is emptied: the next frame writes every cell the
	// tree paints instead of diffing against cells that belong to the old size.
	e.front.Resize(size.Width, size.Height)
	e.front.Clear()
	e.back.Resize(size.Width, size.Height)
	e.contentHeight = 0
	e.treeHeight = 0
	e.selection = nil
	e.cacheSelectedText()
	e.pressing = false
	e.pressSelectable = false
	e.selectBounds = element.Rect{}
	e.dragged = false
	e.scrollDrag = nil
	if e.state.Mode() == screen.Inline {
		if previous.Width != size.Width {
			// A width change rewraps every row, so what the terminal holds is stale down to
			// its scrollback. The next frame clears both and prints the whole frame again.
			e.reflow = true
			e.reserved = 0
			e.blockTop = 0
			return
		}
		// A height change only decides how much of the frame fits, so the block is cleared
		// and drawn again from the first row, the way pi's inline renderer does it.
		e.openSync()
		_, _ = e.term.Writer().WriteString(eraseScreen + cursorHome)
		e.reserved = 0
		e.blockTop = 0
		return
	}
	if e.output {
		_, _ = e.term.Writer().WriteString(eraseScreen)
	}
}

// openSync starts a synchronized output block unless one is already open, so the erase
// a resize writes and the frame that follows reach the terminal as one update.
func (e *Engine) openSync() {
	if e.syncing {
		return
	}
	e.syncing = true
	_, _ = e.term.Writer().WriteString(beginSync)
}

// closeSync ends the synchronized output block openSync started, if one is open.
func (e *Engine) closeSync() {
	if !e.syncing {
		return
	}
	e.syncing = false
	_, _ = e.term.Writer().WriteString(endSync)
}

// frameRect reports the rect one frame occupies: the whole viewport on the alternate
// screen, and the height the content asks for inline, both clipped to the viewport.
// measured is the size the tree asked for, which may be taller than the viewport.
func frameRect(measured element.Size, viewport element.Size, mode screen.Mode) element.Rect {
	rect := element.Rect{Width: viewport.Width, Height: viewport.Height}
	if mode == screen.Alt {
		return rect
	}
	rect.Height = min(max(measured.Height, 1), viewport.Height)
	return rect
}

// frameInterval reports how long one frame may take at fps.
func frameInterval(fps int) time.Duration {
	if fps <= 0 {
		fps = DefaultMaxFPS
	}
	return time.Second / time.Duration(min(fps, maxFPS))
}
