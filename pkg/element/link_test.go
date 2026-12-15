package element_test

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

func TestLink(t *testing.T) {
	paint := func(link element.Link, width int) *frameRecorder {
		frame := newFrameRecorder(width, 1)
		painter := element.NewPainterIn(frame, element.Rect{Width: width, Height: 1}, element.Env{Terminal: element.Size{Width: width, Height: 1}})
		link.Paint(painter)
		return frame
	}

	t.Run("should_draw_an_underlined_bright_blue_label_with_the_link", func(t *testing.T) {
		frame := paint(element.Link{Href: "https://example.com", Label: "site"}, 10)
		cell := frame.cells[point{0, 0}]
		if cell.rune != 's' {
			t.Fatalf("first rune = %q, want 's'", cell.rune)
		}
		if cell.style.Link != "https://example.com" {
			t.Fatalf("link = %q, want https://example.com", cell.style.Link)
		}
		if cell.style.Fg != style.BrightBlue {
			t.Fatalf("color = %v, want %v", cell.style.Fg, style.BrightBlue)
		}
		if cell.style.Attrs&style.Underline == 0 {
			t.Fatalf("attrs = %v, want underline", cell.style.Attrs)
		}
	})

	t.Run("should_draw_the_href_when_the_label_is_empty", func(t *testing.T) {
		frame := paint(element.Link{Href: "https://example.com"}, 30)
		if got := strings.TrimRight(frame.row(0), " "); got != "https://example.com" {
			t.Fatalf("row = %q, want the href as the label", got)
		}
	})

	t.Run("should_keep_a_custom_style_and_attach_the_link", func(t *testing.T) {
		link := element.Link{
			Href:  "https://example.com",
			Label: "docs",
			Style: element.TextStyle{Color: style.Yellow, Bold: true},
		}
		frame := paint(link, 10)
		cell := frame.cells[point{0, 0}]
		if cell.style.Fg != style.Yellow || cell.style.Attrs&style.Bold == 0 {
			t.Fatalf("style = %+v, want yellow bold", cell.style)
		}
		if cell.style.Attrs&style.Underline != 0 {
			t.Fatalf("attrs = %v, want the custom style without a forced underline", cell.style.Attrs)
		}
		if cell.style.Link != "https://example.com" {
			t.Fatalf("link = %q, want https://example.com", cell.style.Link)
		}
	})

	t.Run("should_measure_like_the_label_text", func(t *testing.T) {
		got := element.Link{Href: "https://example.com", Label: "docs"}.Measure(element.Constraints{MaxWidth: 20})
		want := element.Size{Width: 4, Height: 1}
		if got != want {
			t.Fatalf("Measure() = %v, want %v", got, want)
		}
	})
}
