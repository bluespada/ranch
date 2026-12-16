package engine

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	xinput "github.com/charmbracelet/x/input"

	input "github.com/bluespada/ranch/internal/input"
	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	pkginput "github.com/bluespada/ranch/pkg/input"
	"github.com/bluespada/ranch/pkg/screen"
	"github.com/bluespada/ranch/pkg/style"
)

// Control sequences the engine sends for pointer and keyboard reporting.
const (
	// enableMouseTracking asks for button presses, button motion and the extended SGR
	// coordinate encoding, so a drag can select text as well as click.
	enableMouseTracking = "\x1b[?1000h\x1b[?1002h\x1b[?1006h"
	// enableHoverTracking also asks for pointer motion while no button is held.
	enableHoverTracking = "\x1b[?1003h"
	// disableHoverTracking undoes enableHoverTracking.
	disableHoverTracking = "\x1b[?1003l"
	// pointerSequence sets the mouse pointer shape through OSC 22. A terminal
	// without OSC 22 ignores it.
	pointerSequence = "\x1b]22;%s\x1b\\"
	// pointerDefault is the pointer shape that returns the terminal's own pointer.
	pointerDefault = "default"
	// disableMouseTracking undoes enableMouseTracking.
	disableMouseTracking = "\x1b[?1000l\x1b[?1002l\x1b[?1006l"
	// enableKeyEvents asks for key release and repeat events with the Kitty
	// keyboard protocol flag 2. Terminals without the protocol ignore it.
	enableKeyEvents = "\x1b[>2u"
	// disableKeyEvents pops the flag enableKeyEvents pushed.
	disableKeyEvents = "\x1b[<u"
	// cursorReport asks the terminal to report where the cursor is.
	cursorReport = "\x1b[6n"
	// selectionColorQueries ask the terminal for its selection highlight
	// background (OSC 17) and foreground (OSC 19) colors. Terminals that do not
	// support the query ignore it.
	selectionColorQueries = "\x1b]17;?\x07\x1b]19;?\x07"
)

// cursorReportTimeout bounds the wait for that report. A terminal that stays silent
// has its inline block anchored to the bottom of the screen instead.
const cursorReportTimeout = 300 * time.Millisecond

// quitKey reports whether a key press stops the loop.
//
// No key quits by default. When the application sets Config.CtrlCExit, Control-C
// stops the loop, either as the control character a legacy terminal sends or as
// c with the control modifier a Kitty terminal reports. An application overrides
// it by binding the same combination, because its key handler runs before this
// check.
func quitKey(key pkginput.Key, ctrlC bool) bool {
	if !ctrlC {
		return false
	}
	switch key.Code {
	case 0x03:
		return true
	case pkginput.KeyC:
		return key.Mods.Contains(pkginput.ModCtrl)
	}
	return false
}

// readEvents forwards parsed input events to the loop until the reader is closed.
// Cursor position reports go to reports, which is how the engine learns the row an
// inline block starts on. A loop that cannot keep up drops events instead of
// blocking the parser.
func readEvents(reader *xinput.Reader, events chan<- pkginput.Event, reports chan<- int) {
	readEventsWithColors(reader, events, reports, nil)
}

// readEventsWithColors forwards events like readEvents and also parses the
// terminal's selection highlight color reports when colors is not nil.
func readEventsWithColors(reader *xinput.Reader, events chan<- pkginput.Event, reports chan<- int, colors chan<- selectionColorReport) {
	defer close(events)
	for {
		parsed, err := reader.ReadEvents()
		for _, event := range parsed {
			if position, ok := event.(xinput.CursorPositionEvent); ok {
				select {
				case reports <- position.Y:
				default:
				}
				continue
			}
			if unknown, ok := event.(xinput.UnknownEvent); ok {
				if report, ok := parseSelectionColorEvent(unknown); ok {
					if colors != nil {
						select {
						case colors <- report:
						default:
						}
					}
					continue
				}
			}
			translated, ok := input.Translate(event)
			if !ok {
				continue
			}
			select {
			case events <- translated:
			default:
			}
		}
		if err != nil {
			return
		}
	}
}

