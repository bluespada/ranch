# Components

Each page covers one element, its fields, and the styles it uses. The root `ranch` package re-exports every type listed here, so an application can build a tree with one import.

- [Box](box.md) groups children, draws borders and backgrounds, lays out rows and columns, and reports pointer edge drags.
- [Text](text.md) draws a wrapped string with colors, attributes, and callbacks.
- [Link](link.md) draws a label as an OSC 8 terminal hyperlink.
- [Input](input.md) draws a controlled single-line or multi-line field with cursor tracking.
- [Image](image.md) draws a picture with Kitty placeholder cells when the terminal supports them, and half-block cells otherwise.
- [Table](table.md) draws typed rows as aligned columns with optional virtualized scrolling.
- [ScrollView](scroll.md) clips one child to a scrollable viewport and virtualizes children that implement the virtual protocol.
- [List view and split](scroll.md#list-view) covers `ranch.ListView` and `ranch.Split`.
- [Styles and colors](styles.md) lists the color helpers and the style structs shared by the components.

All elements implement `ranch.Element`. An element value is copied every frame, so it must not hold mutable state. Keep state in a store and rebuild the tree in `Render`, as described in [State and stores](../state.md). For the `Element` and `Painter` interfaces behind these components, see [Custom elements](../custom-elements.md).
