// Package ranch renders terminal interfaces from a tree of elements.
//
// An application returns a tree on every frame. The engine paints the tree into
// a cell buffer and keeps two buffers: the frame it painted last and the frame it
// just painted. Only the cells that differ go to the terminal, so a widget that
// changes one character costs one cursor move and one character instead of a
// repaint of the screen.
//
//	type App struct {
//		ranch.Element
//	}
//
//	func NewApp() *App { return &App{} }
//
//	func (app *App) Render() ranch.Element {
//		return ranch.Box{
//			Border: ranch.BorderRounded,
//			Children: []ranch.Element{
//				ranch.Text{Child: "Hello"},
//				ranch.Text{Child: "World"},
//			},
//		}
//	}
//
//	func main() {
//		render, err := ranch.New(ranch.Options{
//			ScreenMode: ranch.InlineRenderer | ranch.AltRenderer,
//			MaxFPS:     30,
//		})
//		if err != nil {
//			log.Fatal(err)
//		}
//		defer render.Close()
//		if err := render.Render(NewApp()); err != nil {
//			log.Fatal(err)
//		}
//	}
//
// The node types live in the element and style packages. This package re-exports
// the ones a tree needs, so an application can be written with one import.
//
// Rendering stops when the user presses q, Q, Escape or Control-C. A terminal
// that receives no keys still redraws at the configured frame rate.
package ranch
