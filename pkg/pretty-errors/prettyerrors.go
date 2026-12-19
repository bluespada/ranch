// Package prettyerrors turns a recovered panic into a readable report: the
// panic message, the source line that raised it, and the call stack. Write
// prints the report as styled terminal text after the terminal is restored, so
// the error stays in the scrollback like any other command output.
//
// The runtime calls FromPanic and Write when Options.Debug is set and the
// render loop recovers a panic.
package prettyerrors

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Frame is one call in a parsed goroutine stack.
type Frame struct {
	// Function is the fully qualified function name, such as
	// github.com/bluespada/ranch.(*Runtime).Render.
	Function string
	// File is the source file path from the stack.
	File string
	// Line is the 1-based line number in File.
	Line int
}

// Report is the data one panic report carries.
type Report struct {
	// Title is the first line of the panic message.
	Title string
	// Detail is the rest of the panic message, if any, such as the signal line
	// the runtime prints under a fault.
	Detail string
	// Location is the display path and line of the panic site, such as
	// internal/components/files.go:53.
	Location string
	// Source holds the source lines around the panic site.
	Source []string
	// FirstLine is the 1-based line number of Source[0].
	FirstLine int
	// ErrorLine is the 1-based line number of the line that panicked.
	ErrorLine int
	// Stack is the call stack led by the panic site.
	Stack []Frame
}

// sourceRadius is how many lines on each side of the panic site the report
// keeps.
const sourceRadius = 4

// FromPanic builds a Report from the value recovered from a panic and the stack
// captured at recovery.
func FromPanic(value any, stack []byte) Report {
	text := formatValue(value)
	title, detail, _ := strings.Cut(text, "\n")
	detail = strings.TrimSpace(detail)
	frames := ParseStack(stack)
	report := Report{Title: title, Detail: detail, Stack: frames}
	if len(frames) == 0 {
		return report
	}
	site := frames[0]
	report.Location = displayPath(site.File) + ":" + strconv.Itoa(site.Line)
	source, first, errLine := readSource(site.File, site.Line, sourceRadius)
	report.Source = source
	report.FirstLine = first
	report.ErrorLine = errLine
	return report
}

// formatValue renders a panic value the way the runtime prints it.
func formatValue(value any) string {
	switch panicValue := value.(type) {
	case nil:
		return "panic with nil value"
	case error:
		return panicValue.Error()
	case string:
		return panicValue
	default:
		return fmt.Sprint(value)
	}
}

// ParseStack parses the frames of a Go goroutine stack, in the order the stack
// lists them. Frames from the recover plumbing and the runtime panic machinery
// are dropped, so the first frame is the code that panicked.
func ParseStack(stack []byte) []Frame {
	var frames []Frame
	lines := strings.Split(string(stack), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "goroutine ") || !strings.Contains(line, "(") {
			continue
		}
		fileLine := ""
		if i+1 < len(lines) {
			fileLine = strings.TrimSpace(lines[i+1])
		}
		file, number, ok := parseFileLine(fileLine)
		if !ok {
			continue
		}
		i++
		frames = append(frames, Frame{Function: line, File: file, Line: number})
	}
	return trimRecoverFrames(frames)
}

// parseFileLine splits "path/file.go:123 +0x45" into the path and line.
func parseFileLine(raw string) (string, int, bool) {
	fields := strings.Fields(raw)
	if len(fields) == 0 || !strings.Contains(fields[0], ":") {
		return "", 0, false
	}
	file, numberText, ok := strings.Cut(fields[0], ":")
	if !ok {
		return "", 0, false
	}
	number, err := strconv.Atoi(numberText)
	if err != nil {
		return "", 0, false
	}
	return file, number, true
}

// trimRecoverFrames drops frames above the panicking call: the stack captured
// at recovery starts in the runtime and the recover plumbing and lists the
// panicking function below runtime.gopanic.
func trimRecoverFrames(frames []Frame) []Frame {
	for i, frame := range frames {
		name, _, _ := strings.Cut(frame.Function, "(")
		if name == "runtime.gopanic" || name == "runtime.sigpanic" || name == "panic" {
			return frames[i+1:]
		}
	}
	return frames
}

