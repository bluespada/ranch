//go:build windows

package sheep

// mapRegion falls back to Go heap memory where anonymous mappings are not
// available. The allocator contract is unchanged; only the off-heap guarantee
// is platform-specific.
func mapRegion(size int) ([]byte, error) {
	return make([]byte, size), nil
}

func unmapRegion([]byte) error {
	return nil
}
