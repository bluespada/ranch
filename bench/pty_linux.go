//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// ptyProcess is a child process attached to a fresh pseudo terminal. The parent
// talks to it through the master side, which is what a real terminal emulator
// would consume and write to.
type ptyProcess struct {
	master    *os.File
	cmd       *exec.Cmd
	done      chan struct{}
	err       error
	once      sync.Once
	telemetry *telemetryClient
}

type ptyWinsize struct {
	rows, cols    uint16
	width, height uint16
}

func openPTY() (*os.File, *os.File, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	var unlock int32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); errno != 0 {
		_ = master.Close()
		return nil, nil, errno
	}
	var number uint32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCGPTN, uintptr(unsafe.Pointer(&number))); errno != 0 {
		_ = master.Close()
		return nil, nil, errno
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		_ = master.Close()
		return nil, nil, err
	}
	return master, slave, nil
}

func setWinsize(file *os.File, cols, rows int) error {
	ws := ptyWinsize{rows: uint16(max(rows, 1)), cols: uint16(max(cols, 1))}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&ws))); errno != 0 {
		return errno
	}
	return nil
}

func startPTY(exe string, args, env []string, cols, rows int, extraFiles ...*os.File) (*ptyProcess, error) {
	master, slave, err := openPTY()
	if err != nil {
		return nil, err
	}
	if err := setWinsize(master, cols, rows); err != nil {
		_ = master.Close()
		_ = slave.Close()
		return nil, err
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = env
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.ExtraFiles = extraFiles
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		_ = master.Close()
		_ = slave.Close()
		return nil, err
	}
	_ = slave.Close()
	p := &ptyProcess{master: master, cmd: cmd, done: make(chan struct{})}
	go func() {
		p.err = cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

func (p *ptyProcess) Read(data []byte) (int, error) {
	return p.master.Read(data)
}

func (p *ptyProcess) Write(data []byte) (int, error) {
	return p.master.Write(data)
}

func (p *ptyProcess) Resize(cols, rows int) error {
	return setWinsize(p.master, cols, rows)
}

func (p *ptyProcess) PID() int {
	if p.cmd == nil || p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

func (p *ptyProcess) Alive() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func (p *ptyProcess) WaitError() error {
	select {
	case <-p.done:
		return p.err
	default:
		return errors.New("process still running")
	}
}

// SampleStats requests a runtime snapshot from the child. The first request
// waits for the child to start its telemetry responder, so the timeout covers
// process startup as well as the round trip.
func (p *ptyProcess) SampleStats() (childStats, bool) {
	return p.telemetry.Sample()
}

// Close asks the child to quit with Control-C, then kills it if it does not
// leave, so an application that handles Ctrl+C can restore its terminal.
func (p *ptyProcess) Close() {
	if p == nil {
		return
	}
	p.once.Do(func() {
		if p.Alive() {
			_, _ = p.master.Write([]byte{0x03})
			select {
			case <-p.done:
			case <-time.After(500 * time.Millisecond):
				if p.cmd.Process != nil {
					_ = p.cmd.Process.Kill()
				}
				<-p.done
			}
		}
		_ = p.master.Close()
		if p.telemetry != nil {
			p.telemetry.Close()
		}
	})
}
