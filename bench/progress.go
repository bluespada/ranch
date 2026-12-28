//go:build linux

package main

import (
	"fmt"
	"os"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/bluespada/ranch"
)

type progressState struct {
	Name  string
	Index int
	Total int
}

type progressApp struct {
	store *ranch.Store[progressState]
	start func()
}

// OnMount starts the scenario worker on the running ranch runtime, so a panic
// in the worker stops the spinner loop and returns a PanicError from Render.
func (a progressApp) OnMount() {
	a.start()
}

func (a progressApp) Render() ranch.Element {
	state := ranch.Use(a.store, func(s *progressState) progressState { return *s })
	label := fmt.Sprintf("running %s (%d/%d)", state.Name, state.Index+1, state.Total)
	return ranch.Box{
		Style: ranch.BoxStyle{
			Flex:    ranch.StyleFlexRow,
			Gap:     1,
			Padding: ranch.Padding{Left: 1, Right: 1},
		},
		Children: []ranch.Element{
			ranch.Animate{
				Children:   spinnerFrames,
				DurationMs: 800,
				Transition: ranch.TransitionTween,
			},
			ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: label},
		},
	}
}

var spinnerFrames = buildSpinnerFrames()

func buildSpinnerFrames() []ranch.Element {
	color := ranch.ColorBrightCyan
	if os.Getenv("NO_COLOR") != "" {
		color = ranch.ColorDefault
	}
	runes := []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
	frames := make([]ranch.Element, len(runes))
	for i, r := range runes {
		frames[i] = ranch.Text{
			Style: ranch.TextStyle{Bold: true, Color: color},
			Child: string(r),
		}
	}
	return frames
}

// runScenarios runs each scenario through run and returns the reports in order.
// On a terminal it shows a progress spinner on stderr and runs the scenarios on
// a ranch.Go worker; otherwise it runs them directly with no progress output.
func runScenarios(scenarios []string, run func(string) *report) []*report {
	if len(scenarios) == 0 || !stderrIsTerminal() {
		reports := make([]*report, 0, len(scenarios))
		for _, name := range scenarios {
			reports = append(reports, run(name))
		}
		return reports
	}
	render, err := ranch.New(ranch.Options{
		ScreenMode:   ranch.InlineRenderer,
		MaxFPS:       30,
		ClearOnExit:  true,
		DisableMouse: true,
		DisableHover: true,
		Out:          os.Stderr,
		In:           os.Stdin,
	})
	if err != nil {
		reports := make([]*report, 0, len(scenarios))
		for _, name := range scenarios {
			reports = append(reports, run(name))
		}
		return reports
	}
	defer func() { _ = render.Close() }()

	store := ranch.NewStore(progressState{Name: scenarios[0], Total: len(scenarios)})
	reports := make([]*report, 0, len(scenarios))
	done := make(chan struct{})
	var started atomic.Bool
	start := func() {
		started.Store(true)
		ranch.Go(func() {
			defer close(done)
			for i, name := range scenarios {
				store.Update(func(s *progressState) {
					s.Name = name
					s.Index = i
				})
				reports = append(reports, run(name))
			}
			ranch.Quit()
		})
	}
	if err := render.Render(progressApp{store: store, start: start}); err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
	}
	if !started.Load() {
		for _, name := range scenarios {
			reports = append(reports, run(name))
		}
		return reports
	}
	<-done
	return reports
}

func stderrIsTerminal() bool {
	return isTerminal(os.Stderr.Fd())
}

func isTerminal(fd uintptr) bool {
	var termios syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCGETS, uintptr(unsafe.Pointer(&termios)))
	return errno == 0
}

// terminalWidth reports the terminal column count behind fd, or zero when fd
// is not a terminal.
func terminalWidth(fd uintptr) int {
	var ws ptyWinsize
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws)))
	if errno != 0 {
		return 0
	}
	return int(ws.cols)
}
