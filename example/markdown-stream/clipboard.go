package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// clipboardCommand is one clipboard backend to try.
type clipboardCommand struct {
	name string
	args []string
}

// errNoClipboard reports that no clipboard backend was found.
var errNoClipboard = errors.New("clipboard: no backend available")

// clipboardCommands lists the clipboard backends for the running platform.
// Windows and other platforms have none, so copying does nothing there.
func clipboardCommands() []clipboardCommand {
	switch runtime.GOOS {
	case "darwin":
		return []clipboardCommand{{name: "pbcopy"}}
	case "linux":
		wayland := clipboardCommand{name: "wl-copy"}
		x11 := []clipboardCommand{
			{name: "xclip", args: []string{"-selection", "clipboard"}},
			{name: "xsel", args: []string{"--clipboard", "--input"}},
		}
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			return append([]clipboardCommand{wayland}, x11...)
		}
		return append(x11, wayland)
	default:
		return nil
	}
}

// copyToClipboard writes text through the first platform clipboard backend that
// runs successfully. A platform with no backend returns nil and does nothing.
func copyToClipboard(text string) error {
	commands := clipboardCommands()
	if len(commands) == 0 {
		return nil
	}
	for _, spec := range commands {
		path, err := exec.LookPath(spec.name)
		if err != nil {
			continue
		}
		command := exec.Command(path, spec.args...)
		command.Stdin = strings.NewReader(text)
		if command.Run() == nil {
			return nil
		}
	}
	return errNoClipboard
}
