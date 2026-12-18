package ranch

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/bluespada/ranch/pkg/element"
)

// Page is an element whose tree is built on every frame by Build. Pass a Page
// to NavPush, NavPop, or NavPushAndRemove when an Element route needs to read
// application state or the payload it was opened with. For a route with its own
// state and lifecycle, pass a Component instead:
//
//	ranch.NavPush(ranch.Page{Build: func() ranch.Element {
//		name, _ := ranch.NavPayload().(string)
//		return ranch.Text{Child: "hello " + name}
//	}}, "reader")
//
// The navigator calls Build once per frame while Render is active, so UseState,
// UseStore, and the other frame hooks inside Build record their reads for frame
// skipping. A static Element route is drawn as given; use a Page when the
// route needs to change with the application.
//
// Page also implements Element directly. Used outside a route, Build runs from
// Measure and Paint without frame tracking.
type Page struct {
	// Build returns the route tree for the next frame.
	Build func() Element
}

// Measure implements Element.
func (p Page) Measure(c Constraints) Size {
	if p.Build == nil {
		return Size{}
	}
	tree := p.Build()
	if tree == nil {
		return Size{}
	}
	return tree.Measure(c)
}

// Paint implements Element.
func (p Page) Paint(painter *Painter) {
	if p.Build == nil {
		return
	}
	tree := p.Build()
	if tree == nil {
		return
	}
	tree.Paint(painter)
}

// NavPayload reports the payload passed when the route currently being built
// was opened by NavPush, NavPop, or NavPushAndRemove. It returns nil outside a
// route frame and for the application base tree.
func NavPayload() any {
	if frameSession == nil {
		return nil
	}
	return frameSession.payload
}

// NavPush opens a page route showing content and waits until the route closes.
// It returns the data passed to NavClose, or an error when the route could not
// open or was removed before it closed.
//
// NavPush blocks the calling goroutine until the page closes. The render loop
// keeps drawing while it waits, so call it from its own goroutine when the push
// starts inside an element handler, a key handler, or Render:
//
//	go func() {
//		data, err := ranch.NavPush(NewSimplePage(), nil)
//		...
//	}()
//
// content may be a Component, an Element, or a func() Element, matching what
// Runtime.Render accepts. A Component route keeps its own state and lifecycle:
// the navigator renders it every frame, binds the states registered with its
// StateSet, applies its queued updates before each frame, and calls OnMount and
// OnUnmount as the route enters and leaves the stack. A Component is the usual
// choice for a page; an Element or Page is a static tree or a builder.
//
// payload is available to the route through NavPayload.
//
// A page is opaque: it replaces the page underneath until it closes. To keep
// the current page visible behind the new route, use NavPop.
func NavPush(content any, payload any) (any, error) {
	return activeNavigation(func(n *navigator) (any, error) {
		return n.open(content, payload, navPage, false)
	})
}

// NavPop opens a modal route showing content above the current page and waits
// until the route closes. It returns the data passed to NavClose, or an error
// when the route could not open or was removed before it closed.
//
// The Pop name marks this as the popup opener: the call pushes a modal layer
// instead of removing the current route. Use NavClose to close the modal and
// resolve this call with its data.
//
// The modal is centered over the page behind it and blocks pointer input,
// selection, scrolling, resizing, and keyboard focus from reaching the page
// underneath. The page behind stays visible around the modal. content accepts
// the same Component, Element, and func() Element forms as NavPush.
//
// Like NavPush, NavPop blocks until the route closes. Call it from a goroutine
// when starting it from an input handler or Render. payload is available to the
// route through NavPayload.
func NavPop(content any, payload any) (any, error) {
	return activeNavigation(func(n *navigator) (any, error) {
		return n.open(content, payload, navModal, false)
	})
}

// NavPushAndRemove opens a page route and removes every page and modal already
// on the navigation stack below it. Routes removed this way return
// ErrRouteRemoved from their NavPush, NavPop, or NavPushAndRemove call. The
// root application tree stays underneath and is shown again when the new page
// closes.
//
// Like the other openers, NavPushAndRemove blocks until the new page closes and
// returns the data passed to NavClose. content accepts the same Component,
// Element, and func() Element forms as NavPush. Call it from a goroutine when
// starting it from an input handler or Render.
func NavPushAndRemove(content any, payload any) (any, error) {
	return activeNavigation(func(n *navigator) (any, error) {
		return n.open(content, payload, navPage, true)
	})
}