// readSource reads the lines around line in file and reports the first line
// number and the error line the report draws.
func readSource(file string, line int, radius int) ([]string, int, int) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, 0, 0
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if line < 1 || line > len(lines) {
		return nil, 0, 0
	}
	first := max(line-radius, 1)
	last := min(line+radius, len(lines))
	kept := make([]string, 0, last-first+1)
	for _, text := range lines[first-1 : last] {
		kept = append(kept, strings.TrimRight(text, " \t"))
	}
	return kept, first, line
}

// displayPath shortens an absolute path under the working directory to the
// relative path, and leaves other paths whole.
func displayPath(file string) string {
	wd, err := os.Getwd()
	if err != nil {
		return file
	}
	relative, err := filepath.Rel(wd, file)
	if err != nil || strings.HasPrefix(relative, "..") {
		return file
	}
	return filepath.ToSlash(relative)
}

// shortFunction trims the package path from a function name, keeping the
// package name and the call.
func shortFunction(function string) string {
	if index := strings.LastIndex(function, "/"); index >= 0 {
		return function[index+1:]
	}
	return function
}

// ANSI styles the report prints with, matching the runtime's palette.
const (
	styleReset   = "\x1b[0m"
	styleBadge   = "\x1b[1;38;2;228;231;239;48;2;229;72;77m"
	styleTitle   = "\x1b[1;38;2;228;231;239m"
	styleMuted   = "\x1b[38;2;124;130;150m"
	styleSource  = "\x1b[38;2;201;206;219m"
	styleGutter  = "\x1b[38;2;106;112;132m"
	styleStack   = "\x1b[38;2;138;144;164m"
	styleBold    = "\x1b[1m"
	styleDimName = "\x1b[38;2;124;130;150m"
)

// Write prints report to w as styled terminal text: the badge and message,
// the source excerpt with the panic line highlighted, and the call stack.
func Write(w io.Writer, report Report) error {
	var out bytes.Buffer
	fmt.Fprintf(&out, "\n%s ERROR %s %s%s%s\n", styleBadge, styleReset, styleTitle, report.Title, styleReset)
	if report.Detail != "" {
		fmt.Fprintf(&out, "%s%s%s\n", styleMuted, report.Detail, styleReset)
	}
	if report.Location != "" {
		fmt.Fprintf(&out, "\n%s%s%s\n", styleMuted, report.Location, styleReset)
	}
	if len(report.Source) > 0 {
		out.WriteString("\n")
		width := len(strconv.Itoa(report.FirstLine + len(report.Source)))
		for index, text := range report.Source {
			number := report.FirstLine + index
			text = strings.ReplaceAll(text, "\t", tabWidth)
			if number == report.ErrorLine {
				fmt.Fprintf(&out, "%s%*d  %s%s\n", styleBadge, width, number, text, styleReset)
				continue
			}
			fmt.Fprintf(&out, "%s%*d%s%s  %s%s\n", styleGutter, width, number, styleReset, styleSource, text, styleReset)
		}
	}
	if len(report.Stack) > 0 {
		out.WriteString("\n")
		for _, frame := range report.Stack {
			name := displayFunction(frame.Function)
			if frame.File == "" {
				fmt.Fprintf(&out, "%s- %s%s%s\n", styleStack, styleBold, name, styleReset)
				continue
			}
			location := displayPath(frame.File) + ":" + strconv.Itoa(frame.Line)
			fmt.Fprintf(&out, "%s- %s%s%s %s(%s)%s\n", styleStack, styleBold, name, styleReset, styleDimName, location, styleReset)
		}
	}
	_, err := w.Write(out.Bytes())
	return err
}

// tabWidth replaces source tabs so a highlighted line paints one continuous
// background; a terminal moves its cursor over a tab without filling cells.
const tabWidth = "    "

// displayFunction trims the package path and the traceback argument values from
// a function name, so a stack row reads "pkg.triggerError()" instead of
// "pkg.triggerError({0x1, 0x2})". The receiver keeps its parentheses.
func displayFunction(function string) string {
	name := shortFunction(function)
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] == '(' && (i == 0 || name[i-1] != '.') {
			return name[:i] + "()"
		}
	}
	return name
}
