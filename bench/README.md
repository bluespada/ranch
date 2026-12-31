# Bench harness for whole-application performance checks

`bench` runs a real ranch application in a pseudo terminal, decodes its terminal output into a reference screen, validates observable screen properties, and reports timing alongside process runtime cost. The harness answers two questions. It determines whether the application rendered the expected cells and measures the cost of producing that output.

The implementation is contained in this directory and depends only on the Go standard library and this module. It does not invoke vtebench, notcurses-demo, or hyperfine.

## Summary

- A child process runs the application on a PTY through `ranch.Runtime.Render`. Rendering, state application, scope evaluation, diffing, escape-sequence encoding, and PTY writes execute in that child.
- The reference terminal model in `emulator.go` decodes terminal output into cells. Checks therefore evaluate the screen a terminal would display, and an application cannot pass by skipping paint or emitting fewer cells than the screen requires.
- The parent prints one `Checks` table that lists every invariant across all scenarios, then one `Metrics` table that holds every observation and runtime telemetry at the very bottom, and multi-scenario runs end with a `Summary` table. Failing checks appear alongside passing checks. A full run is therefore three tables; a single-scenario run prints two. Scenario reports are pooled and printed once the run finishes, and multi-scenario runs end with a summary table. Tables fit the output terminal when stdout is one and stay within 110 columns otherwise, wrap long details, and use color only when stdout is a terminal and `NO_COLOR` is unset. On a terminal, a spinner on stderr shows the running scenario while the scenarios execute on a `ranch.Go` worker.
- Every scenario reports runtime cost over its measured window, including `ops` (completed render frames), `ops_sec`, `allocs`, `alloc_bytes`, `allocs_per_op`, `alloc_bytes_per_op`, `frees`, `gc_cycles`, `gc_pause_ms`, `gc_cpu_fraction`, `heap_alloc_mib`, `heap_sys_mib`, and `runtime_sys_mib`.
- A single execution constitutes one observation. Statistical comparisons require repeated runs on the same machine and Go version. Component microbenchmarks remain in `*_test.go` files and are compared with `benchstat`.

## Architecture

- The parent re-executes its own binary with `RANCH_BENCH_SCENARIO` set. `launch` opens a PTY, passes `RANCH_BENCH_TELEMETRY_FD=3` for the runtime channel, and starts the child.
- The child renders on the alternate screen at 60 FPS with mouse reporting, hover, and the `Ctrl+C` quit key disabled, so measured output carries frame data only. `Close` sends `Ctrl+C` and kills the child if it does not exit.
- Runtime telemetry uses a Unix socket pair. The parent requests snapshots at the start and end of a scenario, so allocation and GC deltas cover the measured window and exclude process startup. The child answers with `runtime.ReadMemStats` and `runtime/metrics` CPU classes. This briefly stops the world at the two boundaries only. No sampling occurs during the measured window.
- `ops` counts completed frames from `Runtime.Frames`, so `allocs_per_op` and `alloc_bytes_per_op` are per rendered frame. Scenarios with few state changes have small op counts, and their per-operation values are correspondingly coarse.
- Telemetry covers the whole process and therefore includes workload goroutines. `allocs` includes short-lived garbage, and GC pause time is cumulative across goroutines. If a wrapper closes the extra descriptor, the report notes `child runtime telemetry unavailable` and omits those metrics.

## Validation protocol

1. Whole-application coverage. Every scenario drives the real render loop. The parent observes only PTY bytes and process metrics.
2. Reference screen validation. Checks compare the decoded screen. A single-cell update must touch exactly one cell, a full repaint must change most of the screen, borders must land on the expected columns, and the last memory record must be readable after a jump.
3. Correctness before timing. Each scenario declares its invariants before reporting performance. Timing and checks are printed together, so an incorrect fast result is not mistaken for a good one.
4. Distribution reporting. Repeated events report p50, p95, p99, max, and sample count `n`. A single average is not used in place of the distribution.
5. Deterministic inputs. Workloads are fixed, the viewport comes from the PTY size, and the application receives no external input except through the PTY. `time_to_first_frame` includes launch, Go runtime startup, file open, and mapping. Absolute values depend on hardware and terminal behavior.
6. Complete reporting. Every check is printed. A failing check represents a finding about the application or the reference model and remains in the report.

