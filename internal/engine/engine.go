// Package engine, nicknamed the sheep render engine, runs the frame loop of a
// ranch application. It asks the application for an element tree, paints it into
// a cell buffer, and sends only the cells that changed to the terminal.
package engine

import (
	"io"
	"os"
	"runtime"
	"slices"
	"sync/atomic"
	"time"

	"github.com/bluespada/ranch/internal/input"
	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/internal/sheep"
	"github.com/bluespada/ranch/internal/state"
	"github.com/bluespada/ranch/pkg/element"
	pkginput "github.com/bluespada/ranch/pkg/input"
	prettyerrors "github.com/bluespada/ranch/pkg/pretty-errors"
	"github.com/bluespada/ranch/pkg/screen"
	"github.com/bluespada/ranch/pkg/style"
)

// DefaultMaxFPS is the frame rate the engine draws at when the application does
// not ask for one.
const DefaultMaxFPS = 60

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
	// Paste runs for a bracketed paste no focused Input consumed. It reports
	// whether the application handled the paste.
	Paste func(paste pkginput.Paste) bool
	// Animating reports whether an animation still needs frames. While it returns
	// true the loop keeps drawing at the frame rate instead of going idle.
	Animating func() bool
	// Prepare runs before each frame attempt. It applies queued state updates and
	// steps animations, and reports whether the frame has to be built. A bool
	// result keeps the original contract: true builds a fresh tree, false skips.
	// A PrepareResult with a cached tree skips the root builder and repaints only
	// the reported damage rects; a nil tree builds a fresh frame.
	Prepare func(Frame) PrepareResult
}

// Plan describes what the engine has to redraw. A nil Tree means the root
// builder has to run; otherwise the engine draws Tree. Regions limits the
// frame buffer writes to cached scopes whose cells changed, and Full asks for
// a whole-frame repaint.
type Plan struct {
	Tree    element.Element
	Regions []element.Rect
	Full    bool
	// Stable reports that the prepared tree is the cached previous tree with no
	// scope rebuild, so its measure is unchanged when the viewport is the same.
	Stable bool
}

// RetainedCells records the painted cells of a scope that was skipped in the
// current frame. The runtime passes them to the engine so the back buffer keeps
// their content and image registrations.
type RetainedCells struct {
	Rect  element.Rect
	Width int
	// Raw is the pointer-free retained cell snapshot. When it is set, restore
	// copies it directly instead of converting Cells.
	Raw   []renderer.RetainedCell
	Cells []renderer.Cell
	Marks []string
}

// PrepareResult is the value a Prepare hook returns. A nil Tree keeps the old
// bool behavior: true builds a fresh tree, false skips the frame. A non-nil
// Tree is drawn without calling the root builder, making incremental scope
// caching possible.
type PrepareResult struct {
	Tree     element.Element
	Rects    []element.Rect
	Retained []RetainedCells
	Full     bool
	Frames   bool
	// Stable reports that no scope rebuilt and the cached tree is unchanged.
	Stable bool
}

// RequestQuit asks the loop to stop after the current frame, the same way a
// quit key does. It is safe to call from any goroutine, including while Run is
// still starting, so it reads the state Run installs through an atomic pointer.
func (e *Engine) RequestQuit() {
	if e == nil {
		return
	}
	loopState := e.statePtr.Load()
	if loopState == nil {
		return
	}
	loopState.RequestQuit()
	if e.wake != nil {
		select {
		case e.wake <- struct{}{}:
		default:
		}
	}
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
	// Drag is the active pointer drag for the frame, nil when none is active.
	Drag *element.DragState
	// Keys is the held-key table of the frame, nil outside a running loop.
	Keys *element.KeyState
	// Mode is the screen mode the frame is drawn with.
	Mode screen.Mode
	// AnimationOnly reports that a timer-only animation frame asked for this
	// draw; no input, wake, resize, or state invalidation changed the tree.
	AnimationOnly bool
	// Resized reports that the engine ran its resize lifecycle since the last
	// frame. A forced resize from Revalidate sets it too, so both paths rebuild
	// the same way.
	Resized bool
}

