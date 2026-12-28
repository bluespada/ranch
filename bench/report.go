//go:build linux

package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/bluespada/ranch/pkg/element"
	"github.com/bluespada/ranch/pkg/style"
)

// maxReportWidth bounds the rendered width of every table so reports stay
// readable in wide terminals and in captured logs.
const maxReportWidth = 110

// reportWidth fits tables to the terminal when stdout is one, and otherwise
// uses maxReportWidth.
func reportWidth() int {
	width := terminalWidth(os.Stdout.Fd())
	if width <= 0 {
		return maxReportWidth
	}
	return min(max(width, 40), maxReportWidth)
}

type theme struct {
	color bool
}

func newTheme() theme {
	if os.Getenv("NO_COLOR") != "" {
		return theme{}
	}
	info, err := os.Stdout.Stat()
	return theme{color: err == nil && info.Mode()&os.ModeCharDevice != 0}
}

func (t theme) paint(code, text string) string {
	if !t.color || code == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (t theme) bold(text string) string { return t.paint("1", text) }
func (t theme) dim(text string) string  { return t.paint("2", text) }

func statusText(ok bool) string {
	if ok {
		return "PASS"
	}
	return "FAIL"
}

func statusCode(ok bool) string {
	if ok {
		return "32"
	}
	return "31"
}

func passCount(checks []checkResult) (passed, total int) {
	for _, c := range checks {
		if c.ok {
			passed++
		}
	}
	return passed, len(checks)
}

func tableStyle() element.TableStyle {
	return element.TableStyle{
		Variant:     element.TableVariantFramed,
		BorderColor: style.BrightBlack,
		HeaderBold:  true,
	}
}

func printReport(w io.Writer, r *report) {
	th := newTheme()
	passed, total := passCount(r.checks)
	ok := passed == total
	head := th.bold(r.name) + "  " + th.paint(statusCode(ok), statusText(ok)) + "  " + th.dim(r.size)
	if total > 0 {
		head += th.dim(fmt.Sprintf("  %d/%d checks", passed, total))
	}
	_, _ = fmt.Fprintln(w, head)

	if total > 0 {
		printSection(w, th, "Checks", checksTable(r.checks))
	}
	if len(r.notes) > 0 {
		_, _ = fmt.Fprintln(w)
		_, _ = fmt.Fprintln(w, th.bold("Notes"))
		for _, note := range r.notes {
			_, _ = fmt.Fprintln(w, th.dim("•"), note)
		}
	}
	if len(r.metrics) > 0 {
		printSection(w, th, "Metrics", metricsTable(r.metrics))
	}
}

// printReports prints one pooled report for a multi-scenario run so the whole
// output holds three tables: Checks, Metrics, and the summary printed by
// printSummary. A single scenario keeps its compact per-scenario layout.
func printReports(w io.Writer, reports []*report) {
	if len(reports) == 1 {
		printReport(w, reports[0])
		return
	}
	th := newTheme()
	var checks []pooledCheck
	var metrics []pooledMetric
	var notes []string
	for _, r := range reports {
		for _, c := range r.checks {
			checks = append(checks, pooledCheck{scenario: r.name, checkResult: c})
		}
		for _, m := range r.metrics {
			metrics = append(metrics, pooledMetric{scenario: r.name, metricEntry: m})
		}
		for _, note := range r.notes {
			notes = append(notes, r.name+": "+note)
		}
	}
	if len(checks) > 0 {
		printSection(w, th, "Checks", pooledChecksTable(checks))
	}
	if len(notes) > 0 {
		_, _ = fmt.Fprintln(w)
		_, _ = fmt.Fprintln(w, th.bold("Notes"))
		for _, note := range notes {
			_, _ = fmt.Fprintln(w, th.dim("•"), note)
		}
	}
	if len(metrics) > 0 {
		printSection(w, th, "Metrics", pooledMetricsTable(metrics))
	}
}

type pooledCheck struct {
	scenario string
	checkResult
}

type pooledMetric struct {
	scenario string
	metricEntry
}

func pooledChecksTable(checks []pooledCheck) element.Table[pooledCheck] {
	return element.Table[pooledCheck]{
		Columns: []element.Column[pooledCheck]{
			{Title: "Scenario", Cell: func(c pooledCheck, _ int) element.Element {
				return element.Text{Child: c.scenario}
			}},
			{Title: "Result", Cell: func(c pooledCheck, _ int) element.Element {
				return statusElement(c.ok)
			}},
			{Title: "Check", Cell: func(c pooledCheck, _ int) element.Element {
				return element.Text{Child: c.name}
			}},
			{Title: "Detail", Cell: func(c pooledCheck, _ int) element.Element {
				return element.Text{Child: c.detail}
			}},
		},
		Rows:     checks,
		Selected: -1,
		Style:    tableStyle(),
	}
}

func pooledMetricsTable(metrics []pooledMetric) element.Table[pooledMetric] {
	return element.Table[pooledMetric]{
		Columns: []element.Column[pooledMetric]{
			{Title: "Scenario", Cell: func(m pooledMetric, _ int) element.Element {
				return element.Text{Child: m.scenario}
			}},
			{Title: "Metric", Cell: func(m pooledMetric, _ int) element.Element {
				return element.Text{Child: m.name, Style: element.TextStyle{Dim: true}}
			}},
			{Title: "Value", Cell: func(m pooledMetric, _ int) element.Element {
				return element.Text{Child: m.value}
			}},
		},
		Rows:     metrics,
		Selected: -1,
		Style:    tableStyle(),
	}
}

func printSummary(w io.Writer, reports []*report) {
	th := newTheme()
	failedScenarios := 0
	for _, r := range reports {
		if r.failed() {
			failedScenarios++
		}
	}
	rows := make([]summaryRow, 0, len(reports))
	for _, r := range reports {
		passed, total := passCount(r.checks)
		ok := passed == total
		row := summaryRow{name: r.name, size: r.size, ok: ok, checks: fmt.Sprintf("%d/%d", passed, total)}
		if failedScenarios > 0 {
			var failures []string
			for _, c := range r.checks {
				if !c.ok {
					failures = append(failures, c.name)
				}
			}
			row.failures = strings.Join(failures, ", ")
		}
		rows = append(rows, row)
	}
	columns := []element.Column[summaryRow]{
		{Title: "Scenario", Cell: func(row summaryRow, _ int) element.Element {
			return element.Text{Child: row.name}
		}},
		{Title: "Result", Cell: func(row summaryRow, _ int) element.Element {
			return statusElement(row.ok)
		}},
		{Title: "Size", Cell: func(row summaryRow, _ int) element.Element {
			return element.Text{Child: row.size}
		}},
		{Title: "Checks", Cell: func(row summaryRow, _ int) element.Element {
			return element.Text{Child: row.checks}
		}},
	}
	if failedScenarios > 0 {
		columns = append(columns, element.Column[summaryRow]{
			Title: "Failed",
			Cell: func(row summaryRow, _ int) element.Element {
				return element.Text{Child: row.failures}
			},
		})
	}
	title := fmt.Sprintf("Summary  %d/%d scenarios passed", len(reports)-failedScenarios, len(reports))
	_, _ = fmt.Fprintln(w, th.bold(title))
	paintElement(w, th, element.Table[summaryRow]{
		Columns:  columns,
		Rows:     rows,
		Selected: -1,
		Style:    tableStyle(),
	})
}

func printSection(w io.Writer, th theme, title string, e element.Element) {
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, th.bold(title))
	paintElement(w, th, e)
}

