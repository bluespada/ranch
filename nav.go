package ranch

import (
	"reflect"
	"sync/atomic"

	"github.com/bluespada/ranch/pkg/element"
)

// Modal describes a modal route. OnClose receives the result passed to Pop.
type Modal struct {
	Content Component
	Payload any
	OnClose func(result any)
}

// NavPayload reports the payload passed when the route currently being built
// was opened by Push or ShowModal. It returns nil outside a route frame and for
// the application base tree.
func NavPayload() any {
	session := ownSession()
	if session == nil {
		return nil
	}
	return session.payloadValue()
}

// Push opens a page route with payload. The route is opaque and stays until Pop
// closes it. Push is non-blocking and safe to call from any goroutine.
func Push(page Component, payload any) {
	if runtime := activeRuntime.Load(); runtime != nil {
		runtime.nav.pushRoute(page, payload, navPage, nil)
	}
}

// Pop closes the top route and passes result to its result hook. It does nothing
// when no route is open and is safe to call from any goroutine.
func Pop(result any) {
	if runtime := activeRuntime.Load(); runtime != nil {
		runtime.nav.closeTop(result)
	}
}

// ShowModal opens a modal route above the current page. OnClose receives the
// result passed to Pop and runs on the render goroutine when the modal closes.
// ShowModal is non-blocking and safe to call from any goroutine.
func ShowModal(modal Modal) {
	if runtime := activeRuntime.Load(); runtime != nil {
		runtime.nav.pushRoute(modal.Content, modal.Payload, navModal, modal.OnClose)
	}
}

// navKind tells an opaque page route from a modal layer.
type navKind uint8

const (
	navPage navKind = iota
	navModal
)

// navRoute is one pushed page or modal on the navigation stack.
type navRoute struct {
	component Component
	payload   any
	kind      navKind
	onClose   func(any)
	mounted   bool
}

// navOpKind selects one deferred route operation.
type navOpKind uint8

const (
	navOpPush navOpKind = iota
	navOpClose
)

// navOp is one route operation queued by Push, Pop, or ShowModal. It runs on
// the render goroutine so the route stack needs no lock.
type navOp struct {
	kind      navOpKind
	component Component
	payload   any
	routeKind navKind
	onClose   func(any)
	result    any
}

// navOpNode is one queued operation. Nodes are recycled through the navigator's
// free list so a steady push and pop does not allocate.
type navOpNode struct {
	op   navOp
	next *navOpNode
}

// pendingClose is one deferred close callback: OnClose receives result and a
// component implementing OnResult receives it too. Storing the receiver and the
// result as fields avoids allocating a closure per pop.
type pendingClose struct {
	onClose   func(any)
	component Component
	result    any
}

// navigator owns the route stack of one render loop. The stack is separate from
// the root application tree: that tree is the base page shown when no pushed
// page covers it.
//
// Push, Pop, and ShowModal may be called from any goroutine: they queue an
// operation on the atomic stack and wake the loop. The render goroutine applies
// queued operations before it reads the stack, and is the only writer of the
// stack after that, so no mutex is used.
type navigator struct {
	runtime        *Runtime
	routes         []navRoute
	pendingUnmount []Component
	pendingClose   []pendingClose
	closed         bool
	// viewRevision counts pushes and pops that change the rendered layer tree.
	viewRevision uint64
	// ops is the MPSC stack of queued operations; the render goroutine swaps it.
	ops atomic.Pointer[navOpNode]
	// free is the recycle list of drained nodes.
	free atomic.Pointer[navOpNode]
}

// revision reports how many route stack changes the navigator has applied. It
// drains queued operations first, so it is only valid on the render goroutine.
func (n *navigator) revision() uint64 {
	if n == nil {
		return 0
	}
	n.applyOps()
	return n.viewRevision
}

// takeNode pops one node from the free list, or allocates when it is empty.
func (n *navigator) takeNode() *navOpNode {
	for {
		head := n.free.Load()
		if head == nil {
			return &navOpNode{}
		}
		if n.free.CompareAndSwap(head, head.next) {
			head.next = nil
			return head
		}
	}
}

// recycleNode returns a drained node to the free list.
func (n *navigator) recycleNode(node *navOpNode) {
	for {
		head := n.free.Load()
		node.next = head
		if n.free.CompareAndSwap(head, node) {
			return
		}
	}
}

