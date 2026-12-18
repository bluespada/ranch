# ranch benchmark harness

This folder is the whole-application self-measurement harness, not the
per-component microbenchmarks. Component regression benchmarks stay in
`*_test.go` files beside the code and run with `go test -bench`. This harness runs
a real ranch application through the real runtime, engine, scopes, renderer, and
`ranch.Options{In, Out}` loop, with the application attached to a pseudo terminal.

It is built from the standard library and this module only. There is no vtebench,
notcurses-demo, or hyperfine dependency: the PTY driver, the reference terminal
emulator, and all workloads live in this folder.

## Platform requirement

The harness requires a supported Unix platform. It currently runs on Linux only:

- PTY creation and resize use `/dev/ptmx` and `TIOCSWINSZ` ioctls.
- CPU and RSS sampling read `/proc/<pid>/stat` and `/proc/<pid>/status`.
- The memory scenario memory-maps the dataset with `syscall.Mmap`.
- The resize scenario relies on the kernel delivering `SIGWINCH` to a child that
  owns the PTY.

On other operating systems the `bench` command builds a stub that prints a
platform error and exits. Port `pty_linux.go`, `proc_linux.go`, and the build tags
to add another Unix platform.

## Running

Run from the repository root:

```sh
go run ./bench                         # all scenarios
go run ./bench diff                     # one issue-focused scenario
go run ./bench -cols 300 -rows 100 animation
go run ./bench -data-size 5G memory     # multi-gigabyte dataset profile
go run -race ./bench resize             # race detector on the parent and child
```

The parent re-executes its own binary with `RANCH_BENCH_SCENARIO` set, so a
`go build -race` or `go run -race` parent also starts a race-instrumented child.
Any race or panic printed to the PTY is flagged by the `no_panic_output` check.
Use `-race` for correctness checks and compare timings from a normal build only,
because the race detector changes execution time.

Flags:

- `-cols`, `-rows`: PTY size, default `120x40`.
- `-duration`: measurement window for `flood` and `animation`, default `3s`.
- `-probes`: key probes for `flood` and `latency`, default `20`.
- `-burst`: key count for the `latency` burst, default `1000`.
- `-storm`: resize steps for the `resize` storm, default `60`.
- `-data-size`: dataset size for `memory`, default `512M`; accepts `K`, `M`, `G`.
- `-data-file`: explicit dataset path; the default lives under the user cache
  directory, not `/tmp`, so large files do not consume tmpfs memory.
- `-record-size`: fixed record size for the `memory` dataset, default `64`.
- `-list`: print the scenario names.

## Fair-proof method

The harness is designed so a result can be read as evidence, not just a number:

1. Whole application, not a function. Every scenario starts a child on a PTY and
   drives the real `ranch.Runtime.Render` loop. Rendering, state application,
   scope checks, cell diffing, escape-sequence encoding, and PTY writes all run
   in the measured process. The parent only observes PTY bytes and process
   metrics.
2. Reference terminal screen. A small terminal model in `emulator.go` decodes the
   writer's cursor controls, erase sequences, alternate screen, and Unicode
   grapheme clusters into a cell grid. Correctness checks compare against that
   screen, so an application cannot score well by silently skipping paint or
   writing fewer cells than the screen needs.
3. Completion criteria before timing. Each scenario has explicit invariants: a
   single-cell change must change exactly one cell, a full redraw must change more
   than half the screen, the final resized frame must have a border at the
   viewport edges, the last memory record must be readable after a jump. Timing
   numbers are reported next to those checks.
4. Separated correctness and performance. `check` lines are deterministic
   pass/fail evidence. `metric` lines are observations, including distributions
   (p50, p95, p99, max) where the event repeats. Do not collapse a run to a single
   average.
5. Controlled environment. Workloads are deterministic, the viewport is fixed by
   the PTY size, the application has no external input except the PTY, and
   `time_to_first_frame` includes process launch, Go runtime startup, file open,
   and mapping. For comparisons, run each scenario on the same machine and Go
   version, on an otherwise idle system, and compare before/after over repeated
   runs; absolute values are hardware and terminal dependent.
6. No cherry-picking. Every check is printed, including failures. A failing check
   is a finding about the application or the reference model, not a suppressed
   result.

### Reference width model and limits

