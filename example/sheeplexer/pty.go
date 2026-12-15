package main

import "github.com/bluespada/ranch/example/sheeplexer/pty"

// ptySession is the pty package session used by the panes.
type ptySession = pty.Session

// startPTY starts name with args on a new pty.
func startPTY(name string, args []string, rows, cols int) (*ptySession, error) {
	return pty.Start(name, args, rows, cols)
}
