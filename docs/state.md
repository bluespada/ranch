# State and stores

ranch has two scopes of state. Component state belongs to one component, and a keyed store is shared by whatever holds its pointer. Both use the same mutation queue, apply mutations on the render goroutine, and wake the frame loop through the same binding.

## Component state

Embed `ranch.State` in the component's state struct. Mutations go through `State.Update`, which queues a function and wakes the loop when a wake function is bound. `Update` is safe to call from any goroutine, so background workers and handlers can queue changes without locks.

Register the state with `StateSet.Use` and the runtime applies it before each frame attempt: `State.Apply` runs the queued mutations in submission order on the render goroutine and clears the queue. `State.Pending` reports whether a mutation is waiting. `State.BindWake(wake)` installs the wake function and a nil argument clears it. `Runtime.BindState` installs the frame loop's wake function for you. A component does not need an `ApplyStateUpdates` method while every state is registered; the `Stateful` interface remains for a component that applies state the runtime does not hold.

Inside `Render`, read a field through `ranch.UseState(&field)`. It returns the value and records that the frame read the field. The engine snapshots the value and skips the next frame when the field still holds it, so values a component renders have to be read through `UseState` to be tracked.

```go
type AppState struct {
	ranch.State
	Count int
}

type App struct {
	ranch.StateSet
	State AppState
}

func NewApp() *App {
	app := &App{}
	app.Use(&app.State)
	return app
}

func (app *App) Increment() {
	app.State.Update(func() {
		app.State.Count++
	})
}

func (app *App) Render() ranch.Element {
	count := ranch.UseState(&app.State.Count)
	return ranch.Text{Child: fmt.Sprintf("count: %d", count)}
}
```

`ranch.StateSet` registers the states a component uses. `Use(state)` ignores a nil state and appends the state to the set. A keyed store is also indexed by its `Key()` value. `UsedStates()` reports the registered states in order, and `LookupState(key)` returns the registered state with that key and whether it was found.

`Runtime.Render` binds every state returned by `UsedStates` before the loop starts. `StateSet` implements both `StateUser` and `StateLookup` for this. `Runtime.BindState` remains available for a state created outside a component.

Using any bound state turns off ticker drawing for the whole component. Other sources of change, such as a time-based animation or an unbound polled value, then call `Runtime.Wake` when they need a frame. Background state updates coalesce into one check and respect `MaxFPS`; an update that changes a value the frame read draws, and one that leaves every read unchanged is skipped. Input and resize events always draw the next frame because their handlers can change application fields the engine cannot see through recorded dependencies. Pointer motion without a pressed button only updates the pointer shape and does not draw unless it changes a selection. An application that binds no state still wakes on every tick, but the frame is skipped when its recorded dependencies did not change.

## Shared stores

`ranch.Store[T]` owns a typed value under a string key and embeds `ranch.State`, so it uses the same mutation queue and wake binding. A store is not automatically global. Its scope is wherever its pointer lives:

- An app-wide store is created once in `main` and passed to components.
- A screen store is created once and passed to the components on that screen.
- A component store is owned by one component and never passed out.

Create a store before `Render`:

```go
type TodoState struct {
	Tasks []Task
}

todo, err := ranch.NewStore("todos", TodoState{
	Tasks: []Task{{Label: "read the README"}},
})
if err != nil {
	// handle initialization error
}
```

Register the store with the component so `UseStore` can find it, and bind its wake function the same way as any other state:

```go
type App struct {
	ranch.StateSet
	Todos *ranch.Store[TodoState]
}

func NewApp(todos *ranch.Store[TodoState]) *App {
	app := &App{Todos: todos}
	app.Use(todos)
	return app
}
```

Read it by key inside `Render`:

```go
func (app *App) Render() ranch.Element {
	todos := ranch.UseStore[TodoState]("todos")
	if len(todos.Tasks) == 0 {
		return ranch.Text{Child: "no tasks"}
	}
	return ranch.Text{Child: todos.Tasks[0].Label}
}
```

Register every store with `StateSet.Use` before `Render`. `Runtime.BindState(store)` binds the wake function for a store created outside a component, but `UseStore` resolves stores through the component's `StateLookup`. It returns the zero value when the key is missing or the registered store has a different type.

## Store methods and errors

- `Store.Key()` reports the key passed to `NewStore`, or an empty string on a nil receiver.
- `Store.Version()` reports how many mutations have been applied, or zero on a nil receiver.
- `Store.Update(mutate func(*T)) error` queues a typed mutation. The mutation runs on the render goroutine when `Apply` runs, and the version increments after it finishes. `Store[T]` embeds `State`, so `Apply`, `Pending`, and `BindWake` are promoted from it.

The store API returns errors at the call boundary:

- `ErrEmptyStoreKey` is returned by `NewStore` when the key is empty.
- `ErrStoreInRender` is returned by `NewStore` when called while `Render` is running. Create stores before the loop starts; a store created in `Render` would be recreated every frame and lose queued mutations.
- `ErrNilStore` is returned by `Store.Update` on a nil receiver.
- `ErrNilMutation` is returned by `Store.Update` when the mutation function is nil.

`UseStore` reads a value during `Render` and returns no error. A failed lookup must not leave a half-built tree, so it returns the zero value instead. A wrong key or wrong type is a programming error.

The returned value is a copy, but a struct holding a slice or map shares that backing storage. Changing the returned slice or map in place does not bump the store version. Write through `Store.Update` so the change reaches the store and frame skipping sees it.

## Updates and applying

`Store.Update` queues a typed mutation and wakes the runtime through the embedded `State`. The mutation runs on the render goroutine when `Apply` runs, never while `Render` is reading the value.

A component that owns stores registers them with `StateSet.Use`, usually in its constructor. The runtime binds and applies every registered state before each frame, so local state and shared stores need no `ApplyStateUpdates` method:

```go
func NewApp() *App {
	app := &App{}
	app.Use(&app.State)
	app.Use(app.Todos)
	return app
}
```

Registered states apply in registration order before the frame checks `UseState` and `UseStore` values. `ApplyStateUpdates` is only for state the runtime cannot see through `UsedStates`.

Two stores apply in separate queues. There is no transaction API because a transaction would need its own owner and a rollback contract. If two changes must be atomic, put them in one store.

## Version tracking

Each applied mutation increments the store's version. `UseStore` records the store and the version it read in the current frame session. Before the next frame the engine compares that version with the current one: a store mutation draws a frame even when the store value happens to compare equal, while an unchanged version lets the frame be skipped when every other recorded dependency also matches.

Frame skipping compares `UseState` read values against deep-copied snapshots, `UseStore` versions, and `UseMotion` read values. When all of them match and no animation is moving, `Render` is not called, the tree is not painted, and the frame number does not advance. The first frame, input, terminal resize, scroll, pointer selection change, an active animation, and `Runtime.Wake` always draw. See [Runtime and options](runtime.md#frame-skipping) for the full boundary list.

`UseStore` returns the whole store value. A selector API is not implemented. When one is added, a selector that allocates a slice must not silently disable frame skipping, so version checks and selector equality should stay separate checks.
