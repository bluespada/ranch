package ranch

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

type navTestPage struct {
	label    string
	mounts   int
	unmounts int
	results  []any
	keys     []Key
}

func (p *navTestPage) Render() Element {
	payload, _ := NavPayload().(string)
	return Text{Child: fmt.Sprintf("%s/%s", p.label, payload)}
}

func (p *navTestPage) OnMount()   { p.mounts++ }
func (p *navTestPage) OnUnmount() { p.unmounts++ }
func (p *navTestPage) OnResult(result any) {
	p.results = append(p.results, result)
}
func (p *navTestPage) OnKey(key Key) bool {
	p.keys = append(p.keys, key)
	return true
}

type navRoot struct{ keys []Key }

func (r *navRoot) Render() Element { return Text{Child: "root"} }
func (r *navRoot) OnKey(key Key) bool {
	r.keys = append(r.keys, key)
	return false
}

func newNavRuntime(t *testing.T, root Component) *Runtime {
	t.Helper()
	runtime, err := New(Options{In: strings.NewReader(""), Out: io.Discard})
	if err != nil {
		t.Fatalf("New() error = %v, want nil", err)
	}
	runtime.rootKey = root
	runtime.nav.begin()
	t.Cleanup(func() { runtime.nav.shutdown() })
	return runtime
}

func TestNavPushPopPayload(t *testing.T) {
	t.Run("push then pop delivers the result to OnResult", func(t *testing.T) {
		runtime := newNavRuntime(t, &navRoot{})
		page := &navTestPage{label: "page"}
		runtime.nav.pushRoute(page, "payload-1", navPage, nil)

		entries := runtime.nav.snapshot()
		if len(entries) != 1 || entries[0].modal {
			t.Fatalf("entries = %+v, want one page route", entries)
		}
		if entries[0].payload != "payload-1" {
			t.Fatalf("payload = %v, want payload-1", entries[0].payload)
		}

		runtime.nav.prepare()
		if page.mounts != 1 {
			t.Fatalf("mounts = %d, want 1 after prepare", page.mounts)
		}

		beginFrame(Env{})
		tree := runtime.nav.view(Text{Child: "base"})
		endFrame()
		text, ok := tree.(Text)
		if !ok || text.Child != "page/payload-1" {
			t.Fatalf("view() = %T %#v, want page text with payload", tree, tree)
		}

		runtime.nav.closeTop("saved")
		if len(runtime.nav.snapshot()) != 0 {
			t.Fatal("route still open after closeTop")
		}
		runtime.nav.prepare()
		if len(page.results) != 1 || page.results[0] != "saved" {
			t.Fatalf("results = %v, want [saved]", page.results)
		}
		if page.unmounts != 1 {
			t.Fatalf("unmounts = %d, want 1", page.unmounts)
		}
	})

	t.Run("stacked pages pop one at a time", func(t *testing.T) {
		runtime := newNavRuntime(t, &navRoot{})
		first := &navTestPage{label: "first"}
		second := &navTestPage{label: "second"}
		runtime.nav.pushRoute(first, nil, navPage, nil)
		runtime.nav.pushRoute(second, nil, navPage, nil)
		runtime.nav.prepare()

		beginFrame(Env{})
		tree := runtime.nav.view(Text{Child: "base"})
		endFrame()
		if text, ok := tree.(Text); !ok || text.Child != "second/" {
			t.Fatalf("top view = %T %#v, want second", tree, tree)
		}

		runtime.nav.closeTop("b")
		runtime.nav.prepare()
		beginFrame(Env{})
		tree = runtime.nav.view(Text{Child: "base"})
		endFrame()
		if text, ok := tree.(Text); !ok || text.Child != "first/" {
			t.Fatalf("restored view = %T %#v, want first", tree, tree)
		}
		if len(second.results) != 1 || second.results[0] != "b" {
			t.Fatalf("second results = %v, want [b]", second.results)
		}
	})

	t.Run("pop with no route is a no-op", func(t *testing.T) {
		runtime := newNavRuntime(t, &navRoot{})
		runtime.nav.closeTop("x") // must not panic
		if len(runtime.nav.snapshot()) != 0 {
			t.Fatal("routes appeared after a no-op pop")
		}
	})

	t.Run("pushing nil opens no route", func(t *testing.T) {
		runtime := newNavRuntime(t, &navRoot{})
		runtime.nav.pushRoute(nil, nil, navPage, nil)
		if len(runtime.nav.snapshot()) != 0 {
			t.Fatal("nil push opened a route")
		}
	})

	t.Run("NavPayload is nil for the base tree", func(t *testing.T) {
		runtime := newNavRuntime(t, &navRoot{})
		beginFrame(Env{})
		tree := runtime.nav.view(Text{Child: fmt.Sprint(NavPayload())})
		endFrame()
		if text, ok := tree.(Text); !ok || text.Child != "<nil>" {
			t.Fatalf("base view = %T %#v, want nil payload text", tree, tree)
		}
	})
}

