# Routing

ranch keeps a route stack on every running `Runtime`. The tree returned by the root component's `Render` method is the base page the stack paints over. Four functions drive the stack:

- `NavPush(content, payload)` opens a page route.
- `NavModal(content, payload)` opens a modal route above the current page.
- `NavPushAndRemove(content, payload)` opens a page and removes every route below it.
- `NavPop(data)` closes the top modal or page and returns `data` to its opener.

`content` may be a `Component`, an `Element`, or a `func() ranch.Element`, matching what `Runtime.Render` accepts. A `Component` is the usual choice for a page because it keeps its own state and lifecycle while the route stays mounted.

The stack is process-wide like `ranch.Quit`: the functions act on the runtime whose `Render` loop is running. Calling them while no loop runs returns `ErrNoNavigator`.

## Pages

`NavPush` pushes an opaque page. The page underneath is hidden until the new page closes.

```go
type DetailsState struct {
	ranch.State
	Count int
}

type DetailsPage struct {
	ranch.StateSet
	State DetailsState
}

func NewDetailsPage() *DetailsPage {
	page := &DetailsPage{}
	page.Use(&page.State)
	return page
}

func (p *DetailsPage) Render() ranch.Element {
	count := ranch.UseState(&p.State.Count)
	return ranch.Text{Child: fmt.Sprintf("count: %d", count)}
}

func (app *App) openDetails() {
	go func() {
		result, err := ranch.NavPush(NewDetailsPage(), nil)
		if err != nil {
			return
		}
		app.State.Update(func() {
			app.State.Selected = result
		})
	}()
}
```

Each `Component` route is a separate component instance with its own state. The navigator renders it every frame, binds every state registered through its `StateSet`, applies its queued mutations before each frame, and calls `OnMount` when the route enters the stack and `OnUnmount` when it leaves. Pushing a second `DetailsPage` creates a second instance with its own counter; closing it restores the first instance and its state.

`NavPush` blocks the calling goroutine until the route closes, then returns the data passed to `NavPop`:

```go
ranch.NavPop("selected item")
```

The render loop keeps drawing while the call waits. Call the opener in its own goroutine whenever it starts inside `Render`, a keybind handler, or an element handler; calling it synchronously on the render goroutine stops the loop. `NavPop` does not block and is safe from any callback or goroutine. Closing when no route is open does nothing; the base application tree is not a route.

## Modals

`NavModal` opens a modal layer above the current page without removing it. The modal is centered over the page behind it and the page remains visible around it.

```go
go func() {
	choice, err := ranch.NavModal(NewConfirmPage(), "delete this row?")
	if err != nil {
		return
	}
	if choice == true {
		app.deleteCurrent()
	}
}()
```

A modal layer blocks pointer input, text selection, wheel scrolling, resize drags, and keyboard focus from reaching the page behind it. Controls inside the modal still receive clicks, selection, scrolling, and input focus. Close the modal with `NavPop(data)`; the modal's opener receives `data`.

## Clearing the stack

`NavPushAndRemove` pushes a page and removes every page and modal already on the stack below it. The removed routes return `ErrRouteRemoved` to the calls that opened them. The root application tree stays underneath and appears again when the new page closes.

```go
go func() {
	result, err := ranch.NavPushAndRemove(NewDashboardPage(), account)
	if err != nil {
		return
	}
	_ = result
}()
```

Use this after sign-in or when finishing a wizard to replace the stack. Each removed opener receives `ErrRouteRemoved` from its call.

## Route content and payload

A route passed to `NavPush`, `NavModal`, or `NavPushAndRemove` can be:

- a `Component`, which keeps per-route state and lifecycle and is rendered every frame;
- an `Element`, drawn as a static tree every frame;
- a `func() ranch.Element`, called every frame inside the frame session;
- a `ranch.Page{Build: func() ranch.Element {...}}`, an Element builder for a route that needs hooks.

The navigator runs route rendering while the frame session is active, so `UseState`, `UseStore`, `UseMotion`, `TerminalSize`, and the other frame hooks inside a route record their reads for frame skipping. `NavPayload` returns the payload passed to the opener for the route currently being built, and returns nil for the base application tree.

```go
type GreetingState struct {
	ranch.State
	Tasks []string
}

type GreetingPage struct {
	ranch.StateSet
	State GreetingState
}

func (p *GreetingPage) Render() ranch.Element {
	todos := ranch.UseState(&p.State.Tasks)
	name, _ := ranch.NavPayload().(string)
	return ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol},
		Children: []ranch.Element{
			ranch.Text{Child: "hello " + name},
			ranch.Text{Child: fmt.Sprintf("%d tasks", len(todos))},
		},
	}
}

go func() {
	_, err := ranch.NavPush(NewGreetingPage(), "reader")
	_ = err
}()
```

`Page` also implements `Element` directly. Used outside a route it builds from `Measure` and `Paint` without hook tracking.

## Errors

The openers return `(data, error)`:

- `(data, nil)` when `NavPop(data)` closes the route.
- `ErrNoNavigator` when no `Runtime.Render` loop is running.
- `ErrNavigatorClosed` when the render loop ends before the route opens or while the call is waiting.
- `ErrRouteRemoved` when `NavPushAndRemove` removes the route before it closes.
- `ErrNilRoute` when the content is nil or a `Page` has no `Build` function.
- `ErrRouteType` when the content is not a `Component`, an `Element`, or a `func() ranch.Element`.

When a render loop ends, every route still on its stack is settled with `ErrNavigatorClosed`, so a goroutine waiting in a navigation call returns instead of leaking.

## Modal input blocking

Modal isolation is built on `element.InputBlocker`:

```go
type InputBlocker interface {
	BlocksInput() bool
}
```

A node whose element reports true shields elements painted before it across the node's layout rect. Click, selection, resize, scrollbar, scroll, and focus hit testing stop at the blocker; `Node.InputBlockedAt(p)` reports whether a point is covered by one. The navigator's modal layer implements this interface. A custom element that paints its own overlay can implement it too.

Run `go run ./example/basic-navigation` for a mouse-driven inline example with separate `SimplePage` and `ModalPage` components, each owning its own state, using `NavPush`, `NavModal`, `NavPop`, and `NavPushAndRemove`. Pass `-alt` to draw on the alternate screen buffer.

## Earlier names

Earlier builds named the modal opener `NavPop` and the closer `NavClose`. Use `NavModal` and `NavPop`.
