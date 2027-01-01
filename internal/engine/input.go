package engine

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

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
	// pointerHand marks a clickable element.
	pointerHand = "pointer"
	// pointerText marks a text field.
	pointerText = "text"
	// pointerGrab marks a draggable element the pointer can pick up.
	pointerGrab = "grab"
	// pointerGrabbing marks an active drag.
	pointerGrabbing = "grabbing"
	// disableMouseTracking undoes enableMouseTracking.
	disableMouseTracking = "\x1b[?1000l\x1b[?1002l\x1b[?1006l"
	// enableBracketedPaste asks the terminal to wrap pasted text in
	// ESC[200~ and ESC[201~ so it arrives as one Paste event. Terminals
	// without the mode ignore it and send the paste as plain keys.
	enableBracketedPaste = "\x1b[?2004h"
	// disableBracketedPaste undoes enableBracketedPaste.
	disableBracketedPaste = "\x1b[?2004l"
	// enableKeyEvents asks for the Kitty keyboard protocol flags 1 and 2. Flag
	// 1 disambiguates escape codes so Escape is always sent as CSI 27 u, which
	// gives its release a CSI form the decoder can drop. Without it Escape is a
	// bare ESC byte and its release arrives as a second press. Flag 2 reports
	// key release and repeat events. Terminals without the protocol ignore it.
	enableKeyEvents = "\x1b[>3u"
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
// Config.CtrlCExit makes Control-C stop the loop, either as the control
// character a legacy terminal sends or as c with the control modifier a Kitty
// terminal reports. An application overrides it by binding the same combination,
// because its key handler runs before this check.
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

