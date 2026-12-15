# State and stores

ranch uses one actor queue for two scopes of state. The split is about ownership. Both layers queue mutations, apply them on the render goroutine, and wake the frame loop through the same binding.

## Component state

Component state is implemented today.

- Embed `ranch.State` in the component's state struct.
- Embed `ranch.StateSet` in the component and register each state with `app.Use`.
- Queue mutations with `State.Update`.
- Apply queued mutations in `ApplyStateUpdates`, which the engine calls before each frame.
- Read fields in `Render` with `ranch.UseState(&field)`.
- Read `ranch.TerminalSize()` for responsive layout.

Use component state for fields only that component needs, such as a draft value, focus flag, cursor, or transient display state.

```go
type AppState struct {
	ranch.State
	Draft   string
	Editing bool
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

func (app *App) ApplyStateUpdates() {
	app.State.Apply()
}

func (app *App) Render() ranch.Element {
	draft := ranch.UseState(&app.State.Draft)
	editing := ranch.UseState(&app.State.Editing)
	_, _ = draft, editing
	return ranch.Text{Child: draft}
}
```

`Runtime.Render` binds every state in the component's `StateSet` before the loop starts. This keeps a component's state registration local and still works when the component owns many states. `Runtime.BindState` remains for states created outside a component.

## Shared stores

Shared stores are implemented on top of `ranch.State`. A store is not automatically global. Its scope is where the pointer lives.

- App-global store: created once in `main` and passed to components.
- Screen store: created once and passed to the components on that screen.
- Component store: owned by one component and never passed out.

`Store[T]` owns a typed value under a string key and embeds `ranch.State`, so it keeps the same queue and wake behavior.

```go
type TodoState struct {
	Tasks []Task
}

type TodoStore struct {
	*ranch.Store[TodoState]
}

func NewTodoStore() (*TodoStore, error) {
	store, err := ranch.NewStore("todos", TodoState{
		Tasks: []Task{{Label: "read the README"}},
	})
	if err != nil {
		return nil, err
	}
	return &TodoStore{Store: store}, nil
}

func (store *TodoStore) Toggle(index int) error {
	return store.Update(func(state *TodoState) {
		state.Tasks[index].Done = !state.Tasks[index].Done
	})
}
```

The component reads the store by key:

```go
func (app *App) Render() ranch.Element {
	todos := ranch.UseStore[TodoState]("todos")
	return ranch.Text{Child: todos.Tasks[0].Label}
}
```

Register the store with the component, or bind it once before `Render`:

```go
type App struct {
	ranch.StateSet
	Store *TodoStore
}

func NewApp(store *TodoStore) *App {
	app := &App{Store: store}
	app.Use(store)
	return app
}
```

```go
store, err := NewTodoStore()
if err != nil {
	// handle initialization error
}
render.BindState(store)
```

`Store[T]` embeds `State`, so it promotes `BindWake` and satisfies `WakeBinder`. `StateSet` also indexes keyed stores by `Key()`, which lets `UseStore[T]("todos")` resolve the store from the component currently rendering.

## Updates and applying

`Store.Update` queues a typed mutation and wakes the runtime. The mutation runs on the render goroutine when `Apply` runs. It must not run while `Render` is reading the value.

A component that owns one or more stores applies them in `ApplyStateUpdates`:

```go
func (app *App) ApplyStateUpdates() {
	app.Store.Apply()
	app.State.Apply()
}
```

Automatic apply registration is not part of the first Store version. Explicit application keeps the ordering visible when a component owns both local state and a shared store.

## Error contract

The actor queue must not turn a bad call into silent state loss or a stale frame. Errors are returned at the call boundary. Design constraints are documented and stay out of error returns.

### Errors returned by the store API

- `ErrEmptyStoreKey` is returned by `NewStore` when the key is empty.
- `ErrStoreInRender` is returned by `NewStore` when called while `Render` is running. Stores must be created before the frame loop starts, otherwise the store is recreated every frame and its queued mutations are lost.
- `ErrNilStore` is returned by store methods that return errors when the receiver is nil.
- `ErrNilMutation` is returned by `Store.Update` when the mutation function is nil.

`UseStore` is a render hook and stays infallible because a failed lookup must not leave a partially built tree. It returns the zero value when the key is not registered in the component or the registered store has a different type. Register every store with `app.Use` before `Render`; wrong keys and wrong types are programming errors covered by tests.

### Constraints that are not errors

- **Whole-state reads**: `UseStore[T](key)` returns the whole store value and records the store version. A selector API that reads a subset can be added later. Until then, derive values from the returned state inside `Render`.
- **Cross-store transactions**: two stores apply in separate queues. There is no transaction API, because a transaction would need a separate owner and a rollback contract. If two changes must be atomic, put them in one store.
- **Apply registration**: a component applies each store it owns. Missing the call is a component bug. The pattern is shown above and should be covered by tests.
- **Store lifetime**: a store is created once outside `Render` and bound before the loop. `NewStore` rejects creation during `Render` with `ErrStoreInRender`.
- **Over-fragmentation**: one store per domain is the useful unit. Tiny stores make dependencies harder to follow. Keep transient UI fields in component state.

## Store version tracking

`Store[T]` keeps a version counter:

```go
type Store[T any] struct {
	ranch.State
	key     string
	value   T
	version atomic.Uint64
}
```

Each applied mutation increments the version. `UseStore` records the store and the version it read in the frame session. A later phase can compare those versions before calling `Render` and skip a frame when no dependency changed.

A selector API can be added later. Version tracking answers whether the store changed. Selector equality will answer whether the selected value changed. Keep the two checks separate so a selector that allocates a slice does not silently disable frame skipping.

## Testing obligations

Every store behavior should be covered before it ships:

- an empty key returns `ErrEmptyStoreKey`;
- an update queues the mutation and wakes the runtime;
- the mutation runs only after `Apply`;
- the version increments once per applied mutation;
- a nil store returns `ErrNilStore`;
- a nil mutation returns `ErrNilMutation`;
- creating a store during `Render` returns `ErrStoreInRender`;
- `UseStore` returns the registered value and records the store version;
- a keyed store is indexed by `StateSet.LookupState`;
- a bound store draws after a state update;
- an idle bound store skips ticker draws;
- an unbound store survives a ticker frame without losing queued work.
