# Custom elements

A custom element is any value implementing `ranch.Element`. Elements are built from component state; a drawn frame builds a fresh tree unless a scope or Builder reuses cached nodes. Keep mutable data in component state and return a fresh tree from `Render`. The types live in `pkg/element` and are re-exported by the root `ranch` package.

## Element

```go
type Element interface {
	Measure(c Constraints) Size
	Paint(p *Painter)
}
```

`Measure` reports the space the element wants without drawing. `Paint` draws inside the rect of the painter it receives. The painter clips every cell to that rect, so an element never writes outside its box. An element paints children through `Painter.Child`, which records their geometry in the frame tree.

`Constraints` bounds one measure pass:

- `MaxWidth` is the width the parent can give the element. Zero means the parent does not limit the width.
- `MaxHeight` is the height the parent can give the element. Zero means the parent does not limit the height, so the element may report the height its content needs.
- `Env` is the geometry the element is measured in, the same environment `Paint` receives from its painter.

`Env` has three sizes:

- `Terminal` is the whole viewport, the size of the terminal window.
- `Element` is the box this element was given. It is zero while the element is measured and before the first frame.
- `Parent` is the box of the parent element. It is zero at the root.

`Env.Graphics` carries the resolved image path:

- `Protocol` is the resolved path: `ranch.ImageProtocolKitty`, `ranch.ImageProtocolHalfBlock`, or `ranch.ImageProtocolNone`. A zero `Env` leaves it at `ImageProtocolAuto`, and an image draws half-block cells when no sink is present.
- `Placeholders` reports whether the terminal resolves Kitty placeholder cells.
- `Sink` receives an image transmission and marks it used for the current frame. It is nil on the half-block path. Its two methods are `HasImage(id)` and `UseImage(id, sequence)`. Call `HasImage` before encoding, and call `UseImage` on every frame that draws the image, with an empty sequence once it is resident.

A custom element that draws its own picture can read `Env.Graphics` and write placeholder cells through `Painter.SetCluster`. `Image` is the reference implementation.

## Geometry

The geometry types are aliases for `pkg/geometry`. Every coordinate is an integer cell: `X` counts columns right and `Y` counts rows down. A rect covers its first cell and not the column or row just past its last one, so a 1x1 rect at `(0,0)` contains `(0,0)` and nothing else.

- `Point` has `X` and `Y`.
- `Size` has `Width` and `Height`. `Size.Contains(inner)` reports whether `inner` fits inside the receiver.
- `Rect` has `X`, `Y`, `Width`, and `Height`. `Empty` reports whether it covers no cell. `Size()` converts it to a `Size`. `Right()` and `Bottom()` report the column and row just past the last cell. `Contains(p)` checks a point. `Intersect(other)` reports the shared cells or `Rect{}`. `Union(other)` reports the smallest rect covering both. `Inset(top, right, bottom, left)` shrinks each side without going below zero. `Offset(dx, dy)` moves the origin.

## Painter

`NewPainter(frame, rect)` creates a painter clipped to the frame bounds. `NewPainterIn(frame, rect, env)` also takes an explicit `Env`, which is how a nested element receives the viewport and parent size.

Every coordinate a painter accepts is local to its own rect. An element draws at `(0, 0)` to reach the top left cell of the space it was given.

- `Rect()` reports the rect the painter owns in frame coordinates. `Size()` returns that rect's size.
- `Env()` reports the geometry the element is painted in. `Nodes()` reports the children painted so far in painting order.
- `Ink()` reports the box of the cells written through this painter in frame coordinates. A painter that wrote nothing reports the zero rect. Hit testing uses ink, so a click only lands on painted cells.
- `Child(child, rect)` paints a child into `rect` relative to this painter and records the child's node. The child is clipped to the parent rect and receives an `Env` with its own size and the parent size.
- `Set(x, y, r, st)` writes one cell and widens the painter's ink. A wide rune covers both columns. Cells outside the rect are dropped.
- `SetCluster(x, y, r, marks, st)` writes one cell whose base rune is followed by zero-width combining marks. A frame that cannot hold marks keeps the base rune.
- `Text(x, y, s, st)` writes a string starting at `x, y` and advances by display width. A wide rune that does not fit before the right edge is dropped whole.
- `Fill(r, ch, st)` writes `ch` into every cell of `r` after clipping it to the painter rect.
- `SetOverlay(st)` applies a style to every cell painted through this painter and its children. It fills a foreground or background a cell leaves at `style.Default` and adds its attributes. A color the cell sets itself wins. A zero style clears the overlay. `Overlay()` reports the current overlay.

