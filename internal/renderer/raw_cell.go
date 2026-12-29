package renderer

import (
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/bluespada/ranch/internal/sheep"
	"github.com/bluespada/ranch/pkg/style"
)

// rawCell is the pointer-free cell stored in the off-heap frame grid. Links are
// interned to uint32 ids so the grid contains no Go pointers and the garbage
// collector never scans it.
//
// The fields are laid out as three complete 64-bit words so the SIMD kernels
// can compare whole cells as bytes. The blank field makes the tail padding
// explicit and always zero, so a byte comparison sees the same equality as the
// field comparison.
type rawCell struct {
	Rune  rune
	Fg    style.Color
	Bg    style.Color
	Link  uint32
	Attrs style.Attrs
	Wide  bool
	_     [5]byte
}

var blankRaw = rawCell{Rune: ' '}

// asTriples views a cell slice as the three-word cells the sheep kernels read.
// rawCell is exactly 24 bytes with no implicit padding, checked by
// TestRawCellLayoutIsThreeZeroPaddedWords.
func asTriples(cells []rawCell) []sheep.Triple {
	if len(cells) == 0 {
		return nil
	}
	return unsafe.Slice((*sheep.Triple)(unsafe.Pointer(&cells[0])), len(cells))
}

func rawTriple(c rawCell) sheep.Triple {
	return *(*sheep.Triple)(unsafe.Pointer(&c))
}

var blankTriple = rawTriple(blankRaw)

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

// ResetLinks drops every interned link so a new engine run starts with an empty
// table. Callers must not reset while another buffer can still store a link id.
func ResetLinks() {
	linkMu.Lock()
	defer linkMu.Unlock()
	linkIDs.Clear()
	linkTexts.Clear()
	nextLink.Store(0)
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
	var link uint32
	if st.Link != "" {
		link = internLink(st.Link)
	}
	return rawCell{
		Rune:  r,
		Fg:    st.Fg,
		Bg:    st.Bg,
		Attrs: st.Attrs,
		Link:  link,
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
