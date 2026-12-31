//go:build linux

// Command bench measures a running ranch application through a pseudo terminal
// and a reference terminal screen. Run it from the repository root:
//
//	go run ./bench [scenario ...]
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

var scenarioNames = []string{"flood", "animation", "diff", "unicode", "latency", "resize", "memory", "files", "editor", "dashboard", "modal", "palette", "autoscroll", "firstframe"}

type options struct {
	cols       int
	rows       int
	duration   time.Duration
	probes     int
	burst      int
	storm      int
	dataSize   int64
	dataFile   string
	recordSize int
}

func main() {
	if os.Getenv("RANCH_BENCH_SCENARIO") != "" {
		runChild()
		return
	}
	var opts options
	dataSize := flag.String("data-size", "512M", "dataset size for the memory scenario, for example 512M or 5G")
	flag.IntVar(&opts.cols, "cols", 120, "PTY width")
	flag.IntVar(&opts.rows, "rows", 40, "PTY height")
	flag.DurationVar(&opts.duration, "duration", 3*time.Second, "measurement window for the flood and animation scenarios")
	flag.IntVar(&opts.probes, "probes", 20, "key probes for the latency and flood scenarios")
	flag.IntVar(&opts.burst, "burst", 1000, "keys written in the latency burst")
	flag.IntVar(&opts.storm, "storm", 60, "resize steps in the SIGWINCH storm")
	flag.StringVar(&opts.dataFile, "data-file", "", "path of the memory dataset file; defaults to the user cache directory")
	flag.IntVar(&opts.recordSize, "record-size", 64, "fixed record size of the memory dataset")
	list := flag.Bool("list", false, "list the scenarios and exit")
	flag.Parse()

	if *list {
		for _, name := range scenarioNames {
			fmt.Println(name)
		}
		return
	}
	parsed, err := parseSize(*dataSize)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench: -data-size:", err)
		os.Exit(2)
	}
	opts.dataSize = parsed

	scenarios := flag.Args()
	if len(scenarios) == 0 {
		scenarios = scenarioNames
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(2)
	}
	run := func(name string) *report {
		switch name {
		case "flood":
			return runFlood(exe, opts)
		case "animation":
			return runAnimation(exe, opts)
		case "diff":
			return runDiff(exe, opts)
		case "unicode":
			return runUnicode(exe, opts)
		case "latency":
			return runLatency(exe, opts)
		case "resize":
			return runResize(exe, opts)
		case "memory":
			return runMemory(exe, opts)
		case "files":
			return runFiles(exe, opts)
		case "editor":
			return runEditor(exe, opts)
		case "dashboard":
			return runDashboard(exe, opts)
		case "modal":
			return runModal(exe, opts)
		case "palette":
			return runPalette(exe, opts)
		case "autoscroll":
			return runAutoscroll(exe, opts)
		case "firstframe":
			return runFirstFrame(exe, opts)
		default:
			fmt.Fprintf(os.Stderr, "bench: unknown scenario %q\nscenarios: %s\n", name, strings.Join(scenarioNames, ", "))
			os.Exit(2)
			return nil
		}
	}
	reports := runScenarios(scenarios, run)
	failed := false
	for _, rep := range reports {
		if rep.failed() {
			failed = true
		}
	}
	printReports(os.Stdout, reports)
	if len(reports) > 1 {
		fmt.Println()
		printSummary(os.Stdout, reports)
	} else {
		fmt.Println()
	}
	if failed {
		os.Exit(1)
	}
}

type checkResult struct {
	name   string
	ok     bool
	detail string
}

type metricEntry struct {
	name  string
	value string
}

type report struct {
	name    string
	size    string
	metrics []metricEntry
	checks  []checkResult
	notes   []string
}

func newReport(name string, opts options) *report {
	return &report{name: name, size: fmt.Sprintf("%dx%d", opts.cols, opts.rows)}
}

func (r *report) metric(format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	name, value, _ := strings.Cut(text, ": ")
	r.metrics = append(r.metrics, metricEntry{name: name, value: value})
}

func (r *report) check(name string, ok bool, format string, args ...any) {
	r.checks = append(r.checks, checkResult{name: name, ok: ok, detail: fmt.Sprintf(format, args...)})
}

func (r *report) note(format string, args ...any) {
	r.notes = append(r.notes, fmt.Sprintf(format, args...))
}

func (r *report) failed() bool {
	for _, c := range r.checks {
		if !c.ok {
			return true
		}
	}
	return false
}

