# Components

Each page covers one element, its fields, and the styles it uses. The root
`ranch` package re-exports every type listed here, so an application can build a
tree with one import.

- [Box](box.md) groups children, draws borders and backgrounds, lays out rows
  and columns, and can report pointer drags on its edges.
- [Text](text.md) draws a wrapped string with colors and attributes.
- [Link](link.md) draws a label as an OSC 8 terminal hyperlink.
- [Input](input.md) draws a controlled single-line or multi-line field with
  cursor tracking.
- [Image](image.md) draws a picture with Kitty placeholder cells when the
  terminal supports them, and half-block cells otherwise.
- [Table](table.md) draws typed rows as aligned columns.
- [ScrollView](scroll.md) clips a taller child to a viewport and routes the wheel
  to it.
- [Styles and colors](styles.md) lists the color helpers and the style structs
  shared by the components.

All elements implement `ranch.Element`. An element value is copied every frame,
so it must not hold mutable state. Keep state in the component and rebuild the
tree in `Render`, as described in [state and stores](../state.md). For the
`Element` and `Painter` interfaces behind these components, see [custom
elements](../custom-elements.md).
