# Motion

Motion is internal to the engine. `ranch` exposes transition types and the `Animate` element; there is no application-facing animated value or motion hook. Put changing numbers in a `ranch.Store[T]` and update them from callbacks or workers; see [State and stores](state.md).

## Animate

`ranch.Animate` cycles through child elements on the frame clock, which suits a spinner or a repeating frame sequence.

```go
ranch.Animate{
	Children: []ranch.Element{
		ranch.Text{Child: "⠋"},
		ranch.Text{Child: "⠙"},
		ranch.Text{Child: "⠹"},
	},
	DurationMs: 400,
	Transition: ranch.TransitionTween,
	Ease:       ranch.EaseLinear,
}
```

- `Children` are the frames shown in order, one at a time.
- `DurationMs` is the time for one full pass. Zero shows the first frame without animating.
- `Transition` selects the timing: `TransitionTween` uses `Ease`, `TransitionSpring` uses linear timing, and `TransitionInstant` shows the first frame.
- `Ease` is `EaseLinear` (zero), `EaseIn`, `EaseOut`, or `EaseInOut`.

The pass repeats while the element is painted. `Animate` measures the largest frame so the layout stays still and keeps the frame clock active until the element leaves the tree. The application starts no timer.

## Transition types

The transition types are exported for `Animate` and for scroll or visual styles that need a timing description:

- `ranch.Transition{Type: ranch.TransitionTween, Duration: 200*time.Millisecond, Ease: ranch.EaseOut}` moves over `Duration`.
- `ranch.Transition{Type: ranch.TransitionSpring, VisualDuration: 300*time.Millisecond, Bounce: 0.25}` uses a damped spring. `Stiffness`, `Damping`, and `Mass` override the derived spring values when stiffness and damping are both set.
- `ranch.Transition{Type: ranch.TransitionInstant}` jumps to the target.

`TransitionType` values are `TransitionTween` (zero), `TransitionSpring`, and `TransitionInstant`. `Ease` values are `EaseLinear` (zero), `EaseIn`, `EaseOut`, and `EaseInOut`.

## Scheduling

While a painted `Animate` element is active, the engine draws frames at `Options.MaxFPS`. When it leaves the tree, the loop returns to waiting for state updates, input, and resize events. A retained scope keeps its animation registration alive while it is clean. See [Frame skipping](runtime.md#frame-skipping).