// NavClose closes the top modal or page and resolves the NavPush, NavPop, or
// NavPushAndRemove call that opened it with data. It does nothing when no route
// is open; the root application is not a route and cannot be closed this way.
//
// NavClose is safe to call from any goroutine, including an element click
// handler or a key handler.
func NavClose(data any) {
	runtime := activeRuntime.Load()
	if runtime == nil || runtime.nav == nil {
		return
	}
	runtime.nav.closeTop(data)
}

// activeNavigation runs action on the navigator of the running runtime.
func activeNavigation(action func(*navigator) (any, error)) (any, error) {
	runtime := activeRuntime.Load()
	if runtime == nil || runtime.nav == nil {
		return nil, ErrNoNavigator
	}
	return action(runtime.nav)
}

// navKind tells an opaque page route from a modal layer.
type navKind uint8

const (
	navPage navKind = iota
	navModal
)

// navResult is the value one route opener waits for.
type navResult struct {
	data any
	err  error
}

// navRoute is one pushed page or modal on the navigation stack.
type navRoute struct {
	element   Element
	component Component
	payload   any
	kind      navKind
	done      chan navResult
	once      sync.Once
	appliers  []func()
	mounted   bool
}

// complete delivers the result of the route once.
func (r *navRoute) complete(data any, err error) {
	r.once.Do(func() {
		r.done <- navResult{data: data, err: err}
	})
}

// navigator owns the route stack of one render loop. The stack is separate from
// the root application tree: that tree is the base page shown when no pushed
// page covers it.
type navigator struct {
	mutex          sync.Mutex
	runtime        *Runtime
	routes         []*navRoute
	pendingUnmount []Component
	closed         bool
	// viewRevision counts pushes and pops that change the rendered layer tree.
	viewRevision uint64
}

// revision reports how many route stack changes the navigator has seen.
func (n *navigator) revision() uint64 {
	if n == nil {
		return 0
	}
	n.mutex.Lock()
	defer n.mutex.Unlock()
	return n.viewRevision
}

// newNavigator returns an empty navigator for runtime.
func newNavigator(runtime *Runtime) *navigator {
	return &navigator{runtime: runtime}
}

// wakeFrame asks the render loop to draw the stack change.
func (n *navigator) wakeFrame() {
	if n != nil && n.runtime != nil {
		n.runtime.Wake()
	}
}

// begin prepares the stack for a new render loop and settles anything left
// behind from a previous one.
func (n *navigator) begin() {
	if n == nil {
		return
	}
	n.mutex.Lock()
	stale := n.routes
	pending := n.pendingUnmount
	n.routes = nil
	n.pendingUnmount = nil
	n.closed = false
	n.viewRevision++
	var unmount []Component
	for _, route := range stale {
		if route.mounted && route.component != nil {
			unmount = append(unmount, route.component)
		}
	}
	unmount = append(unmount, pending...)
	n.mutex.Unlock()
	for _, component := range unmount {
		unmountRouteComponent(component)
	}
	for _, route := range stale {
		route.complete(nil, ErrNavigatorClosed)
	}
}

// shutdown closes the stack when the render loop ends and unblocks every caller
// still waiting for a route result. Route components still mounted get their
// OnUnmount call.
func (n *navigator) shutdown(cause error) {
	if n == nil {
		return
	}
	n.mutex.Lock()
	if n.closed {
		n.mutex.Unlock()
		return
	}
	n.closed = true
	routes := n.routes
	pending := n.pendingUnmount
	n.routes = nil
	n.pendingUnmount = nil
	n.viewRevision++
	var unmount []Component
	for _, route := range routes {
		if route.mounted && route.component != nil {
			unmount = append(unmount, route.component)
		}
	}
	unmount = append(unmount, pending...)
	n.mutex.Unlock()
	for _, route := range routes {
		route.complete(nil, cause)
	}
	for _, component := range unmount {
		unmountRouteComponent(component)
	}
}

// open pushes a route and waits until it closes.
func (n *navigator) open(content any, payload any, kind navKind, removeBelow bool) (any, error) {
	if isNilRoute(content) {
		return nil, ErrNilRoute
	}
	route := &navRoute{
		payload: payload,
		kind:    kind,
		done:    make(chan navResult, 1),
	}
	switch value := content.(type) {
	case Component:
		route.component = value
	case func() Element:
		route.component = componentFunc(value)
	case Element:
		route.element = value
	default:
		return nil, fmt.Errorf("%w %T", ErrRouteType, content)
	}
	if route.component != nil && n.runtime != nil {
		route.appliers = n.runtime.bindRouteComponent(route.component)
	}
	if err := n.push(route, removeBelow); err != nil {
		return nil, err
	}
	result := <-route.done
	return result.data, result.err
}