## Workloads

### Stress and throughput

- `flood` runs a background producer that emits log lines in unthrottled 64-line batches into a bounded ring while the application renders the latest rows. The parent spaces key probes across the window, pauses the producer, and probes idle latency. Reported metrics are lines produced, lines per second, bytes per second, and key latency under flood and idle conditions. The checks verify that probes are answered during the flood, the producer pauses, no keys are lost, and no panic occurs.
- `animation` draws a full-viewport TrueColor grid from a 60 Hz state ticker. `-cols 300 -rows 100` selects the ultra-wide profile. Reported metrics are observed updates and FPS, frame interval distribution, dropped counter jumps, CPU percentage of one core, bytes per second, bytes per update, and screen clears. The checks verify that the animation advances, no long stall occurs, the process remains alive, and no panic occurs.
- `diff` toggles one header cell between `1` and `0` and inverts every body cell with `f`. Reported metrics are changed cells and PTY bytes for both updates, their ratio, and bytes per changed cell on a full frame. The checks verify that the one-cell change touches exactly one cell and stays within 64 bytes, the full change repaints more than half the screen, and the one-cell frame is at least 10 times cheaper.

### Unicode and text layout

- `unicode` draws a fixed 64-column bordered box with Latin and CJK text, a ZWJ family emoji, a skin-tone modifier, a regional-indicator flag, combining marks, Hebrew and Arabic mixed with English, and a long ideograph row. The scenario then sends key probes that force redraws. Reported metrics are box width, right-border positions, and redraw probe results. The checks verify left and right borders at fixed columns, all four corners, no cells outside the box, every expected row token, and one rendered frame per probe. A border failure prints the screen rows for diagnosis.

### Input latency and resizing

- `latency` measures idle key-to-screen latency with probes, then writes a contiguous burst of printable keys. This burst represents the terminal paste-equivalent workload, and ranch ignores paste events. The scenario waits for the exact count, checks that no keys were lost, and measures one post-burst probe. Reported metrics are idle latency distribution, burst settle time, burst throughput in keys per second, post-burst latency, and final key count.
- `resize` runs a 30 Hz ticker while resizing the PTY through `10x5`, `14x6`, `20x8`, near-final, and larger-than-final sizes in 1 to 3 ms steps, then sets the final size. Reported metrics are storm time, settle time, and screen clears. The checks verify that the process remains alive, no panic occurs, the final size is rendered, and the full-viewport border is intact.

### Memory and large datasets

- `memory` creates or reuses a fixed-record dataset with a default size of `512M`. The `-data-size 5G` option selects the multi-gigabyte profile. The child maps the file read-only and renders only visible records. Keys `j` and `k` move by line, `d` and `u` move by page, `g` jumps to the top, and `b` jumps to the bottom. Reported metrics are record count, fixture setup time excluded from application timing, time to first frame, RSS before and after the bottom jump, RSS delta, and jump latency. The checks verify that the first frame shows line 0, the bottom jump shows the expected record prefix, `g` returns to line 0, the first frame completes under 1 second, RSS growth remains under 64 MiB, the process remains alive, and no panic occurs.

### TUI application workloads

These scenarios build element trees from the public component API, including `ListView`, `Table`, `Split`, `Input`, `Spans`, `ScrollView`, `ranch.For`, and `ranch.ShowModal`. They also report the runtime telemetry described above.

