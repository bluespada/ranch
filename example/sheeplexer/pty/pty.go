// Package pty starts a child process on a pseudo terminal using only the
// standard library.
package pty

import (
	"errors"
	"os"
	"os/exec"
	"sync"
)

// Session runs one child process on a pty.
type Session struct {
	master *os.File
	cmd    *exec.Cmd
	once   sync.Once
}

// Start starts name with args on a new pty sized rows by cols.
func Start(name string, args []string, rows, cols int) (*Session, error) {
	master, slave, err := openPTY()
	if err != nil {
		return nil, err
	}
	if err := resizefd(master, rows, cols); err != nil {
		master.Close()
		slave.Close()
		return nil, err
	}
	cmd := exec.Command(name, args...)
	cmd.Env = os.Environ()
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = sysProcAttr()
	if err := cmd.Start(); err != nil {
		master.Close()
		slave.Close()
		return nil, err
	}
	slave.Close()
	return &Session{master: master, cmd: cmd}, nil
}

// Read reads pty output.
func (s *Session) Read(data []byte) (int, error) {
	return s.master.Read(data)
}

// Write sends input to the child.
func (s *Session) Write(data []byte) error {
	_, err := s.master.Write(data)
	return err
}

// Resize updates the pty window size.
func (s *Session) Resize(rows, cols int) error {
	return resizefd(s.master, rows, cols)
}

// Close ends the child and closes the master.
func (s *Session) Close() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		if s.cmd != nil && s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
			_ = s.cmd.Wait()
		}
		if s.master != nil {
			_ = s.master.Close()
		}
	})
}

var errUnsupported = errors.New("pty: unsupported platform")