// push appends route to the stack, clearing the routes below it when
// removeBelow is true.
func (n *navigator) push(route *navRoute, removeBelow bool) error {
	n.mutex.Lock()
	if n.closed {
		n.mutex.Unlock()
		return ErrNavigatorClosed
	}
	var removed []*navRoute
	if removeBelow {
		removed = n.routes
		n.routes = []*navRoute{route}
		for _, old := range removed {
			if old.component != nil && old.mounted {
				n.pendingUnmount = append(n.pendingUnmount, old.component)
			}
		}
	} else {
		n.routes = append(n.routes, route)
	}
	n.viewRevision++
	n.mutex.Unlock()
	for _, old := range removed {
		old.complete(nil, ErrRouteRemoved)
	}
	n.wakeFrame()
	return nil
}

// closeTop removes the top route and resolves its opener with data.
func (n *navigator) closeTop(data any) {
	if n == nil {
		return
	}
	n.mutex.Lock()
	if len(n.routes) == 0 {
		n.mutex.Unlock()
		return
	}
	last := len(n.routes) - 1
	route := n.routes[last]
	// Drop the reference in the backing array before shrinking the slice, so a
	// closed route and its component do not stay reachable until the next push.
	n.routes[last] = nil
	n.routes = n.routes[:last]
	n.viewRevision++
	if route.component != nil && route.mounted {
		n.pendingUnmount = append(n.pendingUnmount, route.component)
	}
	n.mutex.Unlock()
	route.complete(data, nil)
	n.wakeFrame()
}

// prepare runs the lifecycle of route components and applies their queued state
// updates on the render goroutine before a frame is built.
func (n *navigator) prepare() {
	if n == nil {
		return
	}
	n.mutex.Lock()
	unmount := n.pendingUnmount
	n.pendingUnmount = nil
	var mounts []Component
	var appliers []func()
	for _, route := range n.routes {
		if route.component == nil {
			continue
		}
		if !route.mounted {
			route.mounted = true
			mounts = append(mounts, route.component)
		}
		appliers = append(appliers, route.appliers...)
	}
	n.mutex.Unlock()
	for _, component := range unmount {
		unmountRouteComponent(component)
	}
	for _, component := range mounts {
		mountRouteComponent(component)
	}
	for _, apply := range appliers {
		apply()
	}
}

// mountPending calls OnMount for route components that have not mounted yet.
// prepare runs it before the frame decision, and view runs it again so a route
// pushed between prepare and draw still mounts before its first Render.
func (n *navigator) mountPending() {
	if n == nil {
		return
	}
	n.mutex.Lock()
	var mounts []Component
	for _, route := range n.routes {
		if route.component != nil && !route.mounted {
			route.mounted = true
			mounts = append(mounts, route.component)
		}
	}
	n.mutex.Unlock()
	for _, component := range mounts {
		mountRouteComponent(component)
	}
}

// mountRouteComponent calls OnMount on a route component that implements
// Mounted.
func mountRouteComponent(component Component) {
	if mounted, ok := component.(Mounted); ok {
		mounted.OnMount()
	}
}

// unmountRouteComponent calls OnUnmount on a route component that implements
// Unmounted.
func unmountRouteComponent(component Component) {
	if unmounted, ok := component.(Unmounted); ok {
		unmounted.OnUnmount()
	}
}

// navEntry is one route copied for a frame so rendering does not hold the stack
// lock while route builders run.
type navEntry struct {
	element   Element
	component Component
	payload   any
	modal     bool
}

// snapshot copies the current route stack in bottom-to-top order.
func (n *navigator) snapshot() []navEntry {
	if n == nil {
		return nil
	}
	n.mutex.Lock()
	defer n.mutex.Unlock()
	entries := make([]navEntry, len(n.routes))
	for i, route := range n.routes {
		entries[i] = navEntry{
			element:   route.element,
			component: route.component,
			payload:   route.payload,
			modal:     route.kind == navModal,
		}
	}
	return entries
}

