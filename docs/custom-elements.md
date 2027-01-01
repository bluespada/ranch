# Custom elements

A custom element is any value implementing `ranch.Element`. The types live in `pkg/element` and the root `ranch` package re-exports the common ones. Helper functions such as `element.NewPainterIn`, `element.WrapText`, and `element.ScrollOffsetAt` are only in `pkg/element`, so import it when a custom element needs them.

```go
type Element interface {
	Measure(c Constraints) Size
	Paint(p *Painter)
}
```

`Measure` reports the space the element wants and must not draw. `Paint` draws inside the rect of the painter it receives. The painter clips every cell to that rect, so an element never writes outside its box. An element paints children through `Painter.Child`, which records their geometry in the frame node tree.

`Constraints` bounds one measure pass:

- `MaxWidth` is the width the parent can give the element. Zero means the parent does not limit the width.
- `MaxHeight` is the height the parent can give the element. Zero means the parent does not limit the height.
- `Env` is the geometry the element is measured in, the same environment `Paint` receives from its painter.

`Env` has three sizes and the image path:

- `Terminal` is the whole viewport.
- `Element` is the box this element was given. It is zero while the element is measured and before the first frame.
- `Parent` is the box of the parent element. It is zero at the root.
- `Graphics` carries the resolved image path. `Protocol` is `ImageProtocolKitty`, `ImageProtocolHalfBlock`, or `ImageProtocolNone`. `Placeholders` reports whether the terminal resolves Kitty placeholder cells. `Sink` receives transmissions and marks an image used for the frame. It is nil on the half-block path. Its two methods are `HasImage(id)` and `UseImage(id, sequence)`. Call `HasImage` before encoding and `UseImage` on every frame that draws the image, with an empty sequence once the image is resident.

`Image` is the reference implementation for `Env.Graphics` and placeholder cells.

## Geometry

The geometry types are aliases for `pkg/geometry`. Every coordinate is an integer cell: `X` counts columns right and `Y` counts rows down. A rect covers its first cell and excludes the column or row just past its last cell, so a 1x1 rect at `(0,0)` contains `(0,0)` and nothing else.

- `Point` has `X` and `Y`.
- `Size` has `Width` and `Height`. `Size.Contains(inner)` reports whether `inner` fits inside the receiver.
- `Rect` has `X`, `Y`, `Width`, and `Height`. `Empty` reports whether it covers no cell. `Size()` converts it to a `Size`. `Right()` and `Bottom()` report the column and row just past the last cell. `Contains(p)` checks a point. `Intersect(other)` reports the shared cells or `Rect{}`. `Union(other)` reports the smallest rect covering both. `Inset(top, right, bottom, left)` shrinks each side without going below zero. `Offset(dx, dy)` moves the origin.

## Painter

`ranch.NewPainter(frame, rect)` creates a painter clipped to the frame bounds. `element.NewPainterIn(frame, rect, env)` also takes an explicit `Env`, which is how a nested element receives the viewport and parent size.

Every coordinate a painter accepts is local to its own rect. An element draws at `(0, 0)` to reach the top left cell of the space it was given.

The everyday methods are:

- `Rect()` reports the rect the painter owns in frame coordinates. `Size()` returns that rect's size. `ClipRect()` reports the clip in frame coordinates.
- `Env()` reports the geometry the element is painted in.
- `Ink()` reports the box of the cells written through this painter in frame coordinates. A painter that wrote nothing reports the zero rect. Hit testing matches painted cells.
- `Child(child, rect)` paints a child into `rect` relative to this painter and records the child's node. The child is clipped to the parent rect and receives an `Env` with its own size and the parent size. `ChildClipped(child, rect, clip)` adds a clip rect.
- `Set(x, y, r, st)` writes one cell and widens the painter's ink. A wide rune covers both columns. Cells outside the rect are dropped.
- `Text(x, y, s, st)` writes a string starting at `x, y` and advances by display width. A wide rune that does not fit before the right edge is dropped whole.
- `Fill(r, ch, st)` writes `ch` into every cell of `r` after clipping it to the painter rect.