func TestNavModal(t *testing.T) {
	t.Run("modal paints over the base and reports OnClose", func(t *testing.T) {
		runtime := newNavRuntime(t, &navRoot{})
		base := &Text{Child: "base"}
		modal := &navTestPage{label: "modal"}
		var closed []any
		runtime.nav.pushRoute(modal, "mp", navModal, func(result any) { closed = append(closed, result) })

		entries := runtime.nav.snapshot()
		if len(entries) != 1 || !entries[0].modal {
			t.Fatalf("entries = %+v, want one modal route", entries)
		}

		beginFrame(Env{})
		tree := runtime.nav.view(base)
		endFrame()
		layers, ok := tree.(navLayers)
		if !ok || len(layers.layers) != 2 {
			t.Fatalf("view() = %T, want two layers (base + modal)", tree)
		}

		runtime.nav.closeTop("closed-data")
		runtime.nav.prepare()
		if len(closed) != 1 || closed[0] != "closed-data" {
			t.Fatalf("OnClose received %v, want [closed-data]", closed)
		}
		if len(modal.results) != 1 || modal.results[0] != "closed-data" {
			t.Fatalf("modal OnResult = %v, want [closed-data]", modal.results)
		}

		beginFrame(Env{})
		tree = runtime.nav.view(base)
		endFrame()
		if tree != base {
			t.Fatalf("view after close = %#v, want the base tree", tree)
		}
	})

	t.Run("a pushed page hides modals below it", func(t *testing.T) {
		runtime := newNavRuntime(t, &navRoot{})
		base := &Text{Child: "base"}
		runtime.nav.pushRoute(&navTestPage{label: "modal"}, nil, navModal, nil)
		runtime.nav.pushRoute(&navTestPage{label: "page"}, nil, navPage, nil)

		beginFrame(Env{})
		tree := runtime.nav.view(base)
		endFrame()
		if text, ok := tree.(Text); !ok || text.Child != "page/" {
			t.Fatalf("view = %T %#v, want the opaque page", tree, tree)
		}

		runtime.nav.closeTop(nil) // pop the page
		runtime.nav.prepare()
		beginFrame(Env{})
		tree = runtime.nav.view(base)
		endFrame()
		if layers, ok := tree.(navLayers); !ok || len(layers.layers) != 2 {
			t.Fatalf("view after page pop = %T, want base + modal layers", tree)
		}
	})
}

func TestKeyRoutingPrecedence(t *testing.T) {
	key := Key{Code: KeyA, Kind: KeyPress}

	t.Run("route handler wins over the root", func(t *testing.T) {
		root := &navRoot{}
		runtime := newNavRuntime(t, root)
		page := &navTestPage{label: "page"}
		runtime.nav.pushRoute(page, nil, navPage, nil)

		if !runtime.keyPress(key) {
			t.Fatal("keyPress = false, want the route handler to claim it")
		}
		if len(page.keys) != 1 {
			t.Fatalf("route keys = %v, want one entry", page.keys)
		}
		if len(root.keys) != 0 {
			t.Fatalf("root keys = %v, want none; route must win", root.keys)
		}
	})

	t.Run("unhandled keys fall through to the root", func(t *testing.T) {
		root := &navRoot{}
		runtime := newNavRuntime(t, root)
		// A page without OnKey: use a plain component.
		runtime.nav.pushRoute(staticComponent{tree: Text{Child: "x"}}, nil, navPage, nil)

		runtime.keyPress(key)
		if len(root.keys) != 1 {
			t.Fatalf("root keys = %v, want one fallthrough entry", root.keys)
		}
	})

	t.Run("modal handler is tried before the page below it", func(t *testing.T) {
		root := &navRoot{}
		runtime := newNavRuntime(t, root)
		page := &navTestPage{label: "page"}
		modal := &navTestPage{label: "modal"}
		runtime.nav.pushRoute(page, nil, navPage, nil)
		runtime.nav.pushRoute(modal, nil, navModal, nil)

		if !runtime.keyPress(key) {
			t.Fatal("keyPress = false, want the modal to claim it")
		}
		if len(modal.keys) != 1 {
			t.Fatalf("modal keys = %v, want one", modal.keys)
		}
		if len(page.keys) != 0 {
			t.Fatalf("page keys = %v, want none below the modal", page.keys)
		}
	})

	t.Run("no handler anywhere reports false", func(t *testing.T) {
		runtime := newNavRuntime(t, staticComponent{tree: Text{Child: "x"}})
		if runtime.keyPress(key) {
			t.Fatal("keyPress = true, want false with no handlers")
		}
	})
}

func TestPublicNavParensNoRuntime(t *testing.T) {
	previous := activeRuntime.Load()
	activeRuntime.Store(nil)
	defer activeRuntime.Store(previous)

	// All three are safe no-ops with no running loop.
	Push(&navTestPage{label: "x"}, nil)
	ShowModal(Modal{Content: &navTestPage{label: "m"}})
	Pop(nil)
	Quit()
}