// selectionColorKind distinguishes the terminal's highlight background and
// foreground reports.
type selectionColorKind uint8

const (
	selectionBackgroundColor selectionColorKind = iota
	selectionForegroundColor
)

// selectionColorReport is one highlight color the terminal reported.
type selectionColorReport struct {
	kind  selectionColorKind
	color style.Color
}

// parseSelectionColorEvent parses an OSC 17 or OSC 19 reply into a selection
// color report. Unknown or malformed events report false.
func parseSelectionColorEvent(event xinput.UnknownEvent) (selectionColorReport, bool) {
	raw := string(event)
	if !strings.HasPrefix(raw, "\x1b]") {
		return selectionColorReport{}, false
	}
	raw = raw[2:]
	switch {
	case strings.HasSuffix(raw, "\x07"):
		raw = raw[:len(raw)-1]
	case strings.HasSuffix(raw, "\x1b\\"):
		raw = raw[:len(raw)-2]
	case strings.HasSuffix(raw, "\x1b"):
		raw = raw[:len(raw)-1]
	}
	command, data, ok := strings.Cut(raw, ";")
	if !ok {
		return selectionColorReport{}, false
	}
	var kind selectionColorKind
	switch command {
	case "17":
		kind = selectionBackgroundColor
	case "19":
		kind = selectionForegroundColor
	default:
		return selectionColorReport{}, false
	}
	color, ok := parseTerminalColor(data)
	if !ok {
		return selectionColorReport{}, false
	}
	return selectionColorReport{kind: kind, color: color}, true
}

// parseTerminalColor parses an XParseColor rgb: value or a #RRGGBB value.
func parseTerminalColor(s string) (style.Color, bool) {
	s = strings.TrimSpace(s)
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		if len(hex) != 6 {
			return style.Default, false
		}
		value, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			return style.Default, false
		}
		return style.Hex(uint32(value)), true
	}
	rgb, ok := strings.CutPrefix(s, "rgb:")
	if !ok {
		return style.Default, false
	}
	parts := strings.Split(rgb, "/")
	if len(parts) != 3 {
		return style.Default, false
	}
	var channels [3]uint8
	for i, part := range parts {
		if part == "" || len(part) > 4 {
			return style.Default, false
		}
		value, err := strconv.ParseUint(part, 16, 32)
		if err != nil {
			return style.Default, false
		}
		maxValue := uint64(1)<<(len(part)*4) - 1
		channels[i] = uint8((value*255 + maxValue/2) / maxValue)
	}
	return style.RGB(channels[0], channels[1], channels[2]), true
}

// applySelectionColor records a highlight color the terminal reported and
// updates the active selection. It reports whether the style changed.
func (e *Engine) applySelectionColor(report selectionColorReport) bool {
	next := e.selectionStyle
	switch report.kind {
	case selectionBackgroundColor:
		next.Background = report.color
	case selectionForegroundColor:
		next.Foreground = report.color
	default:
		return false
	}
	if next == e.selectionStyle {
		return false
	}
	e.selectionStyle = next
	if e.selection != nil {
		e.selection.Style = next
	}
	return true
}

// placeInline starts the inline block on the row the cursor is on, so the first frame
// is drawn below the prompt instead of on the bottom row of the screen.
func (e *Engine) placeInline() error {
	row, err := e.askCursorRow(cursorReportTimeout)
	e.blockTop = row
	return err
}

// askCursorRow asks the terminal where the cursor is and reports the row it answers
// with, or -1 when nothing arrives within timeout.
func (e *Engine) askCursorRow(timeout time.Duration) (int, error) {
	if _, err := e.term.Writer().WriteString(cursorReport); err != nil {
		return -1, err
	}
	if err := e.term.Flush(); err != nil {
		return -1, err
	}
	return awaitRow(e.reports, timeout), nil
}

// awaitRow reports the cursor row the terminal sent, or -1 when it does not answer in
// time, which anchors the inline block to the bottom of the screen.
func awaitRow(reports <-chan int, timeout time.Duration) int {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case row := <-reports:
		return row
	case <-timer.C:
		return -1
	}
}

