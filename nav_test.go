package ranch

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluespada/ranch/pkg/element"
)

type navOutcome struct {
	data any
	err  error
}

func newNavTestRuntime(t *testing.T) *Runtime {
	t.Helper()
	runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	runtime.nav.begin()
	activeRuntime.Store(runtime)
	t.Cleanup(func() {
		runtime.nav.shutdown(ErrNavigatorClosed)
		activeRuntime.CompareAndSwap(runtime, nil)
	})
	return runtime
}

func startNavOpen(open func() (any, error)) <-chan navOutcome {
	outcomes := make(chan navOutcome, 1)
	go func() {
		data, err := open()
		outcomes <- navOutcome{data: data, err: err}
	}()
	return outcomes
}

func awaitNavOutcome(t *testing.T, outcomes <-chan navOutcome) navOutcome {
	t.Helper()
	select {
	case outcome := <-outcomes:
		return outcome
	case <-time.After(time.Second):
		t.Fatal("navigation call did not return")
		return navOutcome{}
	}
}

func waitNavRoutes(t *testing.T, runtime *Runtime, want int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for len(runtime.nav.snapshot()) != want {
		if time.Now().After(deadline) {
			t.Fatalf("routes = %d, want %d", len(runtime.nav.snapshot()), want)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestNavPush(t *testing.T) {
	t.Run("should_open_a_page_and_return_the_data_passed_to_close", func(t *testing.T) {
		runtime := newNavTestRuntime(t)
		outcomes := startNavOpen(func() (any, error) {
			return NavPush(Text{Child: "details"}, "note")
		})
		waitNavRoutes(t, runtime, 1)

		entries := runtime.nav.snapshot()
		if len(entries) != 1 || entries[0].modal {
			t.Fatalf("entries = %+v, want one page route", entries)
		}
		if entries[0].payload != "note" {
			t.Fatalf("payload = %v, want note", entries[0].payload)
		}

		NavClose("saved")
		outcome := awaitNavOutcome(t, outcomes)
		if outcome.err != nil || outcome.data != "saved" {
			t.Fatalf("NavPush() = %v, %v, want saved, nil", outcome.data, outcome.err)
		}
		waitNavRoutes(t, runtime, 0)
	})

	t.Run("should_keep_lower_pages_when_a_page_closes", func(t *testing.T) {
		runtime := newNavTestRuntime(t)
		first := startNavOpen(func() (any, error) { return NavPush(Text{Child: "first"}, nil) })
		waitNavRoutes(t, runtime, 1)
		second := startNavOpen(func() (any, error) { return NavPush(Text{Child: "second"}, nil) })
		waitNavRoutes(t, runtime, 2)

		NavClose("second")
		if outcome := awaitNavOutcome(t, second); outcome.err != nil || outcome.data != "second" {
			t.Fatalf("second NavPush() = %v, %v, want second, nil", outcome.data, outcome.err)
		}
		waitNavRoutes(t, runtime, 1)
		if len(runtime.nav.snapshot()) != 1 {
			t.Fatal("first page was closed with the second")
		}

		NavClose("first")
		if outcome := awaitNavOutcome(t, first); outcome.err != nil || outcome.data != "first" {
			t.Fatalf("first NavPush() = %v, %v, want first, nil", outcome.data, outcome.err)
		}
		waitNavRoutes(t, runtime, 0)
	})
}

func TestNavPop(t *testing.T) {
	t.Run("should_open_a_modal_above_the_base_and_close_with_data", func(t *testing.T) {
		runtime := newNavTestRuntime(t)
		base := &Text{Child: "base"}
		modal := &Text{Child: "modal"}
		outcomes := startNavOpen(func() (any, error) { return NavPop(modal, "payload") })
		waitNavRoutes(t, runtime, 1)

		entries := runtime.nav.snapshot()
		if len(entries) != 1 || !entries[0].modal {
			t.Fatalf("entries = %+v, want one modal route", entries)
		}
		beginFrame(Env{})
		tree := runtime.nav.view(base)
		endFrame()
		layers, ok := tree.(navLayers)
		if !ok || len(layers.layers) != 2 {
			t.Fatalf("view() = %T %+v, want two layers", tree, tree)
		}
		if layers.layers[0] != base {
			t.Fatalf("first layer = %#v, want the base tree", layers.layers[0])
		}
		layer, ok := layers.layers[1].(modalLayer)
		if !ok || layer.child != modal {
			t.Fatalf("second layer = %T, want the modal route", layers.layers[1])
		}

		NavClose("closed")
		outcome := awaitNavOutcome(t, outcomes)
		if outcome.err != nil || outcome.data != "closed" {
			t.Fatalf("NavPop() = %v, %v, want closed, nil", outcome.data, outcome.err)
		}
		beginFrame(Env{})
		tree = runtime.nav.view(base)
		endFrame()
		if tree != base {
			t.Fatalf("view() = %#v after close, want the base tree", tree)
		}
	})

	t.Run("should_hide_modals_under_a_pushed_page_and_restore_them_on_close", func(t *testing.T) {
		runtime := newNavTestRuntime(t)
		base := &Text{Child: "base"}
		modal := &Text{Child: "modal"}
		page := &Text{Child: "page"}
		modalOutcome := startNavOpen(func() (any, error) { return NavPop(modal, nil) })
		waitNavRoutes(t, runtime, 1)
		pageOutcome := startNavOpen(func() (any, error) { return NavPush(page, nil) })
		waitNavRoutes(t, runtime, 2)

		beginFrame(Env{})
		tree := runtime.nav.view(base)
		endFrame()
		if tree != page {
			t.Fatalf("view() = %#v, want the opaque page", tree)
		}

		NavClose("page")
		if outcome := awaitNavOutcome(t, pageOutcome); outcome.err != nil || outcome.data != "page" {
			t.Fatalf("page NavPush() = %v, %v, want page, nil", outcome.data, outcome.err)
		}
		beginFrame(Env{})
		tree = runtime.nav.view(base)
		endFrame()
		if layers, ok := tree.(navLayers); !ok || len(layers.layers) != 2 {
			t.Fatalf("view() = %T, want the modal layer again", tree)
		}

		NavClose(nil)
		if outcome := awaitNavOutcome(t, modalOutcome); outcome.err != nil || outcome.data != nil {
			t.Fatalf("modal NavPop() = %v, %v, want nil, nil", outcome.data, outcome.err)
		}
	})
}

func TestNavPushAndRemove(t *testing.T) {
	t.Run("should_remove_routes_below_the_new_page", func(t *testing.T) {
		runtime := newNavTestRuntime(t)
		first := startNavOpen(func() (any, error) { return NavPush(Text{Child: "first"}, nil) })
		waitNavRoutes(t, runtime, 1)
		second := startNavOpen(func() (any, error) { return NavPop(Text{Child: "modal"}, nil) })
		waitNavRoutes(t, runtime, 2)

		replacement := startNavOpen(func() (any, error) {
			return NavPushAndRemove(Text{Child: "replacement"}, "new")
		})
		if outcome := awaitNavOutcome(t, first); !errors.Is(outcome.err, ErrRouteRemoved) {
			t.Fatalf("first route error = %v, want ErrRouteRemoved", outcome.err)
		}
		if outcome := awaitNavOutcome(t, second); !errors.Is(outcome.err, ErrRouteRemoved) {
			t.Fatalf("modal route error = %v, want ErrRouteRemoved", outcome.err)
		}
		waitNavRoutes(t, runtime, 1)
		entries := runtime.nav.snapshot()
		if len(entries) != 1 || entries[0].modal || entries[0].payload != "new" {
			t.Fatalf("entries = %+v, want only the replacement page", entries)
		}

		NavClose("done")
		if outcome := awaitNavOutcome(t, replacement); outcome.err != nil || outcome.data != "done" {
			t.Fatalf("NavPushAndRemove() = %v, %v, want done, nil", outcome.data, outcome.err)
		}
		waitNavRoutes(t, runtime, 0)
	})
}

func TestNavigationErrors(t *testing.T) {
	t.Run("should_report_no_navigator_outside_render", func(t *testing.T) {
		previous := activeRuntime.Load()
		activeRuntime.Store(nil)
		defer activeRuntime.Store(previous)

		if _, err := NavPush(Text{Child: "page"}, nil); !errors.Is(err, ErrNoNavigator) {
			t.Fatalf("NavPush() error = %v, want ErrNoNavigator", err)
		}
		NavClose(nil)
	})

	t.Run("should_reject_nil_routes", func(t *testing.T) {
		newNavTestRuntime(t)
		if _, err := NavPush(nil, nil); !errors.Is(err, ErrNilRoute) {
			t.Fatalf("NavPush(nil) error = %v, want ErrNilRoute", err)
		}
		if _, err := NavPop(Page{}, nil); !errors.Is(err, ErrNilRoute) {
			t.Fatalf("NavPop(Page{}) error = %v, want ErrNilRoute", err)
		}
	})

	t.Run("should_reject_content_that_is_not_a_route", func(t *testing.T) {
		newNavTestRuntime(t)
		if _, err := NavPush(42, nil); !errors.Is(err, ErrRouteType) {
			t.Fatalf("NavPush(42) error = %v, want ErrRouteType", err)
		}
	})

	t.Run("should_unblock_openers_when_the_navigator_shuts_down", func(t *testing.T) {
		runtime := newNavTestRuntime(t)
		outcomes := startNavOpen(func() (any, error) { return NavPop(Text{Child: "modal"}, nil) })
		waitNavRoutes(t, runtime, 1)

		runtime.nav.shutdown(ErrNavigatorClosed)

		if outcome := awaitNavOutcome(t, outcomes); !errors.Is(outcome.err, ErrNavigatorClosed) {
			t.Fatalf("NavPop() error = %v, want ErrNavigatorClosed", outcome.err)
		}
		if _, err := NavPush(Text{Child: "page"}, nil); !errors.Is(err, ErrNavigatorClosed) {
			t.Fatalf("NavPush() after shutdown error = %v, want ErrNavigatorClosed", err)
		}
	})
}

func TestPageRoute(t *testing.T) {
	t.Run("should_build_from_state_and_payload_and_record_reads", func(t *testing.T) {
		runtime := newNavTestRuntime(t)
		count := 7
		route := Page{Build: func() Element {
			payload := NavPayload()
			return Text{Child: fmt.Sprintf("%v/%d", payload, UseState(&count))}
		}}
		outcomes := startNavOpen(func() (any, error) { return NavPush(route, "reader") })
		waitNavRoutes(t, runtime, 1)

		session := beginFrame(Env{Terminal: Size{Width: 40, Height: 10}})
		tree := runtime.nav.view(Text{Child: "base"})
		endFrame()
		text, ok := tree.(Text)
		if !ok || text.Child != "reader/7" {
			t.Fatalf("view() = %T %#v, want a Text built from payload and state", tree, tree)
		}
		if session.needsFrame() {
			t.Fatal("needsFrame() = true, want false while the recorded state is unchanged")
		}
		count = 8
		if !session.needsFrame() {
			t.Fatal("needsFrame() = false, want true after the state read by the route changed")
		}

		NavClose(nil)
		awaitNavOutcome(t, outcomes)
	})

	t.Run("should_build_a_root_page_outside_a_pushed_route", func(t *testing.T) {
		runtime := newNavTestRuntime(t)
		beginFrame(Env{})
		tree := runtime.nav.view(Page{Build: func() Element {
			return Text{Child: fmt.Sprint(NavPayload())}
		}})
		endFrame()
		text, ok := tree.(Text)
		if !ok || text.Child != "<nil>" {
			t.Fatalf("view(Page) = %T %#v, want root page built with a nil payload", tree, tree)
		}
	})
}

type navTestPageState struct {
	State
	Count int
}

type navTestPage struct {
	StateSet
	State    navTestPageState
	Label    string
	mounts   int
	unmounts int
	renders  int
}

func newNavTestPage(label string) *navTestPage {
	page := &navTestPage{Label: label}
	page.Use(&page.State)
	return page
}

func (p *navTestPage) Render() Element {
	p.renders++
	count := UseState(&p.State.Count)
	payload, _ := NavPayload().(string)
	return Text{Child: fmt.Sprintf("%s/%s/%d", p.Label, payload, count)}
}

func (p *navTestPage) OnMount() {
	p.mounts++
}

func (p *navTestPage) OnUnmount() {
	p.unmounts++
}

func TestComponentRoute(t *testing.T) {
	t.Run("should_render_each_component_with_its_own_state_and_lifecycle", func(t *testing.T) {
		runtime := newNavTestRuntime(t)
		first := newNavTestPage("first")
		firstOutcome := startNavOpen(func() (any, error) { return NavPush(first, "one") })
		waitNavRoutes(t, runtime, 1)
		runtime.nav.prepare()
		if first.mounts != 1 || first.unmounts != 0 {
			t.Fatalf("first lifecycle = mounts %d unmounts %d, want 1 and 0", first.mounts, first.unmounts)
		}

		first.State.Update(func() { first.State.Count = 2 })
		runtime.nav.prepare()
		beginFrame(Env{Terminal: Size{Width: 40, Height: 10}})
		tree := runtime.nav.view(Text{Child: "base"})
		endFrame()
		if text, ok := tree.(Text); !ok || text.Child != "first/one/2" {
			t.Fatalf("view() = %T %#v, want first/one/2", tree, tree)
		}

		second := newNavTestPage("second")
		secondOutcome := startNavOpen(func() (any, error) { return NavPush(second, "two") })
		waitNavRoutes(t, runtime, 2)
		runtime.nav.prepare()
		if second.mounts != 1 {
			t.Fatalf("second mounts = %d, want 1", second.mounts)
		}
		second.State.Update(func() { second.State.Count = 5 })
		runtime.nav.prepare()
		beginFrame(Env{Terminal: Size{Width: 40, Height: 10}})
		tree = runtime.nav.view(Text{Child: "base"})
		endFrame()
		if text, ok := tree.(Text); !ok || text.Child != "second/two/5" {
			t.Fatalf("view() = %T %#v, want second/two/5", tree, tree)
		}

		NavClose("second done")
		if outcome := awaitNavOutcome(t, secondOutcome); outcome.err != nil || outcome.data != "second done" {
			t.Fatalf("second NavPush() = %v, %v, want second done, nil", outcome.data, outcome.err)
		}
		runtime.nav.prepare()
		if second.unmounts != 1 {
			t.Fatalf("second unmounts = %d, want 1", second.unmounts)
		}
		beginFrame(Env{Terminal: Size{Width: 40, Height: 10}})
		tree = runtime.nav.view(Text{Child: "base"})
		endFrame()
		if text, ok := tree.(Text); !ok || text.Child != "first/one/2" {
			t.Fatalf("restored view() = %T %#v, want first/one/2 with its state kept", tree, tree)
		}

		NavClose("first done")
		if outcome := awaitNavOutcome(t, firstOutcome); outcome.err != nil || outcome.data != "first done" {
			t.Fatalf("first NavPush() = %v, %v, want first done, nil", outcome.data, outcome.err)
		}
		runtime.nav.prepare()
		if first.unmounts != 1 {
			t.Fatalf("first unmounts = %d, want 1", first.unmounts)
		}
	})

	t.Run("should_call_unmount_on_shutdown", func(t *testing.T) {
		runtime := newNavTestRuntime(t)
		page := newNavTestPage("open")
		outcomes := startNavOpen(func() (any, error) { return NavPop(page, nil) })
		waitNavRoutes(t, runtime, 1)
		runtime.nav.prepare()

		runtime.nav.shutdown(ErrNavigatorClosed)

		if page.unmounts != 1 {
			t.Fatalf("unmounts = %d, want 1", page.unmounts)
		}
		if outcome := awaitNavOutcome(t, outcomes); !errors.Is(outcome.err, ErrNavigatorClosed) {
			t.Fatalf("NavPop() error = %v, want ErrNavigatorClosed", outcome.err)
		}
	})

	t.Run("should_render_a_func_route", func(t *testing.T) {
		runtime := newNavTestRuntime(t)
		outcomes := startNavOpen(func() (any, error) {
			return NavPush(func() Element { return Text{Child: "from func"} }, nil)
		})
		waitNavRoutes(t, runtime, 1)
		beginFrame(Env{Terminal: Size{Width: 40, Height: 10}})
		tree := runtime.nav.view(Text{Child: "base"})
		endFrame()
		if text, ok := tree.(Text); !ok || text.Child != "from func" {
			t.Fatalf("view() = %T %#v, want from func", tree, tree)
		}
		NavClose(nil)
		awaitNavOutcome(t, outcomes)
	})
}

type liveNavPageState struct {
	State
	Count int
}

type liveNavPage struct {
	StateSet
	State    liveNavPageState
	mounts   atomic.Int64
	unmounts atomic.Int64
	renders  atomic.Int64
	first    chan struct{}
	once     sync.Once
}

func newLiveNavPage() *liveNavPage {
	page := &liveNavPage{first: make(chan struct{})}
	page.Use(&page.State)
	return page
}

func (p *liveNavPage) Render() Element {
	p.renders.Add(1)
	p.once.Do(func() { close(p.first) })
	count := UseState(&p.State.Count)
	return Text{Child: fmt.Sprintf("live %d", count)}
}

func (p *liveNavPage) OnMount() {
	p.mounts.Add(1)
}

func (p *liveNavPage) OnUnmount() {
	p.unmounts.Add(1)
}

func TestRuntimeComponentRoute(t *testing.T) {
	runtime, err := New(Options{MaxFPS: 60, In: strings.NewReader(""), Out: io.Discard})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	done := make(chan error, 1)
	go func() {
		done <- runtime.Render(newNavTestPage("root"))
	}()
	waitActiveRuntime(t, runtime)

	page := newLiveNavPage()
	outcomes := startNavOpen(func() (any, error) { return NavPush(page, "live") })
	select {
	case <-page.first:
	case <-time.After(time.Second):
		t.Fatal("route component did not render")
	}
	if got := page.mounts.Load(); got != 1 {
		t.Fatalf("mounts = %d, want 1", got)
	}

	page.State.Update(func() { page.State.Count = 4 })
	deadline := time.Now().Add(time.Second)
	for page.renders.Load() < 2 {
		if time.Now().After(deadline) {
			t.Fatal("route component did not redraw after its state update")
		}
		time.Sleep(time.Millisecond)
	}

	NavClose("done")
	if outcome := awaitNavOutcome(t, outcomes); outcome.err != nil || outcome.data != "done" {
		t.Fatalf("NavPush() = %v, %v, want done, nil", outcome.data, outcome.err)
	}
	deadline = time.Now().Add(time.Second)
	for page.unmounts.Load() != 1 {
		if time.Now().After(deadline) {
			t.Fatal("route component did not unmount")
		}
		time.Sleep(time.Millisecond)
	}

	runtime.Quit()
	runtime.Wake()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Render() error = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Render did not stop")
	}
}

func TestNavModalBlocksPointerInput(t *testing.T) {
	runtime := newNavTestRuntime(t)
	var baseClicks, modalClicks int
	base := Box{
		Style:   BoxStyle{Flex: StyleFlexCol, Background: ColorBlue},
		OnClick: func() { baseClicks++ },
		Children: []Element{
			Text{Child: "base"},
		},
	}
	modal := Box{
		Style:   BoxStyle{Width: 5, Height: 1, Background: ColorRed},
		OnClick: func() { modalClicks++ },
		Children: []Element{
			Text{Child: "modal"},
		},
	}
	outcomes := startNavOpen(func() (any, error) { return NavPop(modal, nil) })
	waitNavRoutes(t, runtime, 1)

	beginFrame(Env{Terminal: Size{Width: 20, Height: 5}})
	tree := runtime.nav.view(base)
	endFrame()
	frame := &navTestFrame{width: 20, height: 5}
	painter := element.NewPainter(frame, element.Rect{Width: 20, Height: 5})
	tree.Paint(painter)
	root := element.Node{
		Element:  tree,
		Rect:     element.Rect{Width: 20, Height: 5},
		Ink:      painter.Ink(),
		Children: painter.Nodes(),
	}

	outside := Point{X: 0, Y: 0}
	if root.ClickableAt(outside) {
		t.Fatal("ClickableAt(outside) = true, want false behind the modal")
	}
	if root.ClickAt(outside) {
		t.Fatal("ClickAt(outside) = true, want false behind the modal")
	}
	if baseClicks != 0 {
		t.Fatalf("base clicks = %d, want 0", baseClicks)
	}
	if !root.InputBlockedAt(outside) {
		t.Fatal("InputBlockedAt(outside) = false, want true")
	}
	if _, ok := root.ScrollAt(outside); ok {
		t.Fatal("ScrollAt(outside) = true, want false behind the modal")
	}

	inside := Point{X: 8, Y: 2}
	if !root.ClickAt(inside) {
		t.Fatal("ClickAt(inside) = false, want the modal handler to run")
	}
	if modalClicks != 1 || baseClicks != 0 {
		t.Fatalf("clicks = modal %d, base %d, want modal 1 and base 0", modalClicks, baseClicks)
	}

	NavClose(nil)
	awaitNavOutcome(t, outcomes)
}

type navTestFrame struct {
	width  int
	height int
}

func (f *navTestFrame) Set(x, y int, r rune, st Style) {}

func (f *navTestFrame) Size() Size {
	return Size{Width: f.width, Height: f.height}
}

type firstFrameComponent struct {
	first chan struct{}
	once  sync.Once
}

func newFirstFrameComponent() *firstFrameComponent {
	return &firstFrameComponent{first: make(chan struct{})}
}

func (c *firstFrameComponent) Render() Element {
	c.once.Do(func() { close(c.first) })
	return Text{Child: "home"}
}

func waitFirstFrame(t *testing.T, component *firstFrameComponent) {
	t.Helper()
	select {
	case <-component.first:
	case <-time.After(time.Second):
		t.Fatal("Render did not draw the first frame")
	}
}

func TestRuntimeNavigation(t *testing.T) {
	t.Run("should_navigate_while_render_is_running", func(t *testing.T) {
		runtime, err := New(Options{MaxFPS: 30, In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		root := newFirstFrameComponent()
		done := make(chan error, 1)
		go func() {
			done <- runtime.Render(root)
		}()
		waitFirstFrame(t, root)

		outcomes := startNavOpen(func() (any, error) {
			return NavPush(Text{Child: "details"}, nil)
		})
		waitNavRoutes(t, runtime, 1)
		NavClose("saved")
		if outcome := awaitNavOutcome(t, outcomes); outcome.err != nil || outcome.data != "saved" {
			t.Fatalf("NavPush() = %v, %v, want saved, nil", outcome.data, outcome.err)
		}

		runtime.Quit()
		runtime.Wake()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Render() error = %v, want nil", err)
			}
		case <-time.After(time.Second):
			t.Fatal("Render did not stop")
		}
		if activeRuntime.Load() != nil {
			t.Fatal("activeRuntime is still set after Render returned")
		}
	})

	t.Run("should_close_pending_routes_when_render_ends", func(t *testing.T) {
		runtime, err := New(Options{MaxFPS: 30, In: strings.NewReader(""), Out: io.Discard})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		root := newFirstFrameComponent()
		done := make(chan error, 1)
		go func() {
			done <- runtime.Render(root)
		}()
		waitFirstFrame(t, root)

		outcomes := startNavOpen(func() (any, error) {
			return NavPop(Text{Child: "modal"}, nil)
		})
		waitNavRoutes(t, runtime, 1)
		runtime.Quit()
		runtime.Wake()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Render() error = %v, want nil", err)
			}
		case <-time.After(time.Second):
			t.Fatal("Render did not stop")
		}
		if outcome := awaitNavOutcome(t, outcomes); !errors.Is(outcome.err, ErrNavigatorClosed) {
			t.Fatalf("NavPop() error = %v, want ErrNavigatorClosed", outcome.err)
		}
	})
}

func waitActiveRuntime(t *testing.T, runtime *Runtime) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for activeRuntime.Load() != runtime {
		if time.Now().After(deadline) {
			t.Fatal("Runtime.Render did not become active")
		}
		time.Sleep(time.Millisecond)
	}
}
