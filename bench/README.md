# Ranch benchmark harness: a whole-application performance measurement methodology

## Abstract

This document describes the measurement harness for ranch applications. The harness evaluates a complete ranch application in a pseudo terminal, including its runtime, engine, scope system, renderer, and terminal output path. It combines deterministic workloads, a reference terminal screen model, explicit correctness checks, and distributional performance metrics. Results are reported as observations from one execution together with pass or fail checks, and repeated executions are required for statistical comparisons. The current implementation runs on Linux and measures frame production, terminal output, input latency, resize stability, and memory-mapped dataset handling.

## 1. Scope

The harness measures the whole application. Component regression benchmarks remain in `*_test.go` files beside the code and are executed with `go test -bench`. The harness starts a child process attached to a pseudo terminal and drives the `ranch.Runtime.Render` loop through `ranch.Options{In, Out}`. The child requests the alternate screen at 60 FPS and disables mouse reporting, hover, and the `Ctrl+C` quit key, so the measured output carries only frame data. Rendering, state application, scope checks, cell diffing, escape-sequence encoding, and PTY writes all execute in the measured process. The parent process observes PTY output and process metrics.

The implementation uses the Go standard library and this module only. The PTY driver, reference terminal emulator, and all workloads are contained in this directory. The harness does not use vtebench, notcurses-demo, or hyperfine.

## 2. Platform requirements

The harness requires a supported Unix platform and currently runs on Linux only. PTY creation and resizing use `/dev/ptmx` and `TIOCSWINSZ` ioctls. CPU and resident set size sampling read `/proc/<pid>/stat` and `/proc/<pid>/status`. The memory scenario maps its dataset with `syscall.Mmap`. The resize scenario depends on the kernel delivering `SIGWINCH` to a child process that owns the PTY.

On other operating systems the `bench` command builds a stub that reports a platform error and exits. Porting the harness requires implementing `pty_linux.go` and `proc_linux.go` and updating the build tags for the target Unix platform.

## 3. Measurement protocol

The harness is designed so each reported result can be examined as evidence rather than a performance number alone.

1. **Whole-application coverage.** Every scenario starts a child process on a PTY and drives the real `ranch.Runtime.Render` loop. Rendering, state application, scope checks, cell diffing, escape-sequence encoding, and PTY writes run in the measured process. The parent only observes PTY bytes and process metrics.
2. **Reference terminal screen.** A terminal model in `emulator.go` decodes cursor controls, erase sequences, alternate screen handling, and Unicode grapheme clusters emitted by the writer into a cell grid. Correctness checks compare the resulting screen with expected properties, so an application cannot pass by skipping paint or emitting fewer cells than the screen requires.
3. **Completion criteria before timing.** Each scenario defines explicit invariants before performance is reported. A single-cell change must modify exactly one cell, a full redraw must modify more than half of the screen, the final resized frame must contain a border at the viewport edges, and the last memory record must be readable after a jump. Timing measurements are reported together with these checks.
4. **Separated correctness and performance.** `check` lines report deterministic pass or fail evidence. `metric` lines report observations, including distributions with p50, p95, p99, and maximum values when an event repeats. A single average is not used in place of the distribution.
5. **Controlled environment.** Workloads are deterministic, the viewport is fixed by the PTY size, and the application receives no external input except through the PTY. The `time_to_first_frame` measurement includes process launch, Go runtime startup, file open, and mapping. Comparisons should use the same machine and Go version on an otherwise idle system and compare repeated before and after runs. Absolute values depend on hardware and terminal behavior.
6. **Complete reporting.** Every check is printed, including failures. A failing check is reported as a finding about the application or the reference model rather than being suppressed.

## 4. Workloads

### 4.1 Render and throughput stress