func statusElement(ok bool) element.Element {
	text := element.Text{Child: statusText(ok), Style: element.TextStyle{Color: style.Green}}
	if !ok {
		text.Style.Color = style.Red
	}
	return text
}

type metricRow []metricEntry

func metricsTable(metrics []metricEntry) element.Table[metricRow] {
	pairs := metricPairs(metrics)
	nameWidths, valueWidths := metricColumnWidths(metrics, pairs)
	columns := make([]element.Column[metricRow], 0, pairs*2)
	for slot := range pairs {
		columns = append(columns,
			element.Column[metricRow]{
				Title: "Metric",
				Width: nameWidths[slot],
				Cell: func(row metricRow, _ int) element.Element {
					if slot >= len(row) {
						return nil
					}
					return element.Text{Child: row[slot].name, Style: element.TextStyle{Dim: true}}
				},
			},
			element.Column[metricRow]{
				Title: "Value",
				Width: valueWidths[slot],
				Cell: func(row metricRow, _ int) element.Element {
					if slot >= len(row) {
						return nil
					}
					return element.Text{Child: row[slot].value}
				},
			},
		)
	}
	rows := make([]metricRow, 0, (len(metrics)+pairs-1)/pairs)
	for i := 0; i < len(metrics); i += pairs {
		rows = append(rows, metricRow(metrics[i:min(i+pairs, len(metrics))]))
	}
	return element.Table[metricRow]{
		Columns:  columns,
		Rows:     rows,
		Selected: -1,
		Style:    tableStyle(),
	}
}

