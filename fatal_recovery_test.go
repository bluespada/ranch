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
	key     func(Key) bool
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

func (c *fatalComponent) OnKey(key Key) bool {
	if c.key != nil {
		return c.key(key)
	}
	return false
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
	runtime := fatalRuntime("")
	component := &fatalComponent{}
	var quitAfter time.Duration
	switch scenario {
	case "render-panic":
		component.render = func() Element { panic("render boom") }
	case "scope-panic":
		component.render = func() Element {
			return Widget(func() Element { panic("scope boom") })
		}
	case "paint-panic":
		component.render = func() Element { return panicPaintElement{} }
	case "key-panic":
		// Drive the panic through the engine's real input path: an "a" key on
		// stdin reaches the component's OnKey on the loop goroutine, where
		// the engine recovers it into a PanicError.
		component.key = func(Key) bool { panic("key boom") }
		component.render = func() Element { return Text{Child: "x"} }
		runtime = func() *Runtime {
			r, err := New(Options{MaxFPS: 60, In: strings.NewReader("a"), Out: io.Discard})
			if err != nil {
				panic(err)
			}
			return r
		}()
		quitAfter = 200 * time.Millisecond
	case "mount-panic":
		component.mount = func() { panic("mount boom") }
	case "unmount-panic":
		component.render = func() Element { return Text{Child: "x"} }
		component.unmount = func() { panic("unmount boom") }
		quitAfter = 50 * time.Millisecond
	case "store-panic":
		store := NewStore(0)
		component.render = func() Element { return Text{Child: "x"} }
		component.mount = func() {
			store.Update(func(v *int) { panic("update boom") })
		}
		quitAfter = 200 * time.Millisecond
	case "hook-race":
		store := NewStore(1)
		component.render = func() Element {
			_ = Use(store, func(v *int) int { return *v })
			return Text{Child: "x"}
		}
		component.mount = func() {
			go func() {
				deadline := time.Now().Add(300 * time.Millisecond)
				for time.Now().Before(deadline) {
					_ = Use(store, func(v *int) int { return *v })
					runtime.Wake()
				}
				runtime.Quit()
			}()
		}
		quitAfter = 500 * time.Millisecond
	case "frame-session-churn":
		store := NewStore(1)
		done := make(chan struct{})
		go func() {
			for {
				select {
				case <-done:
					return
				default:
					s := beginFrame(Env{})
					_ = s
					endFrame()
				}
			}
		}()
		deadline := time.Now().Add(300 * time.Millisecond)
		for time.Now().Before(deadline) {
			_ = Use(store, func(v *int) int { return *v })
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
		_, _ = os.Stderr.WriteString("Render error: " + err.Error() + "\n")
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
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	result := fatalResult{scenario: scenario, output: out.String()}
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

var panicScenarios = map[string]bool{
	"render-panic":  true,
	"scope-panic":   true,
	"paint-panic":   true,
	"key-panic":     true,
	"mount-panic":   true,
	"unmount-panic": true,
	"store-panic":   true,
}

func TestFatalSweep(t *testing.T) {
	scenarios := []string{
		"render-panic",
		"scope-panic",
		"paint-panic",
		"key-panic",
		"mount-panic",
		"unmount-panic",
		"store-panic",
		"hook-race",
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

// virtualDebugTerminal pretends to be a terminal so Debug writes its report.
type virtualDebugTerminal struct {
	buf  strings.Builder
	w, h int
}

func (v *virtualDebugTerminal) Write(p []byte) (int, error) { return v.buf.Write(p) }
func (v *virtualDebugTerminal) TerminalSize() (int, int)    { return v.w, v.h }

func TestDebugReportInlineAfterRestore(t *testing.T) {
	term := &virtualDebugTerminal{w: 20, h: 5}
	runtime, err := New(Options{In: strings.NewReader(""), Out: term, Debug: true})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	done := make(chan error, 1)
	go func() {
		done <- runtime.Render(&fatalComponent{render: func() Element { panic("debug boom") }})
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrPanic) {
			t.Fatalf("Render() error = %v, want ErrPanic", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Render blocked with a virtual terminal")
	}
	out := term.buf.String()
	if !strings.Contains(out, "debug boom") {
		t.Fatalf("Debug output = %q, want the panic message inline after restore", out)
	}
	if strings.Contains(out, "ERROR") && !strings.Contains(out, "debug boom") {
		t.Fatalf("Debug output = %q, want the report inline", out)
	}
}

func TestDebugReportSkipsNonTerminalOutput(t *testing.T) {
	runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard, Debug: true})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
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

func TestPanicErrorWrapping(t *testing.T) {
	sentinel := errors.New("sentinel")
	pe := &PanicError{Value: sentinel}
	if !errors.Is(pe, ErrPanic) {
		t.Fatal("PanicError does not wrap ErrPanic")
	}
	if !errors.Is(pe, sentinel) {
		t.Fatal("PanicError does not wrap an error panic value")
	}
	strPE := &PanicError{Value: "plain"}
	if !errors.Is(strPE, ErrPanic) {
		t.Fatal("string PanicError does not wrap ErrPanic")
	}
	if !strings.Contains(strPE.Error(), "plain") {
		t.Fatalf("Error() = %q, want the panic value included", strPE.Error())
	}
	_ = sync.Once{} // keep sync imported for the race scenarios above
}

func tailLines(text string, count int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return strings.Join(lines, "\n")
}