func runFirstFrame(exe string, opts options) *report {
	rep := newReport("firstframe", opts)
	const runs = 10
	var samplesMs []float64
	for i := 0; i < runs; i++ {
		spawnStart := time.Now()
		proc, live, err := launch(exe, "firstframe", nil, opts.cols, opts.rows)
		if err != nil {
			rep.check("launch", false, "%v", err)
			return rep
		}
		_, ok := waitInitial(live, "static row", 5*time.Second)
		firstMs := float64(time.Since(spawnStart).Microseconds()) / 1000.0
		_, _, _, panics := live.snapshot()
		proc.Close()
		if !ok {
			rep.check("first_frame", false, "no firstframe header on the reference screen")
			return rep
		}
		if panics {
			rep.check("no_panic_output", false, "panic markers in child output")
			return rep
		}
		samplesMs = append(samplesMs, firstMs)
	}
	p50, p95, p99, maxValue := summarizeLatency(samplesMs)
	rep.metric("runs: %d", runs)
	rep.metric("first_frame_ms: p50=%.3f p95=%.3f p99=%.3f max=%.3f", p50, p95, p99, maxValue)
	rep.metric("first_frame_us_p50: %.1f", p50*1000)
	rep.check("first_frame_seen", len(samplesMs) == runs, "%d/%d runs rendered a first frame", len(samplesMs), runs)
	rep.check("no_panic_output", true, "scan of child output for panic markers")
	rep.note("spawn to first decoded frame includes exec, Go runtime startup, PTY setup, first Measure/Paint, encode, and reference emulator decode")
	return rep
}

func launch(exe, scenario string, extraEnv []string, cols, rows int) (*ptyProcess, *liveScreen, error) {
	env := append(os.Environ(), "RANCH_BENCH_SCENARIO="+scenario)
	env = append(env, extraEnv...)
	client, childEnd, err := openTelemetryPair()
	if err != nil {
		return nil, nil, err
	}
	env = append(env, "RANCH_BENCH_TELEMETRY_FD=3")
	proc, err := startPTY(exe, nil, env, cols, rows, childEnd)
	_ = childEnd.Close()
	if err != nil {
		client.Close()
		return nil, nil, err
	}
	proc.telemetry = client
	return proc, newLiveScreen(cols, rows, proc), nil
}

// waitChildFrames polls the child's telemetry until it reports want completed
// frames or the timeout passes.
func waitChildFrames(proc *ptyProcess, want uint64, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if stats, ok := proc.SampleStats(); ok && stats.Frames >= want {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(time.Millisecond)
	}
}

// addRuntimeMetrics appends the child's allocation, GC, and frame-operation
// metrics for the window between two runtime samples. One op is one completed
// render frame, matching the per-op units of Go benchmarks.
func addRuntimeMetrics(rep *report, start, end childStats, elapsed time.Duration, ok bool) {
	if !ok {
		rep.note("child runtime telemetry unavailable")
		return
	}
	frames := end.Frames - start.Frames
	allocs := end.Allocs - start.Allocs
	allocBytes := end.AllocBytes - start.AllocBytes
	gcCycles := end.GCCycles - start.GCCycles
	gcPauseMs := float64(end.GCPauseNs-start.GCPauseNs) / 1e6
	gcCPU := end.GCCPUSeconds - start.GCCPUSeconds
	totalCPU := end.TotalCPUSeconds - start.TotalCPUSeconds
	ops := max(frames, 1)
	seconds := max(elapsed.Seconds(), 0.001)
	rep.metric("ops: %d", frames)
	rep.metric("ops_sec: %.1f", float64(frames)/seconds)
	rep.metric("allocs: %d", allocs)
	rep.metric("alloc_bytes: %d", allocBytes)
	rep.metric("allocs_per_op: %.1f", float64(allocs)/float64(ops))
	rep.metric("alloc_bytes_per_op: %.0f", float64(allocBytes)/float64(ops))
	rep.metric("frees: %d", end.Frees-start.Frees)
	rep.metric("gc_cycles: %d", gcCycles)
	rep.metric("gc_pause_ms: %.2f", gcPauseMs)
	if totalCPU > 0 {
		rep.metric("gc_cpu_fraction: %.4f", gcCPU/totalCPU)
	}
	rep.metric("heap_alloc_mib: %.1f", float64(end.HeapAlloc)/(1<<20))
	rep.metric("heap_sys_mib: %.1f", float64(end.HeapSys)/(1<<20))
	rep.metric("runtime_sys_mib: %.1f", float64(end.Sys)/(1<<20))
}

func msSince(t time.Time) float64 {
	return float64(time.Since(t).Microseconds()) / 1000.0
}

func snapshotContains(s emuSnapshot, token string) bool {
	for y := 0; y < s.height; y++ {
		if strings.Contains(s.text(y), token) {
			return true
		}
	}
	return false
}

func waitInitial(live *liveScreen, token string, timeout time.Duration) (emuSnapshot, bool) {
	return live.waitFor(timeout, func(s emuSnapshot) bool { return snapshotContains(s, token) })
}

func fieldInt(s emuSnapshot, row int, key string) (int64, bool) {
	line := s.text(row)
	needle := key + "="
	pos := strings.Index(line, needle)
	if pos < 0 {
		return 0, false
	}
	rest := line[pos+len(needle):]
	end := 0
	for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}
	value, err := strconv.ParseInt(rest[:end], 10, 64)
	return value, err == nil
}

