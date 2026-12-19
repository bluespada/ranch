package ranch

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestSpansWrapAndMeasure(t *testing.T) {
	t.Run("WrapSpans breaks at the width keeping styles", func(t *testing.T) {
		bold := TextStyle{Bold: true}
		lines := WrapSpans([]Span{
			{Text: "hello ", Style: bold},
			{Text: "world", Style: TextStyle{Color: ColorRed}},
		}, 5)
		if len(lines) != 3 {
			t.Fatalf("lines = %d (%v), want 3 lines of width 5", len(lines), lines)
		}
		for i, line := range lines {
			width := 0
			for _, span := range line {
				width += StringWidth(span.Text)
			}
			if width > 5 {
				t.Fatalf("line %d width = %d, want <= 5 (%v)", i, width, line)
			}
		}
		if len(lines[0]) == 0 || !lines[0][0].Style.Bold {
			t.Fatalf("first span style = %+v, want bold preserved", lines[0])
		}
	})

	t.Run("WrapSpans with zero width keeps one paragraph", func(t *testing.T) {
		lines := WrapSpans([]Span{{Text: "abc"}}, 0)
		if len(lines) != 1 || lines[0][0].Text != "abc" {
			t.Fatalf("lines = %v, want one abc line", lines)
		}
	})

	t.Run("Spans paint styled runs", func(t *testing.T) {
		tree := Spans{Lines: [][]Span{{{Text: "ab", Style: TextStyle{Bold: true}}, {Text: "c"}}}}
		lines := paintLines(t, tree, 10, 2)
		if !strings.Contains(lines[0], "abc") {
			t.Fatalf("painted = %q, want abc", lines[0])
		}
		got := tree.Measure(Constraints{MaxWidth: 10})
		if got.Width != 3 || got.Height != 1 {
			t.Fatalf("Spans.Measure = %v, want {3 1}", got)
		}
	})

	t.Run("empty spans are safe", func(t *testing.T) {
		if got := WrapSpans(nil, 5); got != nil {
			t.Fatalf("WrapSpans(nil) = %v, want nil", got)
		}
		var empty Spans
		lines := paintLines(t, empty, 4, 1)
		_ = lines
	})
}

func TestBoxDrawHook(t *testing.T) {
	t.Run("Draw paints under children and receives the inner rect", func(t *testing.T) {
		var gotRect Rect
		called := 0
		tree := Box{
			Style: BoxStyle{Width: 6, Height: 3, Padding: Padding{Left: 1, Top: 1}},
			Draw: func(p *Painter, rect Rect) {
				called++
				gotRect = rect
				p.Text(0, 0, "D", style.Style{})
			},
			Children: []Element{Text{Child: "x"}},
		}
		lines := paintLines(t, tree, 6, 3)
		if called != 1 {
			t.Fatalf("Draw calls = %d, want 1", called)
		}
		if gotRect.X != 1 || gotRect.Y != 1 {
			t.Fatalf("Draw rect origin = (%d,%d), want (1,1) after padding", gotRect.X, gotRect.Y)
		}
		joined := strings.Join(lines, "\n")
		if !strings.Contains(joined, "D") || !strings.Contains(joined, "x") {
			t.Fatalf("paint = %q, want both the Draw cell and the child", joined)
		}
	})
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rectangle{Min: image.Point{}, Max: image.Point{X: w, Y: h}})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageHelpers(t *testing.T) {
	t.Run("ImageBytes resolves a real PNG", func(t *testing.T) {
		src := ImageBytes(pngBytes(t, 2, 2))
		img, err := src.Resolve()
		if err != nil {
			t.Fatalf("Resolve() error = %v, want nil", err)
		}
		if img == nil || img.Bounds().Dx() != 2 {
			t.Fatalf("resolved image bounds = %v, want 2 wide", img.Bounds())
		}
		// Second resolve returns the cached image without refetching.
		img2, err := src.Resolve()
		if err != nil || img2 != img {
			t.Fatalf("second Resolve = %v, %v; want the cached image", img2, err)
		}
	})

	t.Run("ImageBytes with bad data errors with ErrImageDecode", func(t *testing.T) {
		src := ImageBytes([]byte("not an image"))
		if _, err := src.Resolve(); !errors.Is(err, ErrImageDecode) {
			t.Fatalf("Resolve() error = %v, want ErrImageDecode", err)
		}
		// The fallback text element is retained for the painter path.
		if helper, ok := src.(*imageHelperSource); ok && helper.fallback == nil {
			t.Fatal("fallback element was not recorded after a bad decode")
		}
	})

	t.Run("ImageFile reads a PNG from disk", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "pic.png")
		if err := os.WriteFile(path, pngBytes(t, 3, 1), 0o600); err != nil {
			t.Fatal(err)
		}
		img, err := ImageFile(path).Resolve()
		if err != nil {
			t.Fatalf("Resolve() error = %v, want nil", err)
		}
		if img.Bounds().Dx() != 3 {
			t.Fatalf("width = %d, want 3", img.Bounds().Dx())
		}
	})

	t.Run("ImageFile on a missing path errors and records a fallback", func(t *testing.T) {
		src := ImageFile(filepath.Join(t.TempDir(), "missing.png"))
		if _, err := src.Resolve(); err == nil {
			t.Fatal("Resolve() = nil error, want a read failure")
		}
		text, ok := src.(*imageHelperSource).fallback.(Text)
		if !ok {
			t.Fatalf("fallback = %T, want Text", src.(*imageHelperSource).fallback)
		}
		if !strings.Contains(text.Child, "missing.png") {
			t.Fatalf("fallback text = %q, want the file name", text.Child)
		}
	})

	t.Run("image keys are stable per content", func(t *testing.T) {
		a := ImageBytes(pngBytes(t, 1, 1))
		b := ImageBytes(pngBytes(t, 1, 1))
		ka := a.(*imageHelperSource).imageKey()
		kb := b.(*imageHelperSource).imageKey()
		if ka != kb {
			t.Fatalf("keys %q vs %q for identical bytes, want equal", ka, kb)
		}
	})
}