// Config configures one engine run.
type Config struct {
	// Mode requests the screen mode. screen.Resolve decides which one is used.
	Mode screen.Mode
	// MaxFPS caps timer-scheduled frame draws per second, such as animations
	// and periodic repaints. Input, resize, bound state changes, and Wake draw
	// immediately. Values that are not positive fall back to DefaultMaxFPS,
	// values above 240 are clamped.
	MaxFPS int
	// CtrlCExit makes Control-C stop the loop. When it is off, no key stops the
	// loop unless the application binds it and calls Runtime.Quit.
	CtrlCExit bool
	// ClearOnExit erases the inline block when the loop ends and deletes the images
	// the run transmitted. Without it, the block stays on screen and transmitted
	// images stay in the terminal so placeholder cells keep drawing from the
	// visible frame or scrollback.
	ClearOnExit bool
	// Debug prints the recovered panic report to Out after the terminal is
	// restored, so it stays in the scrollback like ordinary command output.
	// Nothing is printed when Out is not a terminal.
	Debug bool
	// Mouse asks the terminal to report pointer events, which is what makes OnClick
	// run. Reporting takes the mouse away from the terminal: while it is on, dragging
	// over text selects it inside the application instead of in the terminal.
	Mouse bool
	// Hover asks the terminal to report pointer motion without a button, so the
	// engine can change the pointer shape over resizable box edges. It requires
	// Mouse. The caller chooses the default.
	Hover bool
	// BracketedPaste asks the terminal to wrap pasted text in paste markers
	// so it arrives as one Paste event instead of a burst of keys.
	BracketedPaste bool
	// WheelLines is how many rows one wheel event scrolls the alternate screen. Zero asks
	// for the accelerated behaviour: one row for an isolated notch, up to six for a fast
	// spin. Terminals that already accelerate wheel input themselves always move one row.
	WheelLines int
	// DisableSmoothScroll turns off the default eased wheel scrolling, which
	// animates the offset to its target and decelerates to a stop.
	DisableSmoothScroll bool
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
	reader *input.Reader
	// events collects input between the reader goroutine and the frame loop.
	events *eventQueue
	// readerPanic holds a panic recovered on the input reader goroutine, so Run
	// stops and returns it instead of the process dying on that goroutine.
	readerPanic atomic.Pointer[PanicError]
	readerError atomic.Pointer[inputFailure]
	// workerPanic holds the first panic reported by an application worker
	// goroutine, so Run stops and returns it.
	workerPanic atomic.Pointer[PanicError]
	// statePtr mirrors state for RequestQuit, which other goroutines call while
	// start may still be installing the state.
	statePtr atomic.Pointer[state.Runtime]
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
	// focusScratch backs the focused-input walk so a tree with or without a
	// focused input allocates no path slice per node.
	focusScratch []int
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
	bracketedPaste      bool
	// syncing reports whether a synchronized output block is open.
	syncing bool
	// windowTop is the frame row the first row of the screen holds. Everything above
	// it has scrolled into the terminal's scrollback and is never written again.
	windowTop int
	// inlineWindowValid reports that front holds the inline window rows at
	// prevWindowTop, so the next inline frame can diff against them.
	inlineWindowValid bool
	// frameCache holds the whole inline frame in logical frame rows. It is the
	// source a reprint (first frame, reflow, a whole-screen scroll) prints from
	// and it is never diffed.
	frameCache *renderer.Buffer
	// paintingFull reports that the current paint covers the whole frame, so
	// an element asking for the inline window paints every row.
	paintingFull bool
	// copyCells and copyMarks back the row copies between the inline window
	// buffers and the frame cache.
	copyCells []renderer.RetainedCell
	copyMarks []string
	// reflow reports that the whole frame must be printed again, because a width change
	// made every row the terminal holds stale.
	reflow bool
	// scrollPrint reports that the inline block grew by at least a viewport in
	// one frame, so the frame is printed from scrollPrintFrom instead of diffed
	// into a screen that scrolled past the rows in between.
	scrollPrint bool
	// scrollPrintFrom is the buffer row scrollPrint starts printing at.
	scrollPrintFrom int
	// resized reports that the terminal size changed since the last frame, so the
	// alternate-screen scroll offset does not treat new content height as appended
	// rows.
	resized bool
	// modeSwitched reports that the last frame drew the previous screen mode, so
	// the next frame must repaint every cell.
	modeSwitched bool
	// scrollOffset counts the rows the alternate screen window sits above the tail, which is
	// the scrollback the application owns because a terminal keeps none there.
	scrollOffset int
	// prevWindowTop is the buffer row the screen started at on the last frame, so a window
	// that moved can be painted again.
	prevWindowTop int
	// wheel turns wheel events into a row count.
	wheel wheelScroll
	// scroll owns offsets and activity for automatic scroll views.
	scroll scrollState
	// hideAt is the earliest time a timed repaint is due, such as a scrollbar
	// auto-hide. Paint replaces it on every frame; zero means none.
	hideAt time.Time
	// now is the clock the wheel accelerator reads; nil means time.Now.
	now func() time.Time
	// resize carries a resize request into the frame loop, from the SIGWINCH
	// watcher or from Revalidate.
	resize chan struct{}
	// frames counts completed frames for callers that need to wait for a draw.
	frames atomic.Uint64
	// completion runs after each frame with the count of completed frames.
	completion func(uint64)
	// printStart reports that the first inline frame still has to print its whole content,
	// so a first frame taller than the screen leaves its rows in the terminal.
	printStart bool
	// selection is the text selection the pointer is dragging, or nil when none is
	// active.
	selection *renderer.Selection
	// pressing reports whether the left button is down.
	pressing bool
	// hoverPath is the painted path of the hovered node on the last motion.
	hoverPath []int
	// hoverLeave runs when the pointer leaves the hovered node.
	hoverLeave func()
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
	// scrollDrag maps pointer points to automatic scroll commands, or nil when
	// the press did not land on a scrollbar.
	scrollDrag func(element.Point) element.ScrollCommand
	// resizing is the edge handler the pointer is dragging, or nil when no resize
	// is active.
	resizing func(element.Size)
	// resizeEdges are the box edges the active resize drag moves.
	resizeEdges element.ResizeEdges
	// resizeStart is the node rect at the press that started the resize drag.
	resizeStart element.Rect
	// resizeLimits bounds the size resolved by the active resize drag.
	resizeLimits element.ResizeLimits
	// resizePoint is the frame cell where the active resize press landed.
	resizePoint element.Point
	// drag holds the callbacks of the element whose pointer drag is active, and
	// dragActive reports whether a drag is active. dragPending reports a press
	// on a value drag that has not left its cell.
	drag        element.DragCallbacks
	dragActive  bool
	dragPending bool
	// dragStart is the frame cell where the active drag press landed, and
	// dragPoint is the last drag pointer cell.
	dragStart element.Point
	dragPoint element.Point
	// dragTarget is the drop zone under the pointer, when dragHasTarget is true.
	dragTarget    element.DropTarget
	dragHasTarget bool
	// frameDrag is the drag state handed to the frame being built. It is reused
	// so a steady frame does not allocate.
	frameDrag element.DragState
	// keyState tracks which keys are held and which changed this frame. It is
	// updated on every key event before any handler runs.
	keyState element.KeyState
	// smooth enables eased wheel scrolling, and smoothScrolls holds the active
	// wheel targets animating toward their offsets.
	smooth        bool
	smoothScrolls []smoothScroll
	// pointer is the mouse pointer shape last sent to the terminal, empty when
	// none has been sent.
	pointer string
	// wake carries a request to draw a frame. The channel holds at most one signal,
	// so a burst of state updates produces one frame.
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
	// selectionText caches the selected text as an atomic pointer so
	// SelectedText can be called from another goroutine while the loop owns the
	// selection and frame buffers.
	selectionText atomic.Pointer[string]
	// painter is the root painter reused across frames, keeping its arena and
	// node slice capacity so a steady frame does not allocate them.
	painter *element.Painter
	// replayPainter paints only animated elements on a stable frame, with its
	// own arena so the full-frame node tree stays intact for hit testing.
	replayPainter *element.Painter
	// animations holds the Animate contexts recorded by the last painted frame.
	animations []renderer.AnimationRecord
	// nativeCursor is the caret cell recorded by the last painted frame for an
	// Input with CursorNative set.
	nativeCursor    element.Rect
	nativeCursorSet bool
	// nativeCursorShown reports that the terminal cursor is visible at
	// nativeCursor instead of parked and hidden.
	nativeCursorShown bool
	// measuredSize caches the last tree measure so a stable frame skips it.
	measuredSize     element.Size
	measuredViewport element.Size
	measuredMode     screen.Mode
	measuredValid    bool
	// cursorSource is the input cursor source bound once for the frame env.
	cursorSource element.InputCursorSource
	// readerDone closes when the input reader goroutine exits, so stop can wait
	// for it before closing the reader it is using.
	readerDone chan struct{}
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
	// retained holds cells painted by scopes that were skipped in the current frame.
	// The rects are in frame coordinates and use the same Cell layout as Buffer.
	retained []retainedCells
	// viewDamage is the old and new caret or selection rectangles the engine owns.
	// They are added to a cached-tree frame's repaint regions, so a focus switch or
	// selection drag does not force a whole-frame repaint.
	viewDamage []element.Rect
	// viewPending is the next batch of engine-owned damage.
	viewPending []element.Rect
	// regionsScratch backs a cached-tree plan's regions so its slice is reused.
	regionsScratch []element.Rect
	// pool is the fixed worker set for parallel pure buffer passes.
	pool *sheep.Pool
	// pendingMode holds a requested screen mode, or -1 when none is queued.
	pendingMode atomic.Int32
	// effective is the screen mode the loop currently draws with.
	effective atomic.Int32
}

type inputFailure struct {
	err error
}

type retainedCells struct {
	rect  element.Rect
	width int
	raw   []renderer.RetainedCell
	cells []renderer.Cell
	marks []string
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
	engine := &Engine{
		config:    config,
		wake:      make(chan struct{}, 1),
		stateWake: make(chan struct{}, 1),
		resize:    make(chan struct{}, 1),
		layout:    element.NewLayoutCache(),
		clock:     element.NewAnimationClock(),
	}
	engine.cursorSource = engine.resolveDefaultInputCursor
	engine.pendingMode.Store(-1)
	return engine, nil
}