// enqueue pushes op onto the atomic stack and wakes the loop. Safe from any
// goroutine.
func (n *navigator) enqueue(op navOp) {
	if n == nil {
		return
	}
	node := n.takeNode()
	node.op = op
	for {
		head := n.ops.Load()
		node.next = head
		if n.ops.CompareAndSwap(head, node) {
			break
		}
	}
	n.wakeFrame()
}

// dropOps clears the queued operations, recycling their nodes.
func (n *navigator) dropOps() {
	head := n.ops.Swap(nil)
	for node := head; node != nil; {
		next := node.next
		node.next = nil
		n.recycleNode(node)
		node = next
	}
}

// applyOps drains the queued operations in FIFO order and applies them to the
// route stack. Render goroutine only.
func (n *navigator) applyOps() {
	head := n.ops.Swap(nil)
	if head == nil {
		return
	}
	// The stack is LIFO; reverse it in place so push and pop apply in call
	// order.
	var reversed *navOpNode
	for node := head; node != nil; {
		next := node.next
		node.next = reversed
		reversed = node
		node = next
	}
	for node := reversed; node != nil; {
		next := node.next
		n.applyOp(&node.op)
		node.next = nil
		n.recycleNode(node)
		node = next
	}
}

// applyOp applies one queued operation to the route stack. Render goroutine
// only.
func (n *navigator) applyOp(op *navOp) {
	switch op.kind {
	case navOpPush:
		if n.closed || isNilComponent(op.component) {
			return
		}
		n.routes = append(n.routes, navRoute{
			component: op.component,
			payload:   op.payload,
			kind:      op.routeKind,
			onClose:   op.onClose,
		})
		n.viewRevision++
	case navOpClose:
		n.popLocked(op.result)
	}
}

// popLocked removes the top route and queues its result callback. The caller
// is the render goroutine.
func (n *navigator) popLocked(result any) {
	if len(n.routes) == 0 {
		return
	}
	last := len(n.routes) - 1
	route := n.routes[last]
	// Drop the references in the backing slot before shrinking the slice, so a
	// closed route and its component do not stay reachable until the next push.
	n.routes[last] = navRoute{}
	n.routes = n.routes[:last]
	n.viewRevision++
	if route.component != nil && route.mounted {
		n.pendingUnmount = append(n.pendingUnmount, route.component)
	}
	if route.onClose != nil {
		n.pendingClose = append(n.pendingClose, pendingClose{onClose: route.onClose, result: result})
	}
	if _, ok := route.component.(interface{ OnResult(any) }); ok {
		n.pendingClose = append(n.pendingClose, pendingClose{component: route.component, result: result})
	}
}

// runCloseCallbacks invokes every deferred close callback.
func runCloseCallbacks(callbacks []pendingClose) {
	for _, callback := range callbacks {
		if callback.onClose != nil {
			callback.onClose(callback.result)
		}
		if publisher, ok := callback.component.(interface{ OnResult(any) }); ok {
			publisher.OnResult(callback.result)
		}
	}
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
	n.dropOps()
	stale := n.routes
	pending := n.pendingUnmount
	closeCallbacks := n.pendingClose
	n.routes = nil
	n.pendingUnmount = nil
	n.pendingClose = nil
	n.closed = false
	n.viewRevision++
	var unmount []Component
	for _, route := range stale {
		if route.mounted && route.component != nil {
			unmount = append(unmount, route.component)
		}
	}
	unmount = append(unmount, pending...)
	runCloseCallbacks(closeCallbacks)
	for _, component := range unmount {
		unmountRouteComponent(component)
	}
}

// shutdown closes the stack when the render loop ends. Route components still
// mounted get their OnUnmount call.
func (n *navigator) shutdown() {
	if n == nil {
		return
	}
	n.dropOps()
	if n.closed {
		return
	}
	n.closed = true
	routes := n.routes
	pending := n.pendingUnmount
	closeCallbacks := n.pendingClose
	n.routes = nil
	n.pendingUnmount = nil
	n.pendingClose = nil
	n.viewRevision++
	var unmount []Component
	for _, route := range routes {
		if route.mounted && route.component != nil {
			unmount = append(unmount, route.component)
		}
	}
	unmount = append(unmount, pending...)
	runCloseCallbacks(closeCallbacks)
	for _, component := range unmount {
		unmountRouteComponent(component)
	}
}

