# Image

`ranch.Image` draws a picture on one of two paths.

Placeholder cells are ordinary text cells that a terminal replaces with pixels from a transmitted image. On a terminal that resolves them, the runtime sends the picture once at full resolution and then draws cells carrying the `U+10EEEE` placeholder. Elsewhere `Image` samples pixels into half-block cells: one cell holds two pixel rows with the upper pixel in the foreground of `▀` and the lower pixel in the background.

Both paths produce ordinary cells that scroll and clip with the text around them.

```go
ranch.Image{
	Source: ranch.ImageFile("sheep.png"),
	Width:  40,
	Height: 12,
	Style: ranch.ImageStyle{
		Alignment: ranch.AlignmentCenter | ranch.AlignmentBottom,
		Repeat:    false,
	},
}
```

## Fields

- `Source ranch.ImageSource` supplies the picture. Use `ranch.ImageFile(path)` for a local file, an HTTP or HTTPS URL, or a `data:` URL with base64 payload. Use `ranch.ImageBytes(data)` for raw decoded bytes. `ranch.ImageNetwork(url)` and `ranch.ImageBinary(data)` remain available for URL and base64 sources.
- `Width int` and `Height int` fix the outer size in cells. Zero fits the other axis or the content.
- `Style ranch.ImageStyle` sets the tint, blend mode, alignment, repeat, and protocol.

`ImageSource.Resolve() (image.Image, error)` caches the picture or its error on first use. A network fetch runs on the render goroutine, so call `Resolve` from `OnMount` when the first frame must not wait for it.

## Sizing

The natural cell size is one pixel per column and two pixel rows per cell. `Width` and `Height` keep the aspect ratio and clamp to parent constraints. A fixed size larger than the natural size enlarges the picture. An image with no fixed size is not enlarged when a stretched parent gives it extra room. With both sizes set, the picture keeps its aspect ratio inside the box.

## ImageStyle

- `Color` is the tint. `ranch.ColorDefault` leaves pixels unchanged.
- `BlendMode` is `BlendModeNormal` (zero), `BlendModeMultiply`, `BlendModeScreen`, or `BlendModeOverlay`. Normal ignores `Color`.
- `Alignment` places the picture in its rect. Horizontal bits are `AlignmentLeft`, `AlignmentRight`, and `AlignmentCenter`; vertical bits are `AlignmentTop`, `AlignmentBottom`, and `AlignmentMiddle`. Combine them with `|`; zero is top left.
- `Repeat` tiles the picture at its natural cell size across the rect. The placeholder path does not tile, so `Repeat` draws half-block cells.
- `Protocol` overrides the run's image path for this image: `ImageProtocolAuto` (zero, use the run's path), `ImageProtocolHalfBlock`, `ImageProtocolKitty`, or `ImageProtocolNone`. A tint that changes pixels or `Repeat` also falls back to half-block cells. A per-image `ImageProtocolKitty` cannot create the placeholder sink, so it draws half-block cells when the run resolved that path. `ImageProtocolNone` draws nothing.

## Color and alpha

The half-block path reads pixels through `color.NRGBAModel`, so a semi-transparent pixel keeps its color. A half below 128 alpha counts as transparent and is left unpainted. The placeholder path sends the picture as PNG and leaves compositing to the terminal. The standard library decoders for PNG, JPEG, and GIF are linked in, and a network response is limited to 32 MiB.

## Errors

`ImageSource.Resolve` returns errors `errors.Is` can classify:

- `ranch.ErrImageFetch`, `ranch.ErrImageRead`, and `ranch.ErrImageResponseTooLarge`.
- `ranch.ErrImageHTTPStatus`, with the concrete `*ranch.ImageHTTPError` carrying `StatusCode` and `Status`.
- `ranch.ErrImageDecode` when no linked decoder recognizes the body.
- `ranch.ErrImageMalformedDataURL`, `ranch.ErrImageDataURLNotBase64`, and `ranch.ErrImageInvalidBase64` for a bad data URL or base64 payload.

## Protocol images

The runtime resolves the image path once at startup, reading the environment only. `RANCH_IMAGE_PROTOCOL` overrides detection; leave it unset to detect. An unknown value, including `auto`, resolves to none. Detection checks tmux and screen first, then Kitty and Ghostty markers such as `KITTY_WINDOW_ID`, `GHOSTTY_RESOURCES_DIR`, `TERM_PROGRAM`, and `TERM`. Other terminals draw half-block cells.

The resolution order is `ImageStyle.Protocol`, `Options.ImageProtocol`, `RANCH_IMAGE_PROTOCOL`, then detection. Force the placeholder path only on a terminal known to resolve placeholder cells; a terminal that speaks Kitty graphics without that support paints the codepoint as text.

The placeholder path transmits the picture once with `U=1` and deletes pictures the tree stops drawing. Pictures stay in the terminal on exit so placeholder cells left in scrollback keep drawing; `ranch.Options.ClearOnExit` deletes every transmitted picture when the loop ends. Inside a custom element, `p.Env().Graphics` reports the resolved protocol and whether placeholder cells work.
