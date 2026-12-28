package ranch_test

import (
	"fmt"
	"io"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bluespada/ranch"
)

// cpuTime reports this process's CPU time, user plus system.
func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		t.Fatalf("Getrusage() error = %v", err)
	}
	return time.Duration(ru.Utime.Sec+ru.Stime.Sec)*time.Second +
		time.Duration(ru.Utime.Usec+ru.Stime.Usec)*time.Microsecond
}

// discardTerminal reports itself as a terminal and throws every byte away, so
// the measurement is the frame work and not the test's own recorder building a
// string over tens of megabytes.
type discardTerminal struct{ width, height int }

func (d *discardTerminal) TerminalSize() (int, int)    { return d.width, d.height }
func (d *discardTerminal) Write(p []byte) (int, error) { return len(p), nil }

type largeInlineListApp struct {
	rows *ranch.Store[[]string]
}

func (a largeInlineListApp) Render() ranch.Element {
	rows := ranch.Use(a.rows, func(v *[]string) []string { return *v })
	return ranch.ListView{
		Count: len(rows),
		Row: func(i int) ranch.Element {
			return ranch.Text{Child: rows[i]}
		},
	}
}

// TestMeasureInlineTranscriptCPU renders a 45K row inline transcript and reports
// process CPU against wall time, so a waiting pool that spins shows up as
// cpu/wall well above 1.
func TestMeasureInlineTranscriptCPU(t *testing.T) {
	if testing.Short() {
		t.Skip("45K row transcript measurement")
	}
	const count = 45000
	rows := make([]string, count)
	for i := range rows {
		rows[i] = fmt.Sprintf("row %05d transcript line text %s", i, strings.Repeat("x", 40))
	}
	store := ranch.NewStore(rows)
	term := &discardTerminal{width: 120, height: 40}
	in, _ := io.Pipe()
	rt, err := ranch.New(ranch.Options{In: in, Out: term, ScreenMode: ranch.InlineRenderer, DisableMouse: true})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	cpu0 := cpuTime(t)
	start := time.Now()
	go func() { done <- rt.Render(largeInlineListApp{rows: store}) }()
	waitFrames(t, rt, 0)
	frameWall := time.Since(start)
	frameCPU := cpuTime(t) - cpu0
	t.Logf("GOMAXPROCS = %d, rows = %d", runtime.GOMAXPROCS(0), count)
	t.Logf("first frame 45K: wall=%v cpu=%v cpu/wall=%.2f", frameWall, frameCPU, float64(frameCPU)/float64(frameWall))

	// Change one row near the tail and let the frame redraw.
	cpu1 := cpuTime(t)
	start = time.Now()
	changed := append([]string(nil), rows...)
	changed[count-1] = "row 44999 changed"
	store.Set(changed)
	rt.Wake()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) && rt.Frames() < 2 {
		time.Sleep(time.Millisecond)
	}
	redrawWall := time.Since(start)
	redrawCPU := cpuTime(t) - cpu1
	t.Logf("redraw one row: wall=%v cpu=%v cpu/wall=%.2f frames=%d", redrawWall, redrawCPU, float64(redrawCPU)/float64(redrawWall), rt.Frames())

	rt.Quit()
	if err := <-done; err != nil {
		t.Fatalf("Render() error = %v", err)
	}
}