func metricPairs(metrics []metricEntry) int {
	for pairs := 3; pairs > 1; pairs-- {
		if metricGridWidth(metrics, pairs) <= reportWidth() {
			return pairs
		}
	}
	return 1
}

func metricGridWidth(metrics []metricEntry, pairs int) int {
	nameWidths, valueWidths := metricColumnWidths(metrics, pairs)
	width := 1
	for slot := range pairs {
		width += 3 + nameWidths[slot] + 3 + valueWidths[slot]
	}
	return width
}

func metricColumnWidths(metrics []metricEntry, pairs int) (nameWidths, valueWidths []int) {
	nameWidths = make([]int, pairs)
	valueWidths = make([]int, pairs)
	for slot := range pairs {
		nameWidths[slot] = element.StringWidth("Metric")
		valueWidths[slot] = element.StringWidth("Value")
	}
	for i, m := range metrics {
		slot := i % pairs
		nameWidths[slot] = max(nameWidths[slot], element.StringWidth(m.name))
		valueWidths[slot] = max(valueWidths[slot], element.StringWidth(m.value))
	}
	return nameWidths, valueWidths
}

func checksTable(checks []checkResult) element.Table[checkResult] {
	return element.Table[checkResult]{
		Columns: []element.Column[checkResult]{
			{Title: "Result", Cell: func(c checkResult, _ int) element.Element {
				return statusElement(c.ok)
			}},
			{Title: "Check", Cell: func(c checkResult, _ int) element.Element {
				return element.Text{Child: c.name}
			}},
			{Title: "Detail", Cell: func(c checkResult, _ int) element.Element {
				return element.Text{Child: c.detail}
			}},
		},
		Rows:     checks,
		Selected: -1,
		Style:    tableStyle(),
	}
}

type summaryRow struct {
	name     string
	size     string
	ok       bool
	checks   string
	failures string
}

// paintElement lays an element out and paints it into an in-memory cell grid,
// then writes the grid to w. Bench reports stay plain text on stdout while the
// layout and borders come from ranch's own elements.
func paintElement(w io.Writer, th theme, e element.Element) {
	size := e.Measure(element.Constraints{MaxWidth: reportWidth()})
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	grid := newCellGrid(size.Width, size.Height)
	painter := element.NewPainter(grid, element.Rect{Width: size.Width, Height: size.Height})
	e.Paint(painter)
	grid.writeTo(w, th.color)
}

type gridCell struct {
	r     rune
	marks string
	width int
	style style.Style
}

type cellGrid struct {
	width, height int
	cells         []gridCell
}

func newCellGrid(width, height int) *cellGrid {
	cells := make([]gridCell, width*height)
	for i := range cells {
		cells[i] = gridCell{r: ' ', width: 1}
	}
	return &cellGrid{width: width, height: height, cells: cells}
}

func (g *cellGrid) Size() element.Size {
	return element.Size{Width: g.width, Height: g.height}
}

func (g *cellGrid) Set(x, y int, r rune, st style.Style) {
	g.place(x, y, r, "", max(element.RuneWidth(r), 1), st)
}

// SetCluster implements the painter's optional cluster interface so a grapheme
// keeps its trailing marks.
func (g *cellGrid) SetCluster(x, y int, r rune, marks string, st style.Style) {
	g.place(x, y, r, marks, max(element.ClusterWidth(r, marks), 1), st)
}

func (g *cellGrid) place(x, y int, r rune, marks string, width int, st style.Style) {
	if x < 0 || y < 0 || x >= g.width || y >= g.height {
		return
	}
	row := y * g.width
	for i := 0; i < min(width, g.width-x); i++ {
		cell := gridCell{width: 0, style: st}
		if i == 0 {
			cell = gridCell{r: r, marks: marks, width: width, style: st}
		}
		g.cells[row+x+i] = cell
	}
}

func (g *cellGrid) writeTo(w io.Writer, color bool) {
	var current style.Style
	for y := 0; y < g.height; y++ {
		for x := 0; x < g.width; x++ {
			c := g.cells[y*g.width+x]
			if c.width == 0 {
				continue
			}
			if color && c.style != current {
				_, _ = io.WriteString(w, c.style.SGRFrom(current))
				current = c.style
			}
			_, _ = io.WriteString(w, string(c.r)+c.marks)
		}
		if color && current != (style.Style{}) {
			_, _ = io.WriteString(w, (style.Style{}).SGRFrom(current))
			current = style.Style{}
		}
		_, _ = fmt.Fprintln(w)
	}
}
