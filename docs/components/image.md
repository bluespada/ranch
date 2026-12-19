# Image

`ranch.Image` draws a picture on one of two paths.

Placeholder cells are ordinary text cells that a terminal replaces with pixels from a transmitted image. On a terminal that resolves them, the runtime sends the picture once at full resolution and draws cells carrying the `U+10EEEE` placeholder. The image id travels in the cell foreground color, and each row starts with a combining diacritic.

Elsewhere `Image` samples pixels into half-block cells. One cell holds two pixels: the upper pixel in the foreground of `▀` and the lower pixel in the background.

Both paths are ordinary cells. They scroll and clip with the text around them.

With automatic detection, full resolution is available on Kitty and Ghostty. Force it for the run with `Options.ImageProtocol` set to `ImageProtocolKitty`, or with `RANCH_IMAGE_PROTOCOL=kitty`. Force it only on a terminal known to resolve placeholder cells, since a terminal that speaks Kitty graphics without that support paints the codepoint as text.

```go
ranch.Image{
	Source: ranch.ImageFile("/path/to/picture.png"),
	Width:  40,
	Height: 12,
	Style: ranch.ImageStyle{
		Repeat: false,
	},
}
```

## Fields

- `Source ranch.ImageSource` supplies the picture.
  - `ranch.ImageFile(path)` reads a local path, an HTTP or HTTPS URL, or a base64 data URL, and detects the image format from the bytes. Use it when the source location is a string.
  - `ranch.ImageBytes(data)` decodes raw image bytes in PNG, JPEG, or GIF form. It rejects non-image data with `ErrImageDecode`.
  - `ranch.ImageNetwork(url)` fetches one HTTP or HTTPS URL.
  - `ranch.ImageBinary(data)` decodes a base64 string, with or without padding, and accepts a data URL prefix.
  - `Resolve() (image.Image, error)` caches the picture or its error. A custom `ImageSource` implements this method.

  When a source cannot resolve, `Resolve` returns the error and the `Image` draws nothing. The caller can call `Resolve` itself to show a message.
- `Width int` fixes the outer width in cells. Zero fits the height or the content.
- `Height int` fixes the outer height in cells. Zero fits the width or the content.
- `Style ranch.ImageStyle` sets the tint, blend mode, alignment, repeat, and protocol.

## Sizing

The natural cell size is one pixel per column and two pixel rows per cell. An 800x600 picture asks for 800 columns and 300 rows. `Width` and `Height` keep the aspect ratio and clamp to the parent constraints. A fixed size larger than the natural size enlarges the picture to fit. An image with no fixed size is not enlarged when a stretched parent gives it extra room. When both `Width` and `Height` are set, the picture keeps its aspect ratio inside that box, so one axis can keep unused space.

The first `Resolve` runs on the render goroutine, so a slow fetch delays that frame. Each built-in source guards its cache with a mutex, so another goroutine can call `Resolve` first and then call `Runtime.Wake`; later frames use the cached image. Detection and the picture fetch are separate steps. Detection only reads the environment, and the fetch is what can block.

## ImageStyle

- `Color` is the tint. `ColorDefault` leaves the pixels as they are.
- `BlendMode` combines the tint with each pixel:
  - `BlendModeNormal` (zero) draws the picture unchanged and ignores `Color`.
  - `BlendModeMultiply` multiplies each channel by the tint.
  - `BlendModeScreen` screens each channel with the tint.
  - `BlendModeOverlay` overlays the tint on the image.
- `Alignment` places the picture in its rect. Its type is `element.Alignment` from `pkg/element`, with horizontal bits `element.AlignmentLeft`, `element.AlignmentRight`, and `element.AlignmentCenter`, and vertical bits `element.AlignmentTop`, `element.AlignmentBottom`, and `element.AlignmentMiddle`. Combine them with `|`. The zero value places the picture at the top left.
- `Repeat` tiles the picture at its natural cell size across the whole rect. A tile larger than the rect is scaled down to fit. The Kitty path does not tile, so `Repeat` draws half-block cells.
- `Protocol` overrides the run's image path for this image. The values are `ImageProtocolAuto` (the zero value, which uses the run path), `ImageProtocolHalfBlock`, `ImageProtocolKitty`, and `ImageProtocolNone`, which draws nothing. A per-image `ImageProtocolKitty` cannot create the Kitty sink, so it draws half-block cells when the run resolved half-block cells or none. A tint that changes pixels, which means a non-default `Color` with a `BlendMode` other than `BlendModeNormal`, also falls back to half-block cells. `Repeat` does the same. Neither fallback overrides `ImageProtocolNone`.

## Color and alpha

