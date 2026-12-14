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
// where a frame records what it looked at, which is what frame skipping will use
// once the engine can tell that nothing changed.
//
// The hook is valid only while the engine renders a frame, on the goroutine that
// runs Render. A call from anywhere else still returns the value and records
// nothing.
func UseState[T any](value *T) T {
	if frameSession != nil {
		frameSession.reads++
	}
	return *value
}

// TerminalSize reports the size of the terminal window for the frame being
// rendered, the value a browser calls innerWidth and innerHeight. Build a
// responsive tree from it:
//
//	width := return ranch.TerminalSize().Width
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

// session records what one frame reads and the geometry it is rendered in.
type session struct {
	env   Env
	reads int
}

// frameSession is the session of the frame being rendered. Only the render
// goroutine reads or writes it.
var frameSession *session

// beginFrame opens a hook session for one frame.
func beginFrame(env Env) *session {
	frameSession = &session{env: env}
	return frameSession
}

// endFrame closes the hook session of the current frame.
func endFrame() {
	frameSession = nil
}
