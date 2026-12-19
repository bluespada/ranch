# Routing

Every running runtime has a route stack. The tree returned by the root component's `Render` is the base page shown when no page is pushed. Three package functions drive the stack:

- `ranch.Push(page, payload)` opens an opaque page above the base.
- `ranch.Pop(result)` closes the top route and returns `result` to its opener.
- `ranch.ShowModal(ranch.Modal{Content, Payload, OnClose})` opens a modal layer above the current page.

All three are non-blocking and safe to call from callbacks or worker goroutines. They act on the runtime whose loop is running and do nothing when no loop is active. A `page` or modal `Content` must be a `ranch.Component`.

## Pages

`Push` hides the tree below the new page until the page is closed. Each pushed component is mounted on entry, rendered every frame while it stays on the stack, and unmounted when it leaves. Pushing the same component type again creates a second instance with its own stores.

```go
type Details struct {
	Value *ranch.Store[int]
}

func NewDetails() *Details {
	return &Details{Value: ranch.NewStore(0)}
}

func (d *Details) Render() ranch.Element {
	n := d.Value.Use()
	return ranch.Column(
		ranch.Label(fmt.Sprintf("value: %d", n), ranch.TextStyle{}),
		ranch.Button("done", func() { ranch.Pop(n) }),
	)
}
```

`Pop(result)` passes its argument to the closed page's result hook. A page component can implement:

```go
func (d *Details) OnResult(result any) {
	if n, ok := result.(int); ok {
		d.Value.Set(n)
	}
}
```

`OnResult` runs on the render goroutine when the page closes. `Pop` with no route open does nothing, and the base application tree is not a route.

## Modals

`ShowModal` centers one component over the page behind it and blocks pointer input, selection, scrolling, resize drags, and key routing from reaching that page. Controls inside the modal keep working. Multiple modals stack, and the topmost one receives input first.

```go
ranch.ShowModal(ranch.Modal{
	Content: NewConfirm(),
	Payload: "delete this row?",
	OnClose: func(result any) {
		if yes, ok := result.(bool); ok && yes {
			app.Delete()
		}
	},
})
```

Close the modal with `ranch.Pop(result)`. Both the modal's `OnClose` and the content component's `OnResult` receive the result. A page's `OnResult` receives the result only from the modal or page directly above it.

## Payload

`ranch.NavPayload()` returns the payload passed to `Push` or `ShowModal` while that route's `Render` builds the tree. It returns nil in the base application tree and outside a frame.

```go
func (p *Greeting) Render() ranch.Element {
	name, _ := ranch.NavPayload().(string)
	return ranch.Label("hello "+name, ranch.TextStyle{})
}
```

The payload is set when the component's `Render` runs, including inside retained child scopes. A route that needs a typed payload should assert its type and handle the zero value.

## Lifecycle and stores

Route components implement `ranch.Mounted` and `ranch.Unmounted` to start and stop work such as a worker goroutine feeding a store:

```go
func (p *Page) OnMount()   { go p.Load() }
func (p *Page) OnUnmount() { close(p.stop) }
```

State lives in the stores owned by the component and is read through the hooks in `Render`; see [State and stores](state.md). When a render loop ends, every mounted route receives `OnUnmount`.

## Input blocking

The modal layer uses `ranch.InputBlocker`, implemented by elements with `BlocksInput() bool`. A blocking node shields elements painted before it across its rect: clicks, selection, resize, scrollbar drags, wheel routing, focus, and painted element key handlers stop there. A custom overlay can implement the same interface. `Node.InputBlockedAt(p)` reports whether a point is covered by a blocker; see [Custom elements](custom-elements.md#input-blocking).
