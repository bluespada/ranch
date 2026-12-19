# ScrollView

`ranch.ScrollView` shows one clipped window of a child. Wheel events, scrollbar clicks and drags, clamping, and auto-hide are handled by the engine.

```go
offset := ranch.NewStore(0)

ranch.ScrollView{
	Style: ranch.ScrollStyle{
		Height:    10,
		ScrollBar: ranch.ScrollBarThin,
	},
	Child:  content,
	Offset: offset,
}
```

## Fields

- `Style ranch.ScrollStyle` sets size, axis, physics, and scrollbar behavior.
- `Child ranch.Element` is the one content element, clipped to the viewport. When it implements `ranch.Virtual`, only items near the viewport are measured and painted.
- `Offset *ranch.Store[int]` is optional. A nil store leaves the offset engine-owned and retained by painted node path across re-renders. A store lets callbacks read and reset the position. The engine writes clamped values through it.

`ranch.ScrollView` implements `ranch.Scrollable`, so the wheel routes to the deepest scroll view under the pointer before the alternate-screen fallback.

## ScrollStyle

- `Width` and `Height` fix the viewport size. Zero takes the parent size, or the child size when the parent does not limit it.
- `ShrinkWrap` takes the child height instead of filling the parent height, up to the height the parent allows.
- `Axis` is `ranch.AxisVertical` (zero) or `ranch.AxisHorizontal`.
- `Physics` is `ranch.ScrollClamping` (zero), `ranch.ScrollBounce`, or `ranch.ScrollNever`. Clamping stops at the content ends, bounce allows up to one viewport of overshoot, and never pins the offset to zero.
- `ScrollBar` is `ranch.ScrollBarNone` (zero), `ScrollBarThin`, `ScrollBarBox`, or `ScrollBarRail`. The bar appears when content exceeds the viewport. `ScrollBarColor` colors the thumb and `ScrollBarTrackColor` colors the track; defaults reverse the thumb and dim the track.
- `ScrollBarCustom{Paint, Width}` draws a custom bar in the view's painter coordinates. Its `Paint(p, rect, metrics)` receives `ranch.ScrollBarMetrics` with `ViewportHeight`, `ContentHeight`, `Offset`, and `MaxOffset`. It takes over from `ScrollBar` when `Paint` is set.
- `HideAfter` hides the bar after a duration without wheel, click, or drag activity. The engine owns the timer. Zero keeps the bar visible.

## Virtual content

A child implementing `ranch.Virtual` supplies `ItemCount()`, `Item(i)`, and `ItemExtent(i)`. `ScrollView` uses those methods to build only visible items and keeps their nodes in the painted tree for clicks and bar drags. A regular child is measured at full extent.

## List view

`ranch.ListView` is a virtual list with optional cursor keys:

```go
offset := ranch.NewStore(0)
cursor := ranch.NewStore(0)

ranch.ListView{
	Style:     ranch.ScrollStyle{Height: 12, ScrollBar: ranch.ScrollBarThin},
	Count:     len(items),
	Row:       func(i int) ranch.Element { return ranch.Label(items[i].Name, ranch.TextStyle{}) },
	RowHeight: 1,
	Offset:    offset,
	Cursor:    cursor,
	OnSelect:  func(i int) { open(items[i]) },
}
```

- `Count` is the number of rows and `Row(i)` builds one on demand. `RowHeight` is a fixed extent in cells; zero measures rows lazily.
- `Offset` and `Cursor` are optional stores. A nil cursor disables keys; a nil offset leaves scrolling engine-owned.
- `Focus` is an optional `*ranch.Store[bool]`. With it set, cursor keys act only while it is true. With it nil, the list handles keys when it is the topmost painted key handler.
- `CenterCursor` keeps the cursor row centered in the viewport.
- `OnSelect(i)` runs when Enter confirms the cursor row.

Cursor keys are Up, Down, PageUp, PageDown, Home, and End. The cursor and offset are clamped to `Count`. `ListView` implements the virtual protocol itself, so it stays cheap for long lists.

## Split

`ranch.Split` places two panes with a draggable divider:

```go
ranch.Split{
	Axis:   ranch.SplitHorizontal,
	First:  left,
	Second: right,
	Size:   30,
	Min:    10,
	Max:    60,
	OnResize: func(size int) {
		store.Update(func(s *State) { s.PaneWidth = size })
	},
}
```

`Axis` is `ranch.SplitHorizontal` (zero, panes left and right) or `ranch.SplitVertical` (top and bottom). `Size` is the first pane's main-axis extent before clamping; `Min` and `Max` bound it, with zero unbounded. `OnResize` receives the resolved size of the first pane after a divider drag. The application owns the size and passes it back through `Size` on the next frame. The divider is a one-cell `ranch.Divider` with glyph `│` or `─`; the first pane's edge uses `ranch.ResizeHoriz` or `ranch.ResizeVert` for hit testing.