On the half-block path `Image` reads the image through `color.NRGBAModel`, so a semi-transparent pixel keeps its color before the terminal composites it. A half below 128 alpha counts as transparent and is left unpainted. The Kitty path sends the picture data as PNG and leaves alpha compositing to the terminal.

## Supported formats

The standard library decoders for PNG, JPEG, and GIF are linked in. A network response is limited to 32 MiB and the request times out after 10 seconds.

## Errors

`ImageSource.Resolve` returns errors that `errors.Is` can classify. The common ones are:

- `ranch.ErrImageFetch` when the request could not be made.
- `ranch.ErrImageRead` when the response body could not be read.
- `ranch.ErrImageResponseTooLarge` when the body exceeds 32 MiB.
- `ranch.ErrImageHTTPStatus` for a non-success response. The concrete error is `*ranch.ImageHTTPError`, which carries `StatusCode` and `Status`.
- `ranch.ErrImageDecode` when no linked decoder recognizes the body.
- `ranch.ErrImageMalformedDataURL`, `ranch.ErrImageDataURLNotBase64`, and `ranch.ErrImageInvalidBase64` for a bad data URL or base64 payload.

The transmission errors `ranch.ErrImageEmptyBox`, `ranch.ErrImageBoxTooLarge`, `ranch.ErrImageTransmissionTooLarge`, and `ranch.ErrImageEncode` stay inside the Kitty path. `Image` falls back to half-block cells instead of returning them.

## Protocol images

The runtime resolves the image path once at startup. It reads these environment keys and no others: `RANCH_IMAGE_PROTOCOL`, `KITTY_WINDOW_ID`, `GHOSTTY_RESOURCES_DIR`, `WEZTERM_PANE`, `WARP_SESSION_ID`, `TERM_PROGRAM`, `TERM`, and `TMUX`. Detection does not query the terminal, so it cannot stall startup.

The resolution order is:

1. `ImageStyle.Protocol`, when it is not `ImageProtocolAuto`.
2. `Options.ImageProtocol`, when it is not `ImageProtocolAuto`.
3. `RANCH_IMAGE_PROTOCOL`.
4. Detection.

There is no auto value for `RANCH_IMAGE_PROTOCOL`. Leave it unset to detect. An unknown value, including `auto`, resolves to `none`.

Detection checks tmux and screen first, so `TMUX` wins over any Kitty marker. On an ordinary terminal, `KITTY_WINDOW_ID`, `GHOSTTY_RESOURCES_DIR`, `TERM_PROGRAM=kitty`, `TERM_PROGRAM=ghostty`, `TERM=xterm-kitty`, or `TERM=xterm-ghostty` selects the placeholder path. The remaining terminals draw half-block cells.

Kitty and Ghostty take the placeholder path. The picture is transmitted once with `U=1`, which asks for a virtual placement: nothing appears until a placeholder cell references the image. The `U+10EEEE` cells hold the id in their foreground color. The first cell of each row adds the row and column diacritics, and the rest inherit the column from the left neighbor. The transmission is written before the frame cells that reference it.

The half-block path sends no terminal state, so it needs no cleanup. The Kitty path deletes pictures the tree stops drawing. On exit, pictures stay in the terminal by default so placeholder cells left on screen or in scrollback keep drawing. Set `Options.ClearOnExit` to delete every picture the run transmitted when the loop ends. A killed process cannot send that delete.

With automatic detection, WezTerm and Warp speak the Kitty graphics protocol but do not resolve placeholder cells, so they draw half-block cells. If Kitty is forced at run level, they receive placeholder cells and paint the codepoint as text. tmux and screen also fall back to half-block cells because a transmission needs passthrough configuration this process cannot detect. The iTerm2 inline-image protocol is not implemented, so iTerm2 draws half-block cells.

Inside a custom element, `Painter.Env().Graphics` reports the resolved protocol and whether placeholder cells work. See [Custom elements](../custom-elements.md).

Override the run path with the `ImageProtocol` field of `ranch.Options` or the `RANCH_IMAGE_PROTOCOL` environment variable:

```sh
RANCH_IMAGE_PROTOCOL=kitty go run ./cmd/app
RANCH_IMAGE_PROTOCOL=blocks go run ./cmd/app
```

`ImageProtocolKitty` and `kitty` select the placeholder path. Force them only on a terminal known to resolve placeholder cells. `ImageProtocolHalfBlock` and `blocks` force half-block cells. `ImageProtocolNone` and `none` draw no image. A pixel-changing tint or `Repeat` still falls back to half-block cells, and `ImageProtocolNone` still draws nothing. An unknown `Options.ImageProtocol` value draws half-block cells.