// SetMode asks the running loop to switch the screen buffer mode. The mode is
// validated here and resolved against the output stream by the loop. Repeated
// requests coalesce to the last one. It never blocks.
func (e *Engine) SetMode(mode screen.Mode) error {
	if err := mode.Validate(); err != nil {
		return err
	}
	e.pendingMode.Store(int32(mode))
	e.Wake()
	return nil
}

// Mode reports the effective screen mode of the current or last run. Before a
// run starts it reports the queued request or the configured mode.
func (e *Engine) Mode() screen.Mode {
	if mode := e.effective.Load(); mode != 0 {
		return screen.Mode(mode)
	}
	if pending := e.pendingMode.Load(); pending >= 0 {
		return screen.Mode(pending)
	}
	return e.config.Mode
}

// InlineWindow reports the frame rows the inline screen currently shows: the
// frame row at the top of the screen and the rows it holds. ok is false when
// the whole frame is painted, for the first frame, a reflow, a width change,
// or a frame that scrolls the block in whole.
func (e *Engine) InlineWindow() (top, height int, ok bool) {
	if e == nil || e.state == nil || e.state.Mode() != screen.Inline {
		return 0, 0, false
	}
	if e.paintingFull || e.printStart || e.reflow || e.scrollPrint || e.modeSwitched || e.windowTop <= 0 || e.treeHeight <= 0 {
		return 0, 0, false
	}
	return e.windowTop, min(e.treeHeight, e.state.Size().Height), true
}

