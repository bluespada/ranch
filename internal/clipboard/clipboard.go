// Package clipboard copies text to the clipboard the user's other programs paste
// from.
//
// Two paths exist because neither covers every machine. OSC 52 asks the terminal to
// set the clipboard, which works over ssh and through multiplexers without programs
// installed, but a terminal that does not support it drops the sequence silently. A
// platform program copies text from its standard input and works when a terminal
// refuses OSC 52. A caller can use both: the sequence always, the program when one is
// installed.
package clipboard

import (
	"encoding/base64"
	"os/exec"
	"runtime"
	"strings"
)

// OSC52 reports the sequence that asks the terminal to put text on the clipboard.
func OSC52(text string) string {
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a"
}

// Target is a program that copies its standard input to the clipboard.
type Target struct {
	command []string
}

// Resolve reports the clipboard program installed on this machine. A machine without
// one reports a target that copies nothing, so a caller can rely on OSC 52 alone.
func Resolve() Target {
	return resolve(exec.LookPath, runtime.GOOS)
}

// Available reports whether a program was found.
func (t Target) Available() bool {
	return len(t.command) > 0
}

// Copy pipes text into the program. It reports the program's error, which a caller
// can ignore when it wrote the text through OSC 52 as well.
func (t Target) Copy(text string) error {
	if !t.Available() {
		return nil
	}
	command := exec.Command(t.command[0], t.command[1:]...)
	command.Stdin = strings.NewReader(text)
	return command.Run()
}

// candidates lists the programs to look for on a platform, most specific first.
func candidates(platform string) [][]string {
	switch platform {
	case "darwin":
		return [][]string{{"pbcopy"}}
	case "windows":
		return [][]string{{"clip"}}
	}
	return [][]string{
		{"wl-copy"},
		{"xclip", "-selection", "clipboard"},
		{"xsel", "--clipboard", "--input"},
	}
}

// resolve reports the first candidate look finds, resolved to its full path.
func resolve(look func(string) (string, error), platform string) Target {
	for _, command := range candidates(platform) {
		path, err := look(command[0])
		if err != nil {
			continue
		}
		return Target{command: append([]string{path}, command[1:]...)}
	}
	return Target{}
}