- `files` is a two-pane file manager. The left pane is a `ListView` of 200 names containing ASCII, CJK, emoji, combining marks, and long names. The right pane is a bordered preview that clips long lines. Keys `j` and `k` move with cursor-visible scrolling, `g` and `G` jump to the ends, and the scenario then sends alternating j/k probes. Reported metrics are entry count, move latency distribution, end offset, and top offset. The checks verify the initial selection, selection movement, an emoji-named selection without pane corruption, both ends, scroll probes, the divider column, both preview borders, process liveness, and absence of panic output.
- `editor` is a text editor with a 300-line syntax-highlighted source buffer, a line-number gutter, and normal and insert modes. Keys `j`, `k`, `h`, and `l` move, `g` and `G` jump, `i` enters insert mode, typed text inserts at the cursor, backspace deletes, and Escape returns to normal mode. Reported metrics are source line count, move latency distribution, scroll top, and bottom top. The checks verify those transitions, a fixed gutter column on every body row, cursor-line visibility during scrolling and after bottom jumps, and absence of panic output.
- `dashboard` is a process monitor with eight CPU gauges and a 120-row process list driven by a 10 Hz ticker. Reported metrics are observed ticks, process count, key latency distribution, end offset, and top offset. The checks verify that ticks advance and rows change, gauge brackets and bars hold fixed columns, `j` moves selection, `G` scrolls to the last process, `g` returns to the first, and no panic occurs. The scenario runs for the `-duration` window so ticks accumulate.
- `modal` is a deployment list with a `ranch.ShowModal` filter dialog containing a focused `Input`. Reported metrics are deployment count, filtered count, modal width, left position, and top position. The checks verify that the modal is centered over a still-visible page, typing filters live, the input shows the typed text, Enter keeps the filter, reopening keeps the applied filter, backspaces clear it, a no-match query shows a message, Escape restores the previous filter, and navigation still works afterward.
- `palette` is an 80-command command palette whose `ListView` is driven by the built-in `Cursor` keys with `CenterCursor: true`. Reported metrics are command count, key latency distribution, offset after down, and offset after End. The checks verify cursor movement, visible selected rows, and offset following. Without `CenterCursor` or application-side offset synchronization, the built-in keys move only the cursor store and the selection leaves the viewport.
- `autoscroll` is a release-notes pager whose background ticker advances the `ListView` `Offset` store 12 times at 20 ms spacing and calls `Runtime.Wake` after each update, while the render path reads a separate static title store. Reported metrics are ticker steps, offset after the ticker, and the first row after the ticker. The checks verify that the first frame shows row 0, the screen follows to offset 12 and row 12, the process remains alive, and no panic occurs. `Runtime.Wake` is required here because the offset is not read through a hook.
- `firstframe` spawns the child 10 times and measures spawn to the first decoded frame. The child renders one `ranch.Builder` tree with a header and 40 static rows. Reported metrics are run count and the first-frame latency distribution. The checks verify that every spawn rendered a first frame and produced no panic output. The span includes process launch, Go runtime startup, PTY setup, first measure and paint, encode, and reference emulator decode, so it is a startup cost rather than a render cost.

## Running the harness

```sh
go run ./bench                         # all scenarios
go run ./bench diff                    # one scenario
go run ./bench files editor            # application-shaped scenarios
go run ./bench -cols 300 -rows 100 animation
go run ./bench -data-size 5G memory    # multi-gigabyte dataset profile
go run -race ./bench resize            # race detector on parent and child
```

- `-cols` and `-rows` set the PTY size, which defaults to `120x40`.
- `-duration` sets the measurement window for `flood`, `animation`, and `dashboard`, defaulting to `3s`.
- `-probes` sets the key probe count for `flood`, `unicode`, `latency`, and `files`, defaulting to `20`.
- `-burst` sets the key count for the `latency` burst, defaulting to `1000`.
- `-storm` sets the resize step count for the `resize` storm, defaulting to `60`.
- `-data-size` sets the dataset size for `memory`, defaulting to `512M`. Accepted suffixes are `K`, `M`, and `G`.
- `-data-file` sets an explicit dataset path. The default location is under the user cache directory so large files do not fill tmpfs.
- `-record-size` sets the fixed record size for the `memory` dataset, defaulting to `64`.
- `-list` prints the scenario names and exits.