- `flood` starts a background producer that emits log lines in unthrottled 64-line batches into a bounded ring while the application renders the latest rows. The parent spaces key probes across the measurement window, pauses the producer, and then probes idle latency. Metrics are lines produced per second, bytes per second, and key latency under flood and idle conditions. Checks verify that keys are answered during the flood, the producer pauses, no keys are lost, and no panic occurs.
- `animation` draws a full-viewport TrueColor grid from a 60 Hz state ticker. The ultra-wide profile is run with `-cols 300 -rows 100`. Metrics are observed frame updates and FPS, frame interval distribution, dropped counter jumps, percentage of one CPU core, bytes per second, bytes per update, and screen clears. Checks verify that animation advances, no long stall occurs, the process remains alive, and no panic occurs.
- `diff` toggles one header cell between `1` and `0` and inverts every body cell with `f`. Metrics are changed cells and PTY bytes for each change, the ratio between them, and bytes per changed cell on a full frame. Checks verify that the one-cell change touches exactly one cell and remains within 64 bytes, the full change repaints more than half of the screen, and the one-cell frame is at least 10 times cheaper.

### 4.2 Unicode and text layout

- `unicode` renders a 64-column bordered box containing mixed Latin and CJK text, a ZWJ family emoji, a skin-tone modifier, a regional-indicator flag, combining marks, Hebrew and Arabic mixed with English, and a long ideograph row. Metrics are the box width and the right-border column on each content row. Checks verify the left and right borders at fixed columns, all four corners, that no cells lie outside the box, and that each expected row token is present. On a border failure the screen rows are printed for diagnosis.

### 4.3 Input latency and concurrency

- `latency` measures idle key-to-reference-screen latency with probes, then writes a contiguous burst of printable keys. This burst represents the terminal paste-equivalent workload; ranch ignores paste events. The scenario waits for the final count, checks that no keys were lost, and measures one post-burst probe. Metrics are idle latency distribution, burst settle time, burst throughput, post-burst latency, and final key count. Checks verify that idle probes are answered, the burst settles at the exact count, the post-burst probe is answered, no keys are lost, and no panic occurs.
- `resize` runs a 30 Hz state ticker while resizing the PTY through `10x5`, `14x6`, `20x8`, near-final, and larger-than-final sizes in 1 to 3 ms steps, then sets the final size. Metrics are storm time, settle time, and screen clears. Checks verify that the process remains alive, no panic occurs, the final size is rendered, and the full-viewport border is intact on the final frame.

### 4.4 Memory and large datasets

- `memory` creates or reuses a fixed-record dataset with a default size of `512M`; `-data-size 5G` selects the multi-gigabyte profile. A child process maps the file read-only and renders only the visible records. Keys `j` and `k` move by line, `d` and `u` move by page, `g` moves to the top, and `b` moves to the bottom. Metrics are record count, fixture setup time excluded from application timing, time to first frame, RSS before and after a bottom jump, RSS delta, and jump latency. Checks verify that the first frame shows line 0, the bottom jump shows the expected record prefix, `g` returns to line 0, the first frame completes under 1 second, RSS growth remains under 64 MiB, the process remains alive, and no panic occurs.

## 5. Reference width model and limitations

The terminal emulator segments printable text into Unicode grapheme clusters using the in-repo Unicode tables and assigns each cluster its monospace width. Terminals differ in the treatment of zero-width joiners and emoji modifiers. A border check failure on a ZWJ or skin-tone row therefore indicates that ranch's cell accounting disagrees with a grapheme-aware terminal model. Bidirectional text rows are checked in logical order and for border geometry only; visual reordering is a terminal-side behavior and is not asserted.

Additional limitations are as follows. The PTY observer measures bytes and reference screen updates; display photons and compositor latency are not measured. CPU percentage is derived from `/proc/<pid>/stat` using Linux `USER_HZ`. RSS includes file-backed pages touched through `mmap`. The page cache is warm after fixture creation because cold-cache runs require system cache clearing outside the harness. Flicker is not directly observable, so the resize scenario reports screen clears instead. Benchmarks produce single-run scenario reports; statistical A/B comparisons require repeated executions on the same setup, and the package `go test -bench` suites should be compared with `benchstat`.

## 6. Execution

Run the harness from the repository root:

