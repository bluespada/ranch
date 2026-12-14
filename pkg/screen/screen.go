// Package screen selects the screen buffer a ranch application draws into.
//
// Two buffers exist in a terminal: the normal buffer, which holds the shell
// history, and the alternate buffer, which the terminal restores on exit.
// Inline drawing reuses rows of the normal buffer; the alternate buffer gives the
// frame the whole viewport.
package screen

import "fmt"

// Mode selects the screen buffer frames are drawn into. Combine values with |.
type Mode uint8

// Screen modes.
const (
	// Inline draws frames into the normal screen buffer, below whatever the shell
	// printed before. Its rows are reused on every frame and the last frame stays
	// on screen after the program exits.
	Inline Mode = 1 << iota
	// Alt draws frames into the alternate screen buffer. The whole viewport
	// belongs to the frame and the terminal restores the normal buffer on exit.
	Alt

	// Default asks for both: the alternate screen on a terminal, inline drawing
	// otherwise.
	Default = Inline | Alt
)

// ErrUnknownMode reports a mode value that carries bits this build does not
// know.
var ErrUnknownMode = fmt.Errorf("screen: unknown mode")

// Validate reports whether m is a mode the engine can draw with. 0 is valid and
// means Default.
func (m Mode) Validate() error {
	if m&^Default != 0 {
		return fmt.Errorf("%w %d", ErrUnknownMode, uint8(m))
	}
	return nil
}

// Resolve picks the mode the engine draws with. The alternate screen wins when it
// is requested and the output is a terminal, because it leaves the scrollback
// untouched; anything else draws inline.
func Resolve(requested Mode, outputIsTerminal bool) Mode {
	if requested == 0 {
		requested = Default
	}
	if outputIsTerminal && requested&Alt != 0 {
		return Alt
	}
	return Inline
}
