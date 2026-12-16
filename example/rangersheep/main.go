// Command rangersheep is a small ranger-style file browser built with ranch.
//
// It uses three panes: the parent directory, the current directory, and a
// preview of the selected entry. Text files show their contents; image files
// are decoded on a worker goroutine owned by a separate preview component, so
// a slow preview never blocks the browser's render path.
// The browser opens on the alternate screen with mouse reporting and wheel
// scrolling enabled.
//
// Movement uses j/k or the arrow keys, Enter or l opens a directory, h or
// Backspace goes to the parent, g/G jump to the first/last entry, and q, Q, or
// Esc quits. Clicking a row selects it; double-clicking a directory opens it.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/bluespada/ranch"
)

func main() {
	root := flag.String("root", ".", "directory to browse")
	flag.Parse()

	render, err := ranch.New(ranch.Options{
		ScreenMode: ranch.AltRenderer,
		MaxFPS:     30,
		CtrlCExit:  true,
		Mouse:      true,
		Hover:      true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "rangersheep:", err)
		os.Exit(1)
	}
	defer render.Close()

	preview := newPreviewComponent()
	preview.Bind(render)
	defer preview.Close()

	app, err := NewApp(*root, preview)
	if err != nil {
		fmt.Fprintln(os.Stderr, "rangersheep:", err)
		os.Exit(1)
	}
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "rangersheep:", err)
		os.Exit(1)
	}
}
