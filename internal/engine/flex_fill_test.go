package engine

import (
	"strings"
	"testing"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/screen"
)

func TestAltRootFillsViewportWithFlex(t *testing.T) {
	t.Run("should_measure_the_root_against_the_viewport_when_it_is_shorter", func(t *testing.T) {
		var out strings.Builder
		engine := sizeEngine(&out, screen.Alt, 10, 4)
		root := func(Frame) element.Element {
			return element.Box{
				Style: element.BoxStyle{Flex: element.StyleFlexCol},
				Children: []element.Element{
					element.Spacer{},
					element.Text{Child: "footer"},
				},
			}
		}
		if err := engine.draw(root); err != nil {
			t.Fatalf("draw() error = %v, want nil", err)
		}
		if engine.treeHeight != 4 {
			t.Fatalf("treeHeight = %d, want the viewport height 4", engine.treeHeight)
		}
		lines := trimmedLines(engine.front)
		if len(lines) < 4 || lines[3] != "footer" {
			t.Fatalf("lines = %v, want footer on the last viewport row", lines)
		}
	})
}