// MouseEnabled reports whether the loop asks the terminal for pointer events.
func (e *Engine) MouseEnabled() bool {
	if e == nil {
		return false
	}
	return e.config.Mouse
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

// RequestReflow asks the next inline frame to clear the screen and scrollback
// and print its whole content again, the same way a width change does. An
// inline frame shows a window of the tree on the screen, so a change to the
// rows above the window cannot be written without printing the rows again.
// Alternate-screen frames repaint their window already. It is called on the
// loop goroutine, from the Prepare hook.
func (e *Engine) RequestReflow() {
	if e == nil || e.state == nil {
		return
	}
	if e.state.Mode() == screen.Inline {
		e.reflow = true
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

// ResizeNotifier asks the loop to reread the terminal size. It never blocks.
// It runs the same resize handler as a terminal resize and Revalidate.
func (e *Engine) ResizeNotifier() {
	e.requestResize()
}

func (e *Engine) requestResize() {
	if e.resize == nil {
		return
	}
	select {
	case e.resize <- struct{}{}:
	default:
	}
}

// Frames reports how many frames completed in the current or last run.
func (e *Engine) Frames() uint64 { return e.frames.Load() }

// SetClock replaces the animation clock and time source. Call it before Run.
func (e *Engine) SetClock(clock *element.AnimationClock, now func() time.Time) {
	if clock != nil {
		e.clock = clock
	}
	e.now = now
}

// SetCompletion installs a callback run after each completed frame.
func (e *Engine) SetCompletion(fn func(uint64)) { e.completion = fn }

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
func (e *Engine) Run(root func(Frame) element.Element, hooks Hooks) (err error) {
	if root == nil {
		return ErrNilRoot
	}
	if err := e.start(); err != nil {
		e.stop()
		return err
	}
	// Registered before e.stop so it runs after the terminal is restored.
	defer func() {
		if panicErr, ok := err.(*PanicError); ok && e.config.Debug && e.output {
			_ = prettyerrors.Write(e.config.Out, prettyerrors.FromPanic(panicErr.Value, panicErr.Stack))
		}
	}()
	defer e.stop()
	e.running.Store(true)
	defer e.running.Store(false)
	interval := frameInterval(e.config.MaxFPS)
	e.events = newEventQueue()
	e.readerPanic.Store(nil)
	e.readerError.Store(nil)
	e.workerPanic.Store(nil)
	if e.reader != nil {
		done := make(chan struct{})
		e.readerDone = done
		go func() {
			defer close(done)
			var readErr error
			panicErr := guard(func() {
				readErr = readEventsWithColors(e.reader, e.events, e.reports, e.colors)
			})
			if panicErr != nil {
				e.readerPanic.Store(panicErr)
			} else if readErr != nil {
				e.readerError.Store(&inputFailure{err: readErr})
			}
			if panicErr != nil || readErr != nil {
				e.RequestQuit()
			}
		}()
	}
	if hooks.Unmount != nil {
		defer func() {
			if unmountErr := guard(hooks.Unmount); unmountErr != nil && err == nil {
				err = unmountErr
			}
		}()
	}
	// A panic in Render, a scope build, a state mutation, an element, or an input
	// handler becomes the error Run returns after e.stop restores the terminal.
	defer func() {
		if value := recover(); value != nil {
			err = recoverPanic(value)
		}
	}()
	if hooks.Mount != nil {
		if mountErr := guard(hooks.Mount); mountErr != nil {
			return mountErr
		}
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
	var hideTimer *time.Timer
	var hideC <-chan time.Time
	stopHide := func() {
		if hideTimer != nil && hideC != nil {
			if !hideTimer.Stop() {
				select {
				case <-hideTimer.C:
				default:
				}
			}
			hideC = nil
		}
	}
	defer func() {
		if frameTimer != nil {
			frameTimer.Stop()
		}
		if hideTimer != nil {
			hideTimer.Stop()
		}
	}()
	var lastFrame time.Time
	dirty := true
	immediate := false
	animationOnly := false
	for !e.state.Quitting() {
		e.applyPendingMode()
		e.applyPendingScroll()
		if dirty {
			wait := time.Until(lastFrame.Add(interval))
			if wait <= 0 || immediate {
				e.drainWake()
				now := time.Now()
				// The first frame has no previous frame, so keep delta at zero.
				delta := time.Duration(0)
				if !lastFrame.IsZero() {
					delta = now.Sub(lastFrame)
				}
				e.stepSmoothScroll(delta)
				forced := e.forceDraw.Swap(false)
				plan := Plan{Full: true}
				build := true
				e.retained = e.retained[:0]
				e.viewDamage = e.consumeViewDamage()
				if hooks.Prepare != nil {
					frame := e.pendingFrame(delta)
					frame.AnimationOnly = animationOnly && !forced && !e.mustDraw()
					animating := e.animating(hooks)
					result := hooks.Prepare(frame)
					build = result.Tree == nil
					if build {
						plan = Plan{Full: true}
						if !result.Frames && !forced && !animating && !e.mustDraw() {
							dirty = false
							immediate = false
							stopTimer()
							continue
						}
					} else {
						regions := append(e.regionsScratch[:0], result.Rects...)
						regions = append(regions, e.viewDamage...)
						e.regionsScratch = regions
						plan = Plan{Tree: result.Tree, Regions: regions, Full: result.Full, Stable: result.Stable}
						for _, block := range result.Retained {
							e.retained = append(e.retained, retainedCells{
								rect: block.Rect, width: block.Width, raw: block.Raw, cells: block.Cells, marks: block.Marks,
							})
						}
					}
					if !build && !result.Frames && !result.Full && !forced && !animating && !e.mustDraw() {
						dirty = false
						immediate = false
						stopTimer()
						continue
					}
				}
				e.frameDelta = delta
				lastFrame = now
				if err := e.drawPlan(root, plan, build); err != nil {
					return err
				}
				e.scroll.prune(e.root)
				_ = e.applyFocusedInput()
				animating := e.animating(hooks)
				dirty = animating || e.smoothScrollActive()
				animationOnly = animating && !e.smoothScrollActive()
				immediate = false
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
		// Schedule the next timed repaint, such as a scrollbar auto-hide, when
		// no frame is already pending.
		switch {
		case dirty || e.hideAt.IsZero():
			stopHide()
		default:
			wait := e.hideAt.Sub(e.nowTime())
			if wait <= 0 {
				stopHide()
				e.forceDraw.Store(true)
				dirty = true
				immediate = true
				continue
			}
			if hideC == nil {
				if hideTimer == nil {
					hideTimer = time.NewTimer(wait)
				} else {
					hideTimer.Reset(wait)
				}
				hideC = hideTimer.C
			}
		}
		select {
		case <-frameC:
			frameC = nil
		case <-hideC:
			hideC = nil
			e.forceDraw.Store(true)
			dirty = true
			immediate = true
			animationOnly = false
		case <-e.events.wake:
			pending := e.events.drain()
			if len(pending) == 0 {
				continue
			}
			for _, event := range pending {
				if e.dispatch(event, hooks) {
					e.state.RequestQuit()
					break
				}
			}
			dirty = true
			immediate = true
			animationOnly = false
		case <-resizes:
			// Coalesce a window-drag burst into one forced repaint.
			drainResize(resizes)
			e.handleResize()
			dirty = true
			immediate = true
			animationOnly = false
		case <-e.resize:
			e.handleResize()
			dirty = true
			immediate = true
			animationOnly = false
		case <-e.wake:
			dirty = true
			immediate = true
			animationOnly = false
		case <-e.stateWake:
			dirty = true
			immediate = true
			animationOnly = false
		case report := <-e.colors:
			if e.applySelectionColor(report) && e.selection != nil {
				e.viewRevision++
				dirty = true
				animationOnly = false
			}
		}
	}
	if readerErr := e.readerPanic.Load(); readerErr != nil {
		return readerErr
	}
	if readerErr := e.readerError.Load(); readerErr != nil {
		return readerErr.err
	}
	if workerErr := e.workerPanic.Load(); workerErr != nil {
		return workerErr
	}
	return nil
}

// ReportPanic stops the loop and makes Run return err. It reports false when
// no loop is running to receive the panic.
func (e *Engine) ReportPanic(err *PanicError) bool {
	if e == nil || err == nil || !e.running.Load() {
		return false
	}
	e.workerPanic.CompareAndSwap(nil, err)
	e.RequestQuit()
	return true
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

// closeBuffers releases the frame grids owned by the engine.
func (e *Engine) closeBuffers() {
	for _, b := range []*renderer.Buffer{e.front, e.back, e.frameCache} {
		if b != nil {
			b.Close()
		}
	}
	e.front, e.back, e.frameCache = nil, nil, nil
}

// Close restores the terminal if Run left it changed. It is safe to call more
// than once and safe to call before Run.
func (e *Engine) Close() error {
	e.closeBuffers()
	if e.pool != nil {
		e.pool.Close()
		e.pool = nil
	}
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
	requested := e.config.Mode
	if pending := e.pendingMode.Load(); pending >= 0 {
		requested = screen.Mode(pending)
	}
	e.pendingMode.Store(-1)
	mode := screen.Resolve(requested, e.output)
	size.Width, size.Height = state.ClampSize(size.Width, size.Height)
	e.state = state.New(mode, size.Width, size.Height)
	e.statePtr.Store(e.state)
	e.effective.Store(int32(mode))
	e.resized = false
	e.drawn = false
	e.viewRevision = 0
	e.drawnViewRevision = 0
	e.modeSwitched = false
	e.forceDraw.Store(false)
	e.windowTop = 0
	e.prevWindowTop = 0
	e.inlineWindowValid = false
	e.closeBuffers()
	e.focusKnown = false
	e.focusActive = false
	e.focusPath = nil
	e.defaultCursor = element.InputCursor{}
	e.defaultCursorPath = nil
	e.defaultCursorValue = ""
	e.defaultCursorActive = false
	e.nativeCursor = element.Rect{}
	e.nativeCursorSet = false
	e.nativeCursorShown = false
	// The row the inline block starts on is unknown until the terminal reports its
	// cursor, which Run asks for before the first frame.
	e.blockTop = -1
	e.readerDone = nil
	e.pendingScroll.Store(0)
	e.selectionText.Store(nil)
	e.writer = renderer.NewWriter(e.term.Writer(), mode == screen.Inline)
	if e.output && mode == screen.Alt {
		e.writer.SetPersistStyle(true)
		e.writer.SetPersistCursor(true)
	}
	e.graphics = newImageSession(element.ResolveImageCapability(e.config.ImageProtocol, e.output))
	e.printStart = mode == screen.Inline
	e.retained = nil
	e.wheel = wheelScroll{lines: e.config.WheelLines, accelerate: !terminalAcceleratesWheel()}
	e.smooth = !e.config.DisableSmoothScroll
	e.smoothScrolls = e.smoothScrolls[:0]
	if e.pool == nil {
		e.pool = sheep.NewPool(runtime.GOMAXPROCS(0))
	}
	e.layout.SetWorkerPool(e.pool)
	e.writer.SetPool(e.pool)
	renderer.ResetLinks()
	e.front = renderer.NewBuffer(size.Width, size.Height)
	e.back = renderer.NewBuffer(size.Width, size.Height)
	e.front.SetPool(e.pool)
	e.back.SetPool(e.pool)
	reader, err := input.NewReader(e.term.In())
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
	if e.config.BracketedPaste {
		sequence += enableBracketedPaste
		e.bracketedPaste = true
	}
	_, err = e.term.Writer().WriteString(sequence)
	return err
}

// stop restores the terminal and closes the inline block.
func (e *Engine) stop() {
	if e.term == nil {
		return
	}
	e.hideNativeCursor()
	e.closeSync()
	e.stopReader()
	if e.state != nil && e.state.Mode() == screen.Inline && e.reserved > 0 {
		e.closeInlineBlock()
	}
	if e.output {
		e.setPointer(pointerDefault)
		_ = e.disableMouse()
		_ = e.disableBracketedPaste()
		_, _ = e.term.Writer().WriteString(disableKeyEvents)
		if e.writer != nil {
			e.writer.ResetStyle()
		}
	}
	if e.config.ClearOnExit {
		if sequences := e.graphics.Release(); len(sequences) > 0 {
			_ = e.writeSequences(sequences)
		}
	}
	_ = e.term.Close()
}

// readerStopTimeout bounds how long stop waits for the input reader goroutine to
// return after Cancel. A stream that cannot be canceled keeps its goroutine
// (documented on Run), and closing its reader underneath it would race.
const readerStopTimeout = 250 * time.Millisecond

// applyPendingMode drains a queued screen mode switch on the loop goroutine.
func (e *Engine) applyPendingMode() {
	requested := e.pendingMode.Swap(-1)
	if requested < 0 || e.state == nil {
		return
	}
	next := screen.Resolve(screen.Mode(requested), e.output)
	current := e.state.Mode()
	if next == current {
		return
	}
	if err := e.switchMode(next); err != nil {
		return
	}
}

// switchMode moves the running engine between the inline and alternate screen
// buffers on the loop goroutine. The terminal bytes for leaving one buffer and
// entering the other are queued inside the synchronized output block so the
// first frame of the new mode arrives with them.
func (e *Engine) switchMode(next screen.Mode) error {
	from := e.state.Mode()
	if from == next {
		return nil
	}
	e.openSync()
	e.hideNativeCursor()
	e.nativeCursorSet = false
	e.cancelSmoothScroll(true, nil)
	e.selection = nil
	e.cacheSelectedText()
	e.pressing = false
	e.pressSelectable = false
	e.selectBounds = element.Rect{}
	e.dragged = false
	e.scrollDrag = nil
	e.clearDrag()
	e.front.Clear()
	e.contentHeight = 0
	e.treeHeight = 0
	e.scrollOffset = 0
	e.windowTop = 0
	e.prevWindowTop = 0
	e.inlineWindowValid = false
	if e.output {
		if from == screen.Inline && e.reserved > 0 {
			e.closeInlineBlock()
		}
		e.resetOutputStyle()
		if next == screen.Alt {
			if err := e.term.EnterAltScreen(); err != nil {
				e.closeSync()
				return err
			}
		} else {
			if err := e.term.LeaveAltScreen(); err != nil {
				e.closeSync()
				return err
			}
		}
	}
	e.writer.SetInline(next == screen.Inline)
	if e.output && next == screen.Alt {
		e.writer.SetPersistStyle(true)
		e.writer.SetPersistCursor(true)
	} else {
		e.writer.SetPersistStyle(false)
		e.writer.SetPersistCursor(false)
	}
	e.reserved = 0
	e.reflow = false
	e.blockTop = -1
	e.printStart = next == screen.Inline && e.output
	e.state.SetMode(next)
	e.effective.Store(int32(next))
	e.modeSwitched = true
	e.viewRevision++
	if e.printStart {
		// placeInline writes a cursor query and flushes, so the sync block must
		// close first; the next frame reopens one around the first inline paint.
		e.closeSync()
		if err := e.placeInline(); err != nil {
			return err
		}
	}
	return nil
}

// stopReader cancels the input reader, waits for its goroutine to exit, and then
// closes the reader. Closing without cancelling and joining would race the
// reader goroutine, which polls the cancel pipe Close destroys.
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

// applyFocusedInput records the focused input for the next frame and queues
// caret damage when the focused path changes, so a cached tree repaints both
// caret positions. It returns whether the focus changed.
func (e *Engine) applyFocusedInput(hooks ...Hooks) bool {
	field, path, ok := focusedInputWalk(e.root, &e.focusScratch, 0)
	if !ok {
		path = nil
	}
	if e.focusKnown && e.focusActive == ok && slices.Equal(e.focusPath, path) {
		return false
	}
	oldCaret, _ := e.caretRect(e.focusPath, e.defaultCursor, e.defaultCursorValue)
	newCaret, _ := e.caretRect(path, inputEndCursor(field.Value), field.Value)
	e.addViewDamage(oldCaret, newCaret)
	e.focusKnown = true
	e.focusActive = ok
	e.focusPath = slices.Clone(path)
	if ok {
		e.defaultCursor = inputEndCursor(field.Value)
		e.defaultCursorPath = slices.Clone(path)
		e.defaultCursorValue = field.Value
		e.defaultCursorActive = true
	} else {
		e.defaultCursor = element.InputCursor{}
		e.defaultCursorPath = nil
		e.defaultCursorValue = ""
		e.defaultCursorActive = false
	}
	return false
}

// caretRect resolves the painted cell of a caret from its node path. A focused
// input with a nil Cursor uses the engine-owned position; an application-owned
// cursor is read from the tree at the same path.
func (e *Engine) caretRect(path []int, _ element.InputCursor, value string) (element.Rect, bool) {
	node, ok := nodeAtPath(e.root, path)
	if !ok {
		return element.Rect{}, false
	}
	field, ok := builtinInput(node.Element)
	if !ok {
		return element.Rect{}, false
	}
	cursor := inputEndCursor(value)
	if field.Cursor != nil {
		cursor = *field.Cursor
	}
	x, y := cursor.X, cursor.Y
	if y < 0 {
		y = 0
	}
	if x < 0 {
		x = 0
	}
	return element.Rect{X: node.Rect.X + x, Y: node.Rect.Y + y, Width: 1, Height: 1}, true
}

// nodeAtPath walks the painted tree by child index.
func nodeAtPath(root element.Node, path []int) (element.Node, bool) {
	node := root
	for _, index := range path {
		if index < 0 || index >= len(node.Children) {
			return element.Node{}, false
		}
		node = node.Children[index]
	}
	return node, true
}

// resolveDefaultInputCursor reports the engine-owned caret for the focused input
// at path, or false when path or value does not own one.
func (e *Engine) resolveDefaultInputCursor(path []int, value string) (element.InputCursor, bool) {
	if !e.defaultCursorActive || e.defaultCursorValue != value || !slices.Equal(e.defaultCursorPath, path) {
		return element.InputCursor{}, false
	}
	return e.defaultCursor, true
}

// applyNativeCursor shows the terminal cursor at the caret recorded by an Input
// with CursorNative set, or hides it when no visible caret asked for it. The
// caret cell is in frame coordinates; the writer's row is relative to the window
// top, which is the block top inline and the screen top on the alternate screen.
func (e *Engine) applyNativeCursor(viewport element.Size, windowRows int) error {
	if e.writer == nil || !e.output {
		return nil
	}
	rect := e.nativeCursor
	visible := e.nativeCursorSet && rect.Width == 1 && rect.Height == 1 &&
		rect.X >= 0 && rect.X < viewport.Width &&
		rect.Y >= e.windowTop && rect.Y < e.windowTop+windowRows
	if !visible {
		if e.nativeCursorShown {
			if err := e.writer.HideCursor(); err != nil {
				return err
			}
			e.term.MarkCursorVisible(false)
			e.nativeCursorShown = false
		}
		return nil
	}
	if err := e.writer.ShowCursorAt(rect.Y-e.windowTop, rect.X); err != nil {
		return err
	}
	e.term.MarkCursorVisible(true)
	e.nativeCursorShown = true
	return nil
}

// hideNativeCursor hides the terminal cursor the engine showed at a caret,
// before a resize or mode switch moves the frame under it.
func (e *Engine) hideNativeCursor() {
	if !e.nativeCursorShown {
		return
	}
	e.nativeCursorShown = false
	if e.writer != nil {
		if e.state != nil && e.state.Mode() == screen.Inline {
			_ = e.writer.ParkCursor()
		} else {
			_ = e.writer.HideCursor()
		}
	}
	if e.term != nil {
		e.term.MarkCursorVisible(false)
	}
}

// draw paints one frame and sends the cells that changed since the last frame. The
// geometry of every painted element is kept as the frame tree.
// drawPlan paints one frame from a prepared plan. A cached tree is drawn without
// calling root, which lets the runtime skip a clean component render. The tree
// is measured without a height limit because the buffers hold the whole frame
// and the screen shows a window into it.
func (e *Engine) drawPlan(root func(Frame) element.Element, plan Plan, build bool) error {
	if e.clock != nil {
		e.clock.Advance(e.frameDelta)
		e.clock.Reset()
	}
	frame := e.frameContext()
	if !e.running.Load() {
		e.stepSmoothScroll(frame.Delta)
	}
	var tree element.Element
	if build || plan.Tree == nil {
		tree = root(frame)
	} else {
		tree = plan.Tree
	}
	if tree == nil {
		return ErrNoElement
	}
	viewport := frame.Viewport
	previousWindowRows := 0
	if e.state.Mode() == screen.Alt {
		previousWindowRows = min(e.treeHeight, viewport.Height)
	}
	frameEnv := element.WithAnimationClock(element.WithLayoutCache(element.Env{Terminal: viewport, Graphics: e.graphics.graphics()}, e.layout), e.clock)
	if e.cursorSource == nil {
		e.cursorSource = e.resolveDefaultInputCursor
	}
	frameEnv = element.WithInputCursor(frameEnv, e.cursorSource)
	frameEnv = element.WithScrollOffset(frameEnv, e)
	frameEnv = element.WithDrag(frameEnv, frame.Drag)
	frameEnv = element.WithKeys(frameEnv, frame.Keys)
	constraints := element.Constraints{
		MaxWidth: viewport.Width,
		Env:      frameEnv,
	}
	if e.state.Mode() == screen.Alt {
		constraints.MaxHeight = viewport.Height
	}
	var measured element.Size
	if plan.Stable && e.measuredValid && e.measuredMode == e.state.Mode() && e.measuredViewport == viewport {
		measured = e.measuredSize
	} else {
		if e.state.Mode() == screen.Alt {
			// Measure unbounded first: its height is the true content height.
			// Only a short tree still needs the bounded measure, because a
			// Grow tree fills the viewport there; a tall tree is already done.
			measured = tree.Measure(element.Constraints{
				MaxWidth: viewport.Width,
				Env:      frameEnv,
			})
			if measured.Height < viewport.Height {
				bounded := tree.Measure(constraints)
				if bounded.Height > measured.Height {
					measured = bounded
				}
			}
		} else {
			measured = tree.Measure(constraints)
		}
		e.measuredSize = measured
		e.measuredViewport = viewport
		e.measuredMode = e.state.Mode()
		e.measuredValid = true
	}
	treeHeight := max(measured.Height, 1)
	if e.state.Mode() == screen.Inline {
		treeHeight = state.ClampInlineHeight(treeHeight)
	}
	windowRows := min(treeHeight, viewport.Height)
	offset := treeHeight - windowRows
	if e.state.Mode() == screen.Alt {
		if treeHeight > e.treeHeight && e.scrollOffset > 0 && !e.resized {
			e.scrollOffset += treeHeight - e.treeHeight
		}
		limit := treeHeight - windowRows
		e.scrollOffset = min(max(e.scrollOffset, 0), limit)
		offset = limit - e.scrollOffset
	}
	e.resized = false
	inline := e.state.Mode() == screen.Inline
	rect := frameRect(element.Size{Width: measured.Width, Height: treeHeight}, viewport, e.state.Mode())
	repaintWindow := false
	e.scrollPrint = false
	if inline && e.drawn && e.front.Size().Width != viewport.Width {
		// Every row the terminal holds is wrapped for the old width, so the
		// whole frame has to be printed again.
		e.reflow = true
	}
	if inline && !e.reflow && !e.printStart {
		fitsNow := treeHeight <= viewport.Height
		fitsBefore := e.treeHeight <= viewport.Height
		switch {
		case fitsNow && fitsBefore && windowRows > e.reserved && e.blockTop >= 0 && e.treeHeight > 0:
			if err := e.extendInline(windowRows, viewport.Height); err != nil {
				return err
			}
		case fitsNow && fitsBefore && windowRows < e.reserved && e.blockTop >= 0 && e.treeHeight > 0:
			if err := e.shrinkInline(windowRows, viewport.Height); err != nil {
				return err
			}
		case windowRows != e.reserved:
			if err := e.reanchorInline(windowRows, viewport.Height); err != nil {
				return err
			}
			// The block was erased and reserved again, so the window buffers
			// no longer hold what the screen shows.
			e.inlineWindowValid = false
		case treeHeight > e.treeHeight && e.treeHeight >= viewport.Height:
			if delta := treeHeight - e.treeHeight; delta >= viewport.Height {
				// A jump of a whole screen or more scrolls the previous screen
				// away whole, so a diff would skip the rows in between and
				// leave the old chrome in scrollback. Print the new frame from
				// the old window top so every row lands in scrollback in order.
				e.scrollPrint = true
				e.scrollPrintFrom = e.windowTop
			} else if err := e.scrollInline(delta, viewport.Height); err != nil {
				return err
			}
		case treeHeight != e.treeHeight:
			repaintWindow = true
		}
	}
	previousTop := e.prevWindowTop
	e.treeHeight = treeHeight
	e.windowTop = offset
	e.contentHeight = rect.Height
	frameEnv.Element = rect.Size()
	env := frameEnv
	inlineFull := inline && (e.reflow || e.printStart || e.scrollPrint || e.modeSwitched ||
		!e.inlineWindowValid || e.front.Size().Width != viewport.Width)
	if inline {
		e.inlineWindowValid = false
	}
	e.hideAt = time.Time{}
	fullRepaint := false
	replay := !inline && plan.Stable && len(plan.Regions) == 0 &&
		len(e.animations) > 0 && !e.reflow && !e.printStart && !e.modeSwitched &&
		e.windowTop == e.prevWindowTop && e.viewRevision == e.drawnViewRevision
	var cacheFrame *windowFrame
	var window *windowFrame
	if inline {
		if inlineFull {
			cacheFrame = e.paintInlineCache(tree, viewport.Width, treeHeight, env)
			if e.selection != nil {
				e.selection.Highlight(e.frameCache)
			}
			e.fillInlineWindow(offset, windowRows, viewport.Width)
		} else {
			e.prepareInlineWindow(previousTop, offset, windowRows, viewport.Width)
			window = newWindowFrame(e.back, offset, treeHeight)
			e.restoreRetained(&plan)
			e.painter = element.ResetPainter(e.painter, window, element.Rect{Width: viewport.Width, Height: treeHeight}, env)
			painter := e.painter
			tree.Paint(painter)
			e.back.FinishFrame(e.front)
			e.animations = append(e.animations[:0], e.back.Animations()...)
			e.frame = element.Rect{Width: viewport.Width, Height: treeHeight}
			e.nodes = painter.Advanced().Nodes()
			e.root = element.Node{Element: tree, Rect: e.frame, Ink: painter.Ink(), Env: env, Children: e.nodes}
		}
	} else {
		if e.front.Size().Width == viewport.Width {
			if treeHeight > e.front.Size().Height {
				e.front.Grow(treeHeight)
			}
		}
		e.back.Prepare(e.front, viewport.Width, treeHeight)
	}
	if !inline && replay {
		replayPainter := element.ResetPainter(e.replayPainter, e.back, element.Rect{Width: viewport.Width, Height: treeHeight}, env)
		e.replayPainter = replayPainter
		e.back.SetAnimationRecording(false)
		for _, record := range e.animations {
			if record.HasOverlay {
				replayPainter.Advanced().SetOverlay(record.Overlay)
			} else {
				replayPainter.Advanced().SetOverlay(style.Style{})
			}
			replayPainter.ChildClipped(record.Element, record.Rect, record.Clip)
		}
		e.back.SetAnimationRecording(true)
		replayPainter.Advanced().SetOverlay(style.Style{})
		e.back.KeepPaintedFrom(e.front)
		e.back.FinishFrame(e.front)
	} else if !inline {
		e.restoreRetained(&plan)
		e.painter = element.ResetPainter(e.painter, e.back, element.Rect{Width: viewport.Width, Height: treeHeight}, env)
		painter := e.painter
		tree.Paint(painter)
		fullRepaint = plan.Full || e.reflow || e.printStart || repaintWindow ||
			e.windowTop != e.prevWindowTop || e.modeSwitched
		if !fullRepaint {
			hint := e.front.DamageHint()
			for _, rect := range e.viewDamage {
				hint = hint.Union(rect)
			}
			painter.Advanced().SetDamage(hint)
		}
		if !fullRepaint && len(plan.Regions) > 0 {
			painter.Advanced().SetDamage(regionBounds(plan.Regions, e.back.Size()))
		}
		e.back.FinishFrame(e.front)
		if painter.Advanced().DamageMiss() {
			fullRepaint = true
			e.back.Prepare(e.front, viewport.Width, treeHeight)
			e.restoreRetained(&plan)
			e.painter = element.ResetPainter(e.painter, e.back, element.Rect{Width: viewport.Width, Height: treeHeight}, env)
			painter = e.painter
			e.hideAt = time.Time{}
			tree.Paint(painter)
			e.back.FinishFrame(e.front)
		}
		e.animations = append(e.animations[:0], e.back.Animations()...)
		e.frame = element.Rect{Width: viewport.Width, Height: treeHeight}
		e.nodes = painter.Advanced().Nodes()
		e.root = element.Node{Element: tree, Rect: e.frame, Ink: painter.Ink(), Env: env, Children: e.nodes}
	}
	if inline {
		if !inlineFull {
			if e.selection != nil {
				windowSelection(e.selection, offset).Highlight(e.back)
			}
			e.syncInlineCache(offset, windowRows, viewport.Width, treeHeight)
		}
	} else if e.selection != nil {
		e.selection.Highlight(e.back)
	}
	switch {
	case inline && inlineFull:
		e.nativeCursor = cacheFrame.native
		e.nativeCursorSet = cacheFrame.has
	case inline && window != nil:
		e.nativeCursor = window.native
		e.nativeCursorSet = window.has
	case !inline && !replay:
		if rect, ok := e.back.NativeCursor(); ok {
			e.nativeCursor = rect
			e.nativeCursorSet = true
		} else {
			e.nativeCursorSet = false
		}
	}
	if e.nativeCursorShown {
		// The terminal cursor is sitting at the caret. Park it before the frame
		// writes move the cursor around, and show it again at the new caret.
		if e.state.Mode() == screen.Inline {
			if err := e.writer.ParkCursor(); err != nil {
				return err
			}
		} else if err := e.writer.HideCursor(); err != nil {
			return err
		}
		e.term.MarkCursorVisible(false)
		e.nativeCursorShown = false
	}
	if e.config.Mouse && e.output && !e.mouse {
		if err := e.enableMouse(); err != nil {
			return err
		}
	}
	// Image transmissions must precede placeholder cells.
	if sequences := e.graphics.Frame(); len(sequences) > 0 {
		if err := e.writeSequences(sequences); err != nil {
			return err
		}
		// Some image protocols move the cursor, so the recorded position cannot
		// be trusted for the frame that follows.
		if e.writer != nil {
			e.writer.InvalidateCursor()
		}
	}
	if inline && inlineFull && e.reflow {
		if err := e.reflowInline(e.frameCache); err != nil {
			return err
		}
		e.reflow = false
	} else if inline && inlineFull && e.printStart {
		if err := e.printStartInline(e.frameCache, viewport, windowRows); err != nil {
			return err
		}
	} else if inline && inlineFull && e.scrollPrint {
		top := max(e.blockTop, 0)
		if err := e.writer.WriteScrolling(e.frameCache, e.scrollPrintFrom, top); err != nil {
			return err
		}
		if _, err := e.term.Writer().Write(appendCursorRow(nil, top+1)); err != nil {
			return err
		}
		e.syncInlineCursor()
	} else if inline && (inlineFull || repaintWindow) {
		top := max(e.blockTop, 0)
		if err := e.writer.WriteRowsAt(e.back, 0, windowRows, top); err != nil {
			return err
		}
	} else if inline {
		if delta, ok := e.back.FrameDelta(e.front); ok {
			if err := e.writer.WriteDelta(e.front, e.back, delta); err != nil {
				return err
			}
		} else if err := e.writer.WriteWindow(e.front, e.back, 0); err != nil {
			return err
		}
	} else if e.windowTop != e.prevWindowTop {
		if err := e.writer.WriteRows(e.back, e.windowTop, windowRows); err != nil {
			return err
		}
	} else if fullRepaint || e.windowTop != 0 {
		if err := e.writer.WriteWindow(e.front, e.back, e.windowTop); err != nil {
			return err
		}
	} else if delta, ok := e.back.FrameDelta(e.front); ok {
		if err := e.writer.WriteDelta(e.front, e.back, delta); err != nil {
			return err
		}
	} else if err := e.writer.WriteWindow(e.front, e.back, e.windowTop); err != nil {
		return err
	}
	if e.state.Mode() == screen.Alt && windowRows < previousWindowRows {
		if err := e.clearAltBelow(windowRows); err != nil {
			return err
		}
	}
	if err := e.applyNativeCursor(viewport, windowRows); err != nil {
		return err
	}
	if inline {
		e.inlineWindowValid = true
	}
	e.prevWindowTop = e.windowTop
	e.modeSwitched = false
	e.closeSync()
	if err := e.term.Flush(); err != nil {
		return err
	}
	e.front, e.back = e.back, e.front
	e.cacheSelectedText()
	e.drawn = true
	e.drawnViewRevision = e.viewRevision
	count := e.frames.Add(1)
	if e.completion != nil {
		e.completion(count)
	}
	return nil
}

// restoreRetained copies the cached cells of scopes that were skipped back into
// the freshly prepared back buffer, clipping them to the current frame.
func (e *Engine) restoreRetained(plan *Plan) {
	if len(e.retained) == 0 {
		return
	}
	for _, block := range e.retained {
		logical := block.rect
		if e.state != nil && e.state.Mode() == screen.Inline {
			// The inline buffer holds the window rows: a retained scope's
			// logical rect lands at row minus the window top.
			logical.Y -= e.windowTop
		}
		rect := logical.Intersect(element.Rect{Width: e.back.Size().Width, Height: e.back.Size().Height})
		if rect.Empty() || rect.Width != block.rect.Width || rect.Height != block.rect.Height {
			continue
		}
		if !plan.Full && !rectsIntersectList(plan.Regions, block.rect) {
			continue
		}
		if len(block.raw) > 0 {
			e.back.RestoreRaw(rect, block.raw, block.marks)
			continue
		}
		for y := 0; y < rect.Height; y++ {
			for x := 0; x < rect.Width; x++ {
				cell := block.cells[y*block.width+x]
				e.back.Set(rect.X+x, rect.Y+y, cell.Rune, cell.Style)
				if len(block.marks) > 0 {
					if marks := block.marks[y*block.width+x]; marks != "" {
						e.back.SetCluster(rect.X+x, rect.Y+y, cell.Rune, marks, cell.Style)
					}
				}
			}
		}
	}
}

// regionBounds reports one rect covering every damage region, clipped to the
// frame. The painter uses it as a conservative write window; the cell differ
// still emits only the cells whose final value changed.
func regionBounds(rects []element.Rect, size element.Size) element.Rect {

	bounds := element.Rect{Width: size.Width, Height: size.Height}
	first := true
	result := element.Rect{}
	for _, rect := range rects {
		rect = rect.Intersect(bounds)
		if rect.Empty() {
			continue
		}
		if first {
			result, first = rect, false
			continue
		}
		result = result.Union(rect)
	}
	if first {
		return element.Rect{}
	}
	return result
}

// consumeViewDamage returns and clears the engine-owned damage accumulated since
// the last frame. It runs on the loop goroutine before the frame prepares.
func (e *Engine) consumeViewDamage() []element.Rect {
	out := e.viewPending
	e.viewPending = e.viewPending[:0]
	return out
}

// addViewDamage records old and new engine-owned cell rectangles, so a cached
// tree can repaint both positions after a focus or selection change.
func (e *Engine) addViewDamage(old, next element.Rect) {
	if !old.Empty() {
		e.viewPending = append(e.viewPending, old)
	}
	if !next.Empty() {
		e.viewPending = append(e.viewPending, next)
	}
}

func rectsIntersectList(rects []element.Rect, rect element.Rect) bool {
	for _, other := range rects {
		left, right := max(rect.X, other.X), min(rect.X+rect.Width, other.X+other.Width)
		top, bottom := max(rect.Y, other.Y), min(rect.Y+rect.Height, other.Y+other.Height)
		if left < right && top < bottom {
			return true
		}
	}
	return false
}

// clearAltBelow erases the alternate-screen rows from rows to the bottom of the
// screen. rows is the count of rows the new frame keeps, so the cursor moves to
// the row just below them and clears the rest.
func (e *Engine) clearAltBelow(rows int) error {
	row := max(rows, 0)
	e.resetOutputStyle()
	buf := appendCursorRow(make([]byte, 0, 16), row+1)
	buf = append(buf, eraseBelow...)
	_, err := e.term.Writer().Write(buf)
	if err == nil && e.writer != nil {
		e.writer.SetCursor(row, 0)
	}
	return err
}

// writeSequences writes each sequence without joining them into one string.
func (e *Engine) writeSequences(sequences []string) error {
	for _, seq := range sequences {
		if _, err := e.term.Writer().WriteString(seq); err != nil {
			return err
		}
	}
	return nil
}

// appendCursorRow appends a CUP sequence for a 1-based row and column 1.
func appendCursorRow(dst []byte, row int) []byte {
	dst = append(dst, 27, '[')
	dst = appendInt(dst, row)
	dst = append(dst, ';', '1', 'H')
	return dst
}

func appendInt(dst []byte, n int) []byte {
	if n == 0 {
		return append(dst, '0')
	}
	var tmp [12]byte
	pos := len(tmp)
	for n > 0 {
		pos--
		tmp[pos] = byte('0' + n%10)
		n /= 10
	}
	return append(dst, tmp[pos:]...)
}

// mustDraw reports whether the engine has a view change of its own that forces a
// frame regardless of the dependencies the root builder records.
func (e *Engine) mustDraw() bool {
	return !e.drawn || e.viewRevision != e.drawnViewRevision || e.reflow || len(e.viewPending) > 0 || e.smoothScrollActive()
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
		Drag:     e.frameDragState(),
		Keys:     e.peekKeyState(),
		Mode:     e.state.Mode(),
		Resized:  e.resized,
	}
}

// frameDragState refreshes the reusable drag state handed to a frame.
func (e *Engine) frameDragState() *element.DragState {
	e.frameDrag = e.dragState()
	return &e.frameDrag
}

// frameKeyState starts the held-key table's next frame and returns it for the
// frame environment.
func (e *Engine) frameKeyState() *element.KeyState {
	e.keyState.BeginFrame()
	return &e.keyState
}

// peekKeyState returns the held-key table without starting a new frame, for a
// frame the loop may still skip.
func (e *Engine) peekKeyState() *element.KeyState {
	return &e.keyState
}

// frameContext reports the frame the loop draws next.
func (e *Engine) frameContext() Frame {
	viewport := e.state.Size()
	rect := element.Rect{Width: viewport.Width, Height: viewport.Height}
	if e.state.Mode() == screen.Inline {
		rect.Height = min(max(e.contentHeight, 1), viewport.Height)
	}
	return Frame{Viewport: viewport, Rect: rect, Number: e.state.NextFrame(), Delta: e.frameDelta, Drag: e.frameDragState(), Keys: e.frameKeyState(), Mode: e.state.Mode(), Resized: e.resized}
}

// handleResize is the one resize handler. A terminal resize signal, a queued
// ResizeNotifier, and Revalidate all reach it, so the paths cannot diverge even
// when the reported size is unchanged.
func (e *Engine) handleResize() {
	size, _ := e.term.Size()
	e.resizeToMode(size)
}

// RequestResize asks the loop to run the resize handler, the same way a
// terminal resize does. Revalidate uses it.
func (e *Engine) RequestResize() {
	e.requestResize()
}

// resizeToMode applies a new terminal size. Both buffers take the new geometry
// and the previous frame is cleared so the next frame writes every painted cell.
// Inline drawing reprints the whole frame including scrollback, the same as
// Revalidate, so stale rows above the window are replaced. The alternate screen
// is cleared for the same reason.
func (e *Engine) resizeToMode(size element.Size) {
	size.Width, size.Height = state.ClampSize(size.Width, size.Height)
	e.state.Resize(size.Width, size.Height)
	e.hideNativeCursor()
	e.nativeCursorSet = false
	e.viewRevision++
	e.front.Resize(size.Width, size.Height)
	e.front.Clear()
	e.back.Resize(size.Width, size.Height)
	e.inlineWindowValid = false
	e.contentHeight = min(e.contentHeight, size.Height)
	e.treeHeight = 0
	e.resized = true
	e.selection = nil
	e.cacheSelectedText()
	e.pressing = false
	e.pressSelectable = false
	e.selectBounds = element.Rect{}
	e.dragged = false
	e.scrollDrag = nil
	e.clearDrag()
	if e.state.Mode() == screen.Inline {
		// An inline frame shows a window of the tree; a rebuild can change the
		// rows already in scrollback, so every resize reprints the whole frame.
		e.openSync()
		e.reflow = true
		e.reserved = 0
		e.blockTop = 0
		return
	}
	if e.output {
		e.openSync()
		e.resetOutputStyle()
		_, _ = e.term.Writer().WriteString(eraseScreen)
		if e.writer != nil {
			e.writer.InvalidateCursor()
		}
	}
}

// resetOutputStyle clears a persistent SGR before a control write that erases
// cells. Terminals fill erased cells with the active background, so a leftover
// frame style would paint the cleared region.
func (e *Engine) resetOutputStyle() {
	if e.writer != nil {
		e.writer.ResetStyle()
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
