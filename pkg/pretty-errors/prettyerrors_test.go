package prettyerrors

import (
	"bytes"
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

const testPanicStack = `goroutine 21 [running]:
runtime/debug.Stack()
	/usr/lib/go/src/runtime/debug/stack.go:26 +0x5e
github.com/bluespada/ranch/internal/engine.recoverPanic({0x91d2a8, 0x9ac500})
	/home/dev/ranch/internal/engine/panic.go:52 +0x25
github.com/bluespada/ranch/internal/engine.(*Engine).Run.func1()
	/home/dev/ranch/internal/engine/engine.go:437 +0x38
panic({0x91d2a8?, 0x9ac500?})
	/usr/lib/go/src/runtime/panic.go:859 +0x125
main.triggerFatalError()
	/home/dev/sit/main.go:42 +0x12
main.main.func1()
	/home/dev/sit/main.go:58 +0x10
`

func TestParseStackShouldStartAtThePanickingFunction(t *testing.T) {
	frames := ParseStack([]byte(testPanicStack))
	if len(frames) != 2 {
		t.Fatalf("frames = %d, want 2: %+v", len(frames), frames)
	}
	if frames[0].Function != "main.triggerFatalError()" {
		t.Fatalf("first frame = %q, want main.triggerFatalError()", frames[0].Function)
	}
	if frames[0].File != "/home/dev/sit/main.go" || frames[0].Line != 42 {
		t.Fatalf("first frame location = %s:%d, want /home/dev/sit/main.go:42", frames[0].File, frames[0].Line)
	}
	if frames[1].Function != "main.main.func1()" {
		t.Fatalf("second frame = %q, want main.main.func1()", frames[1].Function)
	}
}

func TestFromPanicShouldReadTheSourceAroundThePanicLine(t *testing.T) {
	_, file, line, _ := runtime.Caller(0)
	target := line + 12
	stack := fmt.Sprintf("goroutine 1 [running]:\nruntime.gopanic({0x1, 0x2})\n\t/usr/lib/go/src/runtime/panic.go:1\n"+
		"main.triggerFatalError()\n\t%s:%d\n", file, target)

	report := FromPanic("runtime error: index out of range [3] with length 0", []byte(stack))
	if report.Title != "runtime error: index out of range [3] with length 0" {
		t.Fatalf("Title = %q", report.Title)
	}
	if report.ErrorLine != target || report.FirstLine != target-sourceRadius {
		t.Fatalf("source window = %d..%d, want %d..%d", report.FirstLine, report.FirstLine+len(report.Source)-1, target-sourceRadius, target+sourceRadius)
	}
	if len(report.Source) != 2*sourceRadius+1 {
		t.Fatalf("Source lines = %d, want %d: %q", len(report.Source), 2*sourceRadius+1, report.Source)
	}
	errorText := report.Source[target-report.FirstLine]
	if !strings.Contains(errorText, "report") {
		t.Fatalf("error line = %q, want a line from this test", errorText)
	}
}

func TestWriteShouldPrintTheReportInline(t *testing.T) {
	var out bytes.Buffer
	report := Report{
		Title:     "runtime error: index out of range [3] with length 0",
		Location:  "main.go:41",
		Source:    []string{"var data []int", "_ = data[3]", "}"},
		FirstLine: 40,
		ErrorLine: 41,
		Stack: []Frame{
			{Function: "github.com/bluespada/ranch/pkg/sample.triggerFatalError()", File: "/src/main.go", Line: 42},
			{Function: "main.main()", File: "/src/main.go", Line: 58},
		},
	}
	if err := Write(&out, report); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	plain := stripANSI(out.String())
	for _, want := range []string{
		" ERROR  runtime error: index out of range [3] with length 0\n",
		"\nmain.go:41\n",
		"40  var data []int\n",
		"41  _ = data[3]\n",
		"42  }\n",
		"- sample.triggerFatalError() (/src/main.go:42)\n",
		"- main.main() (/src/main.go:58)\n",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("Write() output missing %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, "\x1b") {
		t.Fatalf("stripANSI left an escape in %q", plain)
	}
	if !strings.Contains(out.String(), styleBadge+"41  _ = data[3]"+styleReset) {
		t.Fatalf("panic line was not highlighted with the badge style:\n%q", out.String())
	}
}

func TestWriteShouldExpandTabsAndTrimTracebackArguments(t *testing.T) {
	var out bytes.Buffer
	report := Report{
		Title:     "runtime error: index out of range [3] with length 0",
		Source:    []string{"\t_ = values[3]", "\t}"},
		FirstLine: 80,
		ErrorLine: 80,
		Stack: []Frame{
			{Function: "main.triggerIndexError()", File: "/src/main.go", Line: 80},
			{Function: "ranch.(*State).Apply(0x0?)", File: "/src/state.go", Line: 117},
			{Function: "engine.(*Engine).Run(0xea3982488, {0x0, 0x0, 0x1})", File: "/src/engine.go", Line: 527},
		},
	}
	if err := Write(&out, report); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	plain := stripANSI(out.String())
	for _, want := range []string{
		"80      _ = values[3]\n",
		"81      }\n",
		"- main.triggerIndexError() (/src/main.go:80)\n",
		"- ranch.(*State).Apply() (/src/state.go:117)\n",
		"- engine.(*Engine).Run() (/src/engine.go:527)\n",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("Write() output missing %q:\n%s", want, plain)
		}
	}
	if !strings.Contains(out.String(), styleBadge+"80      _ = values[3]"+styleReset) {
		t.Fatalf("highlighted line is not one continuous styled span:\n%q", out.String())
	}
}

func TestWriteShouldOmitSectionsWithoutData(t *testing.T) {
	var out bytes.Buffer
	if err := Write(&out, Report{Title: "boom"}); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	plain := stripANSI(out.String())
	if got, want := plain, "\n ERROR  boom\n"; got != want {
		t.Fatalf("Write() output = %q, want %q", got, want)
	}
}

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripANSI(text string) string {
	return ansiPattern.ReplaceAllString(text, "")
}
