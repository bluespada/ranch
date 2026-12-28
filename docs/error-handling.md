# Error handling

Ranch has three kinds of errors. Keep them separate so each one reaches the right place.

- Setup errors come back from `ranch.New` before the terminal changes.
- Render errors come back from `Runtime.Render` when the loop stops, including recovered panics.
- Application errors are expected failures in the program's own work. They belong in state and on screen, not in a panic.

## Main and shutdown

Wrap the run in a function so `Close` runs before the process exits. `Render` restores the terminal before it returns, and `Close` is safe to call as well.

```go
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "myapp:", err)
		os.Exit(1)
	}
}

func run() error {
	rt, err := ranch.New(ranch.Options{Debug: true})
	if err != nil {
		return err
	}
	defer rt.Close()
	return rt.Render(NewApp())
}
```

Do not call `os.Exit` while the loop is running. Deferred calls do not run, so the terminal stays in its alternate screen or raw mode. Let `Render` return first and exit from `main`.

Do not print diagnostics to the same output while the loop draws. A write between frames corrupts the screen or the inline block. Log to a file, or print to `Out` after `Render` returns.

`ranch.New` reports an unknown `ScreenMode` as `ranch.ErrScreenMode`. Check it with `errors.Is` when the mode comes from configuration or flags.

## Render errors

`Render` returns when the loop stops. A normal quit returns `nil`. A recovered panic returns a `*ranch.PanicError` that matches `ranch.ErrPanic` with `errors.Is`.

```go
err := rt.Render(app)
if err == nil {
	return nil
}
if errors.Is(err, ranch.ErrPanic) {
	var panicErr *ranch.PanicError
	errors.As(err, &panicErr)
	// panicErr.Value is the value passed to panic.
	// panicErr.Stack is the stack captured where it was recovered.
	return fmt.Errorf("recovered render panic: %w", panicErr.Value)
}
return fmt.Errorf("render failed: %w", err)
```

Use `errors.As` when the report matters and `errors.Is` when only the class matters. `PanicError` unwraps to the panic value when that value is an error, so `errors.As(err, &myErr)` reaches the original error type.

`Render` also returns `ranch.ErrApplicationType` when the argument is not a `Component`, an `Element`, or a `func() ranch.Element`. That is a programming error in the call site, and checking it at startup is enough.

## Panics

A panic means the program reached a state the code cannot continue from. Recovering turns it into an error for the caller instead of killing the process on a goroutine and leaving the terminal behind. Do not use panic for user input, network failures, validation, or other expected conditions.

Two places are recovered:

- The render goroutine. This covers `Render`, scope builds, state mutations that run on the render goroutine, element `Measure` and `Paint`, key and pointer handlers, `OnMount`, and `OnUnmount`. See [Runtime and options](runtime.md#panics).
- Workers started with `ranch.Go` or `Runtime.Go`. A panic in the worker stops the loop and comes back from `Render` with that worker's stack.

Do not add your own `recover` around render code, and do not recover inside a `ranch.Go` function. A local recovery hides the bug from the report and lets the rest of the tree keep running against broken state. Let the panic reach the runtime.

A goroutine started with plain `go` is not recovered by ranch. Start application workers with `ranch.Go`:

```go
ranch.Go(func() {
	load()
})
```

`ranch.Go` uses the running runtime. Use `Runtime.Go` when the application owns more than one runtime or already holds the runtime. Both cases return the panic through `Render`; neither turns it into an error on the worker's own goroutine.

With `Options.Debug` set, `Render` prints the same report used for render-thread panics after it restores the terminal and before it returns. Build the option so development builds include it and release builds do not; see [Choosing when debug is on](runtime.md#choosing-when-debug-is-on).

## Expected application errors

A component's `Render` returns an `Element`, not an error. When background work can fail, store the failure in a store and render it. The user can then read it, retry, or dismiss it without stopping the loop.

```go
type AppState struct {
	Loading bool
	ErrText string
}

type App struct {
	Store *ranch.Store[AppState]
}

func (app *App) load() {
	app.Store.Update(func(s *AppState) {
		s.Loading = true
		s.ErrText = ""
	})
	ranch.Go(func() {
		err := fetch()
		app.Store.Update(func(s *AppState) {
			s.Loading = false
			if err != nil {
				s.ErrText = err.Error()
			}
		})
	})
}

func (app *App) Render() ranch.Element {
	loading := ranch.Use(app.Store, func(s *AppState) bool { return s.Loading })
	errText := ranch.Use(app.Store, func(s *AppState) string { return s.ErrText })
	if errText != "" {
		return ranch.Text{Child: "load failed: " + errText}
	}
	if loading {
		return ranch.Text{Child: "loading..."}
	}
	return body()
}
```

Keep the error value when retry logic needs it, for example in a field of the application struct, and keep the text the frame reads in the store. Store selectors compare the values a frame depends on, so a plain string field is enough for the UI. Wrap errors with `%w` where the caller needs to test them; a worker that reports through state can still preserve the cause for logging.

This is different from `ranch.Go` recovering a panic. A network timeout is an expected error and belongs in state. A nil map write or an impossible branch inside `load` is a bug; let it panic so `Render` returns it with the stack.

## Worker goroutines

Workers may read and write stores from any goroutine. `Store.Get`, `Set`, and `Update` are safe there.

- Do not call `ranch.Use`, `ranch.Mount`, or other hooks from a worker. Hooks belong to the render goroutine; send results through a store instead.
- Never call `Get`, `Set`, `Update`, or `Subscribe` on the same store inside its own `Update` closure. The closure holds the store's owner token and receives a pointer to the draft copy. Read and write that pointer.
- Start the worker with `ranch.Go`, so an unhandled panic stops the loop and returns from `Render` instead of crashing the process.
- Give the worker a lifetime. `ranch.Go` starts a goroutine and returns; it does not wait for it and does not cancel it. Create a context in `OnMount`, store its cancel function, and call it in `OnUnmount`. Have the worker check the context between steps and before writing state that no longer has a screen.

```go
func (app *App) OnMount() {
	ctx, cancel := context.WithCancel(context.Background())
	app.cancel = cancel
	ranch.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			if err := step(ctx); err != nil {
				app.Store.Update(func(s *AppState) { s.ErrText = err.Error() })
				return
			}
		}
	})
}

func (app *App) OnUnmount() {
	if app.cancel != nil {
		app.cancel()
	}
}
```

After `OnUnmount` runs, the loop is ending. A worker that finishes later may still write to its store; the write is safe, but nothing will draw it.

## Writing errors from handlers

Event handlers, `OnClick`, `OnResize`, `OnMount`, and `OnUnmount` run on the render goroutine. Return an error through state the same way a worker does, or let a programming bug panic. Do not call `os.Exit`, and do not print to the terminal, from a handler.

A handler that starts other goroutines should use `ranch.Go` for them, not a bare `go` statement.

## Checklist

- Check `ranch.New` errors and exit before the terminal changes.
- Defer `Close` inside a function whose error `main` reports.
- Check `Render` errors, and distinguish `ranch.ErrPanic` with `errors.Is`.
- Turn `Options.Debug` on for development builds only.
- Keep expected failures in a store and render them.
- Start workers with `ranch.Go` or `Runtime.Go`, and cancel them in `OnUnmount`.
- Do not recover panics locally, and do not call a store from inside its own `Update` closure.
