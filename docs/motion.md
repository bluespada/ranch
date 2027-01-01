# Motion

ranch draws animation on the frame clock. While an animated element is on screen, the engine keeps drawing frames. When the animation leaves the tree, the loop goes idle again. The application does not start a timer.

## Animate

`ranch.Animate` cycles through child elements one at a time, which fits a spinner or a loading glyph:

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

- `Children` are the frames shown in order.
- `DurationMs` is the time for one pass through the frames. Zero or negative shows the first frame without animating.
- `Transition` selects the timing. `TransitionTween` is the zero value and uses `Ease`. `TransitionSpring` uses linear timing. `TransitionInstant` shows the first frame without animating.
- `Ease` is the tween curve. `EaseLinear` is the zero value, followed by `EaseIn`, `EaseOut`, and `EaseInOut`.

The pass repeats for as long as the element is painted. `Animate` measures the largest child so the layout stays still while frames change.

## Timing

The engine draws at `Options.MaxFPS` while an `Animate` element is active. When no animation is active, the loop waits for input, state changes, or a wake signal.

## Transition types

`ranch.TransitionType` selects the timing mode. `Animate.Transition` takes one of its constants:

- `TransitionTween` is the zero value and uses `Ease`.
- `TransitionSpring` uses linear timing for the pass.
- `TransitionInstant` shows the first frame without animating.

`ranch.Transition` is the struct that describes one tween or spring. Its `Type` field takes the same `TransitionType` values.

- `Duration` and `Ease` control a tween. Zero duration jumps to the target at once.
- `VisualDuration` is how long a spring takes to reach its target. Zero uses 300ms.
- `Bounce` is spring overshoot from 0 to 1. Zero does not overshoot.
- `Stiffness` and `Damping` override the spring values derived from `VisualDuration` and `Bounce` when both are set.
- `Mass` sets the spring mass. Zero uses 1.

`Runtime.SetFrameClock` replaces the animation clock and time source before `Render`. Tests use it to advance time. `pkg/rentest` does this through `Tick`.
