package element_test

import (
	"fmt"
	"strings"
	"time"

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

// --- shared scroll / int stores ------------------------------------------------

// intStore is a fake IntStore for tests: a plain mutable integer cell.
type intStore struct{ value int }

func (s *intStore) Get() int  { return s.value }
func (s *intStore) Set(v int) { s.value = v }
func (s *intStore) get() int  { return s.value }

// offsetStore is a fake ScrollOffsetStore over an intStore, matching the
// element.AsScrollOffsetStore adapter the table uses.
type offsetStore struct{ inner *intStore }

func (s offsetStore) ScrollOffsetValue() int { return s.inner.Get() }
func (s offsetStore) ScrollOffsetSet(v int)  { s.inner.Set(v) }

// pathKey identifies a painted path the way the engine key does.
func pathKey(path []int) string {
	var b strings.Builder
	for _, i := range path {
		fmt.Fprintf(&b, "%d,", i)
	}
	return b.String()
}

// fakePathOffsetStore is the test PathOffsetStore the engine normally
// supplies. It key-stores offsets, activity and progress by painted path and
// has a settable clock for the HideAfter tests.
type fakePathOffsetStore struct {
	offsets  map[string]int
	activity map[string]time.Time
	progress map[string]float64
	now      time.Time
}

func newFakePathStore() *fakePathOffsetStore {
	return &fakePathOffsetStore{now: time.Unix(1_700_000_000, 0)}
}

func (s *fakePathOffsetStore) OffsetAt(path []int) int {
	if s.offsets == nil {
		return 0
	}
	return s.offsets[pathKey(path)]
}

func (s *fakePathOffsetStore) SetOffset(path []int, offset int) {
	if s.offsets == nil {
		s.offsets = map[string]int{}
	}
	s.offsets[pathKey(path)] = offset
}

func (s *fakePathOffsetStore) ActivityAt(path []int) time.Time {
	if s.activity == nil {
		return time.Time{}
	}
	return s.activity[pathKey(path)]
}

func (s *fakePathOffsetStore) SetProgress(path []int, fraction float64) {
	if s.progress == nil {
		s.progress = map[string]float64{}
	}
	s.progress[pathKey(path)] = fraction
}

func (s *fakePathOffsetStore) ProgressAt(path []int) float64 {
	if s.progress == nil {
		return 0
	}
	return s.progress[pathKey(path)]
}

func (s *fakePathOffsetStore) NowAt() time.Time {
	if s.now.IsZero() {
		return time.Now()
	}
	return s.now
}

func (s *fakePathOffsetStore) recordActivity(path []int, t time.Time) {
	if s.activity == nil {
		s.activity = map[string]time.Time{}
	}
	s.activity[pathKey(path)] = t
}

// paintEnv returns the env a headless paint needs: terminal size plus the
// engine-owned scroll path store, so ScrollView offsets resolve during Paint.
func paintEnv(store *fakePathOffsetStore, width, height int) element.Env {
	env := element.Env{
		Terminal: element.Size{Width: width, Height: height},
		Element:  element.Size{Width: width, Height: height},
	}
	if store != nil {
		env = element.WithScrollOffset(env, store)
	}
	return env
}

// paintScrollView paints view into a fresh recorder with store attached and
// returns the frame and the root painter.
func paintScrollView(view element.ScrollView, store *fakePathOffsetStore, width, height int) (*frameRecorder, *element.Painter) {
	frame := newFrameRecorder(width, height)
	painter := element.NewPainterIn(frame, element.Rect{Width: width, Height: height}, paintEnv(store, width, height))
	view.Paint(painter)
	return frame, painter
}