// enableMouse turns pointer reporting on once.
func (e *Engine) enableMouse() error {
	if e.mouse {
		return nil
	}
	e.mouse = true
	if _, err := e.term.Writer().WriteString(enableMouseTracking); err != nil {
		return err
	}
	if e.config.Hover {
		_, err := e.term.Writer().WriteString(enableHoverTracking)
		return err
	}
	return nil
}

// disableMouse turns pointer reporting off when it was on.
func (e *Engine) disableMouse() error {
	if !e.mouse {
		return nil
	}
	e.mouse = false
	if e.config.Hover {
		if _, err := e.term.Writer().WriteString(disableHoverTracking); err != nil {
			return err
		}
	}
	_, err := e.term.Writer().WriteString(disableMouseTracking)
	return err
}

// setPointer sends the OSC 22 pointer shape when it differs from the shape the
// terminal already has.
func (e *Engine) setPointer(shape string) {
	if e.pointer == shape {
		return
	}
	e.pointer = shape
	if e.term == nil || !e.output {
		return
	}
	_, _ = e.term.Writer().WriteString(fmt.Sprintf(pointerSequence, shape))
	_ = e.term.Flush()
}

// pointerShapeFor reports the pointer shape that marks edges as draggable.
func pointerShapeFor(edges element.ResizeEdges) string {
	horizontal := edges&(element.ResizeLeft|element.ResizeRight) != 0
	vertical := edges&(element.ResizeTop|element.ResizeBottom) != 0
	switch {
	case horizontal && vertical:
		return "nwse-resize"
	case horizontal:
		return "ew-resize"
	case vertical:
		return "ns-resize"
	default:
		return pointerDefault
	}
}

// updatePointer sets the pointer shape from the resizable edge under the mouse,
// and returns it to the terminal's own pointer anywhere else.
func (e *Engine) updatePointer(mouse pkginput.Mouse) {
	point, inside := e.framePoint(mouse)
	if !inside {
		e.setPointer(pointerDefault)
		return
	}
	_, edges, ok := e.root.ResizeAt(point)
	if !ok {
		e.setPointer(pointerDefault)
		return
	}
	e.setPointer(pointerShapeFor(edges))
}

// framePoint reports the frame cell a screen cell points at, and whether it lands inside
// the frame. The alternate screen starts at the top of the screen, so its cells map
// directly; an inline block is offset by the row it starts on. Both add the rows that
// scrolled above the window, because the frame holds everything the elements painted.
func (e *Engine) framePoint(mouse pkginput.Mouse) (element.Point, bool) {
	row := mouse.Y
	if e.state.Mode() == screen.Inline {
		row -= e.inlineTop()
	}
	point := element.Point{X: mouse.X, Y: row + e.windowTop}
	if !e.frame.Contains(point) {
		return element.Point{}, false
	}
	return point, true
}

// dispatch handles one input event and reports whether the loop must stop.
func (e *Engine) dispatch(event pkginput.Event, hooks Hooks) bool {
	switch value := event.(type) {
	case pkginput.Key:
		// A key handler can change application fields the engine cannot see through
		// the frame's recorded dependencies, so a key always draws the next frame.
		e.forceDraw.Store(true)
		if value.Kind == pkginput.KeyRelease {
			if hooks.KeyRelease != nil {
				hooks.KeyRelease(value)
			}
			return false
		}
		if e.inputKey(value) {
			return false
		}
		if hooks.KeyPress != nil && hooks.KeyPress(value) {
			return false
		}
		if e.scrollKey(value) {
			return false
		}
		if value.Kind == pkginput.KeyRepeat {
			return false
		}
		return quitKey(value, e.config.CtrlCExit)
	case pkginput.Mouse:
		e.mouseEvent(value)
		switch value.Kind {
		case pkginput.MouseClick, pkginput.MouseRelease, pkginput.MouseWheel:
			// Handlers for these events can change fields no hook read.
			e.forceDraw.Store(true)
		case pkginput.MouseMotion:
			// A drag changes selection or an application-owned size, and neither is
			// a dependency the engine records itself. Pointer motion without a
			// pressed button only moves the pointer shape.
			if e.resizing != nil || e.pressing {
				e.forceDraw.Store(true)
			}
		}
	}
	return false
}

