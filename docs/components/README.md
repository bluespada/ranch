# Components

Each page covers one element, its fields, and the styles it uses. The root `ranch` package re-exports the common element types and constants, so most applications build a tree with one import. Helper functions such as `element.WrapText` and `element.NewPainterIn` stay in `pkg/element`.

- [Box](box.md) groups children, draws borders and backgrounds, lays out rows and columns with flex sizing, and handles pointer presses, clicks, and edge drags.
- [Text and Spans](text.md) draws a wrapped string, styled runs, and overflow rules.
- [Link](link.md) draws a label as an OSC 8 terminal hyperlink.
- [Input](input.md) draws a controlled single-line or multi-line field with cursor tracking.
- [Image](image.md) draws a picture with Kitty placeholder cells when the terminal supports them, and half-block cells otherwise.
- [Table](table.md) draws typed rows as aligned columns, with an optional scrolling viewport.
- [ScrollView and ListView](scroll.md) clips content to a viewport, handles the wheel and scrollbar, and builds list rows lazily.
- [Split](split.md) places two panes beside each other with a draggable divider.
- [Styles and colors](styles.md) lists the color helpers and the style structs shared by the components.
- [Layout primitives](layout.md) covers Stack, Positioned, Wrap, Clip, Separator, LayoutBuilder, PointerRegion, DragRegion, Draggable, DropZone, and Focus.

All elements implement `ranch.Element`. An element value is copied every frame, so it must not hold mutable state. Keep state in a store and rebuild the tree in `Render`, as described in [State and stores](../state.md). For the `Element` and `Painter` interfaces behind these components, see [Custom elements](../custom-elements.md).
