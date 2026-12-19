// Package builder re-exports the flat-tree Builder from pkg/element.
package builder

import "github.com/bluespada/ranch/pkg/element"

type (
	// Builder builds a reusable flat tree that paints as an Element.
	Builder = element.Builder
	// BuilderRoot is the Element handle for one flat Builder node.
	BuilderRoot = element.BuilderRoot
	// BuilderNodeID identifies one node in a Builder.
	BuilderNodeID = element.BuilderNodeID
	// BuilderKind is the built-in element a flat Builder node draws.
	BuilderKind = element.BuilderKind
	// BuilderNode is one node of a Builder.
	BuilderNode = element.BuilderNode
	// BuilderBoxConfig is the reusable state of a built-in Box node.
	BuilderBoxConfig = element.BuilderBoxConfig
	// BuilderTextConfig is the reusable state of a built-in Text node.
	BuilderTextConfig = element.BuilderTextConfig
	// BuilderInputConfig is the reusable state of a built-in Input node.
	BuilderInputConfig = element.BuilderInputConfig
	// BuilderImageConfig is the reusable state of a built-in Image node.
	BuilderImageConfig = element.BuilderImageConfig
	// BuilderTableConfig is the reusable state of a built-in Table node.
	BuilderTableConfig = element.BuilderTableConfig
	// BuilderScrollViewConfig is the reusable state of a built-in ScrollView node.
	BuilderScrollViewConfig = element.BuilderScrollViewConfig
)

// NewBuilder returns an empty reusable flat-tree builder with room for capacity nodes.
func NewBuilder(capacity int) *Builder {
	return element.NewBuilder(capacity)
}
