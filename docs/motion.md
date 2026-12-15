# Motion

The motion API animates numbers on the frame clock. The engine advances each active
value by the time since the previous frame and keeps drawing until every value
settles. An application does not start a ticker for an animation.

## Transition

```go
ranch.Transition{Type: ranch.TransitionTween, Duration: 200 * time.Millisecond, Ease: ranch.EaseOut}
ranch.Transition{Type: ranch.TransitionSpring, VisualDuration: 300 * time.Millisecond, Bounce: 0.25}
ranch.Transition{Type: ranch.TransitionInstant}
```

- `Type` is `TransitionTween` (zero), `TransitionSpring`, or
  `TransitionInstant`.
- `Duration` and `Ease` (`EaseLinear`, `EaseIn`, `EaseOut`, `EaseInOut`) control a
  tween. Zero duration jumps immediately.
- `VisualDuration` is how long a spring visually takes to reach the target. Zero
  uses 300ms.
- `Bounce` is spring overshoot from 0 to 1. Zero does not overshoot.
- `Stiffness`, `Damping`, and `Mass` override the spring values derived from
  `VisualDuration` and `Bounce` when both stiffness and damping are set.
- `EaseLinear` is the zero `Ease`.

## MotionValue

```go
offset := ranch.NewMotionValue(0)
offset.Set(400, ranch.Transition{Type: ranch.TransitionSpring, VisualDuration: 250 * time.Millisecond})
// in Render:
y := int(offset.Current())
```

- `NewMotionValue(initial)` returns a settled value.
- `Set(target, transition)` starts an animation and wakes the loop.
- `Jump(value)` sets the value and target at once and ends any animation.
- `Current()` reports the value for the frame. Calling it inside `Render`
  registers the value with the loop.
- `Active()` reports whether the value is still moving.

## UseMotion

`ranch.UseMotion(&field, target, transition)` animates an app field without a
separate `MotionValue`:

```go
offset := ranch.UseMotion(&app.Offset, target, ranch.Transition{
	Type: ranch.TransitionSpring, VisualDuration: 300 * time.Millisecond,
})
```

The field identifies the animation across frames and seeds it with its initial
value. `UseMotion` returns the stepped value and writes it back to the field.

## Animate

`ranch.Animate` is the element form of an animation for discrete frames, such as
a spinner:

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
- `DurationMs` is the time for one full pass through the frames. Zero shows the
  first frame without animating.
- `Transition` selects the timing: `TransitionTween` uses `Ease`,
  `TransitionSpring` uses linear timing, and `TransitionInstant` shows the first
  frame.
- `Ease` is `EaseLinear` (zero), `EaseIn`, `EaseOut`, or `EaseInOut`.

The pass repeats while the element is painted. `Animate` measures the largest
frame so the layout stays still, and marks the frame clock active so the engine
keeps drawing until the element leaves the tree. The application starts no timer.

## Scheduling

While any registered motion value or painted `Animate` element is active, the
engine draws frames at `Options.MaxFPS`. When every value settles, the loop goes
idle and waits for state updates, input, or a new `Set`. Changing the target while
a value is moving keeps the motion going instead of restarting from rest.
