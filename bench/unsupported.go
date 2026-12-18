//go:build !linux

// Command bench requires the Linux PTY and /proc interfaces used by its harness.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "bench: requires a supported Unix platform (Linux); this build has no PTY harness")
	os.Exit(2)
}
