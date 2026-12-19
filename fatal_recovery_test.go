package ranch

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bluespada/ranch/pkg/element"
)

const fatalScenarioEnv = "RANCH_FATAL_SCENARIO"

// TestFatalProbe is the subprocess entry point. TestFatalSweep runs it once per
// scenario so a crash is an exit status instead of a dead test binary.
func TestFatalProbe(t *testing.T) {
	scenario := os.Getenv(fatalScenarioEnv)
	if scenario == "" {
		t.Skip("subprocess probe, run through TestFatalSweep")
	}
	runFatalScenario(scenario)
}

type fatalComponent struct {
	render  func() Element
	mount   func()
	unmount func()
	press   func(Key)
	apply   func()
}

func (c *fatalComponent) ApplyStateUpdates() {
	if c.apply != nil {
		c.apply()
	}
}

func (c *fatalComponent) Render() Element {
	if c.render != nil {
		return c.render()
	}
	return Text{Child: "ok"}
}

func (c *fatalComponent) OnMount() {
	if c.mount != nil {
		c.mount()
	}
}

func (c *fatalComponent) OnUnmount() {
	if c.unmount != nil {
		c.unmount()
	}
}

func (c *fatalComponent) OnKeyPress(key Key) {
	if c.press != nil {
		c.press(key)
	}
}

type panicPaintElement struct{}

func (panicPaintElement) Measure(element.Constraints) element.Size {
	return element.Size{Width: 4, Height: 1}
}

func (panicPaintElement) Paint(*Painter) { panic("paint boom") }

func fatalRuntime(in string) *Runtime {
	runtime, err := New(Options{MaxFPS: 60, In: strings.NewReader(in), Out: io.Discard})
	if err != nil {
		panic(err)
	}
	return runtime
}

func runFatalScenario(scenario string) {
	in := ""
	if scenario == "key-panic" {
		in = "a"
	}
	runtime := fatalRuntime(in)
	component := &fatalComponent{}
	var quitAfter time.Duration
	switch scenario {
	case "render-panic":
		component.render = func() Element {
			panic("render boom")
		}
	case "scope-panic":
		scope := NewScope(func() Element { panic("scope boom") })
		component.render = func() Element { return scope }
	case "paint-panic":
		component.render = func() Element { return panicPaintElement{} }
	case "state-panic":
		state := &State{}
		state.BindWake(runtime.Wake)
		component.render = func() Element { return Text{Child: "x"} }
		component.apply = state.Apply
		component.mount = func() { state.Update(func() { panic("update boom") }) }
		quitAfter = 200 * time.Millisecond
	case "key-panic":
		component.press = func(Key) { panic("key boom") }
		component.render = func() Element { return Text{Child: "x"} }
		quitAfter = 200 * time.Millisecond
	case "mount-panic":
		component.mount = func() { panic("mount boom") }
	case "unmount-panic":
		component.render = func() Element { return Text{Child: "x"} }
		component.unmount = func() { panic("unmount boom") }
		quitAfter = 50 * time.Millisecond
	case "use-state-nil":
		var nilPtr *int
		UseState(nilPtr)
		return
	case "hook-race":
		field := &Field[int]{}
		field.Init(1)
		component.render = func() Element {
			UseField(field)
			return Text{Child: "x"}
		}
		var once sync.Once
		component.mount = func() {
			once.Do(func() {
				go func() {
					deadline := time.Now().Add(300 * time.Millisecond)
					for time.Now().Before(deadline) {
						UseField(field)
						runtime.Wake()
					}
					runtime.Quit()
				}()
			})
		}
		quitAfter = 500 * time.Millisecond
	case "hook-race-frame":
		// Deterministic overlap: the frame is open while the worker reads a hook.
		field := &Field[int]{}
		field.Init(1)
		entered := make(chan struct{})
		release := make(chan struct{})
		component.render = func() Element {
			UseField(field)
			select {
			case entered <- struct{}{}:
			default:
			}
			<-release
			return Text{Child: "x"}
		}
		go func() {
			<-entered
			for i := 0; i < 1000; i++ {
				UseField(field)
			}
			close(release)
			runtime.Quit()
			runtime.Wake()
		}()
		quitAfter = 2 * time.Second
	case "frame-session-churn":
		// Raw churn on the frame session between a render goroutine and a worker.
		field := &Field[int]{}
		field.Init(1)
		done := make(chan struct{})
		go func() {
			for {
				select {
				case <-done:
					return
				default:
					session := beginFrame(Env{})
					_ = session
					endFrame()
				}
			}
		}()
		deadline := time.Now().Add(300 * time.Millisecond)
		for time.Now().Before(deadline) {
			UseField(field)
		}
		close(done)
		return
	default:
		panic("unknown fatal scenario " + scenario)
	}
	if quitAfter > 0 {
		go func() {
			time.Sleep(quitAfter)
			runtime.Quit()
			runtime.Wake()
		}()
	}
	if err := runtime.Render(component); err != nil {
		os.Stderr.WriteString("Render error: " + err.Error() + "\n")
	}
}

