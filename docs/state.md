# State and stores

All application state uses one store type, `ranch.Store[T]`. A store holds a typed value, is safe to use from any goroutine, and installs the frame loop's wake when a hook reads it during `Render`.

## Creating a store

`ranch.NewStore(initial)` returns a `*ranch.Store[T]`. Scope follows the pointer:

- An app-wide store is created in `main` and passed to every component that needs it.
- A screen or page store is owned by that component and passed to its children.
- A package-level store is created once at package initialization and shared by any component that imports it.

Create stores before `Render`. A store created inside `Render` would be a new value on every frame.

```go
type State struct {
	Count int
}

store := ranch.NewStore(State{Count: 0})
```

## Actions and updates

Actions are methods on the state struct. `Store.Set` replaces the value; `Store.Update` mutates it in place under the store lock. Both bump the version, notify subscribers, and wake the loop. A nil store or nil update function is ignored.

```go
func (s *State) Inc()       { s.Count++ }
func (s *State) Add(n int)  { s.Count += n }

store.Update((*State).Inc)
store.Update(func(s *State) { s.Add(4) })
store.Set(State{Count: 0})
```

`Set` and `Update` take effect immediately, so a worker can publish a result without waiting for a frame. Several updates before the next frame are observed together by the hooks that read the store.

## Reading a store

Read stores only inside `Render`, in a retained scope build, or in another frame callback:

- `store.Use()` returns the whole value and records the store version.
- `ranch.Use(store, select)` returns a selected value and records what the frame read.
- `ranch.UseEqual(store, select, equal)` uses an explicit comparison for the selection.

```go
func (a *App) Render() ranch.Element {
	count := ranch.Use(a.Store, func(s *State) int { return s.Count })
	return ranch.Column(
		ranch.Label(fmt.Sprintf("count: %d", count), ranch.TextStyle{}),
		ranch.Button("add", func() { a.Store.Update((*State).Inc) }),
	)
}
```

`Get()` returns the current value without recording a dependency. Use it in callbacks and worker goroutines; use the hooks in frame code so changes draw a frame.

Selectors read under the store lock. A snapshot of the selected value is compared on later frames, so a scalar, string, or comparable struct changes only when its value changes. A slice or map selected by `Use` is recorded as volatile when it cannot be snapshotted, which draws whenever the frame is scheduled. Use `UseEqual` when a custom comparison is cheaper or more accurate:

```go
names := ranch.UseEqual(app.Users,
	func(s *Users) []string { return s.Names },
	func(a, b []string) bool { return slices.Equal(a, b) },
)
```

Do not mutate a value returned by a hook to change state. Write through `Set` or `Update` so the version bumps and subscribers run.

## Local, shared, and package-level stores

A component can own a store in its struct:

```go
type Counter struct {
	Value *ranch.Store[State]
}

func NewCounter() *Counter {
	return &Counter{Value: ranch.NewStore(State{})}
}
```

Passing that pointer to `ranch.Mount` children shares it with them. A package-level store works the same way:

```go
var Selected = ranch.NewStore[Task](Task{})

func Select(task Task) { Selected.Set(task) }

func (a *App) Render() ranch.Element {
	task := Selected.Use()
	return ranch.Label(task.Name, ranch.TextStyle{})
}
```

A store's wake is bound when a hook first reads it from a running frame. No registration step is needed. If a value changes outside a store and no hook can observe it, call `Runtime.Wake` after the change.

## Subscriptions

`Store.Subscribe(fn)` registers a callback that runs after every change. It returns a cancel function that is safe to call once and removes only that listener.

```go
cancel := store.Subscribe(func() {
	log.Printf("count is now %d", store.Get())
})
defer cancel()
```

Subscribers run on the goroutine that called `Set` or `Update`, after the value and version have changed. Keep callbacks short. Subscribe during `OnMount` and cancel during `OnUnmount` when the listener belongs to a component lifecycle.

`Store.Version()` reports how many changes the store has seen. A nil store reports zero for `Get`, `Version`, and `Use`, and ignores `Set` and `Update`.

## Multiple stores

Each store is independent. `Set` or `Update` on one store wakes the loop, and hooks on other stores are checked against their own selections. For a change that must apply to several values at once, put them in one state struct and update it in one call.

## Frame skipping

Before drawing a frame, the runtime compares the last frame's recorded reads with current store values. When every selection still matches, no animation is moving, and no route changed, `Render` is not called and the frame number does not advance. A frame with no recorded reads always draws.

Reads through `Get` are invisible to this check. The first frame, input, resize, alternate-screen scrolling, pointer selection changes, active animations, and `Runtime.Wake` always draw. See [Frame skipping](runtime.md#frame-skipping) for the full list.

Use `ranch.Mount`, `ranch.Widget`, and `ranch.For` to give hooks their own dependency scopes; see [Retained scopes](runtime.md#retained-scopes).