The emulator segments printable text into Unicode grapheme clusters with the
in-repo Unicode tables and uses the cluster's monospace width. Terminals differ for zero-width
joiners and emoji modifiers, so a border check failure on a ZWJ or skin-tone row
means ranch's cell accounting disagrees with a grapheme-aware terminal model.
BiDi rows are checked in logical order and for border geometry; visual reordering
is a terminal-side behavior and is not asserted.

Other limits: the PTY observer sees bytes and reference screen updates, not
display photons or compositor latency; CPU percent comes from `/proc/<pid>/stat`
with Linux `USER_HZ`; RSS includes file-backed pages touched through `mmap`; the
page cache is warm after fixture creation because cold-cache runs need system
cache clearing outside this harness; flicker is not directly observable, so the
resize scenario reports screen clears instead. Benchmarks are single-run scenario
reports; for statistical A/B comparisons run the command several times on the
same setup (and use `benchstat` for the package `go test -bench` suites).

## Scenarios

### 1. Render and throughput stress

- `flood`: a background producer emits log lines in unthrottled 64-line batches
  into a bounded ring while the app renders the latest rows. The parent spaces
  key probes across the measurement window, then pauses the producer and probes
  idle latency. Metrics: lines produced per second, bytes per second, key latency
  under flood and idle. Checks: keys answered during flood, producer paused, no
  lost keys, no panic.
- `animation`: draws a full-viewport TrueColor grid from a 60 Hz state ticker.
  Run with `-cols 300 -rows 100` for the ultra-wide profile. Metrics: observed
  frame updates and FPS, frame interval distribution, dropped counter jumps,
  percent of one CPU core, bytes per second, bytes per update, screen clears.
  Checks: animation advanced, no long stall, process alive, no panic.
- `diff`: toggles exactly one header cell with `1`/`0` and inverts every body cell
  with `f`. Metrics: changed cells and PTY bytes for each change, ratio, bytes per
  changed cell on a full frame. Checks: the one-cell change touched exactly one
  cell and stayed within 64 bytes, the full change repainted more than half the
  screen, and the one-cell frame was at least 10x cheaper.

### 2. Unicode and text layout torture

- `unicode`: a 64-column bordered box with mixed Latin/CJK content, a ZWJ family
  emoji, a skin-tone modifier, a regional-indicator flag, combining marks,
  Hebrew/Arabic mixed with English, and a long ideograph row. Metrics: box width
  and right-border column on each content row. Checks: left and right borders at
  fixed columns, all four corners, no cells outside the box, and each expected row
  token present. On a border failure the screen rows are printed for diagnosis.

### 3. Input latency and concurrency

- `latency`: measures idle key-to-reference-screen latency with probes, then
  writes a contiguous burst of printable keys (the terminal paste-equivalent
  workload; ranch ignores paste events), waits for the final count, checks no keys
  were lost, and measures one post-burst probe. Metrics: idle latency
  distribution, burst settle time, burst throughput, post-burst latency, final
  key count. Checks: idle probes answered, burst settled with the exact count,
  post-burst probe answered, no lost keys, no panic.
- `resize`: with a 30 Hz state ticker running, resizes the PTY through tiny
  `10x5`, `14x6`, `20x8`, near-final, and larger-than-final sizes at 1-3 ms steps,
  then sets the final size. Metrics: storm time, settle time, screen clears.
  Checks: process alive, no panic, final size rendered, full-viewport border
  intact on the final frame.

### 4. Memory and massive dataset handling

- `memory`: creates or reuses a fixed-record dataset (default `512M`; use
  `-data-size 5G` for the multi-gigabyte profile), then a child memory-maps it
  read-only and renders only the visible records. Keys: `j`/`k` line,
  `d`/`u` page, `g` top, `b` bottom. Metrics: record count, fixture setup time
  (excluded from app timing), time to first frame, RSS before and after a
  bottom jump, RSS delta, jump latency. Checks: first frame shows line 0, the
  bottom jump shows the expected record prefix, `g` returns to line 0, first
  frame under 1s, RSS growth under 64 MiB, process alive, no panic.

## Reading failures

- `unicode` right-border failure on the emoji row is a real width model
  mismatch: the reference emulator uses grapheme cluster widths, while ranch
  accounts cells per rune.
- `latency` `burst_settled` or `no_lost_keys` failure means the input pipeline
  dropped events under a burst instead of applying all of them.
- A `panic`, `fatal error`, or `runtime error` in the child output fails every
  scenario that scans for it.
