package element

import (
	"os"
	"strings"
)

// ImageProtocol names how an Image draws its pixels.
type ImageProtocol uint8

// Image protocols. ImageProtocolAuto is the zero value: the runtime detects
// whether the attached terminal accepts Kitty placeholder cells and falls back
// to half-block cells when it does not.
const (
	ImageProtocolAuto ImageProtocol = iota
	ImageProtocolHalfBlock
	ImageProtocolKitty
	ImageProtocolNone
)

// String names the protocol for logs and tests.
func (p ImageProtocol) String() string {
	switch p {
	case ImageProtocolHalfBlock:
		return "half-block"
	case ImageProtocolKitty:
		return "kitty"
	case ImageProtocolNone:
		return "none"
	default:
		return "auto"
	}
}

// ImageProtocolEnv names the environment variable that forces a protocol. It
// accepts kitty, blocks, and none; any other value resolves to none.
const ImageProtocolEnv = "RANCH_IMAGE_PROTOCOL"

// ImageCapability is the resolved image path for one run.
type ImageCapability struct {
	// Protocol is the drawing path. It is never ImageProtocolAuto.
	Protocol ImageProtocol
	// Placeholders reports that the terminal resolves Kitty placeholder cells
	// into pixels of the transmitted image. A terminal can speak Kitty graphics
	// without supporting placeholders, which is why this is separate.
	Placeholders bool
}

// ImageSink receives the transmissions and usage of one frame's images. The
// engine implements it for the Kitty path; a nil Sink keeps the half-block
// drawing path.
type ImageSink interface {
	// HasImage reports whether the terminal already holds image id at its
	// declared box.
	HasImage(id uint32) bool
	// UseImage marks image id as needed by the current frame. A non-empty
	// sequence is a transmission the sink must write before the frame's cells.
	UseImage(id uint32, sequence string)
}

// ImageGraphics is the image capability and sink carried in an Env.
type ImageGraphics struct {
	Protocol     ImageProtocol
	Placeholders bool
	Sink         ImageSink
}

// ResolveImageCapability resolves the image path for one run. override is the
// Options value; ImageProtocolAuto falls back to RANCH_IMAGE_PROTOCOL and then
// to terminal detection from the environment. Detection never queries the
// terminal, so it cannot stall startup; a terminal missing from the name table
// gets half-block cells rather than a broken image.
func ResolveImageCapability(override ImageProtocol, terminal bool) ImageCapability {
	return resolveImageCapability(os.Getenv, terminal, override)
}

func resolveImageCapability(getenv func(string) string, terminal bool, override ImageProtocol) ImageCapability {
	if override != ImageProtocolAuto {
		return capabilityFor(override)
	}
	switch strings.ToLower(strings.TrimSpace(getenv(ImageProtocolEnv))) {
	case "kitty":
		return capabilityFor(ImageProtocolKitty)
	case "blocks", "half-block", "halfblock":
		return capabilityFor(ImageProtocolHalfBlock)
	case "none":
		return capabilityFor(ImageProtocolNone)
	case "":
	default:
		return capabilityFor(ImageProtocolNone)
	}
	if !terminal {
		return capabilityFor(ImageProtocolHalfBlock)
	}
	if multiplexed(getenv) {
		return capabilityFor(ImageProtocolHalfBlock)
	}
	if isKitty(getenv) {
		return ImageCapability{
			Protocol:     ImageProtocolKitty,
			Placeholders: placeholderSupport(getenv),
		}
	}
	return capabilityFor(ImageProtocolHalfBlock)
}

// capabilityFor maps an explicit protocol to its capability. Forcing Kitty
// also forces placeholder cells, which is the operator's escape hatch on a
// terminal the name table reads wrong.
func capabilityFor(protocol ImageProtocol) ImageCapability {
	switch protocol {
	case ImageProtocolKitty:
		return ImageCapability{Protocol: ImageProtocolKitty, Placeholders: true}
	case ImageProtocolHalfBlock:
		return ImageCapability{Protocol: ImageProtocolHalfBlock}
	case ImageProtocolNone:
		return ImageCapability{Protocol: ImageProtocolNone}
	default:
		return ImageCapability{Protocol: ImageProtocolHalfBlock}
	}
}

// multiplexed reports whether the terminal is reached through tmux or screen.
// A graphics transmission needs passthrough configuration this process cannot
// detect, so the automatic path draws half-block cells there.
func multiplexed(getenv func(string) string) bool {
	if getenv("TMUX") != "" {
		return true
	}
	name := strings.ToLower(getenv("TERM"))
	return strings.HasPrefix(name, "screen") || strings.HasPrefix(name, "tmux")
}

// isKitty reports terminals that implement the Kitty graphics protocol.
func isKitty(getenv func(string) string) bool {
	if getenv("KITTY_WINDOW_ID") != "" || getenv("GHOSTTY_RESOURCES_DIR") != "" {
		return true
	}
	if getenv("WEZTERM_PANE") != "" || getenv("WARP_SESSION_ID") != "" {
		return true
	}
	switch strings.ToLower(getenv("TERM_PROGRAM")) {
	case "kitty", "ghostty", "wezterm", "warpterminal":
		return true
	}
	switch strings.ToLower(getenv("TERM")) {
	case "xterm-kitty", "xterm-ghostty":
		return true
	}
	return false
}

// placeholderSupport reports whether a Kitty-graphics terminal resolves U+10EEEE
// placeholder cells. WezTerm and Warp paint the codepoint as text, so they get
// half blocks. Only Kitty and Ghostty are known to resolve the cells.
func placeholderSupport(getenv func(string) string) bool {
	if getenv("WEZTERM_PANE") != "" || getenv("WARP_SESSION_ID") != "" {
		return false
	}
	switch strings.ToLower(getenv("TERM_PROGRAM")) {
	case "wezterm", "warpterminal":
		return false
	case "kitty", "ghostty":
		return true
	}
	if getenv("KITTY_WINDOW_ID") != "" || getenv("GHOSTTY_RESOURCES_DIR") != "" {
		return true
	}
	return false
}