// view builds the tree for one frame from the base tree and the route stack.
// The topmost page is opaque and hides everything below it; every modal above
// that page is painted as a blocking layer over it. With no pushed page the
// base tree is the page and every route is a modal over it.
func (n *navigator) view(base Element) Element {
	n.mountPending()
	entries := n.snapshot()
	page := -1
	for i := len(entries) - 1; i >= 0; i-- {
		if !entries[i].modal {
			page = i
			break
		}
	}
	var layers []Element
	if page >= 0 {
		layers = append(layers, routeTree(entries[page]))
		for _, entry := range entries[page+1:] {
			layers = append(layers, modalLayer{child: routeTree(entry)})
		}
	} else {
		if base != nil {
			layers = append(layers, buildRoute(base, nil))
		}
		for _, entry := range entries {
			layers = append(layers, modalLayer{child: routeTree(entry)})
		}
	}
	switch len(layers) {
	case 0:
		return nil
	case 1:
		return layers[0]
	default:
		return navLayers{layers: layers}
	}
}

// routeTree renders one route entry for the current frame.
func routeTree(entry navEntry) Element {
	if entry.component != nil {
		return renderComponent(entry.component, entry.payload)
	}
	return buildRoute(entry.element, entry.payload)
}

// renderComponent calls one route Component's Render inside the current frame
// session, with the route payload available to NavPayload.
func renderComponent(component Component, payload any) Element {
	if frameSession != nil {
		previous := frameSession.payload
		frameSession.payload = payload
		defer func() {
			frameSession.payload = previous
		}()
	}
	tree := component.Render()
	if tree == nil {
		return Box{}
	}
	return tree
}

// buildRoute resolves a Page route while the current frame session is active,
// so its hooks record reads and NavPayload sees the route payload.
func buildRoute(content Element, payload any) Element {
	var build func() Element
	switch page := content.(type) {
	case Page:
		build = page.Build
	case *Page:
		if page != nil {
			build = page.Build
		}
	}
	if build == nil {
		return content
	}
	if frameSession != nil {
		previous := frameSession.payload
		frameSession.payload = payload
		defer func() {
			frameSession.payload = previous
		}()
	}
	tree := build()
	if tree == nil {
		return Box{}
	}
	return tree
}

// isNilRoute reports whether content is nil or a Page without a builder.
func isNilRoute(content any) bool {
	if content == nil {
		return true
	}
	switch page := content.(type) {
	case Page:
		return page.Build == nil
	case *Page:
		return page == nil || page.Build == nil
	}
	value := reflect.ValueOf(content)
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Func, reflect.Map, reflect.Slice:
		return value.IsNil()
	}
	return false
}

// navLayers paints its layers on top of each other in the same rect, in order.
type navLayers struct {
	layers []Element
}

// Measure implements Element.
func (l navLayers) Measure(c element.Constraints) element.Size {
	var size element.Size
	for _, layer := range l.layers {
		if layer == nil {
			continue
		}
		layerSize := layer.Measure(c)
		size.Width = max(size.Width, layerSize.Width)
		size.Height = max(size.Height, layerSize.Height)
	}
	if c.MaxWidth > 0 {
		size.Width = min(size.Width, c.MaxWidth)
	}
	if c.MaxHeight > 0 {
		size.Height = min(size.Height, c.MaxHeight)
	}
	return size
}

// Paint implements Element.
func (l navLayers) Paint(p *element.Painter) {
	size := p.Size()
	rect := element.Rect{Width: size.Width, Height: size.Height}
	for _, layer := range l.layers {
		if layer == nil {
			continue
		}
		p.Child(layer, rect)
	}
}

// modalLayer centers one modal route over the page and blocks input from
// reaching the layers painted before it.
type modalLayer struct {
	child Element
}

// BlocksInput implements element.InputBlocker.
func (m modalLayer) BlocksInput() bool {
	return true
}

// Measure implements Element.
func (m modalLayer) Measure(c element.Constraints) element.Size {
	if m.child == nil {
		return element.Size{}
	}
	return m.child.Measure(c)
}

// Paint implements Element.
func (m modalLayer) Paint(p *element.Painter) {
	size := p.Size()
	if m.child == nil || size.Width <= 0 || size.Height <= 0 {
		return
	}
	constraints := element.Constraints{
		MaxWidth:  size.Width,
		MaxHeight: size.Height,
		Env:       p.Env(),
	}
	childSize := m.child.Measure(constraints)
	width := min(max(childSize.Width, 0), size.Width)
	height := min(max(childSize.Height, 0), size.Height)
	if width <= 0 || height <= 0 {
		return
	}
	p.Child(m.child, element.Rect{
		X:      (size.Width - width) / 2,
		Y:      (size.Height - height) / 2,
		Width:  width,
		Height: height,
	})
}
