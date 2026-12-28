# ScrollView and ListView

`ranch.ScrollView` shows one window of a child tree. `ranch.ListView` builds rows on demand and shows the same window. The engine owns the wheel, scrollbar clicks, scrollbar drags, offset clamping, and the auto-hide timer for both. An application stores the offset only when it wants to read, reset, or share it.

## ScrollView

```go
ranch.ScrollView{
	Style:  ranch.ScrollStyle{Height: 10, ScrollBar: ranch.ScrollBarThin},
	Offset: app.Offset,
	Child:  content,
}
```

### Fields

- `Style ranch.ScrollStyle` sets size, axis, scrollbar, physics, and auto-hide.
- `Offset *ranch.Store[int]` is the scroll position in cells. Positive values scroll down or right. A nil store leaves the offset engine-owned, retained by painted node path across frames.
- `Child ranch.Element` is the content, clipped to the viewport. A child implementing `ranch.Virtual` is virtualized automatically.

## ScrollStyle

- `Width int` fixes the viewport width. Zero takes the parent width, or the child width when the parent does not limit it.
- `Height int` fixes the viewport height. Zero fills the height the parent allows, or the child height when the parent does not limit it.
- `ShrinkWrap bool` takes the child height up to the height the parent allows instead of filling it.
- `Axis ranch.ScrollAxis` selects the axis. `AxisVertical` is the zero value. `AxisHorizontal` scrolls along the width extent with the same input handling, offset, and scrollbar.
- `Physics ranch.ScrollPhysics` selects how an out-of-range offset is treated:
  - `ScrollClamping` (zero) clamps the offset to the content.
  - `ScrollBounce` lets the offset pass either end by up to one viewport.
  - `ScrollNever` pins the offset to zero and draws from the start.
- `ScrollBar ranch.ScrollBarStyle` draws a scrollbar on the trailing edge when the content exceeds the viewport, and narrows the content while the bar shows. Values are `ScrollBarNone` (zero), `ScrollBarThin`, `ScrollBarBox`, and `ScrollBarRail`.
- `ScrollBarColor` colors the thumb, and `ScrollBarTrackColor` colors the track. The defaults reverse and dim.
- `ScrollBarCustom` draws the bar with a callback and wins over `ScrollBar` when `Paint` is set. `Width` reserves columns (zero uses one). `Paint(p *ranch.Painter, rect ranch.Rect, metrics ranch.ScrollBarMetrics)` draws inside `rect` in the view's coordinates. `metrics` carries `ViewportHeight`, `ContentHeight`, `Offset`, and `MaxOffset`.
- `HideAfter time.Duration` hides the bar after this long without wheel, click, or drag activity. Zero keeps the bar visible. The engine owns the timer, so the application starts no timer and reserves no state.

The scrollbar styles are:

- `ScrollBarNone` draws nothing.
- `ScrollBarThin` draws a `│` track with a `┃` proportional thumb.
- `ScrollBarBox` draws a `░` track with a `█` proportional thumb.
- `ScrollBarRail` draws a two-column tick rail with an up chevron, one tick per page, and a down chevron. The active page is highlighted, and a chevron dims when there is no page past it.

`ScrollBarCustom` is a field of `ScrollStyle`. When `ScrollBarCustom.Paint` is set, it draws the bar instead of `ScrollBar`.

```go
ranch.ScrollView{
	Style: ranch.ScrollStyle{
		Height:      12,
		ScrollBar:   ranch.ScrollBarThin,
		ScrollBarColor: ranch.ColorHex("#7AA2F7"),
		HideAfter:   800 * time.Millisecond,
	},
	Child: content,
}
```

## Scrolling behavior

The engine routes a wheel event to the deepest scrollable element under the pointer. It moves that element by the wheel row count and consumes the event. When no scrollable element is under the pointer, the wheel scrolls the alternate-screen viewport.

A click or drag on a scrollbar moves the offset along the track. For a proportional bar the click maps to the matching position in the content. For `ScrollBarRail` a tick reports its page, the up chevron the previous page, and the down chevron the next page. A drag on the bar does not start a text selection.

