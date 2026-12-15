package element

// LayoutCache reuses wrapped text across Measure and Paint. One cache belongs
// to one runtime and is not safe for concurrent use. It keeps a bounded number
// of entries so an application that renders changing text does not grow it
// without limit.
type LayoutCache struct {
	wraps map[wrapKey]wrappedText
}

const maxLayoutEntries = 4096

type wrapKey struct {
	text  string
	width int
}

type wrappedText struct {
	lines []string
	width int
}

// NewLayoutCache returns an empty layout cache.
func NewLayoutCache() *LayoutCache {
	return &LayoutCache{wraps: make(map[wrapKey]wrappedText)}
}

// WithLayoutCache returns env with cache attached. A nil cache gets a fresh one,
// so callers that build an Env by hand keep working.
func WithLayoutCache(env Env, cache *LayoutCache) Env {
	if cache == nil {
		cache = NewLayoutCache()
	}
	env.layout = cache
	return env
}

// wrapLayout reports the wrapped lines of text at width. A nil cache falls back
// to WrapText, which keeps direct calls to Text.Measure working outside the
// engine.
func wrapLayout(cache *LayoutCache, text string, width int) wrappedText {
	if cache == nil {
		return computeWrap(text, width)
	}
	key := wrapKey{text: text, width: width}
	if entry, ok := cache.wraps[key]; ok {
		return entry
	}
	if len(cache.wraps) >= maxLayoutEntries {
		clear(cache.wraps)
	}
	entry := computeWrap(text, width)
	cache.wraps[key] = entry
	return entry
}

func computeWrap(text string, width int) wrappedText {
	lines := WrapText(text, width)
	entry := wrappedText{lines: lines}
	for _, line := range lines {
		if lineWidth := StringWidth(line); lineWidth > entry.width {
			entry.width = lineWidth
		}
	}
	return entry
}
