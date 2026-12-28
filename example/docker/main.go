// Command docker is a Docker Engine dashboard. It lists containers and starts,
// stops, or restarts the selected one.
//
// It uses the alternate screen by default. Pass --inline for the normal buffer
// and --mouse to click rows.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/element"
)

const (
	refreshInterval = 2 * time.Second
	listTimeout     = 3 * time.Second
	actionTimeout   = 20 * time.Second
	chartInterval   = 800 * time.Millisecond
)

// Container is one row of the dashboard.
type Container struct {
	ID     string
	Name   string
	Image  string
	State  string
	Status string
}

// DockerState is the application state.
type DockerState struct {
	Containers []Container
	Cursor     int
	Err        string
	Message    string
	// ListWidth is the container list width while the details panel shows.
	// Zero uses the default split.
	ListWidth int
}

// dockerClient is a stdlib HTTP client over a Docker Unix socket.
type dockerClient struct {
	http *http.Client
}

func newDockerClient(socket string) *dockerClient {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", socket)
		},
	}
	return &dockerClient{http: &http.Client{Transport: transport}}
}

func (client *dockerClient) list(ctx context.Context) ([]Container, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/containers/json?all=1", nil)
	if err != nil {
		return nil, err
	}
	res, err := client.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, dockerError("list containers", res)
	}
	var raw []struct {
		ID     string   `json:"Id"`
		Names  []string `json:"Names"`
		Image  string   `json:"Image"`
		State  string   `json:"State"`
		Status string   `json:"Status"`
	}
	if err := json.NewDecoder(res.Body).Decode(&raw); err != nil {
		return nil, err
	}
	containers := make([]Container, 0, len(raw))
	for _, item := range raw {
		name := item.ID
		if len(name) > 12 {
			name = name[:12]
		}
		if len(item.Names) > 0 {
			name = strings.TrimPrefix(item.Names[0], "/")
		}
		containers = append(containers, Container{
			ID:     item.ID,
			Name:   name,
			Image:  item.Image,
			State:  item.State,
			Status: item.Status,
		})
	}
	sort.Slice(containers, func(i, j int) bool {
		return strings.ToLower(containers[i].Name) < strings.ToLower(containers[j].Name)
	})
	return containers, nil
}

func (client *dockerClient) action(ctx context.Context, id, action string) error {
	ctx, cancel := context.WithTimeout(ctx, actionTimeout)
	defer cancel()
	endpoint := "http://docker/containers/" + url.PathEscape(id) + "/" + action
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return err
	}
	res, err := client.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusNotModified {
		return nil
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return dockerError(action+" container", res)
	}
	return nil
}

func dockerError(action string, res *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
	message := strings.TrimSpace(string(body))
	if message == "" {
		return fmt.Errorf("docker: %s: %s", action, res.Status)
	}
	return fmt.Errorf("docker: %s: %s: %s", action, res.Status, message)
}

// App is the Docker dashboard component.
type App struct {
	Store  *ranch.Store[DockerState]
	Scroll *ranch.Store[int]
	client *dockerClient
	Logs   *LogViewer
	Chart  *ChartPanel
	ctx    context.Context
	cancel context.CancelFunc
	// Mouse reports whether clicking rows is enabled.
	Mouse bool
	// selectedID and selectedName are refreshed during Render so a key handler
	// does not have to read the store outside Render.
	selectedID   string
	selectedName string
	// viewHeight is the height of the list viewport, refreshed during Render so
	// the scroll handlers can clamp the offset.
	viewHeight int
	// width is the last terminal width, used to clamp a divider drag.
	width int
	// chartHeight and logsHeight are the right-panel component heights from
	// the last frame, used to resize both panels while a divider drags.
	chartHeight int
	logsHeight  int
}

// NewApp returns the dashboard with its stores ready.
func NewApp(store *ranch.Store[DockerState], client *dockerClient) *App {
	ctx, cancel := context.WithCancel(context.Background())
	return &App{
		Store:  store,
		Scroll: ranch.NewStore(0),
		client: client,
		Logs:   newLogViewer(client),
		Chart:  newChartPanel(client),
		ctx:    ctx,
		cancel: cancel,
	}
}

// syncSelection tells the log viewer and resource chart which container the
// cursor currently points at.
func (app *App) syncSelection() {
	state := app.Store.Get()
	id := ""
	if state.Cursor >= 0 && state.Cursor < len(state.Containers) {
		id = state.Containers[state.Cursor].ID
	}
	if app.Logs != nil {
		app.Logs.Select(id)
	}
	if app.Chart != nil {
		app.Chart.Select(id)
	}
}

