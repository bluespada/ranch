//go:build !unix

package engine

import "os"

// watchResize is a no-op where the platform has no resize signal, so the loop
// keeps the size it read at startup.
func watchResize(ch chan<- os.Signal) {}

// watchResizeStop is a no-op where the platform has no resize signal.
func watchResizeStop(ch chan<- os.Signal) {}
