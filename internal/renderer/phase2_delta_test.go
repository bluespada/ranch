package renderer

import (
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

type phase2Cell struct {
	rune  rune
	style style.Style
	wide  bool
	marks string
}

func phase2Snapshot(buffer *Buffer) [][]phase2Cell {
	size := buffer.Size()
	rows := make([][]phase2Cell, size.Height)
	for y := range rows {
		rows[y] = make([]phase2Cell, size.Width)
		for x := range rows[y] {
			rows[y][x] = phase2Cell{
				rune:  buffer.Cell(x, y).Rune,
				style: buffer.Cell(x, y).Style,
				wide:  buffer.Cell(x, y).Wide,
				marks: buffer.MarksAt(x, y),
			}
		}
	}
	return rows
}

func phase2WriteRandomFrame(t *testing.T, buffer *Buffer, seed int64, rects []element.Rect) {
	t.Helper()
	random := rand.New(rand.NewSource(seed))
	colors := []style.Color{style.Default, style.Red, style.Green, style.Blue}
	runes := []rune{'a', 'b', '日', ' ', ' '}
	for _, rect := range rects {
		for y := rect.Y; y < rect.Y+rect.Height; y++ {
			for x := rect.X; x < rect.X+rect.Width; x++ {
				r := runes[random.Intn(len(runes))]
				st := style.Style{Fg: colors[random.Intn(len(colors))]}
				if random.Intn(5) == 0 {
					buffer.SetCluster(x, y, 'a', "\u0305", st)
					continue
				}
				buffer.Set(x, y, r, st)
			}
		}
	}
}

func TestPhase2FrameDelta(t *testing.T) {
	t.Run("should_merge_and_clip_rects_within_a_frame", func(t *testing.T) {
		region := Region{width: 10, height: 10}
		region.Add(element.Rect{X: 2, Y: 1, Width: 2, Height: 2})
		region.Add(element.Rect{X: 3, Y: 2, Width: 2, Height: 2})
		region.Add(element.Rect{X: 6, Y: 1, Width: 1, Height: 1})

		got := region.Rects()

		want := []element.Rect{{X: 2, Y: 1, Width: 3, Height: 3}, {X: 6, Y: 1, Width: 1, Height: 1}}
		if len(got) != len(want) {
			t.Fatalf("Rects() = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("Rects()[%d] = %v, want %v", i, got[i], want[i])
			}
		}
	})

	t.Run("should_merge_unbounded_overlapping_and_adjacent_rects", func(t *testing.T) {
		region := Region{}
		region.Add(element.Rect{X: 2, Y: 1, Width: 2, Height: 2})
		region.Add(element.Rect{X: 3, Y: 2, Width: 2, Height: 2})
		region.Add(element.Rect{X: 6, Y: 1, Width: 1, Height: 1})

		got := region.Rects()

		want := []element.Rect{{X: 2, Y: 1, Width: 3, Height: 3}, {X: 6, Y: 1, Width: 1, Height: 1}}
		if len(got) != len(want) {
			t.Fatalf("Rects() = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("Rects()[%d] = %v, want %v", i, got[i], want[i])
			}
		}
	})

	t.Run("should_clip_rects_to_the_frame", func(t *testing.T) {
		region := Region{width: 3, height: 2, clips: true}
		region.Add(element.Rect{X: 2, Y: 1, Width: 5, Height: 5})

		got := region.Rects()
		if !region.clips || len(got) != 1 {
			t.Fatalf("region = %+v, want one clipped rect", region)
		}
		clip := intersectRect(got[0], element.Rect{Width: region.width, Height: region.height})
		if clip != got[0] {
			t.Fatalf("Rects() = %v, want %v", got, clip)
		}
		want := []element.Rect{{X: 2, Y: 1, Width: 1, Height: 1}}
		if len(got) != 1 || got[0] != want[0] {
			t.Fatalf("Rects() = %v, want %v", got, want)
		}
	})

	t.Run("should_report_a_full_frame_when_damage_exceeds_the_threshold", func(t *testing.T) {
		previous := NewBuffer(4, 2)
		next := NewBuffer(4, 2)
		next.Prepare(previous, 4, 2)
		for x := range 4 {
			next.Set(x, 0, 'x', style.Style{})
			next.Set(x, 1, 'y', style.Style{})
		}
		next.FinishFrame(previous)
		next.tracked = false

		delta, ok := next.FrameDelta(previous)

		if !ok || !delta.Full {
			t.Fatalf("FrameDelta() = (%+v, %v), want a full-frame delta", delta, ok)
		}
	})

	t.Run("should_encode_only_damaged_cells", func(t *testing.T) {
		previous := NewBuffer(6, 2)
		previous.Prepare(nil, 6, 2)
		previous.Set(0, 0, 'a', style.Style{})
		previous.FinishFrame(nil)
		next := NewBuffer(6, 2)
		next.Prepare(previous, 6, 2)
		next.Set(0, 0, 'a', style.Style{})
		next.Set(4, 1, 'z', style.Style{})
		next.FinishFrame(previous)
		var out strings.Builder
		writer := NewWriter(&out, false)
		delta, ok := next.FrameDelta(previous)
		if !ok {
			t.Fatal("FrameDelta() = false, want true")
		}

		if err := writer.WriteDelta(previous, next, delta); err != nil {
			t.Fatalf("WriteDelta() error = %v", err)
		}

		const want = "\x1b[2;5Hz"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_erase_the_tail_after_a_damaged_shrink", func(t *testing.T) {
		previous := NewBuffer(5, 1)
		previous.Prepare(nil, 5, 1)
		previous.SetRun(0, 0, 5, 'a', style.Style{})
		previous.FinishFrame(nil)
		next := NewBuffer(5, 1)
		next.Prepare(previous, 5, 1)
		next.SetRun(0, 0, 2, 'a', style.Style{})
		next.FinishFrame(previous)
		var out strings.Builder
		writer := NewWriter(&out, false)
		delta, ok := next.FrameDelta(previous)
		if !ok {
			t.Fatal("FrameDelta() = false, want true")
		}

		if err := writer.WriteDelta(previous, next, delta); err != nil {
			t.Fatalf("WriteDelta() error = %v", err)
		}

		const want = "\x1b[1;3H\x1b[K"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_erase_a_damaged_blank_tail_without_repainting_kept_content", func(t *testing.T) {
		previous := NewBuffer(5, 1)
		previous.Prepare(nil, 5, 1)
		previous.SetRun(0, 0, 5, 'a', style.Style{})
		previous.FinishFrame(nil)
		next := NewBuffer(5, 1)
		next.Prepare(previous, 5, 1)
		next.Set(4, 0, ' ', style.Style{})
		next.FinishFrame(previous)
		var out strings.Builder
		writer := NewWriter(&out, false)
		delta, ok := next.FrameDelta(previous)
		if !ok {
			t.Fatal("FrameDelta() = false, want true")
		}

		if err := writer.WriteDelta(previous, next, delta); err != nil {
			t.Fatalf("WriteDelta() error = %v", err)
		}

		const want = "\x1b[1;1H\x1b[K"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_erase_stale_cells_in_a_full_delta", func(t *testing.T) {
		previous := NewBuffer(5, 1)
		previous.Prepare(nil, 5, 1)
		previous.SetRun(0, 0, 5, 'a', style.Style{})
		previous.FinishFrame(nil)
		next := NewBuffer(5, 1)
		next.Prepare(previous, 5, 1)
		next.Set(0, 0, 'z', style.Style{})
		next.Set(1, 0, 'a', style.Style{})
		next.FinishFrame(previous)
		var out strings.Builder
		writer := NewWriter(&out, false)
		delta, ok := next.FrameDelta(previous)
		if !ok {
			t.Fatal("FrameDelta() = false, want true")
		}
		delta.Full = true

		if err := writer.WriteDelta(previous, next, delta); err != nil {
			t.Fatalf("WriteDelta() error = %v", err)
		}

		const want = "\x1b[1;1Hza\x1b[K"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_erase_stale_cells_when_delta_sizes_differ", func(t *testing.T) {
		previous := NewBuffer(5, 1)
		previous.Prepare(nil, 5, 1)
		previous.SetRun(0, 0, 5, 'a', style.Style{})
		previous.FinishFrame(nil)
		next := NewBuffer(3, 1)
		next.Prepare(previous, 3, 1)
		next.Set(0, 0, 'z', style.Style{})
		next.Set(1, 0, 'a', style.Style{})
		next.FinishFrame(previous)
		var out strings.Builder
		writer := NewWriter(&out, false)
		delta, ok := next.FrameDelta(previous)
		if !ok {
			t.Fatal("FrameDelta() = false, want true")
		}

		if err := writer.WriteDelta(previous, next, delta); err != nil {
			t.Fatalf("WriteDelta() error = %v", err)
		}

		const want = "\x1b[1;1Hza\x1b[K"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_not_extend_a_damaged_span_over_unchanged_cells", func(t *testing.T) {
		previous := NewBuffer(3, 1)
		previous.Prepare(nil, 3, 1)
		previous.Set(0, 0, 'a', style.Style{})
		previous.Set(2, 0, 'c', style.Style{})
		previous.FinishFrame(nil)
		next := NewBuffer(3, 1)
		next.Prepare(previous, 3, 1)
		next.Set(0, 0, 'a', style.Style{})
		next.Set(1, 0, 'b', style.Style{})
		next.Set(2, 0, 'c', style.Style{})
		next.FinishFrame(previous)
		var out strings.Builder
		writer := NewWriter(&out, false)
		delta, ok := next.FrameDelta(previous)
		if !ok {
			t.Fatal("FrameDelta() = false, want true")
		}

		if err := writer.WriteDelta(previous, next, delta); err != nil {
			t.Fatalf("WriteDelta() error = %v", err)
		}

		const want = "\x1b[1;2Hb"
		if out.String() != want {
			t.Fatalf("output = %q, want %q", out.String(), want)
		}
	})

	t.Run("should_match_a_full_repaint_for_seeded_random_damage", func(t *testing.T) {
		const width, height = 12, 5
		rects := []element.Rect{
			{X: 0, Y: 0, Width: 3, Height: 2},
			{X: 5, Y: 1, Width: 3, Height: 2},
		}
		for seed := int64(1); seed <= 24; seed++ {
			previous := NewBuffer(width, height)
			previous.Prepare(nil, width, height)
			phase2WriteRandomFrame(t, previous, seed, rects)
			previous.FinishFrame(nil)
			next := NewBuffer(width, height)
			next.Prepare(previous, width, height)
			phase2WriteRandomFrame(t, next, seed+100, rects)
			next.FinishFrame(previous)
			var want, got strings.Builder
			if err := NewWriter(&want, false).Write(previous, next); err != nil {
				t.Fatalf("Write() error = %v", err)
			}
			delta, ok := next.FrameDelta(previous)
			if !ok {
				t.Fatalf("FrameDelta() = false for seed %d", seed)
			}
			if err := NewWriter(&got, false).WriteDelta(previous, next, delta); err != nil {
				t.Fatalf("WriteDelta() error = %v", err)
			}
			if delta.Full || delta.Region.count(width, height)*2 > width*height {
				t.Fatalf("seed %d: full-frame fallback for sparse damage", seed)
			}
			wantTerm := newPhase2Terminal(phase2Snapshot(previous))
			wantTerm.apply(want.String())
			gotTerm := newPhase2Terminal(phase2Snapshot(previous))
			gotTerm.apply(got.String())
			wantCells := wantTerm.snapshot()
			gotCells := gotTerm.snapshot()
			nextCells := phase2Snapshot(next)
			if !phase2CellsEqual(wantCells, gotCells) {
				t.Fatalf("seed %d: WriteDelta terminal state differs from Write\n want %v\n  got %v", seed, wantCells, gotCells)
			}
			if !phase2CellsEqual(wantCells, nextCells) {
				t.Fatalf("seed %d: Write terminal state differs from next buffer\n want %v\n  got %v", seed, nextCells, wantCells)
			}
			if len(nextCells) != height || len(nextCells[0]) != width {
				t.Fatalf("seed %d: damaged frame has size %dx%d, want %dx%d", seed, len(nextCells[0]), len(nextCells), width, height)
			}
		}
	})
}

func phase2CellsEqual(a, b [][]phase2Cell) bool {
	if len(a) != len(b) {
		return false
	}
	for y := range a {
		if len(a[y]) != len(b[y]) {
			return false
		}
		for x := range a[y] {
			if a[y][x] != b[y][x] {
				return false
			}
		}
	}
	return true
}

// phase2Terminal is the small terminal model the delta test uses to verify that
// two different byte streams leave the same cells on screen. It understands the
// cursor and erase controls, the SGR encoder, wide runes, combining marks, and
// the OSC 8 hyperlink wrapper the writer emits.
type phase2Terminal struct {
	width, height int
	cells         []phase2Cell
	row, col      int
	style         style.Style
}

func newPhase2Terminal(initial [][]phase2Cell) *phase2Terminal {
	term := &phase2Terminal{width: len(initial[0]), height: len(initial), cells: make([]phase2Cell, len(initial)*len(initial[0]))}
	for y := range initial {
		copy(term.cells[y*term.width:], initial[y])
	}
	term.row, term.col = 0, 0
	return term
}

func (t *phase2Terminal) snapshot() [][]phase2Cell {
	out := make([][]phase2Cell, t.height)
	for y := range out {
		out[y] = make([]phase2Cell, t.width)
		copy(out[y], t.cells[y*t.width:(y+1)*t.width])
	}
	return out
}

func (t *phase2Terminal) apply(output string) {
	for i := 0; i < len(output); {
		if output[i] != 0x1b {
			r, size := utf8.DecodeRuneInString(output[i:])
			i += size
			switch r {
			case '\r':
				t.col = 0
			case '\n':
				if t.row+1 < t.height {
					t.row++
				}
			default:
				if r >= 0x20 && r != 0x7f {
					t.writeRune(r)
				}
			}
			continue
		}
		if i+1 >= len(output) {
			return
		}
		switch output[i+1] {
		case '[':
			j := i + 2
			for j < len(output) && !(output[j] >= 0x40 && output[j] <= 0x7e) {
				j++
			}
			if j >= len(output) {
				return
			}
			t.csi(output[j], output[i+2:j])
			i = j + 1
		case ']':
			j := i + 2
			for j < len(output) {
				if output[j] == 0x07 {
					j++
					break
				}
				if output[j] == 0x1b && j+1 < len(output) && output[j+1] == '\\' {
					j += 2
					break
				}
				j++
			}
			i = j
		default:
			i += 2
		}
	}
}

func (t *phase2Terminal) csi(final byte, params string) {
	values := phase2Params(params)
	first := 1
	if len(values) > 0 && values[0] > 0 {
		first = values[0]
	}
	switch final {
	case 'H':
		t.row = phase2Clamp(first-1, 0, t.height-1)
		col := 0
		if len(values) > 1 && values[1] > 0 {
			col = values[1] - 1
		}
		t.col = phase2Clamp(col, 0, t.width-1)
	case 'A':
		t.row = phase2Clamp(t.row-first, 0, t.height-1)
	case 'B':
		t.row = phase2Clamp(t.row+first, 0, t.height-1)
	case 'C':
		t.col = phase2Clamp(t.col+first, 0, t.width-1)
	case 'D':
		t.col = phase2Clamp(t.col-first, 0, t.width-1)
	case 'K':
		for x := max(t.col, 0); x < t.width; x++ {
			t.cells[t.row*t.width+x] = phase2Cell{rune: ' ', style: t.style}
		}
	case 'm':
		t.applySGR(params)
	}
}

func phase2Params(params string) []int {
	if params == "" {
		return nil
	}
	parts := strings.Split(params, ";")
	out := make([]int, len(parts))
	for i, part := range parts {
		part = strings.TrimPrefix(part, "?")
		if part == "" {
			continue
		}
		out[i], _ = strconv.Atoi(part)
	}
	return out
}

func phase2Clamp(value, low, high int) int {
	if high < low {
		return low
	}
	return min(max(value, low), high)
}

func (t *phase2Terminal) applySGR(params string) {
	if params == "" {
		t.style = style.Style{}
		return
	}
	values := phase2Params(params)
	for i := 0; i < len(values); i++ {
		code := values[i]
		switch {
		case code == 0:
			t.style = style.Style{}
		case code == 1:
			t.style.Attrs |= style.Bold
		case code == 2:
			t.style.Attrs |= style.Dim
		case code == 3:
			t.style.Attrs |= style.Italic
		case code == 4:
			t.style.Attrs |= style.Underline
		case code == 5:
			t.style.Attrs |= style.Blink
		case code == 7:
			t.style.Attrs |= style.Reverse
		case code == 8:
			t.style.Attrs |= style.Hidden
		case code == 9:
			t.style.Attrs |= style.Strike
		case code == 53:
			t.style.Attrs |= style.Overline
		case code == 22:
			t.style.Attrs &^= style.Bold | style.Dim
		case code == 23:
			t.style.Attrs &^= style.Italic
		case code == 24:
			t.style.Attrs &^= style.Underline
		case code == 25:
			t.style.Attrs &^= style.Blink
		case code == 27:
			t.style.Attrs &^= style.Reverse
		case code == 28:
			t.style.Attrs &^= style.Hidden
		case code == 29:
			t.style.Attrs &^= style.Strike
		case code == 55:
			t.style.Attrs &^= style.Overline
		case code == 39:
			t.style.Fg = style.Default
		case code == 49:
			t.style.Bg = style.Default
		case code >= 30 && code <= 37:
			t.style.Fg = style.ANSI(uint8(code - 30))
		case code >= 40 && code <= 47:
			t.style.Bg = style.ANSI(uint8(code - 40))
		case code >= 90 && code <= 97:
			t.style.Fg = style.ANSI(uint8(8 + code - 90))
		case code >= 100 && code <= 107:
			t.style.Bg = style.ANSI(uint8(8 + code - 100))
		case code == 38 || code == 48:
			color, used := phase2ExtendedColor(values[i+1:])
			if used == 0 {
				continue
			}
			i += used
			if code == 38 {
				t.style.Fg = color
			} else {
				t.style.Bg = color
			}
		}
	}
}

func phase2ExtendedColor(values []int) (style.Color, int) {
	if len(values) == 0 {
		return style.Default, 0
	}
	switch values[0] {
	case 5:
		if len(values) < 2 {
			return style.Default, 0
		}
		return style.Palette(uint8(values[1])), 2
	case 2:
		if len(values) < 4 {
			return style.Default, 0
		}
		return style.RGB(uint8(values[1]), uint8(values[2]), uint8(values[3])), 4
	}
	return style.Default, 0
}

func (t *phase2Terminal) writeRune(r rune) {
	width := element.RuneWidth(r)
	if width == 0 {
		if t.row >= 0 && t.row < t.height && t.col > 0 {
			x := t.col - 1
			if x > 0 && t.cells[t.row*t.width+x].wide {
				x--
			}
			t.cells[t.row*t.width+x].marks += string(r)
		}
		return
	}
	if t.row < 0 || t.row >= t.height || t.col < 0 || t.col >= t.width {
		return
	}
	if width == 2 && t.col+1 >= t.width {
		return
	}
	y, x := t.row, t.col
	index := y*t.width + x
	old := t.cells[index]
	if old.wide && x > 0 {
		t.cells[index-1] = phase2Cell{rune: ' '}
	} else if element.RuneWidth(old.rune) == 2 && x+1 < t.width {
		t.cells[index+1] = phase2Cell{rune: ' '}
	}
	t.cells[index] = phase2Cell{rune: r, style: t.style}
	if width == 2 {
		t.cells[index+1] = phase2Cell{rune: 0, style: t.style, wide: true}
	}
	t.col += width
}