`Painter.Advanced()` exposes frame-wide operations used by containers and scopes:

- `SetCluster(x, y, r, marks, st)` writes a cell whose base rune is followed by zero-width combining marks.
- `Nodes()` reports the children painted so far in painting order.
- `Frame()` returns the cell grid the painter writes into.
- `SetOverlay(st)` applies a style to every cell painted through this painter and its children. It fills a foreground or background a cell leaves at `style.Default` and adds its attributes. A color the cell sets itself wins. A zero style clears the overlay. `Overlay()` reports the current overlay.
- `RestoreNode(node)` adopts a cached node into a later frame without running `Paint` again.
- `ResetPainters()` releases child-painter storage for reuse. Do not keep a `*Painter` or a cached node that points into that storage across the call.
- `SetDamage(rect)` and `DamageMiss()` report damage hints for the frame.

## Layout cache

The engine creates one layout cache per runtime and carries it through `Env`. `Text` uses the cache to reuse wrapped lines between the root measure, the child measure inside `Box.Paint`, and `Paint`. A custom element should pass the `Env` it receives into child constraints and painters instead of building a fresh environment. Otherwise its text is wrapped again.

The cache belongs to one runtime and is not safe for concurrent use. A headless test can attach one with `element.NewLayoutCache() *element.LayoutCache` and `element.WithLayoutCache(env Env, cache *element.LayoutCache) Env`.

## Frames and nodes

`Frame` is the cell grid a painter writes into. It has two methods, `Set(x, y, r, st)` and `Size()`. The engine passes its own buffer to the root painter. A custom `Frame` is useful for testing an element without a terminal.

`Node` is one painted element together with its geometry:

- `Element` is the element painted in the node.
- `Rect` is the box the element occupied in frame coordinates.
- `Ink` is the box of cells the element itself painted. A hit is reported only inside ink, so blank tails and transparent padding are not click targets.
- `Env` is the geometry the element was painted in.
- `Children` are the nodes painted by the element, in painting order.

Node helpers walk the tree:

- `Node.Hit(p)` reports the deepest node whose painted cells cover `p`.
- `Node.PressAt(p)` dispatches a press and bubbles to parents. `Node.ClickAt(p)` dispatches a click and bubbles to parents. `Node.ClickableAt(p)` reports whether a click at `p` would reach a handler. `ClickHandler(n)` and `PressHandler(n)` report a node's handlers.
- `Node.SelectAt(p, text)` dispatches a finished selection and bubbles to parents. `Node.SelectableAt(p)` reports whether a selection at `p` would reach a handler. `Node.SelectRectAt(p)` reports the rect of the node that owns the handler, which bounds the selection.
- `Node.ResizeAt(p)` reports the resize handler, the edges it moves, and whether an enabled edge covers `p`.
- `Node.ScrollAt(p)` reports the scroll path and whether a scrollable element covers `p`. `Node.ScrollBarAt(p)` reports a scrollbar drag and its first command.
- `Node.OnKey(key)` dispatches a key to the deepest last-painted handler, stopping at a blocker.
- `Node.BlocksInput()` reports whether the element is an input blocker. `Node.InputBlockedAt(p)` reports whether a blocking element painted above `p` absorbs input there.

`Clickable`, `Pressable`, and `Selectable` are closed to the `element` package, so custom element types handle pointer input through the built-in types. `Resizable` and `ResizeLimits` are open: a custom element implements `ResizeHandle() (func(ranch.Size), ranch.ResizeEdges)` and returns the edges it responds to. The occupied rect of the element is the hit target for an enabled edge.

## Key handlers

An element consumes keys by implementing `ranch.KeyHandler`:

```go
func (w Widget) OnKey(key ranch.Key) bool {
	if key.Code == ranch.KeyDown {
		w.next()
		return true
	}
	return false
}
```

