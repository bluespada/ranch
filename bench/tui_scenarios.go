//go:build linux

package main

import (
	"fmt"
	"strings"
	"time"
)

// sendKey writes bytes to the child and waits for the reference screen to
// satisfy pred. It returns the snapshot, the key latency, and whether the
// predicate matched.
func sendKey(proc *ptyProcess, live *liveScreen, keys string, timeout time.Duration, pred func(emuSnapshot) bool) (emuSnapshot, float64, bool) {
	start := time.Now()
	if _, err := proc.Write([]byte(keys)); err != nil {
		return emuSnapshot{}, 0, false
	}
	snap, ok := live.waitFor(timeout, pred)
	return snap, msSince(start), ok
}

func cursorIs(want int64) func(emuSnapshot) bool {
	return func(s emuSnapshot) bool {
		value, ok := fieldInt(s, 0, "cursor")
		return ok && value == want
	}
}

func runFiles(exe string, opts options) *report {
	rep := newReport("files", opts)
	proc, live, err := launch(exe, "files", nil, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	snap, ok := waitInitial(live, "files count=", 5*time.Second)
	if !ok {
		rep.check("first_frame", false, "no file manager header on the reference screen")
		return rep
	}
	live.waitQuiet(40*time.Millisecond, 2*time.Second)
	statsStart, statsOK := proc.SampleStats()
	metricsStart := time.Now()
	snap, _, _, panics := live.snapshot()
	cursor0, _ := fieldInt(snap, 0, "cursor")
	offset0, _ := fieldInt(snap, 0, "offset")
	firstOK := cursor0 == 0 && offset0 == 0 && snapshotContains(snap, "selected=000-README.md") && snapshotContains(snap, "> 000-README.md")

	probes := max(opts.probes, 1)
	var moveLatency []float64
	movedAll := true
	for i := 0; i < 3; i++ {
		after, latency, moved := sendKey(proc, live, "j", 2*time.Second, cursorIs(int64(i+1)))
		if !moved {
			movedAll = false
			break
		}
		moveLatency = append(moveLatency, latency)
		if i == 2 {
			rep.check("wide_name_selected", snapshotContains(after, "selected=003-🎉-release-notes.md") && snapshotContains(after, "> 003-🎉-release-notes.md"),
				"cursor=3 selects the emoji-named file without corrupting the panes")
		}
	}
	afterMoves, _, _, _ := live.snapshot()
	movedOK := movedAll && snapshotContains(afterMoves, "cursor=3") && snapshotContains(afterMoves, "> 003-🎉-release-notes.md")

	lastSnap, _, endOK := sendKey(proc, live, "G", 2*time.Second, cursorIs(int64(len(benchFileNames)-1)))
	endOK = endOK && snapshotContains(lastSnap, "selected=199-main.go") && snapshotContains(lastSnap, "> 199-main.go") &&
		snapshotContains(lastSnap, "preview: 199-main.go")
	endOffset, _ := fieldInt(lastSnap, 0, "offset")

	topSnap, _, topOK := sendKey(proc, live, "g", 2*time.Second, cursorIs(0))
	topOK = topOK && snapshotContains(topSnap, "> 000-README.md") && snapshotContains(topSnap, "preview: 000-README.md")
	topOffset, _ := fieldInt(topSnap, 0, "offset")

	// Alternate j/k probes measure scroll redraw latency and collect frames.
	cursor := int64(0)
	scrollOK := true
	for i := 0; i < probes; i++ {
		key, want := "j", int64(1)
		if cursor == 1 {
			key, want = "k", 0
		}
		_, latency, ok := sendKey(proc, live, key, 2*time.Second, cursorIs(want))
		if !ok {
			scrollOK = false
			break
		}
		moveLatency = append(moveLatency, latency)
		cursor = want
	}
	_, _, _, finalPanics := live.snapshot()
	statsEnd, statsEndOK := proc.SampleStats()

	leftWidth := min(max(opts.cols/3, 20), 34)
	bodyRows := max(opts.rows-2, 1)
	dividerOK := true
	rightBorderOK := true
	for y := 1; y <= bodyRows && y < lastSnap.height-1; y++ {
		if lastSnap.cell(leftWidth, y).text != "│" {
			dividerOK = false
		}
		leftWant, rightWant := "│", "│"
		if y == 1 {
			leftWant, rightWant = "┌", "┐"
		} else if y == bodyRows {
			leftWant, rightWant = "└", "┘"
		}
		if lastSnap.cell(leftWidth+1, y).text != leftWant || lastSnap.cell(opts.cols-1, y).text != rightWant {
			rightBorderOK = false
		}
	}
	rep.metric("entry_count: %d", len(benchFileNames))
	rep.metric("selected: %s", benchFileNames[0])
	rep.metric("move_latency_ms: %s", formatLatency(moveLatency))
	rep.metric("end_offset: %d", endOffset)
	rep.metric("top_offset: %d", topOffset)
	addRuntimeMetrics(rep, statsStart, statsEnd, time.Since(metricsStart), statsOK && statsEndOK)
	rep.check("first_frame_selected", firstOK, "cursor=0 offset=0 selected=000-README.md")
	rep.check("selection_moves", movedOK, "three j presses move the selection to cursor=3")
	rep.check("end_jumps_to_last", endOK, "G selects 199-main.go and scrolls the preview to it")
	rep.check("top_resets", topOK, "g returns to 000-README.md with offset=0")
	rep.check("scroll_probes_answered", scrollOK, "%d/%d j/k probes moved the cursor", probes, probes)
	rep.check("pane_geometry_intact", dividerOK && rightBorderOK, "divider column %d and preview borders stay painted", leftWidth)
	if !dividerOK || !rightBorderOK {
		for y := 1; y <= min(bodyRows, lastSnap.height-2); y++ {
			if lastSnap.cell(leftWidth, y).text != "│" {
				rep.note("row %02d divider=%q text=%q", y, lastSnap.cell(leftWidth, y).text, lastSnap.text(y))
				break
			}
		}
	}
	rep.check("process_alive", proc.Alive(), "child running after navigation")
	rep.check("no_panic_output", !panics && !finalPanics, "scan of child output for panic markers")
	rep.note("the left pane holds ASCII, CJK, emoji, combining, and long file names; the right pane clips long preview lines")
	return rep
}

func runEditor(exe string, opts options) *report {
	rep := newReport("editor", opts)
	proc, live, err := launch(exe, "editor", nil, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	snap, ok := waitInitial(live, "editor lines=", 5*time.Second)
	if !ok {
		rep.check("first_frame", false, "no editor header on the reference screen")
		return rep
	}
	live.waitQuiet(40*time.Millisecond, 2*time.Second)
	statsStart, statsOK := proc.SampleStats()
	metricsStart := time.Now()
	snap, _, _, panics := live.snapshot()
	line0, _ := fieldInt(snap, 0, "line")
	col0, _ := fieldInt(snap, 0, "col")
	top0, _ := fieldInt(snap, 0, "top")
	firstOK := line0 == 0 && col0 == 0 && top0 == 0 && snapshotContains(snap, "mode=normal") &&
		snapshotContains(snap, "   1 │ func worker00(ctx context.Context) error {")

	var moveLatency []float64
	line := int64(0)
	movedOK := true
	for i := 0; i < 40; i++ {
		line++
		_, latency, ok := sendKey(proc, live, "j", 2*time.Second, func(s emuSnapshot) bool {
			value, ok := fieldInt(s, 0, "line")
			return ok && value == line
		})
		if !ok {
			movedOK = false
			break
		}
		moveLatency = append(moveLatency, latency)
	}
	scrollSnap, _, _, _ := live.snapshot()
	scrollTop, _ := fieldInt(scrollSnap, 0, "top")
	scrollOK := movedOK && scrollTop > 0 && snapshotContains(scrollSnap, "  41 │")

	bottomSnap, _, bottomOK := sendKey(proc, live, "G", 2*time.Second, func(s emuSnapshot) bool {
		value, ok := fieldInt(s, 0, "line")
		return ok && value == 299
	})
	bottomTop, _ := fieldInt(bottomSnap, 0, "top")
	bottomOK = bottomOK && bottomTop > 0 && snapshotContains(bottomSnap, " 300 │")

	topSnap, _, topOK := sendKey(proc, live, "g", 2*time.Second, func(s emuSnapshot) bool {
		value, ok := fieldInt(s, 0, "line")
		return ok && value == 0
	})
	topOffset, _ := fieldInt(topSnap, 0, "top")
	topOK = topOK && topOffset == 0 && snapshotContains(topSnap, "   1 │ func worker00(ctx context.Context) error {")

	_, _, insertOK := sendKey(proc, live, "i", 2*time.Second, func(s emuSnapshot) bool {
		return snapshotContains(s, "mode=insert")
	})
	typedOK := false
	if insertOK {
		if _, err := proc.Write([]byte("fmt")); err == nil {
			if _, ok := live.waitFor(2*time.Second, func(s emuSnapshot) bool {
				col, _ := fieldInt(s, 0, "col")
				return col == 3 && snapshotContains(s, "   1 │ fmtfunc worker00")
			}); ok {
				typedOK = true
			}
		}
	}
	deletedOK := false
	if typedOK {
		if _, err := proc.Write([]byte{0x7f}); err == nil {
			deletedOK = waitForSnapshot(live, 2*time.Second, func(s emuSnapshot) bool {
				col, _ := fieldInt(s, 0, "col")
				return col == 2 && snapshotContains(s, "   1 │ fmfunc worker00")
			})
		}
	}
	normalOK := false
	if _, err := proc.Write([]byte{0x1b}); err == nil {
		normalOK = waitForSnapshot(live, 2*time.Second, func(s emuSnapshot) bool {
			return snapshotContains(s, "mode=normal")
		})
	}

	finalSnap, _, _, finalPanics := live.snapshot()
	statsEnd, statsEndOK := proc.SampleStats()
	bodyRows := max(opts.rows-2, 1)
	gutterOK := true
	for y := 1; y <= bodyRows && y < finalSnap.height-1; y++ {
		if finalSnap.cell(5, y).text != "│" {
			gutterOK = false
			break
		}
	}
	rep.metric("source_lines: %d", len(benchEditorLines))
	rep.metric("move_latency_ms: %s", formatLatency(moveLatency))
	rep.metric("scroll_top: %d", scrollTop)
	rep.metric("bottom_top: %d", bottomTop)
	addRuntimeMetrics(rep, statsStart, statsEnd, time.Since(metricsStart), statsOK && statsEndOK)
	rep.check("first_frame_rendered", firstOK, "line=0 col=0 top=0 mode=normal with line 1 in the gutter")
	rep.check("scroll_keeps_cursor_visible", scrollOK, "40 j presses set line=40, top=%d, and show gutter 41", scrollTop)
	rep.check("bottom_jump_visible", bottomOK, "G reaches line=299 with top=%d and shows gutter 300", bottomTop)
	rep.check("top_reset_visible", topOK, "g returns to line=0 with top=0 and shows gutter 1")
	rep.check("insert_mode_entered", insertOK, "i switches the status to mode=insert")
	rep.check("typing_inserts_text", typedOK, "typing fmt inserts at cursor col 0 with col=3")
	rep.check("backspace_deletes", deletedOK, "backspace removes one rune with col=2")
	rep.check("escape_returns_normal", normalOK, "esc returns to mode=normal")
	rep.check("gutter_aligned", gutterOK, "the gutter rule stays at column 5 on all %d body rows", bodyRows)
	rep.check("process_alive", proc.Alive(), "child running after editing")
	rep.check("no_panic_output", !panics && !finalPanics, "scan of child output for panic markers")
	rep.note("source lines contain wide CJK comments and long Go lines clipped by the editor viewport")
	return rep
}

func waitForSnapshot(live *liveScreen, timeout time.Duration, pred func(emuSnapshot) bool) bool {
	_, ok := live.waitFor(timeout, pred)
	return ok
}

func dashboardGaugeOK(snap emuSnapshot) (bool, string) {
	for core := 0; core < dashboardCoreCount; core++ {
		y := 1 + core
		if y >= snap.height-1 {
			return false, fmt.Sprintf("core row %d is outside the frame", core)
		}
		prefix := fmt.Sprintf("cpu%d ", core)
		for i := 0; i < len(prefix); i++ {
			if snap.cell(i, y).text != string(prefix[i]) {
				return false, fmt.Sprintf("row %d column %d is %q, want %q", y, i, snap.cell(i, y).text, string(prefix[i]))
			}
		}
		if snap.cell(5, y).text != "[" || snap.cell(6+dashboardBarWidth, y).text != "]" {
			return false, fmt.Sprintf("row %d brackets at columns %q and %q", y, snap.cell(5, y).text, snap.cell(6+dashboardBarWidth, y).text)
		}
		for x := 6; x < 6+dashboardBarWidth; x++ {
			if snap.cell(x, y).text != "█" && snap.cell(x, y).text != "░" {
				return false, fmt.Sprintf("row %d bar cell %d is %q", y, x, snap.cell(x, y).text)
			}
		}
		for x := 24; x < 26; x++ {
			if text := snap.cell(x, y).text; len(text) != 1 || text[0] < '0' || text[0] > '9' {
				return false, fmt.Sprintf("row %d percent digits at column %d are %q", y, x, text)
			}
		}
		if snap.cell(26, y).text != "%" {
			return false, fmt.Sprintf("row %d percent sign at column 26 is %q", y, snap.cell(26, y).text)
		}
	}
	return true, "8 core gauges have brackets at columns 5 and 22 and a 16-cell bar"
}

func runDashboard(exe string, opts options) *report {
	rep := newReport("dashboard", opts)
	proc, live, err := launch(exe, "dashboard", nil, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	snap, ok := waitInitial(live, "dashboard tick=", 5*time.Second)
	if !ok {
		rep.check("first_frame", false, "no dashboard header on the reference screen")
		return rep
	}
	live.waitQuiet(40*time.Millisecond, 2*time.Second)
	statsStart, statsOK := proc.SampleStats()
	metricsStart := time.Now()
	snap, _, _, panics := live.snapshot()
	tick0, _ := fieldInt(snap, 0, "tick")
	row0 := snap.text(2)
	gaugeOK, gaugeDetail := dashboardGaugeOK(snap)

	tickSnap, _, tickOK := sendKey(proc, live, "", 3*time.Second, func(s emuSnapshot) bool {
		value, ok := fieldInt(s, 0, "tick")
		return ok && value >= tick0+2
	})
	rowChanged := tickSnap.text(2) != row0
	tick1, _ := fieldInt(tickSnap, 0, "tick")

	var keyLatency []float64
	cursor := int64(0)
	movedOK := true
	for i := 0; i < 2; i++ {
		cursor++
		_, latency, ok := sendKey(proc, live, "j", 2*time.Second, cursorIs(cursor))
		if !ok {
			movedOK = false
			break
		}
		keyLatency = append(keyLatency, latency)
	}
	movedSnap, _, _, _ := live.snapshot()
	movedOK = movedOK && snapshotContains(movedSnap, "> 1002") && snapshotContains(movedSnap, "selected_pid=1002")

	lastSnap, _, endOK := sendKey(proc, live, "G", 2*time.Second, cursorIs(dashboardProcCount-1))
	endOK = endOK && snapshotContains(lastSnap, "> 1119") && snapshotContains(lastSnap, "selected_pid=1119")
	endOffset, _ := fieldInt(lastSnap, 0, "offset")

	topSnap, _, topOK := sendKey(proc, live, "g", 2*time.Second, cursorIs(0))
	topOK = topOK && snapshotContains(topSnap, "> 1000") && snapshotContains(topSnap, "selected_pid=1000")
	topOffset, _ := fieldInt(topSnap, 0, "offset")

	if wait := opts.duration - time.Since(metricsStart); wait > 0 {
		time.Sleep(wait)
	}
	finalSnap, _, _, finalPanics := live.snapshot()
	statsEnd, statsEndOK := proc.SampleStats()
	elapsed := time.Since(metricsStart)
	tickEnd, _ := fieldInt(finalSnap, 0, "tick")
	gaugeEndOK, gaugeEndDetail := dashboardGaugeOK(finalSnap)
	rep.metric("ticks_observed: %d", tickEnd-tick0)
	rep.metric("processes: %d", dashboardProcCount)
	rep.metric("key_latency_ms: %s", formatLatency(keyLatency))
	rep.metric("end_offset: %d", endOffset)
	rep.metric("top_offset: %d", topOffset)
	addRuntimeMetrics(rep, statsStart, statsEnd, elapsed, statsOK && statsEndOK)
	rep.check("ticks_advance", tickOK && tick1 >= tick0+2, "tick moved from %d to %d", tick0, tick1)
	rep.check("process_rows_update", rowChanged, "the first process row changed between ticks")
	if !gaugeOK {
		for y := 1; y <= dashboardCoreCount && y < snap.height; y++ {
			rep.note("gauge row %d: %q", y, snap.text(y))
		}
	}
	rep.check("core_gauges_rendered", gaugeOK && gaugeEndOK, "%s", gaugeDetail)
	rep.check("selection_moves", movedOK, "two j presses select pid 1002")
	rep.check("end_scrolls_process_list", endOK && endOffset > 0, "G selects pid 1119 at offset %d", endOffset)
	rep.check("top_resets_process_list", topOK && topOffset == 0, "g returns to pid 1000 at offset 0")
	rep.check("process_alive", proc.Alive(), "child running after monitoring")
	rep.check("no_panic_output", !panics && !finalPanics, "scan of child output for panic markers")
	rep.note("gauges and process rows are recomputed every tick; the list keeps the selection visible while scrolling")
	if gaugeOK && !gaugeEndOK {
		rep.note("final gauge check: %s", gaugeEndDetail)
	}
	return rep
}

func runPalette(exe string, opts options) *report {
	rep := newReport("palette", opts)
	proc, live, err := launch(exe, "palette", nil, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	snap, ok := waitInitial(live, "palette cursor=", 5*time.Second)
	if !ok {
		rep.check("first_frame", false, "no palette header on the reference screen")
		return rep
	}
	live.waitQuiet(40*time.Millisecond, 2*time.Second)
	statsStart, statsOK := proc.SampleStats()
	metricsStart := time.Now()
	snap, _, _, panics := live.snapshot()
	cursor0, _ := fieldInt(snap, 0, "cursor")
	offset0, _ := fieldInt(snap, 0, "offset")
	firstOK := cursor0 == 0 && offset0 == 0 && snapshotContains(snap, "> "+benchPaletteCommands[0])

	downLimit := 10
	var keyLatency []float64
	cursor := int64(0)
	navigatedOK := true
	for i := 0; i < downLimit; i++ {
		cursor++
		_, latency, moved := sendKey(proc, live, "\x1b[B", 2*time.Second, cursorIs(cursor))
		if !moved {
			navigatedOK = false
			break
		}
		keyLatency = append(keyLatency, latency)
	}
	live.waitQuiet(30*time.Millisecond, 500*time.Millisecond)
	afterDown, _, _, _ := live.snapshot()
	downOffset, _ := fieldInt(afterDown, 0, "offset")
	downVisible := snapshotContains(afterDown, "> "+benchPaletteCommands[downLimit])
	movedOK := navigatedOK && cursor == int64(downLimit)

	_, _, endOK := sendKey(proc, live, "\x1b[F", 2*time.Second, cursorIs(int64(len(benchPaletteCommands)-1)))
	live.waitQuiet(30*time.Millisecond, 500*time.Millisecond)
	endSnap, _, _, _ := live.snapshot()
	endOffset, _ := fieldInt(endSnap, 0, "offset")
	endVisible := endOK && snapshotContains(endSnap, "> "+benchPaletteCommands[len(benchPaletteCommands)-1])

	_, _, _, finalPanics := live.snapshot()
	statsEnd, statsEndOK := proc.SampleStats()
	rep.metric("commands: %d", len(benchPaletteCommands))
	rep.metric("key_latency_ms: %s", formatLatency(keyLatency))
	rep.metric("offset_after_down: %d", downOffset)
	rep.metric("offset_after_end: %d", endOffset)
	addRuntimeMetrics(rep, statsStart, statsEnd, time.Since(metricsStart), statsOK && statsEndOK)
	rep.check("first_frame_selected", firstOK, "cursor=0 offset=0 with the first command selected")
	rep.check("cursor_navigation", movedOK, "arrow down moved the cursor to %d", downLimit)
	rep.check("cursor_row_visible", downVisible, "selected command %q is visible after %d down presses", benchPaletteCommands[downLimit], downLimit)
	rep.check("list_follows_cursor", downOffset > 0, "offset moved to %d for cursor %d", downOffset, downLimit)
	rep.check("end_reaches_last", endOK && endVisible, "end selects and shows %q", benchPaletteCommands[len(benchPaletteCommands)-1])
	rep.check("list_follows_end", endOffset > 0, "offset after end is %d", endOffset)
	rep.check("process_alive", proc.Alive(), "child running after navigation")
	rep.check("no_panic_output", !panics && !finalPanics, "scan of child output for panic markers")
	rep.note("the palette uses ListView's built-in Cursor keys with CenterCursor so the selected row stays in view")
	return rep
}

func runAutoscroll(exe string, opts options) *report {
	rep := newReport("autoscroll", opts)
	proc, live, err := launch(exe, "autoscroll", nil, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	snap, ok := waitInitial(live, "autoscroll title=", 5*time.Second)
	if !ok {
		rep.check("first_frame", false, "no autoscroll header on the reference screen")
		return rep
	}
	live.waitQuiet(20*time.Millisecond, time.Second)
	statsStart, statsOK := proc.SampleStats()
	metricsStart := time.Now()
	snap, _, _, panics := live.snapshot()
	offset0, _ := fieldInt(snap, 0, "offset")
	firstRow0 := snap.text(1)
	firstOK := offset0 == 0 && strings.HasPrefix(strings.TrimSpace(firstRow0), "row 000")

	// The ticker advances Offset twelve times at 20ms and calls Runtime.Wake,
	// because frame skipping only observes values read through hooks.
	afterTicker, redrawOK := live.waitFor(2*time.Second, func(s emuSnapshot) bool {
		value, ok := fieldInt(s, 0, "offset")
		row := strings.TrimSpace(s.text(1))
		return ok && value == 12 && strings.HasPrefix(row, "row 012")
	})
	offsetAfter, _ := fieldInt(afterTicker, 0, "offset")
	rowAfter := strings.TrimSpace(afterTicker.text(1))
	_, _, _, finalPanics := live.snapshot()
	statsEnd, statsEndOK := proc.SampleStats()
	rep.metric("ticker_steps: %d", 12)
	rep.metric("offset_after_ticker: %d", offsetAfter)
	rep.metric("first_row_after_ticker: %s", rowAfter)
	addRuntimeMetrics(rep, statsStart, statsEnd, time.Since(metricsStart), statsOK && statsEndOK)
	rep.check("first_frame_at_top", firstOK, "offset=0 and the first row is row 000")
	rep.check("autoscroll_redraws", redrawOK, "after 12 offset updates the screen shows offset=%d with %q", offsetAfter, rowAfter)
	rep.check("process_alive", proc.Alive(), "child running after autoscroll")
	rep.check("no_panic_output", !panics && !finalPanics, "scan of child output for panic markers")
	rep.note("the ticker changes only the ListView Offset store and calls Runtime.Wake; a value not read through a hook does not schedule a frame by itself")
	return rep
}

// modalTitlePosition finds the cell column and row where the modal title is
// painted. Cell columns are used because border glyphs are multi-byte in UTF-8.
func modalTitlePosition(snap emuSnapshot) (x, y int, ok bool) {
	needle := []rune("filter deployments")
	for row := 0; row < snap.height; row++ {
		for col := 0; col+len(needle) <= snap.width; col++ {
			match := true
			for i, r := range needle {
				if snap.cell(col+i, row).text != string(r) {
					match = false
					break
				}
			}
			if match {
				return col, row, true
			}
		}
	}
	return 0, 0, false
}

func runModal(exe string, opts options) *report {
	rep := newReport("modal", opts)
	proc, live, err := launch(exe, "modal", nil, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	snap, ok := waitInitial(live, "deploy filter=", 5*time.Second)
	if !ok {
		rep.check("first_frame", false, "no deployment header on the reference screen")
		return rep
	}
	live.waitQuiet(40*time.Millisecond, 2*time.Second)
	statsStart, statsOK := proc.SampleStats()
	metricsStart := time.Now()
	snap, _, _, panics := live.snapshot()
	shown0, _ := fieldInt(snap, 0, "shown")
	initialOK := shown0 == int64(len(benchDeployNames)) && snapshotContains(snap, `filter=""`) &&
		snapshotContains(snap, "> api-gateway-00")

	openSnap, _, openOK := sendKey(proc, live, "/", 2*time.Second, func(s emuSnapshot) bool {
		return snapshotContains(s, "filter deployments")
	})
	titleX, titleY, titleOK := modalTitlePosition(openSnap)
	boxWidth := 44
	leftBorder := titleX - 2
	expectedLeft := max((opts.cols-boxWidth)/2, 0)
	centered := titleOK && titleY > 0 && leftBorder == expectedLeft &&
		openSnap.cell(leftBorder, titleY-1).text == "┌" &&
		openSnap.cell(leftBorder+boxWidth-1, titleY-1).text == "┐"
	underlyingVisible := snapshotContains(openSnap, `deploy filter=""`) && snapshotContains(openSnap, "api-gateway-00")

	filteredSnap, _, filteredOK := sendKey(proc, live, "api", 2*time.Second, func(s emuSnapshot) bool {
		return snapshotContains(s, `filter="api"`) && snapshotContains(s, "shown=10")
	})
	inputX := leftBorder + 2
	inputOK := titleOK
	if inputOK {
		for i, r := range "api" {
			if filteredSnap.cell(inputX+i, titleY+1).text != string(r) {
				inputOK = false
			}
		}
	}
	filteredOK = filteredOK && snapshotContains(filteredSnap, "> api-gateway-00") && !snapshotContains(filteredSnap, "billing-worker-01")

	appliedSnap, _, appliedOK := sendKey(proc, live, "\r", 2*time.Second, func(s emuSnapshot) bool {
		return !snapshotContains(s, "filter deployments") && snapshotContains(s, `filter="api"`)
	})
	appliedOK = appliedOK && snapshotContains(appliedSnap, "shown=10") && snapshotContains(appliedSnap, "> api-gateway-00")

	_, _, reopenOK := sendKey(proc, live, "/", 2*time.Second, func(s emuSnapshot) bool {
		return snapshotContains(s, "filter deployments")
	})
	_, _, clearOK := sendKey(proc, live, "\x7f\x7f\x7f", 2*time.Second, func(s emuSnapshot) bool {
		return snapshotContains(s, `filter=""`) && snapshotContains(s, "shown=60")
	})
	emptySnap, _, emptyOK := sendKey(proc, live, "zzz", 2*time.Second, func(s emuSnapshot) bool {
		return snapshotContains(s, `filter="zzz"`) && snapshotContains(s, "shown=0")
	})
	emptyOK = emptyOK && snapshotContains(emptySnap, "no matches for zzz")

	restoredSnap, _, restoredOK := sendKey(proc, live, "\x1b", 2*time.Second, func(s emuSnapshot) bool {
		return !snapshotContains(s, "filter deployments") && snapshotContains(s, `filter="api"`)
	})
	restoredOK = restoredOK && snapshotContains(restoredSnap, "shown=10") && snapshotContains(restoredSnap, "> api-gateway-00")

	movedSnap, _, movedOK := sendKey(proc, live, "j", 2*time.Second, cursorIs(1))
	movedOK = movedOK && snapshotContains(movedSnap, "> api-gateway-06")

	_, _, _, finalPanics := live.snapshot()
	statsEnd, statsEndOK := proc.SampleStats()
	rep.metric("deployments: %d", len(benchDeployNames))
	rep.metric("filtered_count: %d", int64(10))
	rep.metric("modal_box_width: %d", boxWidth)
	rep.metric("modal_left: %d", leftBorder)
	rep.metric("modal_top: %d", titleY)
	addRuntimeMetrics(rep, statsStart, statsEnd, time.Since(metricsStart), statsOK && statsEndOK)
	rep.check("initial_list_rendered", initialOK, "filter=\"\" shown=60 and api-gateway-00 selected")
	rep.check("modal_opens", openOK, "/ opens the filter deployments modal")
	rep.check("modal_centered", centered, "modal left=%d want %d, title at column %d row %d", leftBorder, expectedLeft, titleX, titleY)
	rep.check("underlying_page_visible", underlyingVisible, "base header and process rows remain painted around the modal")
	rep.check("typing_filters_list", filteredOK, "typing api filters to 10 deployments behind the modal")
	rep.check("input_shows_typed_text", inputOK, "the focused input renders api at column %d", inputX)
	if !inputOK || !centered {
		for y := max(titleY-2, 0); y <= titleY+3 && y < filteredSnap.height; y++ {
			rep.note("modal row %d: %q", y, filteredSnap.text(y))
		}
	}
	rep.check("enter_applies_filter", appliedOK, "enter closes the modal and keeps filter=\"api\"")
	rep.check("modal_reopens", reopenOK, "/ opens the modal again over the applied filter")
	rep.check("backspace_clears_filter", clearOK, "three backspaces clear the reopened input")
	rep.check("empty_filter_message", emptyOK, "zzz shows 0 matches and the no matches message")
	if !emptyOK {
		for y := 0; y < min(emptySnap.height, 8); y++ {
			rep.note("empty row %d: %q", y, emptySnap.text(y))
		}
	}
	rep.check("escape_restores_filter", restoredOK, "esc restores filter=\"api\" and closes the modal")
	rep.check("navigation_after_filter", movedOK, "j moves through the filtered list to api-gateway-06")
	rep.check("process_alive", proc.Alive(), "child running after the modal flow")
	rep.check("no_panic_output", !panics && !finalPanics, "scan of child output for panic markers")
	rep.note("the modal is opened with ranch.ShowModal and its input is the only focused field")
	return rep
}
