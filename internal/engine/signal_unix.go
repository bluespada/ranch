//go:build unix

package engine

import (
	"os"
	"os/signal"
	"syscall"
)

// watchResize reports terminal size changes on ch.
func watchResize(ch chan<- os.Signal) {
	signal.Notify(ch, syscall.SIGWINCH)
}

// watchResizeStop stops reporting size changes.
func watchResizeStop(ch chan<- os.Signal) {
	signal.Stop(ch)
}