The offset is clamped to the content extent. A stored offset that is out of range is written back clamped on the next paint. The engine writes the store only when the clamped value differs from the stored one, so a store read with `ranch.Use` does not redraw in a loop.

## Virtual content

A `ScrollView` child that implements `ranch.Virtual` is virtualized without a flag:

```go
type Virtual interface {
	ItemCount() int
	Item(i int) Element
	ItemExtent(i int) int
}
```

The engine computes the full extent from `ItemExtent`. An item whose `ItemExtent` is zero is built and measured to find its height, so a `Virtual` with many items should report a positive extent for most of them. During paint only the items intersecting the visible window call `Item` and paint. `ListView` implements `Virtual` for its rows, and `Table` uses it internally for data rows. A child that does not implement `Virtual` is measured and painted at full extent.

For a huge fixed-height list, set `ListView.RowHeight`. A `Virtual` with fixed extents can also implement `ItemOffset(i int) int`, the item's start position along the scroll axis. The view then binary-searches to the visible window instead of walking earlier items to reach a deep offset. `ListView` with a positive `RowHeight` provides it automatically.

An inline `ListView` with mouse reporting off lays every row out in order instead of keeping a virtual window, because the terminal owns the scrollback and keeps the rows above the screen current there. Mouse reporting is off with `Options.DisableMouse`. An inline list with mouse reporting on keeps the virtual window for the wheel, and the alternate screen always keeps it.

## ListView

`ranch.ListView` builds rows on demand and scrolls them in a viewport.

```go
ranch.ListView{
	Style:     ranch.ScrollStyle{Height: 12, ScrollBar: ranch.ScrollBarThin},
	Count:     len(rows),
	Row:       func(i int) ranch.Element { return rowView(rows[i]) },
	RowHeight: 1,
	Offset:    app.Offset,
	Cursor:    app.Cursor,
	Focus:     app.ListFocused,
	CenterCursor: true,
	OnSelect: func(i int) { app.open(rows[i]) },
}
```

### Fields

- `Style ranch.ScrollStyle` sets size, axis, scrollbar, physics, and auto-hide.
- `Count int` is the number of rows.
- `Row func(i int) ranch.Element` builds one row. It runs for rows near the visible window, and for every row when the extent must be measured.
- `RowHeight int` is a fixed row extent in cells. Zero builds and measures each row to compute the scroll extent, so set `RowHeight` for a long list.
- `Offset *ranch.Store[int]` is the optional scroll offset. A nil store leaves the offset engine-owned.
- `Cursor *ranch.Store[int]` is the optional selected row index. The list clamps it to `[0, Count-1]` and sets it to zero when `Count` is zero.
- `Focus *ranch.Store[bool]` restricts key handling to frames when it is true. With `Focus` nil, keys act when a non-nil `Cursor` exists and no element painted above the list handles the key.
- `CenterCursor bool` keeps the cursor row centered in the viewport. It writes the offset only when the centered offset differs from the current one.
- `OnSelect func(i int)` runs when `Enter` confirms the cursor row.

### Keys

With a cursor, the list handles these keys as an element key handler:

- `Up` and `Down` move the cursor by one row.
- `PageUp` and `PageDown` move by one viewport of rows, from the painted height or `Style.Height`.
- `Home` and `End` jump to the first and last row.
- `Enter` calls `OnSelect` with the cursor row.

When a list has `Focus` set, `OnKey` returns false while `Focus` is false, so the key falls through to the next handler. Without `Focus`, the list handles the key when the element key walk reaches it, after elements painted later have declined it.

## Building rows by hand

For content that does not fit `ListView`, wrap it in a `Virtual` value and give it to a `ScrollView`. `ScrollView` takes the extent from `ItemExtent`, builds and measures only the items with zero extent, and paints only the items intersecting the visible window. See [Custom elements](../custom-elements.md#virtual-scrolling).
