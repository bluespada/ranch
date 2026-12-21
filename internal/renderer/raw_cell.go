package renderer

import (
	"sync"
	"sync/atomic"

	"github.com/bluespada/ranch/pkg/style"
)

// rawCell is the pointer-free cell stored in the off-heap frame grid. Links are
// interned to uint32 ids so the grid contains no Go pointers and the garbage
// collector never scans it.
type rawCell struct {
	Rune  rune
	Fg    style.Color
	Bg    style.Color
	Attrs style.Attrs
	Link  uint32
	Wide  bool
}

var blankRaw = rawCell{Rune: ' '}

var (
	linkIDs   sync.Map
	linkTexts sync.Map
	linkMu    sync.Mutex
	nextLink  atomic.Uint32
)

func internLink(link string) uint32 {
	if link == "" {
		return 0
	}
	if id, ok := linkIDs.Load(link); ok {
		return id.(uint32)
	}
	linkMu.Lock()
	defer linkMu.Unlock()
	if id, ok := linkIDs.Load(link); ok {
		return id.(uint32)
	}
	id := nextLink.Add(1)
	linkIDs.Store(link, id)
	linkTexts.Store(id, link)
	return id
}

func linkText(id uint32) string {
	if id == 0 {
		return ""
	}
	if text, ok := linkTexts.Load(id); ok {
		return text.(string)
	}
	return ""
}

func rawFrom(r rune, st style.Style, wide bool) rawCell {
	return rawCell{
		Rune:  r,
		Fg:    st.Fg,
		Bg:    st.Bg,
		Attrs: st.Attrs,
		Link:  internLink(st.Link),
		Wide:  wide,
	}
}

func (rc rawCell) style() style.Style {
	st := style.Style{Fg: rc.Fg, Bg: rc.Bg, Attrs: rc.Attrs}
	if rc.Link != 0 {
		st.Link = linkText(rc.Link)
	}
	return st
}

func (rc rawCell) cell() Cell {
	return Cell{Rune: rc.Rune, Style: rc.style(), Wide: rc.Wide}
}
