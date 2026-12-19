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

Bound state updates call `WakeState`: they ask the loop to check the recorded dependencies without forcing a frame. Other sources of change call `Runtime.Wake` to force one. Use `Runtime.Wake` after changing an unbound plain field directly, a polled value, or any state the engine cannot see; use `WakeState` through bound state for `UseState` and `UseStore` reads. Background state updates coalesce into one check and respect `MaxFPS`; an update that changes a value the frame read draws, and one that leaves every read unchanged is skipped. Input and resize events always draw the next frame because their handlers can change application fields the engine cannot see through recorded dependencies. Pointer motion without a pressed button only updates the pointer shape and does not draw unless it changes a selection. When no frame is pending the loop blocks instead of polling on a ticker.

## Scopes and local field subscriptions

`*ranch.Scope` is a stable, runtime-owned subtree. Create one with `r.NewScope(build, props...)` or `ranch.NewScope(build, props...)`, keep the pointer, and return it from `Render` or from a parent scope's build callback. The runtime discovers scopes inside the built tree and links them to their parent. The root component may own the `State` object; a child scope can call `UseState` on a root-owned field and mutate it through `State.Update` from a callback. Only scopes whose dependency set contains that field are rebuilt; a root or sibling that does not read it stays clean.

A scope build runs in its own hook session. `UseState`, `UseField`, `UseStore`, and `UseMotion` inside that callback record into the scope, not into the root frame session. Each field is stored once per scope dependency set and compared once, even if the callback reads it several times. Prefer pointers to stable state fields; a pointer to a slice element can become stale after append or reallocation.

`ScopeProps{Key, Value}` compares props when a parent rebuilds. Equal props leave the child clean; changed props dirty only that child and its subtree. `ChildScope(key, build, props...)` reuses a pointer by key, so a keyed list preserves scope identity across reorders and stops removed keys from waking or contributing damage.

`MarkDirty` forces a rebuild for changes the hook cannot observe. Scopes record their old painted rect before a rebuild, so a content-only change emits damage for that scope rect; size, position, or structure changes emit both the old and new rects, with a full-frame fallback when correctness requires it. Clean scopes retain their painted cells and side effects for skipped frames. Unmounted keyed scopes release their dependencies, tree, and cells; see [Damage boundaries](runtime.md#damage-boundaries-cache-lifecycle-and-large-scroll-trees) and [Runtime best practices](runtime.md#best-practices).

## Versioned fields for large state

`ranch.Field[T]` is the local-state path for a large slice or map that changes in place. `UseField(&field)` returns the current value and records one `uint64` version in the frame or scope dependency set. It never deep-copies the value, so a 10k-row slice costs one comparison to decide whether a scope is dirty. Keep using `UseState` for scalars and small values: it records a snapshot, which catches in-place mutation that does not go through `Field`.

Register a field with `StateSet.Use` or `Runtime.BindState` so `Set` and `Mutate` wake the loop. Queue mutations through the owning `State.Update`, as with any other state, so they apply on the render goroutine:

```go
type AppState struct {
	ranch.State
	Rows ranch.Field[[]Row]
}

app.State.Rows.Init(make([]Row, 10_000))
app.Use(&app.State)
app.Use(&app.State.Rows)
app.State.Update(func() {
	app.State.Rows.Mutate(func(rows *[]Row) { (*rows)[0].Label = "changed" })
})

// inside Render or a child scope build:
rows := ranch.UseField(&app.State.Rows)
```

`Field.Init` sets the initial value before the loop and does not bump the version. `Field.Version` reports the applied mutation count. `Field.Set` replaces the value and bumps the version; `Field.Mutate` passes a pointer to the value for an in-place change. `BindWake` installs the wake function. A field read from a child scope subscribes that scope only, so a mutation leaves sibling scopes clean. `UseField` outside a frame still returns the current value and records no dependency. A call from another goroutine during a frame returns the value and records into that frame under the session lock; hooks still belong to the render goroutine, so a worker reads the value through its own accessor instead.

`Field` stores the value under a mutex so `Set`, `Mutate`, and concurrent wakes stay race-safe; `Version` reads an atomic counter, so it is safe to call inside a mutation closure. The lock covers the value copy or in-place mutation, the version bump, and the wake lookup; a 10k-element slice is never copied. A panicking `Mutate` closure releases the lock and leaves the version unchanged. Do not call `Set`, `Mutate`, or `BindWake` on the same field from inside its `Mutate` closure. Mutate only through `State.Update` on the render goroutine: the mutex protects the cell, not a data race inside a slice you keep editing from another goroutine.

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

`UseStore` returns the whole store value. A selector API is not implemented. For a large value that needs a cheap read path, use `ranch.Field[T]` and `ranch.UseField`: they reuse the same O(1) version-token dependency mechanism as `UseStore` while keeping the value local to the component. When a store selector is added, a selector that allocates a slice must not silently disable frame skipping, so version checks and selector equality should stay separate checks.
