//go:build !amd64 || purego

package sheep

// The scalar fallbacks in simd.go are used on every other platform and when
// the purego build tag disables assembly.
