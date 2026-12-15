package element_test

import (
	"strings"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

type point struct{ x, y int }

type recordedCell struct {
	rune  rune
	marks string
	style style.Style
}

// frameRecorder is an in-memory element.Frame that remembers every cell an
// element drew, so tests assert exact positions without a terminal.
type frameRecorder struct {
	width, height int
	cells         map[point]recordedCell
}

func newFrameRecorder(width, height int) *frameRecorder {
	return &frameRecorder{width: width, height: height, cells: make(map[point]recordedCell)}
}

func (f *frameRecorder) Set(x, y int, r rune, st style.Style) {
	f.SetCluster(x, y, r, "", st)
}

func (f *frameRecorder) SetCluster(x, y int, r rune, marks string, st style.Style) {
	f.cells[point{x, y}] = recordedCell{rune: r, marks: marks, style: st}
}

func (f *frameRecorder) Size() element.Size {
	return element.Size{Width: f.width, Height: f.height}
}

// row renders one frame row as text, using a space for cells nobody drew.
func (f *frameRecorder) row(y int) string {
	var b strings.Builder
	for x := 0; x < f.width; x++ {
		cell, ok := f.cells[point{x, y}]
		if !ok {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(cell.rune)
		b.WriteString(cell.marks)
	}
	return b.String()
}

// drew reports whether an element wrote the given cell.
func (f *frameRecorder) drew(x, y int) bool {
	_, ok := f.cells[point{x, y}]
	return ok
}

// count reports how many cells an element wrote.
func (f *frameRecorder) count() int {
	return len(f.cells)
}
