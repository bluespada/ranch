# Routing

ranch keeps a route stack on every running `Runtime`. The tree returned by the root component is the base page the stack paints over. Three functions drive the stack:

- `ranch.Push(page Component, payload any)` opens a page route.
- `ranch.ShowModal(ranch.Modal{...})` opens a modal layer above the current page.
- `ranch.Pop(result any)` closes the top route and passes `result` back to it.

All three are non-blocking and safe from any goroutine, so they can be called from a key handler, a click callback, or a worker. When no loop is running they do nothing. Route content is a `Component`.

## Pages

`Push` opens an opaque page. The page underneath is hidden until this page closes.

```go
type Details struct {
	title  string
	store  *ranch.Store[DetailsState]
}

func (d *Details) Render() ranch.Element {
	count := ranch.Use(d.store, func(s *DetailsState) int { return s.Count })
	return ranch.Column(
		ranch.Label(d.title, ranch.TextStyle{Bold: true}),
		ranch.Label(fmt.Sprintf("count: %d", count), ranch.TextStyle{}),
	)
}

func (app *App) openDetails() {
	ranch.Push(&Details{title: "details", store: ranch.NewStore(DetailsState{})}, nil)
}
```

Each `Component` route keeps its own state and lifecycle while it stays on the stack. When a route enters the stack the runtime calls its `OnMount`, and when it leaves it calls `OnUnmount`. Pushing another page above it keeps the route mounted and hides it.

`Push` takes a `Component` and a payload and has no close callback. `Pop` closes the top route. A page component that implements `OnResult(result any)` receives the result on the render goroutine:

```go
func (d *Details) OnResult(result any) {
	// Runs on the render goroutine after the route is popped.
}
```

```go
ranch.Pop("selected item")
```

`Pop` does nothing when the stack is empty. The base page is not a route, so it cannot be popped.

## Modals

`ShowModal` opens a modal layer above the current page. The modal is centered over the page behind it, and the page remains visible around it.

```go
type Confirm struct {
	message string
}

func (c *Confirm) Render() ranch.Element {
	return ranch.Box{
		Style: ranch.BoxStyle{
			Padding: ranch.Padding{Top: 1, Right: 2, Bottom: 1, Left: 2},
			Border:  ranch.BorderOutline{},
		},
		Children: []ranch.Element{
			ranch.Label(c.message, ranch.TextStyle{}),
			ranch.Button("yes", func() { ranch.Pop(true) }),
			ranch.Button("no", func() { ranch.Pop(false) }),
		},
	}
}

func (app *App) confirmDelete(row int) {
	ranch.ShowModal(ranch.Modal{
		Content: &Confirm{message: "delete this row?"},
		OnClose: func(result any) {
			if ok, _ := result.(bool); ok {
				app.deleteRow(row)
			}
		},
	})
}
```

A modal layer blocks pointer input, text selection, wheel scrolling, resize drags, element key handlers, and input focus from reaching the page behind it. Key routing offers the key to the modal's component before any component below it.

`Modal` has three fields:

- `Content Component` is the modal's content.
- `Payload any` is passed to `NavPayload()` while the modal renders.
- `OnClose func(result any)` runs on the render goroutine when the modal closes.

## Payloads

`ranch.NavPayload()` returns the payload passed to `Push` or `ShowModal` for the route being built. It returns nil for the base page and outside a route.

```go
func (p *Greeting) Render() ranch.Element {
	name, _ := ranch.NavPayload().(string)
	return ranch.Label("hello "+name, ranch.TextStyle{})
}

ranch.Push(&Greeting{}, "reader")
```

## Results and shutdown

`Pop(result)` delivers `result` to the closing route. A modal's `Modal.OnClose` runs, and a component that implements `OnResult(any)` receives it too. Callbacks run on the render goroutine before the next frame.

When the render loop ends, every route still on the stack is unmounted, and pending close and result callbacks run before the loop exits.

## Input blocking

Modal isolation uses `element.InputBlocker`:

```go
type InputBlocker interface {
	BlocksInput() bool
}
```

A node whose element reports true shields elements painted before it across the node's rect. Click, press, selection, resize, scrollbar, scroll, and focus hit testing stop at the blocker, and `Node.InputBlockedAt(p)` reports whether a point is covered. The navigator's modal layer implements this interface. A custom element that paints its own overlay can implement it as well.
