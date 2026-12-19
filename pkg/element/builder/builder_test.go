package builder_test

import (
	"testing"

	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/element/builder"
)

func paintTree(t *testing.T, tree element.Element, w, h int) []string {
	t.Helper()
	buffer := renderer.NewBuffer(w, h)
	env := element.Env{Terminal: element.Size{Width: w, Height: h}, Element: element.Size{Width: w, Height: h}}
	tree.Measure(element.Constraints{MaxWidth: w, MaxHeight: h, Env: env})
	tree.Paint(element.NewPainterIn(buffer, element.Rect{Width: w, Height: h}, env))
	return buffer.Lines()
}

func TestBuilderPackageAliases(t *testing.T) {
	t.Run("should_build_a_box_like_the_element_builder", func(t *testing.T) {
		b := builder.NewBuilder(4)
		b.OpenBox(element.BoxStyle{Border: element.BorderOutline{}})
		b.AddText(builder.BuilderTextConfig{Text: "hi"})
		b.Close()

		lines := paintTree(t, b.Root(), 7, 3)
		want := []string{"┌─────┐", "│hi   │", "└─────┘"}
		for y := range want {
			if lines[y] != want[y] {
				t.Fatalf("row %d = %q, want %q", y, lines[y], want[y])
			}
		}
	})

	t.Run("should_share_the_builder_types_with_pkg_element", func(t *testing.T) {
		var _ *element.Builder = builder.NewBuilder(1)
		var _ builder.Builder = element.Builder{}
		var _ builder.BuilderRoot = element.BuilderRoot{}
		var _ builder.BuilderNodeID = element.BuilderNodeID(0)
		var _ builder.BuilderKind = element.BuilderKind(0)
		var _ builder.BuilderNode = element.BuilderNode{}
		var _ builder.BuilderBoxConfig = element.BuilderBoxConfig{}
		var _ builder.BuilderTextConfig = element.BuilderTextConfig{}
		var _ builder.BuilderInputConfig = element.BuilderInputConfig{}
		var _ builder.BuilderImageConfig = element.BuilderImageConfig{}
		var _ builder.BuilderTableConfig = element.BuilderTableConfig{}
		var _ builder.BuilderScrollViewConfig = element.BuilderScrollViewConfig{}
	})

	t.Run("should_dispatch_clicks_through_the_package_builder", func(t *testing.T) {
		clicked := 0
		b := builder.NewBuilder(2)
		id := b.OpenBox(element.BoxStyle{Border: element.BorderOutline{}})
		b.SetBoxHandlers(id, nil, func() { clicked++ }, nil, nil, element.ResizeNone)
		b.AddText(builder.BuilderTextConfig{Text: "x"})
		b.Close()

		// Paint the tree, then click the root node through its handle.
		buffer := renderer.NewBuffer(5, 3)
		env := element.Env{Terminal: element.Size{Width: 5, Height: 3}}
		root := b.Root()
		root.Measure(element.Constraints{MaxWidth: 5, Env: env})
		painter := element.NewPainterIn(buffer, element.Rect{Width: 5, Height: 3}, env)
		root.Paint(painter)
		node := element.Node{Element: root, Rect: element.Rect{Width: 5, Height: 3}, Ink: element.Rect{Width: 5, Height: 3}}
		if !node.Click() || clicked != 1 {
			t.Fatalf("clicks = %d, want 1 through the builder box handler", clicked)
		}
	})
}