If the parent is built with `-race` (`go run -race ./bench`, `go build -race`), the re-executed child is race-instrumented as well. Any race or panic reported on the PTY is detected by the `no_panic_output` check. Use `-race` for correctness checks and a normal build for timing comparisons because the race detector changes execution time.

## Reading a failure

- A `unicode` right-border failure on the emoji row indicates that ranch's cell accounting and the reference emulator disagree on grapheme widths. Terminals can also disagree on ZWJ sequences and skin-tone modifiers. Bidi rows are checked in logical order and for border geometry only. Visual reordering is a terminal-side behavior and is not asserted.
- A `latency` `burst_settled` or `no_lost_keys` failure indicates that the input path dropped events during a burst instead of applying all of them.
- A `panic`, `fatal error`, or `runtime error` reported on the PTY fails every scenario that scans for such output.
- Failures in `palette` row visibility or offset checks indicate that `CenterCursor` is missing and no application-side synchronization maintains cursor visibility. The built-in `ListView` cursor keys update only the cursor store, while wheel input, scrollbar input, and `CenterCursor` move the viewport. The `files` and `dashboard` scenarios demonstrate the alternative pattern, in which the application handles keys and synchronizes the `Offset` store.
- A failure of `autoscroll_redraws` indicates a frame-skipping rule violation. Only `ranch.Use`, `ranch.UseEqual`, and `store.Use` reads are recorded as dependencies. After modifying any other value that affects the frame output, such as an `Offset` store, the application must call `Runtime.Wake` or read the value through a hook. The scenario deliberately uses `Runtime.Wake` to exercise that contract.

The reference screen model and the telemetry harness do not enforce either rule. Both rules belong to the documented runtime contract, and these scenarios act as regression checks for it.

## Notes, assumptions, and limits

- The emulator models cursor controls, erase sequences, alternate screen handling, and Unicode grapheme clusters using the in-repository Unicode tables. It does not measure display photons or compositor latency, so flicker is not directly observable. The `resize` scenario reports `screen_clears` instead.
- CPU percentage is derived from `/proc/<pid>/stat` using Linux `USER_HZ`. RSS is read from `/proc/<pid>/status` and includes file-backed pages touched through `mmap`. The page cache is warm after fixture creation because clearing it requires system-level cache control outside the harness.
- PTY setup and resizing use `/dev/ptmx` and `TIOCSWINSZ`, and process metrics are read from `/proc`. The harness is Linux-only at present. Other platforms build a stub that reports a platform error. Porting requires implementing `pty_linux.go` and `proc_linux.go` and updating the build tags.
- Reports represent single runs and do not constitute statistical comparisons. Re-run the scenarios on the same machine and Go version before and after a change, and compare `go test -bench` output with `benchstat`.

## Reference run (2026-12-22)

The full suite was executed three times via `go run ./bench` at the default `120x40` size. All 13 scenarios passed in all three runs and every command exited with status 0. The table values below come from the first run; the other two runs completed with the same 13/13 result and similar spread.

| Component | Value |
|---|---|
| CPU | AMD Ryzen 7 5825U with Radeon Graphics, 8 cores, 16 logical CPUs |
| Architecture | x86_64 |
| Kernel | Linux 7.3.9-zen1-1-zen |
| Memory | 14 GiB total |
| Go | go1.27.5-X:nodwarf5 linux/amd64 |

### Scenario results

