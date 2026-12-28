package main

import (
	"context"
	"encoding/binary"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/bluespada/ranch"
)

// logState is owned by the log viewer component.
type logState struct {
	ContainerID string
	Lines       []string
	Err         string
	Loading     bool
	Width       int
	Height      int
}

// LogViewer is the right-side log pane of the Docker example. It polls the
// selected container's log tail in its own component and keeps its own state.
type LogViewer struct {
	store   *ranch.Store[logState]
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

// SetSize tells the viewer the box its parent gave it for the next frame.
func (l *LogViewer) SetSize(width, height int) {
	if l.width == width && l.height == height {
		return
	}
	l.width, l.height = width, height
	l.store.Update(func(state *logState) {
		state.Width = width
		state.Height = height
	})
}

func newLogViewer(client *dockerClient) *LogViewer {
	return &LogViewer{
		store:  ranch.NewStore(logState{}),
		client: client,
	}
}

func (l *LogViewer) start() {
	l.mu.Lock()
	if l.started || l.ctx != nil {
		l.mu.Unlock()
		return
	}
	l.started = true
	l.ctx, l.cancel = context.WithCancel(context.Background())
	ctx := l.ctx
	l.mu.Unlock()
	ranch.Go(func() {
		l.reload(ctx)
		ticker := time.NewTicker(refreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				l.reload(ctx)
			case <-ctx.Done():
				return
			}
		}
	})
}

func (l *LogViewer) OnMount() { l.start() }

func (l *LogViewer) OnUnmount() { l.Close() }

// Close stops the log polling worker and cancels in-flight requests.
func (l *LogViewer) Close() {
	l.mu.Lock()
	if l.cancel != nil {
		l.cancel()
	}
	l.started = false
	l.ctx = nil
	l.cancel = nil
	l.mu.Unlock()
}

// Select switches the container whose logs the viewer follows.
func (l *LogViewer) Select(id string) {
	l.mu.Lock()
	changed := l.sel != id
	if changed {
		l.sel = id
		l.seq++
	}
	l.mu.Unlock()
	if !changed {
		return
	}
	l.store.Update(func(state *logState) {
		state.ContainerID = id
		state.Lines = nil
		state.Err = ""
		state.Loading = id != ""
	})
	l.start()
	l.mu.Lock()
	ctx := l.ctx
	l.mu.Unlock()
	if ctx != nil {
		l.reload(ctx)
	}
}

func (l *LogViewer) reload(ctx context.Context) {
	l.mu.Lock()
	id := l.sel
	seq := l.seq
	l.mu.Unlock()
	if id == "" {
		return
	}
	ranch.Go(func() {
		lines, err := l.client.logs(ctx, id)
		l.mu.Lock()
		stale := l.seq != seq || ctx.Err() != nil
		l.mu.Unlock()
		if stale {
			return
		}
		l.store.Update(func(state *logState) {
			state.ContainerID = id
			state.Loading = false
			if err != nil {
				state.Err = err.Error()
				state.Lines = nil
				return
			}
			state.Err = ""
			state.Lines = lines
		})
	})
}

func (l *LogViewer) Render() ranch.Element {
	state := ranch.Use(l.store, func(current *logState) logState { return *current })
	width := max(state.Width, 1)
	height := max(state.Height, 1)
	title := "LOGS"
	if state.ContainerID != "" {
		title += " " + fit(state.ContainerID, max(width-5, 0))
	}
	title = fit(title, width)
	children := []ranch.Element{
		ranch.Text{Style: ranch.TextStyle{Bold: true, Color: accentColor}, Child: title},
	}
	if height <= 1 {
		return ranch.Box{Style: ranch.BoxStyle{Width: width, Height: height}, Children: children}
	}
	body := make([]ranch.Element, 0, len(state.Lines)+1)
	switch {
	case state.Err != "":
		body = append(body, ranch.Text{Style: ranch.TextStyle{Color: ranch.ColorRed}, Child: "log: " + fit(state.Err, max(width-5, 0))})
	case state.Loading && len(state.Lines) == 0:
		body = append(body, ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "loading logs..."})
	case len(state.Lines) == 0:
		body = append(body, ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "no log output"})
	default:
		for _, line := range state.Lines {
			body = append(body, ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: fit(line, width)})
		}
	}
	children = append(children, ranch.ScrollView{
		Style: ranch.ScrollStyle{Width: width, Height: height - 1},
		Child: ranch.Box{Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol}, Children: body},
	})
	return ranch.Box{Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: width, Height: height}, Children: children}
}

// logs fetches the tail of one container's logs and splits Docker's
// multiplexed stdout/stderr frames into display lines.
func (client *dockerClient) logs(ctx context.Context, id string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	endpoint := "http://docker/containers/" + url.PathEscape(id) +
		"/logs?stdout=1&stderr=1&timestamps=0&tail=200"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, dockerError("read logs", res)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 256<<10))
	if err != nil {
		return nil, err
	}
	return splitDockerLogs(data), nil
}

func splitDockerLogs(data []byte) []string {
	var lines []string
	appendText := func(text []byte) {
		for _, line := range strings.Split(strings.TrimRight(string(text), "\r\n"), "\n") {
			line = strings.TrimRight(line, "\r")
			if line == "" {
				continue
			}
			lines = append(lines, line)
		}
	}
	headerSeen := false
	for len(data) >= 8 && (data[0] == 1 || data[0] == 2) && data[1] == 0 && data[2] == 0 && data[3] == 0 {
		size := int(binary.BigEndian.Uint32(data[4:8]))
		if size < 0 || size > len(data)-8 {
			break
		}
		headerSeen = true
		appendText(data[8 : 8+size])
		data = data[8+size:]
	}
	if len(data) > 0 && (!headerSeen || strings.TrimSpace(string(data)) != "") {
		appendText(data)
	}
	return lines
}