type fatalResult struct {
	scenario string
	exitCode int
	output   string
	timedOut bool
}

func probeFatalScenario(t *testing.T, scenario string) fatalResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=TestFatalProbe", "-test.v=false")
	cmd.Env = append(os.Environ(), fatalScenarioEnv+"="+scenario)
	out, err := cmd.CombinedOutput()
	result := fatalResult{scenario: scenario, output: string(out)}
	if ctx.Err() != nil {
		result.timedOut = true
		result.exitCode = -1
		return result
	}
	if err == nil {
		return result
	}
	if exit, ok := err.(*exec.ExitError); ok {
		result.exitCode = exit.ExitCode()
	}
	return result
}

// panicScenarios panic in application code and must come back as a recovered
// panic error. The remaining scenarios exercise hook misuse that must not crash.
var panicScenarios = map[string]bool{
	"render-panic":  true,
	"scope-panic":   true,
	"paint-panic":   true,
	"state-panic":   true,
	"key-panic":     true,
	"mount-panic":   true,
	"unmount-panic": true,
}

func TestFatalSweep(t *testing.T) {
	scenarios := []string{
		"render-panic",
		"scope-panic",
		"paint-panic",
		"state-panic",
		"key-panic",
		"mount-panic",
		"unmount-panic",
		"use-state-nil",
		"hook-race",
		"hook-race-frame",
		"frame-session-churn",
	}
	for _, scenario := range scenarios {
		result := probeFatalScenario(t, scenario)
		if result.timedOut {
			t.Errorf("%s: timed out", scenario)
			continue
		}
		if result.exitCode != 0 {
			t.Errorf("%s: exit=%d, want 0\n%s", scenario, result.exitCode, tailLines(result.output, 20))
			continue
		}
		if panicScenarios[scenario] && !strings.Contains(result.output, "ranch: recovered panic:") {
			t.Errorf("%s: no recovered panic error in output\n%s", scenario, tailLines(result.output, 10))
		}
	}
}

func TestDebugReportSkipsNonTerminalOutput(t *testing.T) {
	// io.Discard is not a terminal, so Debug writes no report and Render
	// returns the panic error at once.
	runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard, Debug: true})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	done := make(chan error, 1)
	go func() {
		done <- runtime.Render(&fatalComponent{render: func() Element { panic("boom") }})
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrPanic) {
			t.Fatalf("Render() error = %v, want ErrPanic", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Render blocked without a terminal")
	}
}

func TestRenderPanicReturnsError(t *testing.T) {
	runtime := fatalRuntime("")
	err := runtime.Render(&fatalComponent{render: func() Element { panic("boom") }})
	if !errors.Is(err, ErrPanic) {
		t.Fatalf("Render() error = %v, want ErrPanic", err)
	}
	var panicErr *PanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("Render() error = %T, want *PanicError", err)
	}
	if panicErr.Value != "boom" {
		t.Fatalf("PanicError.Value = %v, want boom", panicErr.Value)
	}
	if len(panicErr.Stack) == 0 {
		t.Fatal("PanicError.Stack is empty")
	}
	if currentSession() != nil {
		t.Fatal("frame session left active after a recovered panic")
	}
}

func tailLines(text string, count int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return strings.Join(lines, "\n")
}
