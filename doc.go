// Package ranch renders terminal interfaces from a tree of elements.
//
// An application returns a tree on every frame. ranch measures the tree, paints
// it into a cell buffer, and compares that buffer with the previous frame. Only
// cells whose character or style changed reach the terminal. The internal
// renderer is the sheep render engine, which does cell differ rendering.
//
// A minimal application:
//
//	type App struct{}
//
//	func (App) Render() ranch.Element {
//		return ranch.Text{Child: "Hello, ranch"}
//	}
//
//	func main() {
//		render, err := ranch.New(ranch.Options{})
//		if err != nil {
//			log.Fatal(err)
//		}
//		defer render.Close()
//		if err := render.Render(App{}); err != nil {
//			log.Fatal(err)
//		}
//	}
//
// The node types live in pkg/element and pkg/style. This package re-exports the
// ones a tree needs, so an application can be written with one import.
//
// No key stops the loop by default. Options.CtrlCExit makes Control-C quit, and
// an application binds any quit key with Keybinds and ranch.Quit. Runtime.Quit
// stops the loop from code. When no frame is pending, the loop waits for input,
// resize, or a wake signal.
package ranch
