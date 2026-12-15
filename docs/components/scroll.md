# ScrollView

`ranch.ScrollView` shows one window of a taller child. The whole child is laid
out and painted, and the painter clips it to the viewport, so content outside the
window keeps updating through the cell diff and appears when it scrolls in.

`example/scroll` is a complete basic view with keyboard and wheel input.

```go
ranch.ScrollView{
	Style:  ranch.ScrollStyle{Height: 10, ShrinkWrap: true},
	Offset: app.Offset,
	Child:  content,
	OnScroll: func(delta int) {
		app.Offset = clamp(app.Offset+delta, 0, maxOffset)
	},
}
```

## Fields

- `Style ScrollStyle` sets size and scrolling behavior.
- `Offset int` is the number of content rows hidden above the viewport. Positive
  scrolls down.
- `Child Element` is the content, measured at its full height.
- `OnScroll func(delta int)` runs when the pointer wheel is over the view. The
  application clamps and stores the offset; it decides whether the change is
  animated.

## ScrollStyle

- `Width int` fixes the viewport width. Zero takes the parent width, or the child
  width when the parent does not limit it.
- `Height int` fixes the viewport height. Zero fills the height the parent allows,
  or the child height when the parent does not limit it.
- `ShrinkWrap bool` takes the child height up to the height the parent allows
  instead of filling it. Use it for an inline block that grows with its content.
- `Physics ScrollPhysics` selects how an out-of-range offset is drawn:
  - `ScrollClamping` (zero) clamps the offset to the content.
  - `ScrollBounce` lets the offset pass either end by up to one viewport, for a
    spring overshoot.
  - `ScrollNever` pins the offset to zero.

## Wheel routing

The engine sends a wheel event to the deepest `ScrollView` under the pointer
before falling back to the alternate-screen scroll. `OnScroll` receives rows,
positive to scroll down: wheel up sends a negative delta.

The offset is controlled, like `Input.Value`. `ScrollView` does not hide scroll
state, so the application stores it and runs its own key handling. For bounce or
smooth scrolling, animate the stored offset with a `MotionValue` or `UseMotion`
and pass the rounded value back as `Offset`.