## Layout cache

The engine creates one layout cache for each runtime and carries it through `Env`. `Text` uses that cache to reuse wrapped lines between the root measure, the child measure inside `Box.Paint`, and `Paint`. A custom element should pass the `Env` it receives into child constraints and painters instead of building a fresh environment. Otherwise its text will be wrapped again.

The cache belongs to one runtime and is not safe for concurrent use. Tests that paint without an engine can call `element.NewLayoutCache` and `element.WithLayoutCache` to attach one.

## Frames and nodes

`Frame` is the cell grid a painter writes into. It has two methods, `Set(x, y, r, st)` and `Size()`. The engine passes its own buffer to the root painter. A custom `Frame` is useful when testing an element without starting a terminal.

`Node` is one painted element together with its geometry:

- `Element` is the element painted in the node.
- `Rect` is the box the element occupied in frame coordinates.
- `Ink` is the box of cells the element itself painted. A hit is reported only inside ink, so blank tails and transparent padding are not click targets.
- `Env` is the geometry the element was painted in.
- `Children` are the nodes painted by the element, in painting order.

Node helpers walk the tree:

- `Node.Hit(p)` reports the deepest node whose painted cells cover `p`.
- `Node.Click()` runs the element's click handler. `Node.ClickAt(p)` dispatches a click at `p` and bubbles to parents. `Node.ClickableAt(p)` reports whether a click at `p` would reach a handler on the node or a parent. `ClickHandler(n)` reports the handler of a node.
- `Node.SelectAt(p, text)` dispatches a finished selection at `p` and bubbles to parents. `Node.SelectableAt(p)` reports whether a selection at `p` would reach a handler on the node or a parent. `Node.SelectRectAt(p)` reports the rect of the node that owns that handler, which bounds the selection. `SelectHandler(n)` reports the selection handler of a node.
- `Node.ScrollBarAt(p)` reports the scrollbar drag of a scrollbar covering `p`.
- `Node.ResizeAt(p)` reports the resize handler, the edges it moves, and whether a resizable edge covers `p`.
- `Node.BlocksInput()` reports whether the element is an input blocker, and `Node.InputBlockedAt(p)` reports whether a blocking element painted above `p` absorbs input there.

`Clickable` and `Selectable` are closed to the `element` package. `Resizable` is open: a custom element implements `ResizeHandle() (func(ranch.Size), ranch.ResizeEdges)` and paints the cells it wants draggable, since a drag only starts on its ink. `Box` and `Table` already implement it.

## Scopes and retained painting

A custom element inside a clean scope skips its scope build callback, and the scope returns its cached size. A drawn frame still paints the cached tree, while the scope's cached cells are copied into the back buffer for damage repair so hit testing sees the geometry recorded by the frame that painted it. A skipped frame runs no `Measure` or `Paint`. `Painter.RestoreNode` adopts a cached node into a later frame's node tree without running `Paint` again.

Elements with side effects must survive skipped paints. The runtime retains image usage through the cached scope's cells, keeps `Animate` and motion registrations active from cached effect metadata, and repaints a scope when its recorded field, versioned field, or store version changes. An element whose output depends on a value outside hooks should call `Scope.MarkDirty` after changing it. See [Runtime best practices](runtime.md#best-practices).

Painter child storage comes from a per-painter arena. `Painter.ResetPainters` reuses that storage for the next paint, so do not keep a `*Painter` or cached node that points into the arena across the reset. `Painter.ClipRect` reports the clip in frame coordinates, which a scope uses to bound its retained cells to what was actually painted.

`InputBlocker` is open: a custom element implements `BlocksInput() bool` and returns true to shield elements painted before it across its layout rect. Click, selection, resize, scrollbar, scroll, and keyboard focus hit testing stop at the blocker. The navigator's modal layer uses it so a modal blocks the page behind it. See [Routing](routing.md#modal-input-blocking).

## Text and style helpers

`RuneWidth(r)` reports how many cells a rune occupies. Control characters, combining marks, and format controls report 0. East Asian wide runes and emoji report 2. Other runes report 1.

`StringWidth(s)` sums the cell widths of a string. `WrapText(s, width)` breaks `s` into lines no wider than `width` cells. A newline starts a new line, a blank line stays blank, and a run of whitespace collapses into one separator. A word wider than `width` splits across lines. A width of zero or less disables wrapping and keeps each paragraph on one line.

The low-level style types are in [Styles and colors](components/styles.md). `ranch.Style` has `Fg`, `Bg`, and `Attrs` fields, and `style.Style.SGR()` returns its terminal escape sequence.
