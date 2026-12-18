//go:build linux

package main

import (
	"strings"
	"sync"
	"time"
)

// liveScreen decodes a child's PTY output while a scenario drives it.
type liveScreen struct {
	mu      sync.Mutex
	emu     *emulator
	changed chan struct{}
	bytes   int64
	version uint64
	panics  bool
	tail    string
	closed  bool
}

func newLiveScreen(cols, rows int, proc *ptyProcess) *liveScreen {
	l := &liveScreen{emu: newEmulator(cols, rows), changed: make(chan struct{})}
	go l.read(proc)
	return l
}

func (l *liveScreen) read(proc *ptyProcess) {
	buf := make([]byte, 32*1024)
	for {
		n, err := proc.Read(buf)
		if n > 0 {
			l.mu.Lock()
			l.bytes += int64(n)
			l.scanPanic(buf[:n])
			l.emu.write(buf[:n])
			l.version++
			close(l.changed)
			l.changed = make(chan struct{})
			l.mu.Unlock()
		}
		if err != nil {
			l.mu.Lock()
			l.closed = true
			close(l.changed)
			l.changed = make(chan struct{})
			l.mu.Unlock()
			return
		}
	}
}

func (l *liveScreen) scanPanic(chunk []byte) {
	text := l.tail + string(chunk)
	for _, pattern := range []string{"panic:", "fatal error:", "runtime error:", "SIGSEGV"} {
		if strings.Contains(text, pattern) {
			l.panics = true
		}
	}
	if len(text) > 64 {
		text = text[len(text)-64:]
	}
	l.tail = text
}

func (l *liveScreen) notifyLocked() {
	close(l.changed)
	l.changed = make(chan struct{})
}

func (l *liveScreen) snapshot() (emuSnapshot, int64, int, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.emu.snapshot(), l.bytes, l.emu.clears, l.panics
}

func (l *liveScreen) bytesNow() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.bytes
}

func (l *liveScreen) resize(cols, rows int) {
	l.mu.Lock()
	l.emu.resize(cols, rows)
	l.notifyLocked()
	l.mu.Unlock()
}

// waitFor blocks until pred accepts a snapshot or the timeout passes.
func (l *liveScreen) waitFor(timeout time.Duration, pred func(emuSnapshot) bool) (emuSnapshot, bool) {
	deadline := time.Now().Add(timeout)
	for {
		l.mu.Lock()
		snap := l.emu.snapshot()
		ok := pred(snap)
		wait := l.changed
		l.mu.Unlock()
		if ok {
			return snap, true
		}
		if remaining := time.Until(deadline); remaining <= 0 {
			return snap, false
		} else {
			timer := time.NewTimer(min(remaining, 25*time.Millisecond))
			select {
			case <-wait:
				timer.Stop()
			case <-timer.C:
			}
		}
	}
}

// waitChange waits for the screen version to move past version, or the timeout.
func (l *liveScreen) waitChange(version uint64, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		l.mu.Lock()
		changed := l.version != version
		wait := l.changed
		l.mu.Unlock()
		if changed {
			return true
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return false
		}
		timer := time.NewTimer(min(remaining, 25*time.Millisecond))
		select {
		case <-wait:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// waitQuiet waits until no PTY output has arrived for quiet, so a frame is not
// half-read when its bytes are counted or its screen is compared.
func (l *liveScreen) waitQuiet(quiet, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	l.mu.Lock()
	lastBytes := l.bytes
	quietSince := time.Now()
	l.mu.Unlock()
	for {
		time.Sleep(min(quiet/4+time.Millisecond, 10*time.Millisecond))
		l.mu.Lock()
		current := l.bytes
		closed := l.closed
		l.mu.Unlock()
		if current != lastBytes {
			lastBytes = current
			quietSince = time.Now()
		}
		if time.Since(quietSince) >= quiet {
			l.mu.Lock()
			l.emu.flushPending()
			l.mu.Unlock()
			return true
		}
		if closed || time.Now().After(deadline) {
			return false
		}
	}
}
