package ranch

// UseState reads a component state field inside Render and records that the frame
// depends on state:
//
//	func (app *App) Render() ranch.Element {
//		count := ranch.UseState(&app.State.Count)
//		...
//	}
//
// Read state through the hook rather than through the field directly: the hook is
// where a frame records what it looked at, which is what frame skipping uses. A
// frame whose recorded reads still hold the same values is skipped before Render
// runs.
//
// The hook is valid only while the engine renders a frame, on the goroutine that
// runs Render. A call from anywhere else still returns the value and records
// nothing.
func UseState[T any](value *T) T {
	current := *value
	if frameSession != nil {
		frameSession.reads++
		frameSession.recordState(value, current)
	}
	return current
}

// TerminalSize reports the size of the terminal window for the frame being
// rendered, the value a browser calls innerWidth and innerHeight. Build a
// responsive tree from it:
//
//	width := ranch.TerminalSize().Width
//
// It reports a zero size outside Render.
func TerminalSize() Size {
	return currentEnv().Terminal
}

// ElementSize reports the box this element was given by its parent: the space it
// may use. At the root it is the frame the engine made, which is the whole viewport
// on the alternate screen and the content height inline.
//
// It reports a zero size before the first frame and outside Render.
func ElementSize() Size {
	return currentEnv().Element
}

// ParentSize reports the box of the parent element. It is zero at the root.
func ParentSize() Size {
	return currentEnv().Parent
}

// currentEnv reports the environment of the frame being rendered.
func currentEnv() Env {
	if frameSession == nil {
		return Env{}
	}
	return frameSession.env
}

// storeRead records which store version one frame read.
type storeRead struct {
	store   interface{ Version() uint64 }
	version uint64
}

// session records what one frame reads and the geometry it is rendered in.
type session struct {
	env         Env
	reads       int
	states      StateLookup
	stores      []storeRead
	motions     *motionSet
	stateReads  []stateRead
	motionReads []motionRead
	// payload is the payload of the route Page.Build is running for.
	payload any
}

// frameSession is the session of the frame being rendered. Only the render
// goroutine reads or writes it.
var frameSession *session

// beginFrame opens a hook session for one frame. states resolves keyed stores for
// UseStore and may be omitted by tests that do not use stores.
func beginFrame(env Env, states ...StateLookup) *session {
	var lookup StateLookup
	if len(states) > 0 {
		lookup = states[0]
	}
	frameSession = &session{env: env, states: lookup}
	return frameSession
}

// endFrame closes the hook session of the current frame.
func endFrame() {
	frameSession = nil
}
