package element

// ScrollExtentSource reports the scroll content extent and viewport of a scroll
// wrapper, so pointer commands work with any scroll view implementation.
type ScrollExtentSource interface {
	// ScrollExtent reports the content extent and viewport along the scroll axis.
	ScrollExtent(size Size, env Env) (int, int)
}