```sh
go run ./bench                         # all scenarios
go run ./bench diff                     # one issue-focused scenario
go run ./bench -cols 300 -rows 100 animation
go run ./bench -data-size 5G memory     # multi-gigabyte dataset profile
go run -race ./bench resize             # race detector on the parent and child
```

The parent re-executes its own binary with `RANCH_BENCH_SCENARIO` set, so a parent started with `go build -race` or `go run -race` also starts a race-instrumented child. Any race or panic printed to the PTY is flagged by the `no_panic_output` check. The `-race` option should be used for correctness checks; timing comparisons should use a normal build because the race detector changes execution time.

Flags:

- `-cols`, `-rows`: PTY size, default `120x40`.
- `-duration`: measurement window for `flood` and `animation`, default `3s`.
- `-probes`: key probes for `flood` and `latency`, default `20`.
- `-burst`: key count for the `latency` burst, default `1000`.
- `-storm`: resize steps for the `resize` storm, default `60`.
- `-data-size`: dataset size for `memory`, default `512M`; accepts `K`, `M`, and `G`.
- `-data-file`: explicit dataset path; the default is under the user cache directory so large files do not consume tmpfs memory.
- `-record-size`: fixed record size for the `memory` dataset, default `64`.
- `-list`: print the scenario names.

## 7. Interpreting failures

A `unicode` right-border failure on the emoji row indicates a width model mismatch: the reference emulator uses grapheme cluster widths, while ranch accounts for cells per rune. A `latency` `burst_settled` or `no_lost_keys` failure indicates that the input pipeline dropped events under a burst instead of applying all of them. A `panic`, `fatal error`, or `runtime error` in the child output fails every scenario that scans for it.

## Appendix A. Reference measurement on the development machine

The full suite was executed with `go run ./bench` at the default `120x40` PTY size on 2026-12-19. Every scenario passed and the command exited with status 0.

### A.1 Environment

| Component | Value |
|---|---|
| CPU | AMD Ryzen 7 5825U with Radeon Graphics, 8 cores, 16 logical CPUs |
| Architecture | x86_64 |
| Kernel | Linux 7.3.9-zen1-1-zen |
| Memory | 14 GiB total |
| Go | go1.27.5-X:nodwarf5 linux/amd64 |

### A.2 Results

| Scenario | Result | Selected metrics |
|---|---|---|
| flood | PASS | 1,850,768 lines/s, 150,646 B/s, key latency under flood p50 1.30 ms and p95 1.96 ms, idle key latency p50 0.76 ms, 40/40 keys |
| animation | PASS | 172 updates, 57.3 FPS, frame interval p50 17.37 ms and p95 18.19 ms, 7 dropped counter jumps, 6.3% of one CPU core, 1,742,199 B/s, 30,391 B/update, 0 screen clears |
| diff | PASS | single-cell change: 1 cell and 7 bytes; full frame: 4,681 changed cells and 4,895 bytes; ratio 0.00143; 1.05 bytes per changed cell on a full frame |
| unicode | PASS | box width 64; right border at column 63 on all seven content rows; left border, corners, containment, row content, and panic checks passed |
| latency | PASS | idle key latency p50 0.16 ms, p95 0.34 ms; 1,000-key burst settled in 11.15 ms, 89,714 keys/s; post-burst latency 0.60 ms; 1,021/1,021 final keys |
| resize | PASS | 60 storm steps in 199.1 ms, settle time 45.25 ms, 61 screen clears, final size rendered at 120x40 with intact full-viewport border |
| memory | PASS | 512.0 MiB dataset, 64-byte records, 8,388,608 records, time to first frame 5.77 ms, RSS 10.4 MiB before and after jump, RSS delta 0.1 MiB, jump latency 0.69 ms |

All scenario-specific correctness checks passed, including key delivery, resize border integrity, Unicode row content, dataset navigation, RSS growth under 64 MiB, and the absence of panic markers in child output. These values are a single-run reference for the machine above and are not universal baselines; repeated runs on the same machine are required for statistical comparison.
