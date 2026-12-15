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
- `OnScrollTo func(fraction float64)` runs when the pointer clicks or drags the
  scrollbar column. `fraction` is the position along the track, `0` at the top
  and `1` at the bottom. Leave it nil to draw a bar that only reports position.
- `HideScrollBar bool` hides the bar for this frame while keeping its columns
  reserved, so the content does not reflow as the bar appears and disappears.
  Clicks and drags on the hidden bar do nothing. Use it with an application
  timer to auto-hide the bar after scrolling stops.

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
- `ScrollBar ScrollBarStyle` draws a scrollbar on the right edge when the
  content is taller than the viewport, and wraps the content narrower while it
  shows:
  - `ScrollBarNone` (zero) draws nothing.
  - `ScrollBarThin` draws `│` track with a `┃` proportional thumb.
  - `ScrollBarBox` draws `░` track with a `█` proportional thumb.
  - `ScrollBarRail` draws a two-column tick rail: a `▴` chevron, one tick per
    page of content (a page is one viewport), and a `▾` chevron, centered in the
    view. The active page draws `━━`, other pages ` ─`, and a chevron dims when
    there is no page past it. Ticks are grouped in fixed blocks of
    `height - 2` pages, so the window slides only when the active page crosses
    a block and a clicked tick stays on its row. The rail reads as a timeline
    of pages rather than a proportion.
- `ScrollBarColor` colors the thumb; the default reverses it. `ScrollBarTrackColor`
  colors the track; the default dims it. For `ScrollBarRail`, `ScrollBarColor`
  colors the active tick and `ScrollBarTrackColor` colors idle ticks and the
  chevrons. Both apply to `ScrollBarCustom` only through the painter you write.
- `ScrollBarCustom ScrollBarCustom` draws the bar yourself and wins over
  `ScrollBar` when `Paint` is set. `Width` reserves columns (zero uses one) and
  `Paint(p *Painter, rect Rect, metrics ScrollBarMetrics)` draws inside `rect` in
  the view's own painter coordinates. `metrics` carries `ViewportHeight`,
  `ContentHeight`, `Offset`, and `MaxOffset`.

## Scrollbar

The bar is painted through the same painter as the content, so a parent
`Background` shows behind it. Clicking the bar calls `OnScrollTo` with a
fraction between `0` and `1`; dragging the bar scrubs the track and calls
`OnScrollTo` as the pointer moves without starting a text selection. The
application maps the fraction back to an offset, because it owns `Offset` and
the content height:

```go
ranch.ScrollView{
	Style:  ranch.ScrollStyle{Height: 10, ScrollBar: ranch.ScrollBarThin},
	Offset: app.Offset,
	OnScrollTo: func(fraction float64) {
		app.Offset = int(math.Round(fraction * float64(app.maxOffset())))
	},
}
```

For `ScrollBarThin`, `ScrollBarBox`, and a custom bar, the fraction is the
clicked row along the bar. For `ScrollBarRail`, a tick reports its page, the up
chevron the previous page, and the down chevron the next page.

A custom bar receives the view painter and its own rect:

```go
ranch.ScrollBarCustom{
	Width: 1,
	Paint: func(p *ranch.Painter, rect ranch.Rect, m ranch.ScrollBarMetrics) {
		for y := 0; y < rect.Height; y++ {
			p.Set(rect.X, y, '▏', ranch.Style{Fg: ranch.ColorHex("#7AA2F7")})
		}
	},
}
```

## Wheel routing

The engine sends a wheel event to the deepest `ScrollView` under the pointer
before falling back to the alternate-screen scroll. `OnScroll` receives rows,
positive to scroll down: wheel up sends a negative delta.

The offset is controlled, like `Input.Value`. `ScrollView` does not hide scroll
state, so the application stores it and runs its own key handling. For bounce or
smooth scrolling, animate the stored offset with a `MotionValue` or `UseMotion`
and pass the rounded value back as `Offset`.
