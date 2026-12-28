// Command rangersheep is a ranger-style file browser with parent, current, and
// preview panes. Preview decoding runs off the render path.
//
// j/k move, Enter or l opens, h or Backspace goes up, g/G jump, and q quits.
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
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "rangersheep:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()

	preview := newPreviewComponent()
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