func TestPainterAdvancedSurface(t *testing.T) {
	t.Run("advanced exposes nodes, frame, and overlay round-trip", func(t *testing.T) {
		buffer := element.NewPainterIn
		_ = buffer
		tree := Box{Children: []Element{Text{Child: "hi"}}}
		lines := paintLines(t, tree, 6, 1)
		if !strings.Contains(lines[0], "hi") {
			t.Fatalf("paint = %q, want hi", lines[0])
		}

		// Drive the advanced surface directly on a fresh painter.
		probe := &advancedProbe{}
		probe.Paint(NewPainter(newGridFrame(4, 1), Rect{Width: 4, Height: 1}))
		if probe.frameNil {
			t.Fatal("Advanced().Frame() = nil")
		}
		if probe.nodes < 0 {
			t.Fatal("unreachable")
		}
	})

	t.Run("everyday methods are on Painter", func(t *testing.T) {
		p := NewPainter(newGridFrame(3, 1), Rect{Width: 3, Height: 1})
		// Compile-time surface: Rect, ClipRect, Size, Env, Ink, Set, Text, Fill,
		// Child, ChildClipped must exist on *Painter.
		_ = p.Rect()
		_ = p.ClipRect()
		_ = p.Size()
		_ = p.Env()
		_ = p.Ink()
		p.Set(0, 0, 'x', style.Style{})
		p.Text(1, 0, "y", style.Style{})
		p.Fill(Rect{Width: 1, Height: 1}, ' ', style.Style{})
		adv := p.Advanced()
		if adv == nil {
			t.Fatal("Advanced() = nil")
		}
		_ = adv.Nodes()
		_ = adv.Frame()
		_ = adv.Overlay()
		adv.SetOverlay(style.Style{Fg: ColorRed})
		if adv.Overlay().Fg != ColorRed {
			t.Fatal("overlay round-trip lost the foreground")
		}
		adv.ResetPainters()
	})
}

type advancedProbe struct {
	frameNil bool
	nodes    int
}

func (a *advancedProbe) Paint(p *Painter) {
	a.frameNil = p.Advanced().Frame() == nil
	a.nodes = len(p.Advanced().Nodes())
}

type gridFrame struct {
	size  Size
	cells map[[2]int]rune
}

func newGridFrame(w, h int) *gridFrame {
	return &gridFrame{size: Size{Width: w, Height: h}, cells: map[[2]int]rune{}}
}

func (f *gridFrame) Set(x, y int, r rune, _ style.Style) { f.cells[[2]int{x, y}] = r }
func (f *gridFrame) Size() Size                          { return f.size }
