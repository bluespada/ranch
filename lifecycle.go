package ranch

// Mounted is implemented by components that need to run code once before the
// first frame, such as starting a goroutine that feeds state through
// State.Update.
type Mounted interface {
	OnMount()
}

// Unmounted is implemented by components that need to run code once after the
// loop ends, such as stopping a goroutine started in OnMount.
type Unmounted interface {
	OnUnmount()
}

// Stateful is implemented by components whose state is an actor: the engine calls
// ApplyStateUpdates before each frame, and the component applies the mutations its
// State queued.
//
// Embedding StateSet and registering every state with Use is enough: the runtime
// applies each registered state before every frame, and this interface is only
// needed by a component that applies state the runtime does not hold.
//
//	type App struct {
//		State AppState
//	}
//
//	func (app *App) ApplyStateUpdates() { app.State.Apply() }
type Stateful interface {
	ApplyStateUpdates()
}