// setSelection replaces the pointer selection and marks the frame view changed only
// when the highlighted cells change.
func (e *Engine) setSelection(selection *renderer.Selection) {
	if e.selection == selection {
		return
	}
	e.selection = selection
	e.viewRevision++
}

// mouseEvent updates the text selection from a pointer event and dispatches a
// click when the press ended without dragging. A selection starts only after the
// pointer leaves the pressed cell and only when the node under the press, or one
// of its parents, handles OnSelect. A scrollbar press runs a scrollbar drag
// instead of selecting text.
func (e *Engine) mouseEvent(mouse pkginput.Mouse) {
	switch mouse.Kind {
	case pkginput.MouseWheel:
		e.scrollWheel(mouse)
	case pkginput.MouseClick:
		if mouse.Button != pkginput.ButtonLeft {
			return
		}
		point, inside := e.framePoint(mouse)
		if !inside {
			return
		}
		e.scrollDrag = nil
		if handler, edges, ok := e.root.ResizeAt(point); ok {
			e.resizing = handler
			e.resizeEdges = edges
			e.resizeLast = point
			e.pressing = false
			e.pressSelectable = false
			e.selectBounds = element.Rect{}
			e.dragged = false
			e.setSelection(nil)
			e.setPointer(pointerShapeFor(edges))
			return
		}
		if drag, ok := e.root.ScrollBarAt(point); ok {
			e.scrollDrag = drag
			e.pressing = true
			e.pressPoint = point
			e.pressSelectable = false
			e.selectBounds = element.Rect{}
			e.dragged = false
			e.setSelection(nil)
			return
		}
		e.pressing = true
		e.pressPoint = point
		e.pressSelectable = false
		e.selectBounds = element.Rect{}
		e.dragged = false
		e.setSelection(nil)
		if bounds, ok := e.root.SelectRectAt(point); ok {
			e.pressSelectable = true
			e.selectBounds = bounds
		}
		if !e.pressSelectable && !e.root.ClickableAt(point) {
			// Nothing under the press handles a click or a selection, so no
			// gesture starts and no selection can appear.
			e.pressing = false
		}
	case pkginput.MouseMotion:
		if e.resizing != nil {
			point, inside := e.framePoint(mouse)
			if !inside {
				return
			}
			deltaX := point.X - e.resizeLast.X
			deltaY := point.Y - e.resizeLast.Y
			e.resizeLast = point
			var delta element.Size
			if e.resizeEdges&element.ResizeRight != 0 {
				delta.Width += deltaX
			}
			if e.resizeEdges&element.ResizeLeft != 0 {
				delta.Width -= deltaX
			}
			if e.resizeEdges&element.ResizeBottom != 0 {
				delta.Height += deltaY
			}
			if e.resizeEdges&element.ResizeTop != 0 {
				delta.Height -= deltaY
			}
			if delta.Width != 0 || delta.Height != 0 {
				e.resizing(delta)
			}
			return
		}
		if !e.pressing {
			if e.config.Hover {
				e.updatePointer(mouse)
			}
			return
		}
		point, inside := e.framePoint(mouse)
		if !inside {
			return
		}
		if point != e.pressPoint {
			e.dragged = true
		}
		if e.scrollDrag != nil {
			e.scrollDrag(point)
			return
		}
		if !e.pressSelectable {
			return
		}
		if e.selection == nil {
			if point == e.pressPoint {
				return
			}
			e.setSelection(&renderer.Selection{
				Anchor: e.pressPoint,
				Focus:  point,
				Bounds: e.selectBounds,
				Style:  e.selectionStyle,
			})
			return
		}
		if e.selection.Focus != point {
			e.selection.Focus = point
			e.viewRevision++
		}
	case pkginput.MouseRelease:
		if mouse.Button != pkginput.ButtonLeft {
			return
		}
		if e.resizing != nil {
			e.resizing = nil
			e.resizeEdges = 0
			if e.config.Hover {
				e.updatePointer(mouse)
			} else {
				e.setPointer(pointerDefault)
			}
			return
		}
		if e.scrollDrag != nil {
			if e.pressing && !e.dragged {
				e.root.ClickAt(e.pressPoint)
			}
			e.scrollDrag = nil
			e.pressing = false
			e.pressSelectable = false
			e.selectBounds = element.Rect{}
			e.dragged = false
			return
		}
		if !e.pressing {
			return
		}
		e.pressing = false
		if e.selection == nil {
			if !e.dragged {
				e.root.ClickAt(e.pressPoint)
			}
			e.pressSelectable = false
			e.selectBounds = element.Rect{}
			e.dragged = false
			return
		}
		anchor := e.selection.Anchor
		if text := e.SelectedText(); text != "" {
			e.root.SelectAt(anchor, text)
		}
		e.setSelection(nil)
		e.pressSelectable = false
		e.selectBounds = element.Rect{}
		e.dragged = false
	}
}

