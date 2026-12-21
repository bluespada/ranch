//go:build !windows

package sheep

import "syscall"

// mapRegion returns a fresh anonymous region outside the Go heap. The bytes
// contain no Go pointers and are not visible to the garbage collector.
func mapRegion(size int) ([]byte, error) {
	return syscall.Mmap(-1, 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_PRIVATE|syscall.MAP_ANON)
}

func unmapRegion(mem []byte) error {
	return syscall.Munmap(mem)
}