// OnMount starts the poller and loads containers immediately.
func (app *App) OnMount() {
	ranch.Go(func() {
		app.refresh()
		ticker := time.NewTicker(refreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				app.refresh()
			case <-app.ctx.Done():
				return
			}
		}
	})
}

// OnUnmount stops the poller and cancels any in-flight request.
func (app *App) OnUnmount() {
	if app.cancel != nil {
		app.cancel()
	}
	if app.Logs != nil {
		app.Logs.Close()
	}
	if app.Chart != nil {
		app.Chart.Close()
	}
}

func (app *App) refresh() {
	ctx := app.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	containers, err := app.client.list(ctx)
	app.Store.Update(func(state *DockerState) {
		if err != nil {
			state.Err = err.Error()
			return
		}
		state.Err = ""
		state.Containers = containers
		if len(containers) == 0 {
			state.Cursor = 0
			return
		}
		if state.Cursor >= len(containers) {
			state.Cursor = len(containers) - 1
		}
		app.syncScroll(state)
	})
	app.syncSelection()
}

// syncScroll clamps the offset and keeps the cursor in the table viewport.
func (app *App) syncScroll(state *DockerState) {
	height := max(app.viewHeight, 1)
	row := state.Cursor + 1
	offset := app.Scroll.Get()
	if row < offset {
		offset = row
	}
	if row >= offset+height {
		offset = row - height + 1
	}
	offset = clamp(offset, 0, max(len(state.Containers)+1-height, 0))
	if offset != app.Scroll.Get() {
		app.Scroll.Set(offset)
	}
}

func (app *App) move(delta int) {
	app.Store.Update(func(state *DockerState) {
		count := len(state.Containers)
		if count == 0 {
			return
		}
		state.Cursor = (state.Cursor + delta + count) % count
		app.syncScroll(state)
	})
	app.syncSelection()
}

func (app *App) selectIndex(index int) {
	app.Store.Update(func(state *DockerState) {
		if index >= 0 && index < len(state.Containers) {
			state.Cursor = index
			app.syncScroll(state)
		}
	})
	app.syncSelection()
}

func (app *App) act(action string) {
	id, name := app.selectedID, app.selectedName
	if id == "" {
		return
	}
	ctx := app.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ranch.Go(func() {
		err := app.client.action(ctx, id, action)
		app.Store.Update(func(state *DockerState) {
			if err != nil {
				state.Err = err.Error()
				return
			}
			state.Err = ""
			state.Message = fmt.Sprintf("%s %s", action, name)
		})
		app.refresh()
	})
}

// OnKey implements ranch.KeyHandler.
func (app *App) OnKey(key ranch.Key) bool {
	if key.Mods != 0 || key.Kind == ranch.KeyRelease {
		return false
	}
	switch key.Code {
	case ranch.KeyUp, ranch.KeyK:
		app.move(-1)
	case ranch.KeyDown, ranch.KeyJ:
		app.move(1)
	case ranch.KeyS:
		app.act("start")
	case ranch.KeyX:
		app.act("stop")
	case ranch.KeyR:
		app.act("restart")
	case ranch.KeyF:
		ranch.Go(app.refresh)
	case ranch.KeyQ, 'Q', ranch.KeyEsc:
		ranch.Quit()
	default:
		return false
	}
	return true
}

func stateColor(state string) ranch.Color {
	switch state {
	case "running":
		return ranch.ColorGreen
	case "paused":
		return ranch.ColorYellow
	case "restarting":
		return ranch.ColorBrightYellow
	case "exited", "dead":
		return ranch.ColorRed
	default:
		return ranch.ColorBrightBlack
	}
}

func fit(text string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	if width == 1 {
		return "…"
	}
	return string(runes[:width-1]) + "…"
}

func textWidth(text string) int {
	return ranch.StringWidth(text)
}

// column draws child in a box exactly width cells wide.
func column(child string, st ranch.TextStyle, width int) ranch.Box {
	if child == "" {
		child = " "
	}
	child = fit(child, width)
	return ranch.Box{
		Style: ranch.BoxStyle{
			Padding: ranch.Padding{Right: max(width-textWidth(child), 0)},
		},
		Children: []ranch.Element{
			ranch.Text{Style: st, Child: child},
		},
	}
}

func clamp(value, low, high int) int {
	if high < low {
		high = low
	}
	return min(max(value, low), high)
}

// Palette for the dashboard bars.
var (
	barBackground    = ranch.ColorHex("#1E2228")
	cursorBackground = ranch.ColorHex("#30343B")
	accentColor      = ranch.ColorHex("#7AA2F7")
)