// inputKey sends a key to the focused input and reports whether it handled the
// key. A focused input takes printable keys before the application key handlers,
// so typing q enters q instead of quitting.
func (e *Engine) inputKey(key pkginput.Key) bool {
	field, ok := focusedInput(e.root)
	if !ok {
		return false
	}
	value, handled, changed := editInput(field, key)
	if !handled {
		return false
	}
	if changed && field.OnChange != nil {
		field.OnChange(value)
	}
	return true
}

// focusedInput reports the first focused input in the painted tree. A blocking
// child, such as a modal layer, owns focus when it is painted above earlier
// siblings: its subtree is searched, and when it has no focused input the
// elements painted below it do not receive keys either.
func focusedInput(node element.Node) (element.Input, bool) {
	if field, ok := ownFocusedInput(node); ok {
		return field, true
	}
	blocker := -1
	for i := len(node.Children) - 1; i >= 0; i-- {
		if node.Children[i].BlocksInput() {
			blocker = i
			break
		}
	}
	if blocker < 0 {
		for _, child := range node.Children {
			if field, ok := focusedInput(child); ok {
				return field, true
			}
		}
		return element.Input{}, false
	}
	for _, child := range node.Children[blocker+1:] {
		if field, ok := focusedInput(child); ok {
			return field, true
		}
	}
	return focusedInput(node.Children[blocker])
}

// ownFocusedInput reports the focused input an element itself carries.
func ownFocusedInput(node element.Node) (element.Input, bool) {
	switch field := node.Element.(type) {
	case element.Input:
		if field.Focused {
			return field, true
		}
	case *element.Input:
		if field != nil && field.Focused {
			return *field, true
		}
	}
	return element.Input{}, false
}

// editInput applies one key to input and reports the new value, whether the key
// was handled, and whether the value changed.
func editInput(field element.Input, key pkginput.Key) (string, bool, bool) {
	if key.Code == pkginput.KeyBackspace || key.Code == 0x08 {
		runes := []rune(field.Value)
		if len(runes) == 0 {
			return field.Value, true, false
		}
		return string(runes[:len(runes)-1]), true, true
	}
	text, ok := printableKey(key)
	if !ok {
		return field.Value, false, false
	}
	if field.NumberInput && !digitsOnly(text) {
		return field.Value, true, false
	}
	return field.Value + text, true, true
}

// printableKey reports the text a key inserts, and whether it is a text key at
// all. Control combinations belong to the application and the engine quit keys.
func printableKey(key pkginput.Key) (string, bool) {
	if key.Mods&(pkginput.ModCtrl|pkginput.ModAlt|pkginput.ModSuper) != 0 {
		return "", false
	}
	if key.Code >= pkginput.KeyUp {
		return "", false
	}
	text := key.Text
	if text == "" {
		code := rune(key.Code)
		if code < ' ' || code == 0x7f {
			return "", false
		}
		text = string(code)
	}
	for _, r := range text {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return text, true
}

// digitsOnly reports whether text is one or more ASCII digits.
func digitsOnly(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// SelectedText reports the text the current selection covers, and the empty string
// when nothing is selected.
func (e *Engine) SelectedText() string {
	if e.selection == nil || e.front == nil {
		return ""
	}
	return e.selection.Text(e.front)
}
