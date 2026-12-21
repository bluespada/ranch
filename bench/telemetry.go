//go:build linux

package main

import (
	"bufio"
	"encoding/json"
	"os"
	"runtime"
	"runtime/metrics"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// childStats is a snapshot of the measured child's Go runtime counters.
// Allocs, AllocBytes, Frees, GCCycles, and GCPauseNs are cumulative since the
// child started, so the parent reports deltas between two samples.
type childStats struct {
	Frames          uint64  `json:"frames"`
	Allocs          uint64  `json:"allocs"`
	AllocBytes      uint64  `json:"alloc_bytes"`
	Frees           uint64  `json:"frees"`
	GCCycles        uint64  `json:"gc_cycles"`
	GCPauseNs       uint64  `json:"gc_pause_ns"`
	GCCPUSeconds    float64 `json:"gc_cpu_seconds"`
	TotalCPUSeconds float64 `json:"total_cpu_seconds"`
	HeapAlloc       uint64  `json:"heap_alloc"`
	HeapSys         uint64  `json:"heap_sys"`
	Sys             uint64  `json:"sys"`
}

var cpuMetrics = []string{
	"/cpu/classes/gc/total:cpu-seconds",
	"/cpu/classes/total:cpu-seconds",
}

func readCPUSeconds() (gc, total float64) {
	samples := make([]metrics.Sample, len(cpuMetrics))
	for i, name := range cpuMetrics {
		samples[i].Name = name
	}
	metrics.Read(samples)
	if samples[0].Value.Kind() == metrics.KindFloat64 {
		gc = samples[0].Value.Float64()
	}
	if samples[1].Value.Kind() == metrics.KindFloat64 {
		total = samples[1].Value.Float64()
	}
	return gc, total
}

func readChildStats(frames func() uint64) childStats {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	var frameCount uint64
	if frames != nil {
		frameCount = frames()
	}
	gcCPU, totalCPU := readCPUSeconds()
	return childStats{
		Frames:          frameCount,
		Allocs:          mem.Mallocs,
		AllocBytes:      mem.TotalAlloc,
		Frees:           mem.Frees,
		GCCycles:        uint64(mem.NumGC),
		GCPauseNs:       mem.PauseTotalNs,
		GCCPUSeconds:    gcCPU,
		TotalCPUSeconds: totalCPU,
		HeapAlloc:       mem.HeapAlloc,
		HeapSys:         mem.HeapSys,
		Sys:             mem.Sys,
	}
}

// telemetryClient requests runtime samples from the child over a socket pair.
type telemetryClient struct {
	mu   sync.Mutex
	conn *os.File
	dec  *json.Decoder
}

func openTelemetryPair() (*telemetryClient, *os.File, error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		return nil, nil, err
	}
	parent := os.NewFile(uintptr(fds[0]), "ranch-bench-telemetry-parent")
	child := os.NewFile(uintptr(fds[1]), "ranch-bench-telemetry-child")
	client := &telemetryClient{conn: parent, dec: json.NewDecoder(parent)}
	return client, child, nil
}

// Sample returns one runtime snapshot from the child, or false if the child
// did not answer.
func (c *telemetryClient) Sample() (childStats, bool) {
	if c == nil || c.conn == nil {
		return childStats{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := c.conn.Write([]byte("sample\n")); err != nil {
		return childStats{}, false
	}
	_ = c.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var stats childStats
	if err := c.dec.Decode(&stats); err != nil {
		return childStats{}, false
	}
	return stats, true
}

func (c *telemetryClient) Close() {
	if c == nil || c.conn == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.Close()
	c.conn = nil
}

// startChildTelemetry answers sample requests from the parent. It returns nil
// when the harness did not pass a telemetry descriptor.
func startChildTelemetry(frames func() uint64) (closeFn func()) {
	raw := os.Getenv("RANCH_BENCH_TELEMETRY_FD")
	if raw == "" {
		return nil
	}
	fd, err := strconv.Atoi(raw)
	if err != nil || fd < 3 {
		return nil
	}
	conn := os.NewFile(uintptr(fd), "ranch-bench-telemetry")
	if conn == nil {
		return nil
	}
	go func() {
		scanner := bufio.NewScanner(conn)
		encoder := json.NewEncoder(conn)
		for scanner.Scan() {
			if err := encoder.Encode(readChildStats(frames)); err != nil {
				return
			}
		}
	}()
	return func() { _ = conn.Close() }
}