// readEventsWithColors forwards decoded input to the loop and parses selection
// highlight color reports when colors is not nil.
func readEventsWithColors(reader *input.Reader, events *eventQueue, reports chan<- int, colors chan<- selectionColorReport) error {
	for {
		batch, err := reader.ReadBatch()
		for _, decoded := range batch {
			if decoded.Reply != nil {
				switch decoded.Reply.Kind {
				case input.ReplyCursorPosition:
					if reports != nil {
						select {
						case reports <- decoded.Reply.Row:
						default:
						}
					}
				case input.ReplySelectionColor:
					if colors != nil {
						if report, ok := selectionColorReportFromReply(*decoded.Reply); ok {
							select {
							case colors <- report:
							default:
							}
						}
					}
				}
				continue
			}
			if decoded.Event != nil && events != nil {
				events.push(decoded.Event)
			}
		}
		if err != nil {
			if errors.Is(err, input.ErrCanceled) || errors.Is(err, io.EOF) {
				return nil
			}
			return err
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

// selectionColorReportFromReply parses an OSC 17 or OSC 19 reply into a
// selection color report. Unknown or malformed replies report false.
func selectionColorReportFromReply(reply input.Reply) (selectionColorReport, bool) {
	var kind selectionColorKind
	switch reply.Command {
	case 17:
		kind = selectionBackgroundColor
	case 19:
		kind = selectionForegroundColor
	default:
		return selectionColorReport{}, false
	}
	color, ok := parseTerminalColor(reply.Data)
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
	if e.reader != nil {
		e.reader.ExpectCursorReport(true)
		defer e.reader.ExpectCursorReport(false)
	}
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

// enableBracketedPaste turns bracketed paste reporting on once.
func (e *Engine) enableBracketedPaste() error {
	if e.bracketedPaste {
		return nil
	}
	e.bracketedPaste = true
	_, err := e.term.Writer().WriteString(enableBracketedPaste)
	return err
}

// disableBracketedPaste turns bracketed paste reporting off when it was on.
func (e *Engine) disableBracketedPaste() error {
	if !e.bracketedPaste {
		return nil
	}
	e.bracketedPaste = false
	_, err := e.term.Writer().WriteString(disableBracketedPaste)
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
	_, _ = fmt.Fprintf(e.term.Writer(), pointerSequence, shape)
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

// updatePointer sets the pointer shape from the resizable edge or clickable
// element under the mouse, and returns it to the terminal's own pointer
// anywhere else.
func (e *Engine) updatePointer(mouse pkginput.Mouse) {
	point, inside := e.framePoint(mouse)
	if !inside {
		e.setPointer(pointerDefault)
		return
	}
	if _, edges, ok := e.root.ResizeAt(point); ok {
		e.setPointer(pointerShapeFor(edges))
		return
	}
	if node, ok := e.root.Hit(point); ok {
		if _, isInput := node.Element.(element.Input); isInput {
			e.setPointer(pointerText)
			return
		}
	}
	if _, _, ok := e.root.DragAt(point); ok {
		e.setPointer(pointerGrab)
		return
	}
	if e.root.ClickableAt(point) {
		e.setPointer(pointerHand)
		return
	}
	e.setPointer(pointerDefault)
}

// clearDrag drops all state of the current drag without running callbacks.
func (e *Engine) clearDrag() {
	e.drag = element.DragCallbacks{}
	e.dragActive = false
	e.dragPending = false
	e.dragStart = element.Point{}
	e.dragPoint = element.Point{}
	e.dragTarget = element.DropTarget{}
	e.dragHasTarget = false
}

// cancelDrag stops the current drag without dropping the item and ends a
// started drag through its End callback.
func (e *Engine) cancelDrag() {
	if !e.dragActive && !e.dragPending {
		return
	}
	callbacks, start, point, active := e.drag, e.dragStart, e.dragPoint, e.dragActive
	e.clearDrag()
	if active && callbacks.End != nil {
		callbacks.End(element.DragEvent{Start: start, Point: point})
	}
	e.setPointer(pointerDefault)
}

// updateDragTarget resolves the drop zone under point for the dragged item.
func (e *Engine) updateDragTarget(point element.Point) {
	target, ok := e.root.DropAt(point, e.drag.Item)
	if !ok {
		e.dragTarget = element.DropTarget{}
		e.dragHasTarget = false
		return
	}
	e.dragTarget = target
	e.dragHasTarget = true
}

// dragState reports the active drag for a frame to render.
func (e *Engine) dragState() element.DragState {
	state := element.DragState{
		Active:  e.dragActive,
		Pending: e.dragPending,
		Item:    e.drag.Item,
		Start:   e.dragStart,
		Point:   e.dragPoint,
	}
	if e.dragHasTarget {
		state.HasTarget = true
		state.Target = e.dragTarget.Rect
		state.TargetID = e.dragTarget.ID
		state.Index = e.dragTarget.Index
	}
	return state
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
		e.keyState.Apply(value)
		if value.Kind == pkginput.KeyRelease {
			return false
		}
		if value.Code == pkginput.KeyEsc && (e.dragPending || e.dragActive) {
			e.cancelDrag()
			e.forceDraw.Store(true)
			return false
		}
		e.forceDraw.Store(true)
		if e.inputKey(value) {
			return false
		}
		if e.elementKey(value) {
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
	case pkginput.Paste:
		e.forceDraw.Store(true)
		if e.inputPaste(value) {
			return false
		}
		if hooks.Paste != nil && hooks.Paste(value) {
			return false
		}
	case pkginput.Mouse:
		e.mouseEvent(value)
		switch value.Kind {
		case pkginput.MouseClick, pkginput.MouseRelease, pkginput.MouseWheel:
			e.forceDraw.Store(true)
		case pkginput.MouseMotion:
			// Only an active drag changes selection or size.
			if e.dragPending || e.dragActive || e.resizing != nil || e.pressing {
				e.forceDraw.Store(true)
			}
		}
	}
	return false
}

// clearHover leaves the hovered node when the pointer moves off it or out of
// the frame.
func (e *Engine) clearHover() {
	if e.hoverLeave != nil {
		e.hoverLeave()
		e.hoverLeave = nil
		e.forceDraw.Store(true)
	}
	e.hoverPath = e.hoverPath[:0]
}

// samePath reports whether two painted paths identify the same node.
func samePath(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// setSelection replaces the pointer selection and marks the frame view changed only
// when the highlighted cells change.
func (e *Engine) setSelection(selection *renderer.Selection) {
	if e.selection == selection {
		return
	}
	damage := selectionDamage(e.selection, selection)
	e.selection = selection
	e.viewRevision++
	e.cacheSelectedText()
	for _, rect := range damage {
		e.addViewDamage(rect, element.Rect{})
	}
}

// selectionDamage reports the old and new highlight rectangles of a selection
// change, clipped to the painted frame.
func selectionDamage(old, next *renderer.Selection) []element.Rect {
	var rects []element.Rect
	if old != nil {
		rects = append(rects, old.Damage(nil)...)
	}
	if next != nil {
		rects = append(rects, next.Damage(nil)...)
	}
	return rects
}

// resizePressedNode reports the deepest resizable node whose enabled edge covers
// p. The walk matches Node.ResizeAt so the rect and limits belong to the node
// whose handler will run.
func resizePressedNode(n element.Node, p element.Point) (element.Node, bool) {
	for i := len(n.Children) - 1; i >= 0; i-- {
		child := n.Children[i]
		if _, _, ok := child.ResizeAt(p); ok {
			return resizePressedNode(child, p)
		}
		if child.BlocksInput() && child.Rect.Contains(p) {
			return element.Node{}, false
		}
	}
	if _, _, ok := n.ResizeAt(p); ok {
		return n, true
	}
	return element.Node{}, false
}

// resolvedResizeSize reports the clamped total size for a resize drag, based on
// the node's size at the press and the pointer's cumulative movement.
func resolvedResizeSize(start element.Size, edges element.ResizeEdges, point, origin element.Point, limits element.ResizeLimits) element.Size {
	size := start
	if edges&(element.ResizeLeft|element.ResizeRight) != 0 {
		delta := point.X - origin.X
		if edges&element.ResizeLeft != 0 {
			delta = -delta
		}
		size.Width += delta
	}
	if edges&(element.ResizeTop|element.ResizeBottom) != 0 {
		delta := point.Y - origin.Y
		if edges&element.ResizeTop != 0 {
			delta = -delta
		}
		size.Height += delta
	}
	if limits != nil {
		min, max := limits.ResizeLimits()
		if min.Width > 0 && size.Width < min.Width {
			size.Width = min.Width
		}
		if max.Width > 0 && size.Width > max.Width {
			size.Width = max.Width
		}
		if min.Height > 0 && size.Height < min.Height {
			size.Height = min.Height
		}
		if max.Height > 0 && size.Height > max.Height {
			size.Height = max.Height
		}
	}
	size.Width = max(size.Width, 0)
	size.Height = max(size.Height, 0)
	return size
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
		e.clearDrag()
		if node, ok := resizePressedNode(e.root, point); ok {
			handler, edges, _ := node.ResizeAt(point)
			e.resizing = handler
			e.resizeEdges = edges
			e.resizeStart = node.Rect
			e.resizeLimits, _ = node.Element.(element.ResizeLimits)
			e.resizePoint = point
			e.pressing = false
			e.pressSelectable = false
			e.selectBounds = element.Rect{}
			e.dragged = false
			e.setSelection(nil)
			e.setPointer(pointerShapeFor(edges))
			return
		}
		if drag, command, ok := e.root.ScrollBarAt(point); ok {
			e.scrollDrag = drag
			e.applyScrollCommand(command, e.nowTime())
			e.pressing = true
			e.pressPoint = point
			e.pressSelectable = false
			e.selectBounds = element.Rect{}
			e.dragged = false
			e.setSelection(nil)
			return
		}
		if callbacks, _, ok := e.root.DragAt(point); ok {
			e.drag = callbacks
			e.dragStart = point
			e.dragPoint = point
			e.pressing = false
			e.pressSelectable = false
			e.selectBounds = element.Rect{}
			e.dragged = false
			e.setSelection(nil)
			if callbacks.HasItem {
				e.dragPending = true
				e.dragActive = false
				return
			}
			e.dragActive = true
			e.dragPending = false
			e.setPointer(pointerGrabbing)
			if callbacks.Start != nil {
				callbacks.Start(element.DragEvent{Start: point, Point: point})
			}
			return
		}
		e.pressing = true
		e.pressPoint = point
		e.pressSelectable = false
		e.selectBounds = element.Rect{}
		e.dragged = false
		e.setSelection(nil)
		e.root.PressAt(point)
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
		if e.dragPending {
			point, inside := e.framePoint(mouse)
			if !inside || point == e.dragStart {
				return
			}
			e.dragPending = false
			e.dragActive = true
			e.dragPoint = point
			e.setPointer(pointerGrabbing)
			if e.drag.Start != nil {
				e.drag.Start(element.DragEvent{Start: e.dragStart, Point: point})
			}
			if e.drag.HasItem {
				e.updateDragTarget(point)
			}
			if e.drag.Drag != nil {
				e.drag.Drag(element.DragEvent{Start: e.dragStart, Point: point})
			}
			return
		}
		if e.dragActive {
			point, inside := e.framePoint(mouse)
			if !inside {
				return
			}
			e.dragPoint = point
			if e.drag.HasItem {
				e.updateDragTarget(point)
			}
			if e.drag.Drag != nil {
				e.drag.Drag(element.DragEvent{Start: e.dragStart, Point: point})
			}
			return
		}
		if e.resizing != nil {
			point, inside := e.framePoint(mouse)
			if !inside {
				return
			}
			e.resizing(resolvedResizeSize(e.resizeStart.Size(), e.resizeEdges, point, e.resizePoint, e.resizeLimits))
			return
		}
		if !e.pressing {
			if e.config.Hover {
				e.updatePointer(mouse)
				point, inside := e.framePoint(mouse)
				if !inside {
					e.clearHover()
					return
				}
				path, local, handler, leave, ok := e.root.HoverTargetAt(point)
				if !ok {
					e.clearHover()
					return
				}
				if !samePath(path, e.hoverPath) {
					if e.hoverLeave != nil {
						e.hoverLeave()
					}
					e.hoverPath = append(e.hoverPath[:0], path...)
					e.forceDraw.Store(true)
				}
				e.hoverLeave = leave
				if handler != nil {
					handler(local)
				}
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
			e.applyScrollCommand(e.scrollDrag(point), e.nowTime())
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
			old := *e.selection
			e.selection.Focus = point
			e.viewRevision++
			e.cacheSelectedText()
			for _, rect := range selectionDamage(&old, e.selection) {
				e.addViewDamage(rect, element.Rect{})
			}
		}
	case pkginput.MouseRelease:
		if mouse.Button != pkginput.ButtonLeft {
			return
		}
		if e.dragPending {
			click := e.drag.Click
			e.clearDrag()
			if click != nil {
				click()
			}
			if e.config.Hover {
				e.updatePointer(mouse)
			} else {
				e.setPointer(pointerDefault)
			}
			return
		}
		if e.dragActive {
			point, inside := e.framePoint(mouse)
			if inside {
				e.dragPoint = point
				if e.drag.HasItem {
					e.updateDragTarget(point)
				}
			}
			callbacks, start, end := e.drag, e.dragStart, e.dragPoint
			item, target, hasTarget := e.drag.Item, e.dragTarget, e.dragHasTarget
			e.clearDrag()
			if hasTarget {
				target.Drop(item)
			}
			if callbacks.End != nil {
				callbacks.End(element.DragEvent{Start: start, Point: end})
			}
			if e.config.Hover {
				e.updatePointer(mouse)
			} else {
				e.setPointer(pointerDefault)
			}
			return
		}
		if e.resizing != nil {
			e.resizing = nil
			e.resizeEdges = 0
			e.resizeLimits = nil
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

// elementKey sends a key to the deepest last-painted element that consumes it.
func (e *Engine) elementKey(key pkginput.Key) bool {
	if e.root.Element == nil {
		return false
	}
	return e.root.OnKey(key)
}

// inputKey sends a key to the focused input and reports whether it handled the
// key. A focused input takes printable keys before the application key handlers,
// so typing q enters q instead of quitting.
func (e *Engine) inputPaste(paste pkginput.Paste) bool {
	field, path, ok := focusedInputPath(e.root, nil)
	if !ok {
		return false
	}
	cursor := e.inputCursor(field, path)
	result := pasteInput(field, cursor, paste.Text, paste.Files)
	if result.cursorChanged {
		if field.Cursor != nil {
			*field.Cursor = result.cursor
		} else {
			e.defaultCursor = result.cursor
		}
	}
	if result.valueChanged && field.Cursor == nil {
		e.defaultCursorValue = result.value
	}
	field.Value = result.value
	e.storeInputValue(path, field)
	if result.valueChanged && field.OnChange != nil {
		field.OnChange(result.value)
	}
	if result.cursorChanged && field.OnCursorChange != nil {
		field.OnCursorChange(result.cursor)
	}
	return true
}

func (e *Engine) inputKey(key pkginput.Key) bool {
	field, path, ok := focusedInputPath(e.root, nil)
	if !ok {
		return false
	}
	cursor := e.inputCursor(field, path)
	result := editInput(field, cursor, key)
	if !result.handled {
		return false
	}
	if result.cursorChanged {
		if field.Cursor != nil {
			*field.Cursor = result.cursor
		} else {
			e.defaultCursor = result.cursor
		}
	}
	if result.valueChanged && field.Cursor == nil {
		e.defaultCursorValue = result.value
	}
	field.Value = result.value
	e.storeInputValue(path, field)
	if result.valueChanged && field.OnChange != nil {
		field.OnChange(result.value)
	}
	if result.cursorChanged && field.OnCursorChange != nil {
		field.OnCursorChange(result.cursor)
	}
	return true
}

// storeInputValue writes the edited value back into the painted tree so a
// burst of keys dispatched in one frame builds on the previous key instead of
// the value the last frame drew.
func (e *Engine) storeInputValue(path []int, field element.Input) {
	node := &e.root
	for _, index := range path {
		if index < 0 || index >= len(node.Children) {
			return
		}
		node = &node.Children[index]
	}
	switch current := node.Element.(type) {
	case element.Input:
		current.Value = field.Value
		node.Element = current
	case *element.Input:
		if current != nil {
			current.Value = field.Value
		}
	case interface {
		SetBuiltinInput(element.Input)
	}:
		current.SetBuiltinInput(field)
	}
}

// inputCursor reports the caret to use for field at path. A controlled Cursor
// is clamped to Value. A nil Cursor uses the engine-owned default, initialized
// at the end of Value when the focused path or its Value changed.
func (e *Engine) inputCursor(field element.Input, path []int) element.InputCursor {
	if field.Cursor != nil {
		e.defaultCursorActive = false
		return clampInputCursor(field.Value, *field.Cursor)
	}
	if !e.defaultCursorActive || e.defaultCursorValue != field.Value || !slices.Equal(e.defaultCursorPath, path) {
		e.defaultCursor = inputEndCursor(field.Value)
		e.defaultCursorPath = slices.Clone(path)
		e.defaultCursorValue = field.Value
		e.defaultCursorActive = true
	}
	e.defaultCursor = clampInputCursor(field.Value, e.defaultCursor)
	return e.defaultCursor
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

// builtinInput reports the built-in Input an element carries. Builder handles
// paint through BuilderRoot, which exposes its Input node through BuiltinInput.
func builtinInput(el element.Element) (element.Input, bool) {
	switch field := el.(type) {
	case element.Input:
		return field, true
	case *element.Input:
		if field != nil {
			return *field, true
		}
	case interface {
		BuiltinInput() (element.Input, bool)
	}:
		return field.BuiltinInput()
	}
	return element.Input{}, false
}

// ownFocusedInput reports the focused input an element itself carries.
func ownFocusedInput(node element.Node) (element.Input, bool) {
	field, ok := builtinInput(node.Element)
	if ok && field.Focused {
		return field, true
	}
	return element.Input{}, false
}

// focusedInputPath walks the tree in the same order as focusedInput and also
// reports the child-index path to the focused input. It allocates a fresh path
// per call; the engine uses focusedInputWalk with a reused scratch slice.
func focusedInputPath(node element.Node, path []int) (element.Input, []int, bool) {
	buf := path
	field, found, ok := focusedInputWalk(node, &buf, len(path))
	if !ok {
		return element.Input{}, nil, false
	}
	return field, found, true
}

// focusedInputWalk appends child indices into *path at depth and returns the
// focused input and its path. The caller owns the backing slice, so a tree
// without a focused input allocates nothing once the scratch has capacity.
func focusedInputWalk(node element.Node, path *[]int, depth int) (element.Input, []int, bool) {
	if field, ok := ownFocusedInput(node); ok {
		return field, (*path)[:depth], true
	}
	blocker := -1
	for i := len(node.Children) - 1; i >= 0; i-- {
		if node.Children[i].BlocksInput() {
			blocker = i
			break
		}
	}
	first := 0
	if blocker >= 0 {
		first = blocker + 1
	}
	for i := first; i < len(node.Children); i++ {
		*path = append((*path)[:depth], i)
		if field, found, ok := focusedInputWalk(node.Children[i], path, depth+1); ok {
			return field, found, true
		}
	}
	if blocker >= 0 {
		*path = append((*path)[:depth], blocker)
		return focusedInputWalk(node.Children[blocker], path, depth+1)
	}
	return element.Input{}, nil, false
}

// inputEdit is the outcome of applying one key to an input.
type inputEdit struct {
	value         string
	cursor        element.InputCursor
	handled       bool
	valueChanged  bool
	cursorChanged bool
}

// editInput applies one key to input at cursor and reports the new value, the
// caret, and whether the key was handled or changed the value or caret.
func editInput(field element.Input, cursor element.InputCursor, key pkginput.Key) inputEdit {
	result := inputEdit{value: field.Value, cursor: cursor}

	if field.Cursor != nil && field.Style.CurPosHandler != nil {
		x, y, err := field.Style.CurPosHandler(key, cursor.X, cursor.Y)
		if err == nil {
			next := clampInputCursor(field.Value, element.InputCursor{X: x, Y: y})
			result.handled = true
			result.cursor = next
			result.cursorChanged = next != cursor
			return result
		}
	}

	if inputNavigationKey(key) {
		switch key.Code {
		case pkginput.KeyLeft:
			offset := inputOffset(field.Value, cursor)
			if offset > 0 {
				result.cursor = inputCursorAt(field.Value, offset-1)
			}
			result.handled = true
		case pkginput.KeyRight:
			offset := inputOffset(field.Value, cursor)
			if offset < len([]rune(field.Value)) {
				result.cursor = inputCursorAt(field.Value, offset+1)
			}
			result.handled = true
		case pkginput.KeyHome:
			if key.Mods.Contains(pkginput.ModCtrl) {
				result.cursor = element.InputCursor{}
			} else {
				result.cursor = inputCursorAt(field.Value, inputOffset(field.Value, cursor)-cursor.X)
			}
			result.handled = true
		case pkginput.KeyEnd:
			if key.Mods.Contains(pkginput.ModCtrl) {
				result.cursor = inputEndCursor(field.Value)
			} else {
				lineEnd := inputOffset(field.Value, cursor) - cursor.X + len([]rune(inputLine(field.Value, cursor.Y)))
				result.cursor = inputCursorAt(field.Value, lineEnd)
			}
			result.handled = true
		case pkginput.KeyUp:
			if field.Style.InputType == element.InputTypeMultiLine {
				if cursor.Y > 0 {
					result.cursor = clampInputCursor(field.Value, element.InputCursor{X: cursor.X, Y: cursor.Y - 1})
				}
				result.handled = true
			}
		case pkginput.KeyDown:
			if field.Style.InputType == element.InputTypeMultiLine {
				if cursor.Y < len(inputLines(field.Value))-1 {
					result.cursor = clampInputCursor(field.Value, element.InputCursor{X: cursor.X, Y: cursor.Y + 1})
				}
				result.handled = true
			}
		}
		if result.handled {
			result.cursorChanged = result.cursor != cursor
			return result
		}
	}

	switch key.Code {
	case pkginput.KeyBackspace, 0x08:
		offset := inputOffset(field.Value, cursor)
		result.handled = true
		if offset > 0 {
			result.value = inputDeleteBefore(field.Value, offset)
			result.valueChanged = true
			result.cursor = inputCursorAt(result.value, offset-1)
			result.cursorChanged = result.cursor != cursor
		}
		return result
	case pkginput.KeyDelete:
		offset := inputOffset(field.Value, cursor)
		result.handled = true
		if offset < len([]rune(field.Value)) {
			result.value = inputDeleteAt(field.Value, offset)
			result.valueChanged = true
			result.cursor = inputCursorAt(result.value, offset)
			result.cursorChanged = result.cursor != cursor
		}
		return result
	case pkginput.KeyEnter:
		if field.Style.InputType == element.InputTypeMultiLine && editKeyModsClear(key) {
			result.handled = true
			if field.NumberInput {
				return result
			}
			offset := inputOffset(field.Value, cursor)
			result.value = inputInsertText(field.Value, offset, "\n")
			result.valueChanged = true
			result.cursor = inputCursorAt(result.value, offset+1)
			result.cursorChanged = result.cursor != cursor
			return result
		}
	}

	text, ok := printableKey(key)
	if !ok {
		return result
	}
	result.handled = true
	if field.NumberInput && !digitsOnly(text) {
		return result
	}
	offset := inputOffset(field.Value, cursor)
	result.value = inputInsertText(field.Value, offset, text)
	result.valueChanged = result.value != field.Value
	result.cursor = inputCursorAt(result.value, offset+len([]rune(text)))
	result.cursorChanged = result.cursor != cursor
	return result
}

// pasteInput applies one bracketed paste to field at cursor, after
// sanitizing. PasteHandler replaces the text on a nil error only. A file paste
// with no handler inserts the file paths as text.
func pasteInput(field element.Input, cursor element.InputCursor, raw string, files []pkginput.PasteFile) inputEdit {
	cursor = clampInputCursor(field.Value, cursor)
	text := sanitizePaste(raw, field)
	if field.PasteHandler != nil {
		if replaced, err := field.PasteHandler(element.PasteContext{Text: text, Value: field.Value, Cursor: cursor, Files: files}); err == nil {
			text = sanitizePaste(replaced, field)
		}
	} else if len(files) > 0 {
		text = sanitizePaste(joinPastePaths(files), field)
	}
	result := inputEdit{value: field.Value, cursor: cursor, handled: true}
	if text == "" {
		return result
	}
	offset := inputOffset(field.Value, cursor)
	result.value = inputInsertText(field.Value, offset, text)
	result.valueChanged = result.value != field.Value
	result.cursor = inputCursorAt(result.value, offset+len([]rune(text)))
	result.cursorChanged = result.cursor != cursor
	return result
}

// joinPastePaths joins the paths of a file paste one per line.
func joinPastePaths(files []pkginput.PasteFile) string {
	var out strings.Builder
	for i, file := range files {
		if i > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(file.Path)
	}
	return out.String()
}

// sanitizePaste normalizes line endings, drops escape sequences and control
// runes, then applies the field rules for field.
func sanitizePaste(raw string, field element.Input) string {
	runes := []rune(raw)
	out := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == '\x1b':
			i = skipEscape(runes, i)
		case r == '\r' || r == '\n' || r == '\t':
			if r == '\r' && i+1 < len(runes) && runes[i+1] == '\n' {
				r = '\n'
				i++
			} else if r == '\r' {
				r = '\n'
			}
			if field.Style.InputType == element.InputTypeMultiLine {
				out = append(out, r)
			}
		case unicode.IsControl(r):
			// Drop control runes other than the line ending and tab above.
		default:
			out = append(out, r)
		}
	}
	text := string(out)
	if field.NumberInput {
		text = filterDigits(text)
	}
	return text
}

// skipEscape returns the index of the last rune of the escape sequence at
// runes[i], or i when the sequence is unterminated.
func skipEscape(runes []rune, i int) int {
	if i+1 >= len(runes) {
		return i
	}
	switch runes[i+1] {
	case '[':
		for j := i + 2; j < len(runes); j++ {
			if runes[j] >= 0x40 && runes[j] <= 0x7e {
				return j
			}
		}
	case ']':
		for j := i + 2; j < len(runes); j++ {
			if runes[j] == '\a' || runes[j] == '\x1b' {
				return j
			}
		}
	default:
		return i + 1
	}
	return len(runes) - 1
}

func filterDigits(text string) string {
	out := make([]rune, 0, len(text))
	for _, r := range text {
		if r >= '0' && r <= '9' {
			out = append(out, r)
		}
	}
	return string(out)
}

// inputNavigationKey reports whether the key is one the cursor handles. Alt and
// Super combinations stay with the application, and Ctrl is only reserved for
// Home and End.
func inputNavigationKey(key pkginput.Key) bool {
	if key.Mods&(pkginput.ModAlt|pkginput.ModSuper) != 0 {
		return false
	}
	if key.Mods.Contains(pkginput.ModCtrl) {
		return key.Code == pkginput.KeyHome || key.Code == pkginput.KeyEnd
	}
	return true
}

// editKeyModsClear reports whether key carries no command modifier.
func editKeyModsClear(key pkginput.Key) bool {
	return key.Mods&(pkginput.ModCtrl|pkginput.ModAlt|pkginput.ModSuper) == 0
}

func inputLines(value string) []string {
	return strings.Split(value, "\n")
}

func inputLine(value string, y int) string {
	lines := inputLines(value)
	if y < 0 || y >= len(lines) {
		return ""
	}
	return lines[y]
}

func inputEndCursor(value string) element.InputCursor {
	lines := inputLines(value)
	y := len(lines) - 1
	return element.InputCursor{X: len([]rune(lines[y])), Y: y}
}

func clampInputCursor(value string, c element.InputCursor) element.InputCursor {
	lines := inputLines(value)
	if c.Y < 0 {
		c = element.InputCursor{}
	}
	if c.Y >= len(lines) {
		c.Y = len(lines) - 1
		c.X = len([]rune(lines[c.Y]))
	}
	c.X = max(c.X, 0)
	if n := len([]rune(lines[c.Y])); c.X > n {
		c.X = n
	}
	return c
}

func inputOffset(value string, c element.InputCursor) int {
	lines := inputLines(value)
	c = clampInputCursor(value, c)
	offset := 0
	for y := 0; y < c.Y; y++ {
		offset += len([]rune(lines[y])) + 1
	}
	return offset + c.X
}

func inputCursorAt(value string, offset int) element.InputCursor {
	runes := []rune(value)
	offset = min(max(offset, 0), len(runes))
	x, y := 0, 0
	for idx := 0; idx < offset; idx++ {
		if runes[idx] == '\n' {
			y++
			x = 0
			continue
		}
		x++
	}
	return element.InputCursor{X: x, Y: y}
}

func inputInsertText(value string, offset int, text string) string {
	runes := []rune(value)
	offset = min(max(offset, 0), len(runes))
	inserted := []rune(text)
	out := make([]rune, 0, len(runes)+len(inserted))
	out = append(out, runes[:offset]...)
	out = append(out, inserted...)
	out = append(out, runes[offset:]...)
	return string(out)
}

func inputDeleteBefore(value string, offset int) string {
	runes := []rune(value)
	offset = min(max(offset, 0), len(runes))
	if offset == 0 {
		return value
	}
	return string(runes[:offset-1]) + string(runes[offset:])
}

func inputDeleteAt(value string, offset int) string {
	runes := []rune(value)
	offset = min(max(offset, 0), len(runes))
	if offset >= len(runes) {
		return value
	}
	return string(runes[:offset]) + string(runes[offset+1:])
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
	if text := e.selectionText.Load(); text != nil {
		return *text
	}
	return ""
}

// cacheSelectedText refreshes the text SelectedText reports. The selection and
// the frame buffer it reads are owned by the loop goroutine, so the result is
// copied where they change and read under the mutex from other goroutines.
func (e *Engine) cacheSelectedText() {
	text := ""
	if e.selection != nil && e.front != nil {
		selection := e.selection
		if e.state != nil && e.state.Mode() == screen.Inline {
			selection = windowSelection(selection, e.windowTop)
		}
		text = selection.Text(e.front)
	}
	if current := e.selectionText.Load(); current != nil && *current == text {
		return
	}
	storeSelectionText(&e.selectionText, text)
}

// storeSelectionText publishes text without allocating on a steady frame: the
// caller compares first, and only a changed selection reaches the address-taken
// string here.
func storeSelectionText(dst *atomic.Pointer[string], text string) {
	dst.Store(&text)
}