func summarizeLatency(samples []float64) (p50, p95, p99, maxValue float64) {
	if len(samples) == 0 {
		return 0, 0, 0, 0
	}
	sorted := append([]float64(nil), samples...)
	slices.Sort(sorted)
	pick := func(p float64) float64 {
		idx := int(math.Ceil(p/100*float64(len(sorted)))) - 1
		return sorted[min(max(idx, 0), len(sorted)-1)]
	}
	return pick(50), pick(95), pick(99), sorted[len(sorted)-1]
}

func formatLatency(samples []float64) string {
	p50, p95, p99, maxValue := summarizeLatency(samples)
	return fmt.Sprintf("p50=%.2fms p95=%.2fms p99=%.2fms max=%.2fms n=%d", p50, p95, p99, maxValue, len(samples))
}

func runFlood(exe string, opts options) *report {
	rep := newReport("flood", opts)
	proc, live, err := launch(exe, "flood", nil, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	if _, ok := waitInitial(live, "produced=", 5*time.Second); !ok {
		rep.check("first_frame", false, "no flood header on the reference screen")
		return rep
	}
	statsStart, statsOK := proc.SampleStats()
	startSnap, _, _, _ := live.snapshot()
	startProduced, _ := fieldInt(startSnap, 0, "produced")
	startBytes := live.bytesNow()
	startTime := time.Now()

	probes := max(opts.probes, 1)
	sent := 0
	var during []float64
	for i := 0; i < probes; i++ {
		slot := startTime.Add(time.Duration(float64(opts.duration) * float64(i+1) / float64(probes)))
		if wait := time.Until(slot); wait > 0 {
			time.Sleep(wait)
		}
		sent++
		t0 := time.Now()
		if _, err := proc.Write([]byte("j")); err != nil {
			break
		}
		pred := func(s emuSnapshot) bool {
			v, ok := fieldInt(s, 0, "keys")
			return ok && int(v) >= sent
		}
		if _, ok := live.waitFor(2*time.Second, pred); ok {
			during = append(during, msSince(t0))
		} else {
			live.waitFor(5*time.Second, pred)
		}
	}
	if wait := time.Until(startTime.Add(opts.duration)); wait > 0 {
		time.Sleep(wait)
	}
	elapsed := time.Since(startTime).Seconds()
	pauseSnap, _, _, _ := live.snapshot()
	pausedProduced, _ := fieldInt(pauseSnap, 0, "produced")
	if _, err := proc.Write([]byte("p")); err != nil {
		rep.check("pause_write", false, "%v", err)
	}
	stable := false
	lastProduced := int64(-1)
	var stableSince time.Time
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snap, _, _, _ := live.snapshot()
		value, ok := fieldInt(snap, 0, "produced")
		if ok && value == lastProduced {
			if time.Since(stableSince) >= 40*time.Millisecond {
				stable = true
				break
			}
		} else if ok {
			lastProduced = value
			stableSince = time.Now()
		}
		time.Sleep(4 * time.Millisecond)
	}
	var idle []float64
	for i := 0; i < probes; i++ {
		sent++
		t0 := time.Now()
		if _, err := proc.Write([]byte("j")); err != nil {
			break
		}
		pred := func(s emuSnapshot) bool {
			v, ok := fieldInt(s, 0, "keys")
			return ok && int(v) >= sent
		}
		if _, ok := live.waitFor(2*time.Second, pred); ok {
			idle = append(idle, msSince(t0))
		} else {
			live.waitFor(5*time.Second, pred)
		}
	}
	finalSnap, finalBytes, _, panics := live.snapshot()
	statsEnd, statsEndOK := proc.SampleStats()
	finalKeys, _ := fieldInt(finalSnap, 0, "keys")
	finalProduced, _ := fieldInt(finalSnap, 0, "produced")
	delta := max(pausedProduced-startProduced, 0)
	rep.metric("lines_produced: %d", delta)
	rep.metric("lines_per_sec: %.0f", float64(delta)/max(elapsed, 0.001))
	rep.metric("bytes_sec: %.0f", float64(finalBytes-startBytes)/max(elapsed, 0.001))
	rep.metric("key_latency_under_flood_ms: %s", formatLatency(during))
	rep.metric("key_latency_idle_ms: %s", formatLatency(idle))
	rep.metric("produced_final: %d", finalProduced)
	addRuntimeMetrics(rep, statsStart, statsEnd, time.Since(startTime), statsOK && statsEndOK)
	rep.check("responded_to_keys_during_flood", len(during) == probes, "%d/%d probes answered within 2s", len(during), probes)
	rep.check("producer_paused", stable, "produced stable at %d", lastProduced)
	rep.check("no_lost_keys", int(finalKeys) == sent, "keys=%d want %d", finalKeys, sent)
	rep.check("no_panic_output", !panics, "scan of child output for panic markers")
	rep.note("the producer runs unthrottled; latency is key write to reference screen update")
	return rep
}

