# Custom elements

A custom element is any value implementing `ranch.Element`. Elements are built from store values; a drawn frame builds a fresh tree unless a retained scope caches it. The types live in `pkg/element` and are re-exported by the root `ranch` package.

## Element

```go
type Element interface {
	Measure(c Constraints) Size
	Paint(p *Painter)
}
```

`Measure` reports the space the element wants without drawing. `Paint` draws inside the rect of the painter it receives; the painter clips every cell to that rect. Paint children through `Painter.Child`, which records their geometry in the frame tree.

`Constraints` bounds one measure pass:

- `MaxWidth` is the width the parent can give the element. Zero means no limit.
- `MaxHeight` is the height the parent can give it. Zero means no limit, so the element may report the height its content needs.
- `Env` is the geometry the element is measured in, the same environment `Paint` receives.

`Env` has three sizes:

- `Terminal` is the whole viewport.
- `Element` is the box this element was given.
- `Parent` is the parent element's box, zero at the root.

The `ranch.TerminalSize()`, `ranch.ElementSize()`, and `ranch.ParentSize()` hooks read these values from inside a frame; see [Frame hooks](runtime.md#frame-hooks).

## Geometry

The geometry types are aliases for `pkg/geometry`. Coordinates are integer cells: `X` counts columns right and `Y` counts rows down. A rect covers its first cell and stops before the column and row past its last cell.

- `Point` has `X` and `Y`.
- `Size` has `Width` and `Height`. `Size.Contains(inner)` reports whether `inner` fits.
- `Rect` has `X`, `Y`, `Width`, and `Height`. `Empty`, `Size()`, `Right()`, `Bottom()`, `Contains(p)`, `Intersect(other)`, `Union(other)`, `Inset(top, right, bottom, left)`, and `Offset(dx, dy)` are available.

## Painter

`ranch.NewPainter(frame, rect)` creates a painter clipped to the frame bounds. `element.NewPainterIn(frame, rect, env)` also takes an explicit `Env` for a nested element. Every coordinate a painter accepts is local to its own rect.

Everyday methods on `*ranch.Painter`:

- `Rect()` and `Size()` report the rect the painter owns.
- `ClipRect()` reports the clip in frame coordinates.
- `Env()` reports the element's geometry.
- `Ink()` reports the box of cells written through this painter. Hit testing uses ink, so a click lands only on painted cells.
- `Child(child, rect)` paints a child into `rect` relative to this painter and records its node.
- `ChildClipped(child, rect, clip)` paints a clipped child and records its node.
- `Set(x, y, r, st)` writes one cell and widens the ink.
- `Text(x, y, s, st)` writes a string starting at `x, y`, advancing by display width.
- `Fill(r, ch, st)` writes `ch` into every cell of `r` inside the painter rect.

Frame-wide operations that the engine uses for damage repair, cached nodes, overlays, and cluster-width cells live behind `p.Advanced()`: `SetDamage`, `DamageMiss`, `Nodes`, `Frame`, `RestoreNode`, `SetOverlay`, `Overlay`, `SetCluster`, and `ResetPainters`. `p.Advanced().SetOverlay(st)` fills a foreground or background a painted cell leaves at the default and adds its attributes; a color the cell sets itself wins. `Box` uses it for `BoxStyle.Background`. Cached node geometry is adopted with `RestoreNode` without running `Paint` again.

## Spans and text helpers

`ranch.Spans` draws styled runs:

```go
ranch.Spans{
	Lines: ranch.WrapSpans([]ranch.Span{
		{Text: "status: ", Style: ranch.TextStyle{Dim: true}},
		{Text: "ok", Style: ranch.TextStyle{Bold: true, Color: ranch.ColorGreen}},
	}, 20),
}
```

`Span{Text, Style}` is one run; a newline starts a new line. `Spans.Wrap` wraps runs to the width it is given instead of clipping them, and `Style` is the base appearance. `ranch.WrapSpans(spans, width)` breaks styled runs into lines without splitting a grapheme cluster. `ranch.RuneWidth(r)` and `ranch.StringWidth(s)` report display cells. The low-level `element.WrapText(s, width)` breaks plain text into lines.

## Frames and nodes

`ranch.Frame` is the cell grid a painter writes into. It has `Set(x, y, r, st)` and `Size()`. The engine supplies its buffer; a custom frame is useful for testing an element without a terminal.

`ranch.Node` is one painted element with its geometry:

- `Element`, `Rect`, `Ink`, `Env`, and `Children` describe the painted node and its painted children.
- `Node.Hit(p)` reports the deepest node whose painted cells cover `p`.
- `Node.OnKey(key)` dispatches a key to the deepest painted `KeyHandler`.
- `Node.Click()`, `Node.ClickAt(p)`, and `Node.ClickableAt(p)` handle pointer clicks. `ranch.ClickHandler(n)` reports a node's handler.
- `Node.SelectAt(p, text)`, `Node.SelectableAt(p)`, and `Node.SelectRectAt(p)` handle finished text selections. `ranch.SelectHandler(n)` reports a node's handler.
- `Node.ScrollBarAt(p)` and `Node.ScrollAt(p)` report scrollbar drags and wheel targets.
- `Node.ResizeAt(p)` reports the resize handler, enabled edges, and whether an edge covers a point.
- `Node.BlocksInput()` and `Node.InputBlockedAt(p)` report input blockers.

Clickable and selectable handlers are provided by the built-in `Box`, `Text`, and `Input` elements. A custom element gets clicks and selections through its parent or by returning a built-in element from `Paint`.

## Virtual scrolling

`ranch.Virtual` is the protocol for large scrollable content:

```go
type Virtual interface {
	ItemCount() int
	Item(i int) ranch.Element
	ItemExtent(i int) int
}
```

`ranch.ScrollView` uses it automatically when its child implements `Virtual`. It measures only items near the viewport and paints those items, while their nodes stay in the tree for clicks and bar drags. `ItemExtent` returns the size along the scroll axis; zero lets the view measure the item. `ranch.ListView` adapts `Count` and `Row` to this protocol, and `ranch.Table` virtualizes its data rows when `Scroll` is configured; see [ScrollView](components/scroll.md#virtual-content).

## Input blocking

`ranch.InputBlocker` is implemented by an element with `BlocksInput() bool`. A node whose element reports true shields elements painted before it across its rect: clicks, selection, resize, scrollbar, wheel, focus, and painted element key handlers stop at the blocker. The navigator's modal layer uses this interface; see [Modal input blocking](routing.md#input-blocking).

`ranch.Resizable` is open: a custom element implements `ResizeHandle() (func(ranch.Size), ranch.ResizeEdges)` and paints the cells it wants draggable, since a resize grab only starts on an enabled edge of a painted node. `Box` and `Table` already implement it.

## Flat builder

`pkg/element/builder` contains the flat-tree builder. It was moved out of the root package:

```go
import (
	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/element/builder"
)

b := builder.NewBuilder(64)
b.Reset()
box := b.OpenBox(ranch.BoxStyle{})
b.AddText(builder.BuilderTextConfig{Text: "hello"})
b.Close()
root := b.Root()
```

The package aliases `builder.Builder`, `BuilderRoot`, `BuilderNodeID`, `BuilderKind`, `BuilderNode`, and the config types from `pkg/element`. `NewBuilder(capacity)` returns an empty reusable flat-tree builder. Build nodes with `OpenBox`, `AddText`, `AddInput`, `AddImage`, `AddTableTyped`, `AddCustom`, and `Close`, then use `Root()` or `Element(id)` as an `ranch.Element`. `Reset` clears the tree while keeping its backing storage. A flat `ScrollView` virtualizes when its content uses the built-in box and text nodes.
