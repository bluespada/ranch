package engine

import (
	"fmt"
	"strings"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

// anchorInline reports the bytes that replace an inline block with one rows rows
// tall starting at top, and the row the block sits on once the terminal applied
// them, which is above top when reserving the rows scrolled the screen.
//
// A top below zero places the block on the last row instead. That is what a run
// does while it does not know where its cursor is: the reservation scrolls the
// block's rows in, and the block then starts on the row it reports.
func anchorInline(top, rows, viewport int) (string, int) {
	rows, viewport = max(rows, 1), max(viewport, 1)

	var sequence strings.Builder
	if top < 0 {
		sequence.WriteString(eraseBelow)
		fmt.Fprintf(&sequence, "\x1b[%d;1H", viewport)
	} else {
		fmt.Fprintf(&sequence, "\x1b[%d;1H", min(top, viewport-1)+1)
		sequence.WriteString(eraseBelow)
	}
	for range rows - 1 {
		sequence.WriteString("\r\n")
	}
	if rows > 1 {
		fmt.Fprintf(&sequence, "\x1b[%dA", rows-1)
	}
	sequence.WriteString("\r")

	if top < 0 {
		return sequence.String(), max(viewport-rows, 0)
	}
	return sequence.String(), max(min(top, viewport-rows), 0)
}

// reanchorInline replaces the inline block with one rows rows tall. The block keeps
// the row it was placed on, so a block that fits leaves the rows above it alone
// instead of scrolling the prompt the program was started from away. A block that
// does not fit on the screen moves up by the rows the reservation scrolled.
func (e *Engine) reanchorInline(rows, viewport int) error {
	e.resetOutputStyle()
	sequence, start := anchorInline(e.blockTop, rows, viewport)
	if _, err := e.term.Writer().WriteString(sequence); err != nil {
		return err
	}
	e.reserved = max(rows, 1)
	e.blockTop = start
	e.syncInlineCursor()
	return nil
}

// syncInlineCursor records that the last write left the terminal cursor on the
// first row of the inline block, so a parked native cursor moves relative to
// that row instead of the caret of the previous frame.
func (e *Engine) syncInlineCursor() {
	if e.writer != nil {
		e.writer.SetCursor(0, 0)
	}
}

// extendInline reserves rows for an inline block that grew while it still fits the
// viewport. The rows already painted stay untouched, so the next frame diffs them
// instead of writing them again. Only the new rows are cleared, and when the block
// no longer fits below its top row the terminal scrolls just enough to make room.
func (e *Engine) extendInline(rows, viewport int) error {
	out := e.term.Writer()
	e.resetOutputStyle()
	overflow := max(e.blockTop+rows-viewport, 0)
	if overflow > 0 {
		if _, err := fmt.Fprintf(out, "\x1b[%d;1H", max(viewport, 1)); err != nil {
			return err
		}
		for range min(overflow, max(viewport, 1)) {
			if _, err := out.WriteString("\r\n"); err != nil {
				return err
			}
		}
		e.blockTop -= overflow
	}
	firstNewRow := e.blockTop + e.reserved
	if firstNewRow < viewport {
		if _, err := fmt.Fprintf(out, "\x1b[%d;1H\x1b[J", firstNewRow+1); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(out, "\x1b[%d;1H\r", max(e.blockTop, 0)+1); err != nil {
		return err
	}
	e.reserved = max(rows, 1)
	e.syncInlineCursor()
	return nil
}

// shrinkInline releases rows from an inline block that shrank while it still fits
// the viewport. Only the rows below the new height are cleared; the remaining rows
// stay painted and update through the next diff.
func (e *Engine) shrinkInline(rows, viewport int) error {
	out := e.term.Writer()
	e.resetOutputStyle()
	if firstRemoved := e.blockTop + rows; firstRemoved < viewport {
		if _, err := fmt.Fprintf(out, "\x1b[%d;1H\x1b[J", firstRemoved+1); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(out, "\x1b[%d;1H\r", max(e.blockTop, 0)+1); err != nil {
		return err
	}
	e.reserved = max(rows, 1)
	e.syncInlineCursor()
	return nil
}

// printStartInline prints the whole first inline frame from where the prompt left the cursor,
// so an application whose first frame is taller than the screen leaves the rows that do not
// fit above the block, where the terminal keeps them. The cursor ends on the first row of the
// block, and the block holds the last windowRows rows of the frame.
func (e *Engine) printStartInline(frame *renderer.Buffer, viewport element.Size, windowRows int) error {
	height := frame.Size().Height
	top := max(e.blockTop, 0)
	if height >= viewport.Height {
		// The frame fills the screen and scrolls, so the block starts on the first row.
		top = 0
	} else if top+height > viewport.Height {
		// Printing the whole frame from the launch row scrolls the terminal by the
		// rows that do not fit, so the block's first row moves up by that amount.
		top = max(viewport.Height-height, 0)
	}
	if err := e.writer.WriteAll(frame, top); err != nil {
		return err
	}
	e.printStart = false
	e.blockTop = top
	e.reserved = windowRows
	return nil
}

// reflowInline replaces everything the terminal holds with the whole frame rendered at the
// current width. The screen and the scrollback are cleared and every row is printed again,
// so a width change leaves nothing behind that is still wrapped for the old width. The
// cursor ends on the first row of the block, which is the first row of the screen.
func (e *Engine) reflowInline(frame *renderer.Buffer) error {
	out := e.term.Writer()
	e.resetOutputStyle()
	if _, err := out.WriteString(eraseScreen + cursorHome + eraseScrollback); err != nil {
		return err
	}
	size := frame.Size()
	if err := e.writer.WriteAll(frame, 0); err != nil {
		return err
	}
	e.reserved = max(min(size.Height, e.state.Size().Height), 1)
	e.blockTop = 0
	return nil
}

// scrollInline scrolls the terminal by rows by writing newlines on its last row, so the
// rows that leave an inline block stay in the terminal's scrollback instead of being
// repainted over. It leaves the cursor on the first row of the block.
func (e *Engine) scrollInline(rows, viewport int) error {
	out := e.term.Writer()
	if _, err := fmt.Fprintf(out, "\x1b[%d;1H", max(viewport, 1)); err != nil {
		return err
	}
	for range min(max(rows, 0), max(viewport, 1)) {
		if _, err := out.WriteString("\r\n"); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(out, "\x1b[%d;1H", max(e.blockTop, 0)+1)
	if err == nil {
		e.syncInlineCursor()
	}
	return err
}

// inlineTop reports the row the inline block starts on. A block the engine has not
// placed, or one a resize moved, is anchored to the bottom of the screen, so its
// first row follows from the height it reserved.
func (e *Engine) inlineTop() int {
	if e.blockTop >= 0 {
		return e.blockTop
	}
	return max(e.state.Size().Height-e.reserved, 0)
}

// closeInlineBlock leaves the terminal after an inline frame. With ClearOnExit the
// block is erased and the shell prompt takes its place; otherwise the block stays on
// screen and the cursor moves to the line below it.
func (e *Engine) closeInlineBlock() {
	out := e.term.Writer()
	if e.config.ClearOnExit {
		e.resetOutputStyle()
		_, _ = out.WriteString(eraseBelow)
		return
	}
	if e.reserved > 1 {
		_, _ = fmt.Fprintf(out, "\x1b[%dB", e.reserved-1)
	}
	_, _ = out.WriteString("\r\n")
}
