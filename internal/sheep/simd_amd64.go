//go:build amd64 && !purego

package sheep

import (
	"unsafe"

	"golang.org/x/sys/cpu"
)

//go:noescape
func boundsBlocksAVX2(a, b unsafe.Pointer, blocks int) (first, last int)

//go:noescape
func extentBlocksAVX2(cells unsafe.Pointer, blocks int, v0, v1, v2 uint64) (extent int)

//go:noescape
func fillBlocksAVX2(dst unsafe.Pointer, blocks int, v0, v1, v2 uint64)

//go:noescape
func maskBlocksAVX2(cells unsafe.Pointer, blocks int, v0, v1, v2 uint64) (mask uint64)

//go:noescape
func diffBlocksAVX2(cells unsafe.Pointer, blocks int, v0, v1, v2 uint64) int

func init() {
	if !cpu.X86.HasAVX2 {
		return
	}
	boundsBlocks = boundsBlocksAVX2
	extentBlocks = extentBlocksAVX2
	fillBlocks = fillBlocksAVX2
	maskBlocks = maskBlocksAVX2
	diffBlocks = diffBlocksAVX2
}