func runAnimation(exe string, opts options) *report {
	rep := newReport("animation", opts)
	proc, live, err := launch(exe, "animation", nil, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	snap, ok := waitInitial(live, "frame=", 5*time.Second)
	if !ok {
		rep.check("first_frame", false, "no animation header on the reference screen")
		return rep
	}
	rep.check("first_frame_size", snapshotContains(snap, fmt.Sprintf("size=%dx%d", opts.cols, opts.rows)), "frame header reports size=%dx%d", opts.cols, opts.rows)
	cpu0, _ := procCPUSeconds(proc.PID())
	statsStart, statsOK := proc.SampleStats()
	startBytes := live.bytesNow()
	start := time.Now()
	deadline := start.Add(opts.duration)
	lastFrame, _ := fieldInt(snap, 0, "frame")
	lastTime := start
	updates := 0
	dropped := 0
	var intervals []float64
	for time.Now().Before(deadline) {
		next, ok := live.waitFor(time.Until(deadline), func(s emuSnapshot) bool {
			v, ok := fieldInt(s, 0, "frame")
			return ok && v > lastFrame
		})
		now := time.Now()
		value, okValue := fieldInt(next, 0, "frame")
		if !ok || !okValue {
			break
		}
		intervals = append(intervals, float64(now.Sub(lastTime).Microseconds())/1000.0)
		if jump := value - lastFrame; jump > 1 {
			dropped += int(jump - 1)
		}
		updates++
		lastFrame = value
		lastTime = now
	}
	elapsed := time.Since(start).Seconds()
	cpu1, _ := procCPUSeconds(proc.PID())
	statsEnd, statsEndOK := proc.SampleStats()
	_, _, clears, panics := live.snapshot()
	bytes := live.bytesNow() - startBytes
	_, _, _, maxInterval := summarizeLatency(intervals)
	fps := float64(updates) / max(elapsed, 0.001)
	rep.metric("updates: %d", updates)
	rep.metric("fps_observed: %.1f", fps)
	rep.metric("frame_interval_ms: %s", formatLatency(intervals))
	rep.metric("dropped_counter_jumps: %d", dropped)
	rep.metric("cpu_pct_one_core: %.1f", (cpu1-cpu0)/max(elapsed, 0.001)*100)
	rep.metric("bytes_sec: %.0f", float64(bytes)/max(elapsed, 0.001))
	rep.metric("bytes_per_update: %.0f", float64(bytes)/max(float64(updates), 1))
	rep.metric("screen_clears: %d", clears)
	addRuntimeMetrics(rep, statsStart, statsEnd, time.Since(start), statsOK && statsEndOK)
	rep.check("animation_advanced", updates > 0, "%d displayed frame changes", updates)
	rep.check("no_long_stall", updates == 0 || maxInterval < 1000, "longest frame gap %.2fms", maxInterval)
	rep.check("process_alive", proc.Alive(), "child running after measurement")
	rep.check("no_panic_output", !panics, "scan of child output for panic markers")
	rep.note("frame intervals are observed in the reference screen; a 60 FPS budget is 16.7ms per frame")
	return rep
}

func runDiff(exe string, opts options) *report {
	rep := newReport("diff", opts)
	proc, live, err := launch(exe, "diff", nil, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	if _, ok := waitInitial(live, "bit=0", 5*time.Second); !ok {
		rep.check("first_frame", false, "no diff header on the reference screen")
		return rep
	}
	live.waitQuiet(40*time.Millisecond, 2*time.Second)
	statsStart, statsOK := proc.SampleStats()
	metricsStart := time.Now()
	base, baseBytes, _, _ := live.snapshot()
	if _, err := proc.Write([]byte("1")); err != nil {
		rep.check("single_write", false, "%v", err)
	}
	singleOK := false
	if _, ok := live.waitFor(2*time.Second, func(s emuSnapshot) bool {
		v, ok := fieldInt(s, 0, "bit")
		return ok && v == 1
	}); ok {
		singleOK = true
	}
	live.waitQuiet(40*time.Millisecond, 2*time.Second)
	oneSnap, oneBytes, _, _ := live.snapshot()
	singleBytes := oneBytes - baseBytes
	singleCells := changedCells(base, oneSnap)

	_, _ = proc.Write([]byte("0"))
	live.waitFor(2*time.Second, func(s emuSnapshot) bool {
		v, ok := fieldInt(s, 0, "bit")
		return ok && v == 0
	})
	live.waitQuiet(40*time.Millisecond, 2*time.Second)
	preFull, preFullBytes, _, _ := live.snapshot()
	if _, err := proc.Write([]byte("f")); err != nil {
		rep.check("full_write", false, "%v", err)
	}
	fullOK := false
	if _, ok := live.waitFor(3*time.Second, func(s emuSnapshot) bool {
		v, ok := fieldInt(s, 0, "invert")
		return ok && v == 1
	}); ok {
		fullOK = true
	}
	live.waitQuiet(80*time.Millisecond, 3*time.Second)
	fullSnap, fullBytesNow, _, panics := live.snapshot()
	statsEnd, statsEndOK := proc.SampleStats()
	fullBytes := fullBytesNow - preFullBytes
	fullCells := changedCells(preFull, fullSnap)
	totalCells := fullSnap.width * fullSnap.height

	rep.metric("single_cell_changed: %d", singleCells)
	rep.metric("single_cell_bytes: %d", singleBytes)
	rep.metric("full_frame_changed: %d", fullCells)
	rep.metric("full_frame_bytes: %d", fullBytes)
	rep.metric("frame_cells: %d", totalCells)
	if fullBytes > 0 {
		rep.metric("single_to_full_ratio: %.5f", float64(singleBytes)/float64(fullBytes))
	}
	rep.metric("bytes_per_changed_cell_full: %.2f", float64(fullBytes)/max(float64(fullCells), 1))
	addRuntimeMetrics(rep, statsStart, statsEnd, time.Since(metricsStart), statsOK && statsEndOK)
	rep.check("single_cell_update_seen", singleOK, "header reported bit=1")
	rep.check("single_cell_touched_one_cell", singleCells == 1, "changed cells=%d", singleCells)
	rep.check("single_cell_bytes_minimal", singleBytes > 0 && singleBytes <= 64, "PTY bytes for one changed cell=%d", singleBytes)
	rep.check("full_frame_update_seen", fullOK, "header reported invert=1")
	rep.check("full_change_repaints_screen", fullCells > totalCells/2, "changed cells=%d of %d", fullCells, totalCells)
	rep.check("single_change_much_cheaper", singleBytes*10 < fullBytes, "single=%d bytes vs full=%d bytes", singleBytes, fullBytes)
	rep.check("no_panic_output", !panics, "scan of child output for panic markers")
	rep.note("bytes are PTY output between settled frames; cells are diffs of the reference screen")
	return rep
}

func runUnicode(exe string, opts options) *report {
	rep := newReport("unicode", opts)
	proc, live, err := launch(exe, "unicode", nil, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	if _, ok := waitInitial(live, "unicode layout torture", 5*time.Second); !ok {
		rep.check("first_frame", false, "no unicode layout on the reference screen")
		return rep
	}
	live.waitQuiet(80*time.Millisecond, 2*time.Second)
	snap, _, _, panics := live.snapshot()
	boxW := min(unicodeBoxWidth, max(opts.cols, 4))
	inner := len(unicodeRows)

	leftOK := true
	rightPositions := make([]int, 0, inner)
	for y := 1; y <= inner && y < snap.height; y++ {
		if snap.cell(0, y).text != "│" {
			leftOK = false
		}
		right := -1
		for x := snap.width - 1; x >= 0; x-- {
			if snap.cell(x, y).text == "│" {
				right = x
				break
			}
		}
		rightPositions = append(rightPositions, right)
	}
	aligned := true
	for _, x := range rightPositions {
		if x != boxW-1 {
			aligned = false
		}
	}
	topOK := snap.cell(0, 0).text == "┌" && snap.cell(boxW-1, 0).text == "┐"
	bottomOK := snap.height > inner+1 && snap.cell(0, inner+1).text == "└" && snap.cell(boxW-1, inner+1).text == "┘"
	outsideClean := true
	for y := 0; y < min(inner+2, snap.height); y++ {
		for x := boxW; x < snap.width; x++ {
			cell := snap.cell(x, y)
			if cell.text != "" || cell.cont {
				outsideClean = false
			}
		}
	}
	statsStart, statsOK := proc.SampleStats()
	metricsStart := time.Now()
	probes := max(opts.probes, 1)
	redraws := 0
	for i := 0; i < probes; i++ {
		if _, err := proc.Write([]byte("x")); err != nil {
			break
		}
		if waitChildFrames(proc, statsStart.Frames+uint64(i+1), 2*time.Second) {
			redraws++
		}
	}
	statsEnd, statsEndOK := proc.SampleStats()
	finalSnap, _, _, finalPanics := live.snapshot()
	rep.metric("box_width: %d", boxW)
	rep.metric("redraw_probes: %d", probes)
	rep.metric("right_border_columns: %v", rightPositions)
	addRuntimeMetrics(rep, statsStart, statsEnd, time.Since(metricsStart), statsOK && statsEndOK)
	rep.check("left_border_intact", leftOK, "left border at column 0 on all content rows")
	rep.check("right_border_column", aligned, "right border at column %d on all content rows", boxW-1)
	rep.check("top_bottom_corners", topOK && bottomOK, "top=%t bottom=%t", topOK, bottomOK)
	rep.check("content_stays_inside_box", outsideClean, "no cells outside columns 0..%d", boxW-1)
	rep.check("redraw_probes_answered", redraws == probes, "%d/%d key probes rendered a frame", redraws, probes)
	for _, token := range []string{
		"cjk: 日本語テキスト 中文 한국어 abc",
		"emoji: 👨‍👩‍👧‍👦 👍🏽 🇺🇸 ok",
		"combining: cafe\u0301 nai\u0308ve a\u0308 ok",
		"bidi: Hello שלום مرحبا world ok",
		"end marker: unicode check done",
	} {
		rep.check("row_content: "+strings.Split(token, ":")[0], snapshotContains(finalSnap, token), "expected text %q", token)
	}
	rep.check("no_panic_output", !panics && !finalPanics, "scan of child output for panic markers")
	if !aligned || !topOK || !bottomOK {
		for y := 0; y <= inner+1 && y < snap.height; y++ {
			rep.note("row %d: %q", y, snap.text(y))
		}
	}
	rep.note("the reference emulator segments grapheme clusters with the in-repo Unicode tables; terminals that render ZWJ sequences differently can disagree")
	rep.note("BiDi rows are checked in logical order; visual reordering is terminal-side")
	return rep
}

func runLatency(exe string, opts options) *report {
	rep := newReport("latency", opts)
	proc, live, err := launch(exe, "latency", nil, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	if _, ok := waitInitial(live, "keys=0", 5*time.Second); !ok {
		rep.check("first_frame", false, "no latency header on the reference screen")
		return rep
	}
	statsStart, statsOK := proc.SampleStats()
	metricsStart := time.Now()
	probes := max(opts.probes, 1)
	sent := 0
	var idle []float64
	for i := 0; i < probes; i++ {
		sent++
		t0 := time.Now()
		if _, err := proc.Write([]byte("a")); err != nil {
			break
		}
		pred := func(s emuSnapshot) bool {
			v, ok := fieldInt(s, 0, "keys")
			return ok && int(v) >= sent
		}
		if _, ok := live.waitFor(2*time.Second, pred); ok {
			idle = append(idle, msSince(t0))
		} else {
			live.waitFor(5*time.Second, pred)
		}
	}

	burst := max(opts.burst, 1)
	beforeBurst := sent
	expectedBurst := beforeBurst + burst
	chunk := make([]byte, burst)
	for i := range chunk {
		chunk[i] = 'a'
	}
	burstStart := time.Now()
	for off := 0; off < burst; {
		n := min(256, burst-off)
		if _, err := proc.Write(chunk[off : off+n]); err != nil {
			break
		}
		off += n
	}
	settled := false
	lastKeys := int64(-1)
	lastChange := time.Now()
	burstDeadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(burstDeadline) {
		snap, _, _, _ := live.snapshot()
		keys, ok := fieldInt(snap, 0, "keys")
		if ok && int(keys) >= expectedBurst {
			settled = true
			break
		}
		if !ok || keys != lastKeys {
			lastKeys = keys
			lastChange = time.Now()
		}
		if time.Since(lastChange) >= 300*time.Millisecond {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	burstElapsed := time.Since(burstStart)
	time.Sleep(20 * time.Millisecond)
	burstSnap, _, _, _ := live.snapshot()
	finalBurstKeys, _ := fieldInt(burstSnap, 0, "keys")

	postTarget := int(finalBurstKeys) + 1
	postStart := time.Now()
	_, _ = proc.Write([]byte("a"))
	postOK := false
	if _, ok := live.waitFor(2*time.Second, func(s emuSnapshot) bool {
		v, ok := fieldInt(s, 0, "keys")
		return ok && int(v) >= postTarget
	}); ok {
		postOK = true
	}
	postLatency := msSince(postStart)
	statsEnd, statsEndOK := proc.SampleStats()
	finalSnap, _, _, panics := live.snapshot()
	finalKeys, _ := fieldInt(finalSnap, 0, "keys")
	expectedTotal := probes + burst + 1

	rep.metric("idle_key_latency_ms: %s", formatLatency(idle))
	rep.metric("burst_keys: %d", burst)
	rep.metric("burst_settle_ms: %.2f", float64(burstElapsed.Microseconds())/1000.0)
	rep.metric("burst_throughput_keys_sec: %.0f", float64(burst)/max(burstElapsed.Seconds(), 0.001))
	rep.metric("post_burst_key_latency_ms: %.2f", postLatency)
	rep.metric("final_keys: %d", finalKeys)
	addRuntimeMetrics(rep, statsStart, statsEnd, time.Since(metricsStart), statsOK && statsEndOK)
	rep.check("idle_probes_answered", len(idle) == probes, "%d/%d probes within 2s", len(idle), probes)
	rep.check("burst_settled", settled && int(finalBurstKeys) == expectedBurst, "keys=%d want %d", finalBurstKeys, expectedBurst)
	rep.check("post_burst_responded", postOK, "probe answered=%t latency=%.2fms", postOK, postLatency)
	rep.check("no_lost_keys", int(finalKeys) == expectedTotal, "keys=%d want %d", finalKeys, expectedTotal)
	rep.check("no_panic_output", !panics, "scan of child output for panic markers")
	rep.note("a burst is contiguous printable key bytes; ranch ignores terminal paste events")
	return rep
}

func runResize(exe string, opts options) *report {
	rep := newReport("resize", opts)
	proc, live, err := launch(exe, "resize", nil, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	if _, ok := waitInitial(live, "size=", 5*time.Second); !ok {
		rep.check("first_frame", false, "no resize app header on the reference screen")
		return rep
	}
	statsStart, statsOK := proc.SampleStats()
	metricsStart := time.Now()
	storm := max(opts.storm, 1)
	start := time.Now()
	for i := 0; i < storm; i++ {
		var cols, rows int
		switch i % 5 {
		case 0:
			cols, rows = 10, 5
		case 1:
			cols, rows = 14, 6
		case 2:
			cols, rows = 20, 8
		case 3:
			cols, rows = max(opts.cols-8, 12), max(opts.rows-3, 6)
		default:
			cols, rows = min(opts.cols+4, 200), min(opts.rows+2, 80)
		}
		if cols == opts.cols && rows == opts.rows {
			rows++
		}
		if err := proc.Resize(cols, rows); err != nil {
			rep.check("storm_resize", false, "resize %dx%d: %v", cols, rows, err)
			break
		}
		live.resize(cols, rows)
		time.Sleep(time.Duration(1+(i%3)) * time.Millisecond)
	}
	finalStart := time.Now()
	_ = proc.Resize(opts.cols, opts.rows)
	live.resize(opts.cols, opts.rows)
	want := fmt.Sprintf("size=%dx%d", opts.cols, opts.rows)
	finalSnap, sizeOK := live.waitFor(5*time.Second, func(s emuSnapshot) bool { return snapshotContains(s, want) })
	if sizeOK {
		live.waitQuiet(20*time.Millisecond, 2*time.Second)
		finalSnap, _, _, _ = live.snapshot()
	}
	settleMs := msSince(finalStart)
	stormMs := float64(time.Since(start).Microseconds()) / 1000.0
	statsEnd, statsEndOK := proc.SampleStats()
	_, _, clears, panics := live.snapshot()
	sizeRendered := sizeOK && snapshotContains(finalSnap, want)
	borderOK := sizeOK && borderIntact(finalSnap)
	rep.metric("storm_steps: %d", storm)
	rep.metric("storm_ms: %.1f", stormMs)
	rep.metric("settle_ms: %.2f", settleMs)
	rep.metric("screen_clears: %d", clears)
	addRuntimeMetrics(rep, statsStart, statsEnd, time.Since(metricsStart), statsOK && statsEndOK)
	rep.check("process_alive", proc.Alive(), "child running after storm")
	rep.check("no_panic_output", !panics, "scan of child output for panic markers")
	rep.check("final_size_rendered", sizeRendered, "reference screen reports %s", want)
	rep.check("final_border_intact", borderOK, "full-viewport border at %dx%d", opts.cols, opts.rows)
	rep.note("screen clears are counted as 2J sequences; flicker is not directly observable in the reference model")
	return rep
}

// borderIntact reports whether the snapshot shows the full viewport border.
func borderIntact(snap emuSnapshot) bool {
	topRow := snap.text(0)
	bottomRow := snap.text(snap.height - 1)
	if !strings.HasPrefix(topRow, "┌") || !strings.HasSuffix(strings.TrimRight(topRow, " "), "┐") ||
		!strings.HasPrefix(bottomRow, "└") || !strings.HasSuffix(strings.TrimRight(bottomRow, " "), "┘") {
		return false
	}
	for y := 1; y < snap.height-1; y++ {
		if snap.cell(0, y).text != "│" || snap.cell(snap.width-1, y).text != "│" {
			return false
		}
	}
	return true
}

func runMemory(exe string, opts options) *report {
	rep := newReport("memory", opts)
	rep.check("supported_platform", true, "linux mmap and /proc metrics")
	recordSize := max(opts.recordSize, 1)
	size := opts.dataSize
	if size <= 0 {
		rep.check("data_size", false, "data size must be positive")
		return rep
	}
	size -= size % int64(recordSize)
	dataFile := opts.dataFile
	if dataFile == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			cache = "."
		}
		dir := filepath.Join(cache, "ranch-bench")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			rep.check("data_dir", false, "%v", err)
			return rep
		}
		dataFile = filepath.Join(dir, fmt.Sprintf("records-%d.bin", size))
	}
	genStart := time.Now()
	created, err := ensureDataFile(dataFile, size, recordSize)
	if err != nil {
		rep.check("data_file", false, "%v", err)
		return rep
	}
	genMs := msSince(genStart)
	rep.metric("data_file: %s", dataFile)
	rep.metric("data_size_mib: %.1f", float64(size)/(1<<20))
	rep.metric("record_size: %d", recordSize)
	rep.metric("data_setup_ms: %.1f", genMs)
	rep.note("data_setup_ms is fixture creation or reuse, not part of the measured app time; created=%t", created)

	extra := []string{
		"RANCH_BENCH_DATA_FILE=" + dataFile,
		"RANCH_BENCH_RECORD=" + strconv.Itoa(recordSize),
	}
	spawnStart := time.Now()
	proc, live, err := launch(exe, "memory", extra, opts.cols, opts.rows)
	if err != nil {
		rep.check("launch", false, "%v", err)
		return rep
	}
	defer proc.Close()
	firstSnap, ok := waitInitial(live, "line=", 10*time.Second)
	firstMs := msSince(spawnStart)
	if !ok {
		rep.check("first_frame", false, "no memory header on the reference screen")
		return rep
	}
	total, _ := fieldInt(firstSnap, 0, "total")
	firstLine, _ := fieldInt(firstSnap, 0, "line")
	rssFirst, _ := procRSSBytes(proc.PID())
	statsStart, statsOK := proc.SampleStats()
	metricsStart := time.Now()
	rows := max(opts.rows-1, 1)
	expectedBottom := max(total-int64(rows), 0)

	if _, err := proc.Write([]byte("b")); err != nil {
		rep.check("jump_write", false, "%v", err)
	}
	jumpStart := time.Now()
	jumped := false
	if _, ok := live.waitFor(3*time.Second, func(s emuSnapshot) bool {
		v, ok := fieldInt(s, 0, "line")
		return ok && v == expectedBottom
	}); ok {
		jumped = true
	}
	jumpMs := msSince(jumpStart)
	live.waitQuiet(30*time.Millisecond, time.Second)
	jumpSnap, _, _, panics := live.snapshot()
	rssAfter, _ := procRSSBytes(proc.PID())
	bottomPrefix := fmt.Sprintf("%08d", expectedBottom)
	bottomOK := jumped && strings.HasPrefix(jumpSnap.text(1), bottomPrefix)

	_, _ = proc.Write([]byte("g"))
	topOK := false
	if _, ok := live.waitFor(3*time.Second, func(s emuSnapshot) bool {
		v, ok := fieldInt(s, 0, "line")
		return ok && v == 0
	}); ok {
		live.waitQuiet(30*time.Millisecond, time.Second)
		topSnap, _, _, _ := live.snapshot()
		topOK = strings.HasPrefix(topSnap.text(1), "00000000")
	}
	rssMiB := func(v int64) float64 { return float64(v) / (1 << 20) }
	deltaRSS := rssAfter - rssFirst
	statsEnd, statsEndOK := proc.SampleStats()
	rep.metric("records: %d", total)
	rep.metric("time_to_first_frame_ms: %.2f", firstMs)
	rep.metric("rss_first_mib: %.1f", rssMiB(rssFirst))
	rep.metric("rss_after_jump_mib: %.1f", rssMiB(rssAfter))
	rep.metric("rss_delta_mib: %.1f", rssMiB(deltaRSS))
	rep.metric("jump_latency_ms: %.2f", jumpMs)
	addRuntimeMetrics(rep, statsStart, statsEnd, time.Since(metricsStart), statsOK && statsEndOK)
	rep.check("first_frame_line_zero", ok && firstLine == 0 && total > 0, "line=%d total=%d", firstLine, total)
	rep.check("bottom_jump_reached", bottomOK, "line=%d row1_prefix=%q want %q", expectedBottom, jumpSnap.text(1), bottomPrefix)
	rep.check("top_reset_reached", topOK, "row 1 starts with 00000000 after g")
	rep.check("first_frame_under_1s", firstMs < 1000, "time to first frame %.2fms", firstMs)
	rep.check("rss_growth_bounded", deltaRSS < 64<<20, "RSS grew %.1f MiB after jumping to the last records", rssMiB(deltaRSS))
	rep.check("process_alive", proc.Alive(), "child running after jump")
	rep.check("no_panic_output", !panics, "scan of child output for panic markers")
	rep.note("first frame includes process launch, Go runtime startup, file open, and mmap; file page cache is warm after fixture creation")
	rep.note("RSS includes file-backed mmap pages the app touches; the virtual mapping is much larger than RSS")
	return rep
}

func parseSize(text string) (int64, error) {
	text = strings.TrimSpace(strings.ToUpper(text))
	mult := int64(1)
	if len(text) > 0 {
		switch text[len(text)-1] {
		case 'K':
			mult = 1 << 10
			text = text[:len(text)-1]
		case 'M':
			mult = 1 << 20
			text = text[:len(text)-1]
		case 'G':
			mult = 1 << 30
			text = text[:len(text)-1]
		}
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, err
	}
	return value * mult, nil
}

// ensureDataFile creates or reuses a fixed-record dataset. It returns whether
// the file was created by this call.
func ensureDataFile(path string, size int64, recordSize int) (bool, error) {
	if st, err := os.Stat(path); err == nil && st.Size() == size {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	record := make([]byte, recordSize)
	for i := range record {
		record[i] = ' '
	}
	copy(record, "ranch bench data record")
	record[recordSize-1] = '\n'
	chunk := max((1<<20/recordSize)*recordSize, recordSize)
	buf := make([]byte, chunk)
	for i := 0; i+recordSize <= len(buf); i += recordSize {
		copy(buf[i:i+recordSize], record)
	}
	tmp := path + ".tmp"
	file, err := os.Create(tmp)
	if err != nil {
		return false, err
	}
	written := int64(0)
	for written < size {
		n := int64(len(buf))
		if remaining := size - written; remaining < n {
			n = remaining
		}
		if _, err := file.Write(buf[:n]); err != nil {
			_ = file.Close()
			_ = os.Remove(tmp)
			return false, err
		}
		written += n
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tmp)
		return false, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return false, err
	}
	return true, nil
}