// Render implements ranch.Component.
func (app *App) Render() ranch.Element {
	state := ranch.Use(app.Store, func(current *DockerState) DockerState { return *current })
	window := ranch.TerminalSize()
	width := max(window.Width, 1)
	height := max(window.Height, 3)
	bodyHeight := max(height-2, 1)
	app.viewHeight = bodyHeight

	app.selectedID = ""
	app.selectedName = ""
	var selected Container
	if len(state.Containers) > 0 && state.Cursor >= 0 && state.Cursor < len(state.Containers) {
		selected = state.Containers[state.Cursor]
		app.selectedID = selected.ID
		app.selectedName = selected.Name
	}

	status := fmt.Sprintf("%d containers", len(state.Containers))
	statusStyle := ranch.TextStyle{Dim: true}
	switch {
	case state.Err != "":
		status = state.Err
		statusStyle = ranch.TextStyle{Color: ranch.ColorRed}
	case state.Message != "":
		status = state.Message
		statusStyle = ranch.TextStyle{Color: accentColor}
	}

	avail := max(width-2, 1)
	title := fit("◉ ranch docker", max(avail/2, 1))
	statusText := fit(status, max(avail-textWidth(title)-1, 0))
	statusGap := max(avail-textWidth(title)-textWidth(statusText), 1)
	statusPad := max(width-1-textWidth(title)-statusGap-textWidth(statusText), 0)
	header := ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexRow,
			Background: barBackground,
			Padding:    ranch.Padding{Left: 1, Right: statusPad},
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Bold: true, Color: accentColor},
				Child: title,
			},
			ranch.Box{
				Style: ranch.BoxStyle{
					Flex:    ranch.StyleFlexRow,
					Padding: ranch.Padding{Left: statusGap},
				},
				Children: []ranch.Element{
					ranch.Text{Style: statusStyle, Child: statusText},
				},
			},
		},
	}

	app.width = width
	showDetail := width >= 48
	leftWidth := width
	if showDetail {
		listWidth := state.ListWidth
		if listWidth == 0 {
			listWidth = clamp(width/2, 28, 44)
		}
		leftWidth = clamp(listWidth, 20, max(width-25, 20))
	}
	stateWidth := 7
	nameColWidth := clamp(leftWidth/3, 10, 20)
	statusWidth := leftWidth - 8 - nameColWidth - stateWidth
	if statusWidth < 6 {
		statusWidth = 6
		nameColWidth = max(leftWidth-8-stateWidth-statusWidth, 8)
	}
	nameTextWidth := max(nameColWidth-2, 1)

	cursor := state.Cursor
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= len(state.Containers) && len(state.Containers) > 0 {
		cursor = len(state.Containers) - 1
	}
	dimStyle := ranch.TextStyle{Dim: true}
	var content ranch.Element
	if len(state.Containers) == 0 {
		message := "loading containers..."
		if state.Err != "" {
			message = "cannot reach the Docker socket"
		}
		content = ranch.Text{Style: dimStyle, Child: " " + fit(message, max(leftWidth-1, 0))}
	} else {
		content = ranch.Table[Container]{
			Columns: []element.Column[Container]{
				{
					Title: "NAME",
					Width: nameColWidth,
					Cell: func(container Container, _ int) ranch.Element {
						return ranch.Box{
							Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: 1},
							Children: []ranch.Element{
								ranch.Text{
									Style: ranch.TextStyle{Color: stateColor(container.State)},
									Child: "●",
								},
								ranch.Text{Child: fit(container.Name, nameTextWidth)},
							},
						}
					},
				},
				{
					Title: "STATE",
					Width: stateWidth,
					Cell: func(container Container, _ int) ranch.Element {
						return ranch.Text{
							Style: ranch.TextStyle{Color: stateColor(container.State)},
							Child: fit(container.State, stateWidth),
						}
					},
				},
				{
					Title: "STATUS",
					Width: statusWidth,
					Cell: func(container Container, _ int) ranch.Element {
						return ranch.Text{
							Style: dimStyle,
							Child: fit(container.Status, statusWidth),
						}
					},
				},
			},
			Rows:     state.Containers,
			Selected: cursor,
			OnSelect: app.selectIndex,
			Style: ranch.TableStyle{
				Responsive:         true,
				HeaderColor:        ranch.ColorBrightBlack,
				SelectedColor:      ranch.ColorBrightWhite,
				SelectedBackground: cursorBackground,
			},
		}
	}
	leftPane := ranch.Box{
		Style: ranch.BoxStyle{Flex: ranch.StyleFlexCol, Width: leftWidth, Height: bodyHeight},
		Children: []ranch.Element{
			ranch.ScrollView{
				Style:  ranch.ScrollStyle{Width: leftWidth, Height: bodyHeight},
				Offset: app.Scroll,
				Child:  content,
			},
		},
	}
	var body ranch.Element = leftPane
	if showDetail {
		rightWidth := max(width-leftWidth-1, 1)
		detail := []ranch.Element{ranch.Text{
			Style: ranch.TextStyle{Bold: true, Color: accentColor},
			Child: "DETAILS",
		}}
		if app.selectedID != "" {
			id := app.selectedID
			if len(id) > 12 {
				id = id[:12]
			}
			for _, field := range []struct{ label, value string }{
				{"NAME", selected.Name},
				{"ID", id},
				{"IMAGE", selected.Image},
				{"STATE", selected.State},
				{"STATUS", selected.Status},
			} {
				detail = append(detail, ranch.Box{
					Style: ranch.BoxStyle{Flex: ranch.StyleFlexRow, Gap: 1},
					Children: []ranch.Element{
						column(field.label, dimStyle, 7),
						ranch.Text{Child: fit(field.value, max(rightWidth-8, 0))},
					},
				})
			}
		} else {
			detail = append(detail, ranch.Text{Style: ranch.TextStyle{Dim: true}, Child: "no container selected"})
		}
		if len(detail) > bodyHeight {
			detail = detail[:bodyHeight]
		}
		remaining := bodyHeight - len(detail)
		chartHeight, logsHeight := 0, remaining
		if remaining >= 5 {
			chartHeight = clamp(remaining/2, 4, 7)
			if remaining-chartHeight < 1 {
				chartHeight = remaining - 1
			}
			logsHeight = remaining - chartHeight
		} else if remaining >= 3 {
			chartHeight = 2
			logsHeight = remaining - chartHeight
		}
		app.chartHeight, app.logsHeight = chartHeight, logsHeight
		rightChildren := append([]ranch.Element{}, detail...)
		if chartHeight > 0 {
			app.Chart.SetSize(rightWidth, chartHeight)
			rightChildren = append(rightChildren, ranch.Box{
				Style:    ranch.BoxStyle{Width: rightWidth, Height: chartHeight},
				Children: []ranch.Element{ranch.Mount(app.Chart)},
			})
		}
		if logsHeight > 0 {
			app.Logs.SetSize(rightWidth, logsHeight)
			rightChildren = append(rightChildren, ranch.Box{
				Style:    ranch.BoxStyle{Width: rightWidth, Height: logsHeight},
				Children: []ranch.Element{ranch.Mount(app.Logs)},
			})
		}
		rightPane := ranch.Box{
			Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Height: bodyHeight},
			Children: rightChildren,
		}
		body = ranch.Split{
			Axis:   ranch.SplitHorizontal,
			Size:   leftWidth,
			Min:    20,
			Max:    max(width-25, 20),
			First:  leftPane,
			Second: rightPane,
			OnResize: func(size int) {
				app.Store.Update(func(state *DockerState) {
					state.ListWidth = size
				})
				rightWidth := max(app.width-size-1, 1)
				app.Chart.SetSize(rightWidth, app.chartHeight)
				app.Logs.SetSize(rightWidth, app.logsHeight)
			},
		}
	}

	hint := "j/k move  s start  x stop  r restart  f refresh  q quit"
	if width < 62 {
		hint = "j/k  s/x/r  f  q"
	}
	hint = fit(hint, max(width-2, 0))
	footer := ranch.Box{
		Style: ranch.BoxStyle{
			Flex:       ranch.StyleFlexRow,
			Background: barBackground,
			Padding:    ranch.Padding{Left: 1, Right: max(width-1-textWidth(hint), 0)},
		},
		Children: []ranch.Element{
			ranch.Text{
				Style: ranch.TextStyle{Dim: true},
				Child: hint,
			},
		},
	}

	return ranch.Box{
		Style:    ranch.BoxStyle{Flex: ranch.StyleFlexCol, Border: ranch.BorderNone{}},
		Children: []ranch.Element{header, body, footer},
	}
}

func main() {
	socket := flag.String("socket", "/var/run/docker.sock", "Docker Engine Unix socket")
	inline := flag.Bool("inline", false, "draw inline instead of the alternate screen")
	mouse := flag.Bool("mouse", false, "enable clicking a row")
	flag.Parse()

	mode := ranch.AltRenderer
	if *inline {
		mode = ranch.InlineRenderer
	}
	store := ranch.NewStore(DockerState{})
	render, err := ranch.New(ranch.Options{
		ScreenMode:   mode,
		MaxFPS:       30,
		DisableMouse: !*mouse,
		DisableHover: !*mouse,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "docker:", err)
		os.Exit(1)
	}
	defer func() { _ = render.Close() }()

	app := NewApp(store, newDockerClient(*socket))
	app.Mouse = *mouse
	if err := render.Render(app); err != nil {
		fmt.Fprintln(os.Stderr, "docker:", err)
		os.Exit(1)
	}
}
