# State and stores

A `ranch.Store[T]` holds one value that any goroutine can read and change. Every store has the same API. State is shared by passing its pointer or by storing it in a package variable.

- An app-wide store is created once and passed to the components that need it.
- A screen store is created once and passed to the components on that screen.
- A component store is owned by one component and is not passed out.
- A package-level store is read by any component that imports it.

Create a store before `Render`:

```go
type AppState struct {
	Count int
	Items []string
}

func (s *AppState) Add(item string) {
	s.Items = append(s.Items, item)
}

store := ranch.NewStore(AppState{})
```

## Reading and changing a store

- `Get() T` returns the current value. It is safe from any goroutine and records no dependency.
- `Set(value T)` replaces the value, bumps the version, and notifies listeners.
- `Update(fn func(*T))` runs `fn` on a copy of the value under the store's owner token, bumps the version, and notifies listeners. A nil closure is ignored.
- `Subscribe(fn func()) func()` runs `fn` after every change. The returned function removes the listener and is safe to call more than once. `fn` runs after the store lock is released, so it can call `Get` or `Update`.
- `Version() uint64` reports how many changes the store has seen.

Every method is safe on a nil store. `Get` returns the zero value, `Version` returns zero, and the writers do nothing. Create a store with `NewStore`: its zero value has no mailbox.

## Mailbox state machine

A store is a state machine, not a value behind a mutex. `Set` and `Update` post a transition to a FIFO mailbox. The goroutine that finds work becomes the owner and applies every queued transition in mailbox order under an owner token, so a transition runs exactly once and never retries. Reads take the same token, so a version and a value always come from one applied state.

- `Update` runs `fn` on a shallow copy of the value and commits the copy only when `fn` returns. Replace a slice or map inside `fn` instead of editing it in place.
- `fn` and selectors run under the owner token, so they must not call back into the same store. A subscriber runs after the token is released and may read or update the store.
- A transition may be applied by another goroutine that drained the mailbox. A panic in `fn` leaves the value and version unchanged, calls no listener, and is re-raised on the goroutine that called `Update`.

Callbacks and worker goroutines change state through `Set` or `Update`:

```go
func (a *App) onAddClick() {
	a.store.Update(func(s *AppState) { s.Add("new task") })
}

func (a *App) watch() {
	a.store.Set(AppState{Count: 1})
}
```

An `Update` closure that panics leaves the value and version unchanged. Listeners are not called for that change, and the panic is re-raised on the goroutine that called `Update`.

## Reading state in Render

Inside `Render`, read state through `ranch.Use`:

```go
func (a *App) Render() ranch.Element {
	count := ranch.Use(a.store, func(s *AppState) int { return s.Count })
	return ranch.Text{Child: fmt.Sprintf("count: %d", count)}
}
```

`ranch.Use(store, selector)` returns the value the selector reads and records a dependency on it. `ranch.UseEqual(store, selector, equal)` records the same dependency and compares later values with `equal`. A nil `equal` falls back to the default comparison.

`store.Use()` returns the whole value and records a dependency on the store version:

```go
state := a.store.Use()
```

Use `store.Use()` when the component needs most of the value. Use a selector when the component needs one field, because the selector lets the frame skip when another field changes.

Read state inside `Render` or a retained scope's build callback. Outside a frame the functions still return the current value and record nothing.

## Selectors and frame skipping

A selected read records the store version and the selected value when the frame renders. On the next frame:

- If the store version is unchanged, the read is unchanged. The frame can be skipped.
- If the version changed, the selector runs again on the current value. If the result equals the recorded one, the read is unchanged and the frame can still be skipped. If it differs, the frame draws.

The default comparison compares scalars and the slices `[]string`, `[]byte`, and `[]int` by value. Other slices and structs compare with `reflect.DeepEqual`, which walks the whole value after every store change. A value the comparison cannot copy safely is recorded as volatile: a channel, a function, a value with unexported fields (including `time.Time`), a cycle, or a value nested past 64 levels. A volatile read requests a frame on every store change.

`store.Use()` depends on the version alone, so any `Set` or `Update` draws the scopes that read it, even when the new value equals the old one.

Keep selectors pure and cheap. A selector runs on every render of the component and again on every comparison after a store change. Return a copy in the selector when the component renders a slice whose elements may change in place. Prefer a scalar selector or `ranch.UseEqual` for a large struct or dynamic slice, because `reflect.DeepEqual` walks it on every store change.

```go
rows := ranch.Use(a.store, func(s *AppState) []string {
	return slices.Clone(s.Items)
})
```

`ranch.UseEqual` fits a value whose comparison should be cheaper or wider than the default:

```go
rows := ranch.UseEqual(a.store, func(s *AppState) []string {
	return s.Items
}, func(a, b []string) bool {
	return slices.Equal(a, b)
})
```

A selector that builds a fresh slice on every call returns a different slice each time. With the default comparison a fresh slice compares equal by content, so the frame still skips when the content is unchanged.

## When a change wakes the loop

`Set` and `Update` notify every listener and call the loop's wake callback. The first frame read through `ranch.Use`, `ranch.UseEqual`, or `store.Use` binds a store to the active loop's wake. A later read from another runtime rebinds it. The wake asks the loop to check recorded dependencies, so a change that no rendered value depends on does not draw a frame.

The binding follows the loop that read the store last, so a package-level store used by a second runtime wakes the second runtime.

Call `Runtime.Wake` after changing a value the frame does not read through a hook, such as a polled value or a plain struct field. `Wake` draws regardless of recorded dependencies.

Several `Set` or `Update` calls before the next frame are observed together by the next frame. There is no transaction type. When two changes must be applied as one, put them in one store and one `Update` closure.

## Subscription outside Render

`Subscribe` runs a callback after every change. Use it to react to state outside the render pass, such as writing a log, syncing with another system, or waking an external wait:

```go
cancel := store.Subscribe(func() {
	log.Printf("count: %d", store.Get().Count)
})
defer cancel()
```

Subscribers run synchronously on the goroutine that called `Set` or `Update`, after the owner token is released. Keep them short, or hand work to another goroutine. A subscriber that calls back into the same store is safe.

A subscriber runs on every change, whether or not a frame reads the changed value. Use `ranch.Use` for values that affect rendering, and `Subscribe` for side effects.