The engine calls element key handlers before route components and the root component. Element key handlers are called only on painted nodes, and a blocker above a node prevents keys from reaching it. See [Input](input.md#key-routing).

## Virtual scrolling

A `ScrollView` virtualizes its child when the child implements `ranch.Virtual`:

```go
type Virtual interface {
	ItemCount() int
	Item(i int) Element
	ItemExtent(i int) int
}
```

`ItemExtent` returns the item's size along the scroll axis in cells. Zero asks the engine to build and measure the item to find its extent. `ScrollView` paints only the items near the visible window, and `ListView` and `Table` implement `Virtual` for their rows. An inline `ListView` with mouse reporting off is the exception. See [ScrollView and ListView](components/scroll.md#virtual-content).

`ranch.ScrollView`, `ListView`, and `Table` also report their content extent to the engine so scrollbar drags and wheel events map to the same offsets the elements paint. `element.ScrollOffsetAt(p *ranch.Painter) int` reads the engine-owned offset for the painted path, and `element.SetScrollOffset(p *ranch.Painter, offset int)` writes it. Both come from `pkg/element`.

## Text and span helpers

`ranch.RuneWidth(r)` reports how many cells a rune occupies. Control characters, combining marks, and format controls report 0. East Asian wide runes and emoji report 2. Other runes report 1. `ranch.StringWidth(s)` sums the cell widths of a string.

`ranch.WrapSpans(spans []ranch.Span, width int) [][]ranch.Span` breaks styled runs into lines no wider than `width` cells, keeping grapheme clusters whole. A width of zero or less keeps each paragraph on one line. `Spans` uses the same wrap rules, so a syntax highlighter can return data and let `Spans` draw it. See [Text and spans](components/text.md).

`element.WrapText(s, width)` breaks a plain string into lines with the same wrap rules as `Text`.

## Flat builder

A tree of value elements allocates when each element is boxed into `Element` and measures again on every paint. `ranch.NewBuilder(capacity)` builds a reusable flat tree instead: `Reset` keeps its storage, `Measure` caches layout on the nodes, and `Paint` reuses those sizes. Reuse one builder per component.

```go
func (a *App) build() ranch.Element {
	a.builder.Reset()
	a.builder.OpenBox(ranch.BoxStyle{Border: ranch.BorderOutline{}})
	a.builder.AddText(ranch.BuilderTextConfig{Text: "hello"})
	a.builder.Close()
	return a.builder.Root()
}
```

The builder has built-in nodes for Box, Text, Input, Image, Table, and ScrollView. `AddCustom` embeds any `Element`. `Element(id)` returns a handle for a node. A steady rebuild, measure, and paint of a 500-node tree allocates nothing.

## Testing an element

A headless test can paint an element into a small frame and inspect the nodes:

```go
type testFrame struct {
	width, height int
}

func (f testFrame) Set(x, y int, r rune, st ranch.Style) {}
func (f testFrame) Size() ranch.Size {
	return ranch.Size{Width: f.width, Height: f.height}
}

func TestBox(t *testing.T) {
	frame := testFrame{width: 20, height: 4}
	p := ranch.NewPainter(frame, ranch.Rect{Width: 20, Height: 4})
	box := ranch.Box{
		Style:    ranch.BoxStyle{Border: ranch.BorderOutline{}},
		Children: []ranch.Element{ranch.Text{Child: "hi"}},
	}
	size := box.Measure(ranch.Constraints{MaxWidth: 20})
	p.Child(box, ranch.Rect{X: 0, Y: 0, Width: size.Width, Height: size.Height})
	root := ranch.Node{Children: p.Advanced().Nodes()}
	if _, ok := root.Hit(ranch.Point{X: 1, Y: 1}); !ok {
		t.Fatal("no node under the border")
	}
}
```

`pkg/rentest` drives the full runtime over an in-memory terminal, which is the better fit for testing a whole application. See [Testing](runtime.md#testing).

## Input blocking

`InputBlocker` is open: a custom element implements `BlocksInput() bool` and returns true to shield elements painted before it across its rect. Press, click, selection, resize, scrollbar, scroll, key, and focus hit testing stop at the blocker. The navigator's modal layer uses it. See [Routing](routing.md#input-blocking).
