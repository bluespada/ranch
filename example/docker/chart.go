package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/bluespada/ranch"
)

const chartSamples = 120

// chartState is owned by the resource chart component.
type chartState struct {
	ContainerID string
	CPU         []float64
	MemUsed     float64
	MemLimit    float64
	Err         string
	Width       int
	Height      int
}

// ChartPanel is the right-side resource chart. It polls Docker stats for the
// selected container and plots CPU history as braille bars.
type ChartPanel struct {
	store   *ranch.Store[chartState]
	client  *dockerClient
	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	sel     string
	seq     uint64
	started bool
	width   int
	height  int
}

// SetSize tells the chart the box its parent gave it for the next frame.
func (p *ChartPanel) SetSize(width, height int) {
	if p.width == width && p.height == height {
		return
	}
	p.width, p.height = width, height
	p.store.Update(func(state *chartState) {
		state.Width = width
		state.Height = height
	})
}

func newChartPanel(client *dockerClient) *ChartPanel {
	return &ChartPanel{store: ranch.NewStore(chartState{}), client: client}
}

func (p *ChartPanel) start() {
	p.mu.Lock()
	if p.started || p.ctx != nil {
		p.mu.Unlock()
		return
	}
	p.started = true
	p.ctx, p.cancel = context.WithCancel(context.Background())
	ctx := p.ctx
	p.mu.Unlock()
	ranch.Go(func() {
		p.reload(ctx)
		ticker := time.NewTicker(chartInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				p.reload(ctx)
			case <-ctx.Done():
				return
			}
		}
	})
}

func (p *ChartPanel) OnMount() { p.start() }

func (p *ChartPanel) OnUnmount() { p.Close() }

// Close stops the stats polling worker and cancels in-flight requests.
func (p *ChartPanel) Close() {
	p.mu.Lock()
	if p.cancel != nil {
		p.cancel()
	}
	p.started = false
	p.ctx = nil
	p.cancel = nil
	p.mu.Unlock()
}

// Select switches the container whose stats the chart follows.
func (p *ChartPanel) Select(id string) {
	p.mu.Lock()
	changed := p.sel != id
	if changed {
		p.sel = id
		p.seq++
	}
	p.mu.Unlock()
	if !changed {
		return
	}
	p.store.Update(func(state *chartState) {
		state.ContainerID = id
		state.CPU = nil
		state.MemUsed = 0
		state.MemLimit = 0
		state.Err = ""
	})
	p.start()
	p.mu.Lock()
	ctx := p.ctx
	p.mu.Unlock()
	if ctx != nil {
		p.reload(ctx)
	}
}

func (p *ChartPanel) reload(ctx context.Context) {
	p.mu.Lock()
	id := p.sel
	seq := p.seq
	p.mu.Unlock()
	if id == "" {
		return
	}
	ranch.Go(func() {
		cpu, used, limit, err := p.client.stats(ctx, id)
		p.mu.Lock()
		stale := p.seq != seq || ctx.Err() != nil
		p.mu.Unlock()
		if stale {
			return
		}
		p.store.Update(func(state *chartState) {
			state.ContainerID = id
			if err != nil {
				state.Err = err.Error()
				return
			}
			state.Err = ""
			state.CPU = append(state.CPU, cpu)
			if len(state.CPU) > chartSamples {
				state.CPU = append([]float64(nil), state.CPU[len(state.CPU)-chartSamples:]...)
			}
			state.MemUsed = used
			state.MemLimit = limit
		})
	})
}

func (p *ChartPanel) Render() ranch.Element {
	state := ranch.Use(p.store, func(current *chartState) chartState { return *current })
	width := max(state.Width, 1)
	height := max(state.Height, 1)
	children := []ranch.Element{
		ranch.Text{Style: ranch.TextStyle{Bold: true, Color: accentColor}, Child: fit("RESOURCE", width)},
	}
	if height >= 2 {
		stat := "no container"
		if state.Err != "" {
			stat = "stats: " + state.Err
		} else if state.ContainerID != "" {
			cpu := 0.0
			if len(state.CPU) > 0 {
				cpu = state.CPU[len(state.CPU)-1]
			}
			stat = fmt.Sprintf("cpu %.1f%%  mem %.1f/%.1f MiB", cpu, state.MemUsed, state.MemLimit)
		}
		children = append(children, ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: fit(stat, width)})
	}
	if height >= 3 {
		rows := max(height-2, 1)
		for _, line := range braillePlot(state.CPU, width, rows) {
			children = append(children, ranch.Text{Style: ranch.TextStyle{Color: ranch.ColorGreen}, Child: line})
		}
	}
	return ranch.Box{Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: width, Height: height}, Children: children}
}

// braillePlot draws values as vertical bars on a 2x4-dot-per-cell braille grid.
func braillePlot(values []float64, width, height int) []string {
	if width <= 0 || height <= 0 {
		return nil
	}
	dotRows := height * 4
	dots := make([]uint8, width*height)
	maxValue := 1.0
	for _, value := range values {
		if value > maxValue {
			maxValue = value
		}
	}
	pixels := width * 2
	start := max(len(values)-pixels, 0)
	shown := values[start:]
	for i, value := range shown {
		pixelX := pixels - len(shown) + i
		filled := int(math.Round(value / maxValue * float64(dotRows)))
		if filled <= 0 {
			continue
		}
		filled = min(filled, dotRows)
		cellX := pixelX / 2
		dotColumn := pixelX % 2
		for n := 0; n < filled; n++ {
			dotY := dotRows - 1 - n
			cellY := dotY / 4
			dotRow := dotY % 4
			dots[cellY*width+cellX] |= brailleBit[dotRow][dotColumn]
		}
	}
	lines := make([]string, height)
	for y := 0; y < height; y++ {
		var line strings.Builder
		for x := 0; x < width; x++ {
			line.WriteRune(rune(0x2800) + rune(dots[y*width+x]))
		}
		lines[y] = line.String()
	}
	return lines
}

var brailleBit = [4][2]uint8{
	{0x01, 0x08},
	{0x02, 0x10},
	{0x04, 0x20},
	{0x40, 0x80},
}

type statsResponse struct {
	CPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
		OnlineCPUs     int    `json:"online_cpus"`
	} `json:"cpu_stats"`
	PreCPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
	} `json:"precpu_stats"`
	MemoryStats struct {
		Usage uint64 `json:"usage"`
		Limit uint64 `json:"limit"`
	} `json:"memory_stats"`
}

func (client *dockerClient) stats(ctx context.Context, id string) (cpuPercent, memUsed, memLimit float64, err error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	endpoint := "http://docker/containers/" + url.PathEscape(id) + "/stats?stream=0"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, 0, 0, err
	}
	res, err := client.http.Do(req)
	if err != nil {
		return 0, 0, 0, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return 0, 0, 0, dockerError("read stats", res)
	}
	var raw statsResponse
	if err := json.NewDecoder(res.Body).Decode(&raw); err != nil {
		return 0, 0, 0, err
	}
	cpuDelta := float64(raw.CPUStats.CPUUsage.TotalUsage) - float64(raw.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(raw.CPUStats.SystemCPUUsage) - float64(raw.PreCPUStats.SystemCPUUsage)
	online := raw.CPUStats.OnlineCPUs
	if online <= 0 {
		online = 1
	}
	if sysDelta > 0 && cpuDelta > 0 {
		cpuPercent = cpuDelta / sysDelta * float64(online) * 100
	}
	return cpuPercent, float64(raw.MemoryStats.Usage) / (1024 * 1024), float64(raw.MemoryStats.Limit) / (1024 * 1024), nil
}