// pushRoute queues a route for the next frame. Nil content opens no route.
func (n *navigator) pushRoute(component Component, payload any, kind navKind, onClose func(any)) {
	if n == nil || isNilComponent(component) {
		return
	}
	n.enqueue(navOp{kind: navOpPush, component: component, payload: payload, routeKind: kind, onClose: onClose})
}

// isNilComponent reports whether a component is nil, including a typed nil.
func isNilComponent(component Component) bool {
	if component == nil {
		return true
	}
	value := reflect.ValueOf(component)
	return value.Kind() == reflect.Pointer && value.IsNil()
}

// closeTop queues a pop of the top route for the render goroutine. Safe from
// any goroutine.
func (n *navigator) closeTop(result any) {
	if n == nil {
		return
	}
	n.enqueue(navOp{kind: navOpClose, result: result})
}

// prepare runs the lifecycle of route components before a frame is built.
func (n *navigator) prepare() {
	if n == nil {
		return
	}
	n.applyOps()
	unmount := n.pendingUnmount
	n.pendingUnmount = nil
	closeCallbacks := n.pendingClose
	n.pendingClose = nil
	var mounts []Component
	for i := range n.routes {
		route := &n.routes[i]
		if route.component == nil {
			continue
		}
		if !route.mounted {
			route.mounted = true
			mounts = append(mounts, route.component)
		}
	}
	for _, component := range unmount {
		unmountRouteComponent(component)
	}
	runCloseCallbacks(closeCallbacks)
	for _, component := range mounts {
		mountRouteComponent(component)
	}
}

// mountPending calls OnMount for route components that have not mounted yet.
// prepare runs it before the frame decision, and view runs it again so a route
// pushed between prepare and draw still mounts before its first Render.
func (n *navigator) mountPending() {
	if n == nil {
		return
	}
	n.applyOps()
	var mounts []Component
	for i := range n.routes {
		route := &n.routes[i]
		if route.component != nil && !route.mounted {
			route.mounted = true
			mounts = append(mounts, route.component)
		}
	}
	for _, component := range mounts {
		mountRouteComponent(component)
	}
}

// keyRoutes returns the active route components from the top down to the base.
func (n *navigator) keyRoutes() []Component {
	if n == nil {
		return nil
	}
	n.applyOps()
	components := make([]Component, 0, len(n.routes))
	for i := len(n.routes) - 1; i >= 0; i-- {
		if component := n.routes[i].component; component != nil {
			components = append(components, component)
		}
	}
	return components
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
	component Component
	payload   any
	modal     bool
}

// snapshot copies the current route stack in bottom-to-top order.
func (n *navigator) snapshot() []navEntry {
	if n == nil {
		return nil
	}
	n.applyOps()
	entries := make([]navEntry, len(n.routes))
	for i, route := range n.routes {
		entries[i] = navEntry{
			component: route.component,
			payload:   route.payload,
			modal:     route.kind == navModal,
		}
	}
	return entries
}

// view builds the frame tree from the base tree and the route stack. The top
// page is opaque; modals above it block input.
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
	return renderComponent(entry.component, entry.payload)
}

// renderComponent calls one route Component's Render inside the current frame
// session, with the route payload available to NavPayload.
func renderComponent(component Component, payload any) Element {
	if session := ownSession(); session != nil {
		previous := session.setPayload(payload)
		defer func() {
			session.setPayload(previous)
		}()
	}
	tree := component.Render()
	if tree == nil {
		return Box{}
	}
	return tree
}

// buildRoute resolves an Element outside a route so hooks still see its frame.
func buildRoute(content Element, payload any) Element {
	if session := ownSession(); session != nil && payload != nil {
		previous := session.setPayload(payload)
		defer func() {
			session.setPayload(previous)
		}()
	}
	return content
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
	visible := size
	if terminal := p.Env().Terminal; terminal.Width > 0 && terminal.Height > 0 {
		visible.Width = min(visible.Width, terminal.Width)
		visible.Height = min(visible.Height, terminal.Height)
	}
	visibleX := size.Width - visible.Width
	visibleY := size.Height - visible.Height
	width := min(max(childSize.Width, 0), visible.Width)
	height := min(max(childSize.Height, 0), visible.Height)
	if width <= 0 || height <= 0 {
		return
	}
	p.Child(m.child, element.Rect{
		X:      visibleX + (visible.Width-width)/2,
		Y:      visibleY + (visible.Height-height)/2,
		Width:  width,
		Height: height,
	})
}
