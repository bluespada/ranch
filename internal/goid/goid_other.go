//go:build !amd64 && !arm64

package goid

// Current falls back to one constant on architectures without an assembly
// identity, so every caller shares one shard there.
func Current() uintptr { return 0 }