| Scenario | Result | Selected metrics |
|---|---|---|
| flood | PASS | 100,194 lines produced, 33,384 lines/s, 166,142 B/s, key latency under flood p50 52.00 ms and p95 228.00 ms, idle key latency p50 16.00 ms, 100,237 produced final |
| animation | PASS | 5 updates, 1.7 FPS, frame interval p50 588.20 ms and p95 630.00 ms, 0 dropped counter jumps, 4.3% of one CPU core, 51,371 B/s, 30,218 B/update, 0 screen clears |
| diff | PASS | single-cell change of 1 cell and 12 bytes, full frame of 4,681 changed cells and 4,771 bytes, ratio 0.00252, 1.02 bytes per changed cell on a full frame |
| unicode | PASS | box width 64, right border at column 63 on all seven content rows, 20/20 redraw probes rendered, left border, corners, containment, row content, and panic checks passed |
| latency | PASS | idle key latency p50 17.20 ms and p95 58.80 ms, 1,000-key burst settled in 420.40 ms, 2,379 keys/s, post-burst latency 23.60 ms, 1,021/1,021 final keys |
| resize | PASS | 60 storm steps in 7,676.0 ms, settle time 1,050.0 ms, 61 screen clears, final size rendered at 120x40 with intact full-viewport border |
| memory | PASS | 512.0 MiB dataset, 64-byte records, 8,388,608 records, time to first frame 353.20 ms, RSS 14.1 MiB before and 14.6 MiB after jump, RSS delta 0.5 MiB, jump latency 28.00 ms |
| files | PASS | 200 entries, 000-README.md selected first, emoji selection intact, move latency p50 48.80 ms and p95 88.40 ms (n=23), end offset 162, top offset 0, divider and preview borders intact |
| editor | PASS | 300 lines, move latency p50 28.40 ms and p95 45.60 ms (n=40), scroll top 3, bottom top 262, insert, backspace, Escape, and gutter alignment checks passed |
| dashboard | PASS | 120 processes, 30 ticks observed in the 3 s window, key latency p50 34.40 ms and p95 36.00 ms (n=2), end offset 83, top offset 0, 8 gauge geometry checks passed |
| modal | PASS | 60 deployments, 10 after filtering, modal 44 cells wide at left 38 and top 18, apply, reopen, clear, no-match, restore, and post-filter navigation checks passed |
| palette | PASS | 80 commands, arrow down moved cursor to 10 with key latency p50 20.40 ms and p95 69.20 ms (n=10), centered offset 6 after down and 72 after End, selected rows stayed visible |
| autoscroll | PASS | ticker advanced the offset 12 times, screen followed to offset 12 with first row `row 012 release notes` |

### Runtime telemetry

The telemetry values below come from the same run. One op represents one completed render frame, and per-operation values divide by frames rendered in the measured window. Heap allocation remained between 0.9 and 2.1 MiB and runtime system memory between 8.0 and 18.2 MiB across scenarios.

| Scenario | ops | ops/s | allocs | allocs/op | alloc bytes/op | gc cycles | gc pause ms | gc CPU fraction |
|---|---|---|---|---|---|---|---|---|
| flood | 219 | 73.0 | 220,095 | 1,005.0 | 54,425 | 4 | 1.06 | 0.0126 |
| animation | 5 | 1.7 | 66 | 13.2 | 978 | 0 | 0.00 | - |
| diff | 3 | 0.4 | 226 | 75.3 | 9,293 | 0 | 0.00 | - |
| unicode | 20 | 17.2 | 1,074 | 53.7 | 3,914 | 0 | 0.00 | - |
| latency | 22 | 12.6 | 5,676 | 258.0 | 12,247 | 0 | 0.00 | - |
| resize | 65 | 8.4 | 1,291 | 19.9 | 1,592 | 0 | 0.00 | - |
| memory | 2 | 0.6 | 725 | 362.5 | 28,460 | 0 | 0.00 | - |
| files | 25 | 18.1 | 33,443 | 1,337.7 | 44,466 | 0 | 0.00 | - |
| editor | 46 | 24.5 | 12,699 | 276.1 | 17,492 | 0 | 0.00 | - |
| dashboard | 1 | 0.3 | 416 | 415.9 | 30,383 | 0 | 0.00 | - |
| modal | 8 | 10.0 | 1,049 | 131.1 | 15,248 | 0 | 0.00 | - |
| palette | 18 | 5.0 | 1,398 | 77.7 | 5,832 | 0 | 0.00 | - |
| autoscroll | 12 | 1.0 | 2,338 | 194.8 | 11,631 | 0 | 0.00 | - |

These values constitute a single-run reference for the machine described above and are not universal baselines. Repeat runs on the same machine and Go version are required for statistical comparison.
