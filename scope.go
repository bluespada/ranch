package ranch

import (
	"reflect"
	"slices"

	"github.com/bluespada/ranch/internal/engine"
	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

// ScopeProps is the optional props argument of NewScope. Equal props leave a
// scope clean when its parent rebuilds; changed props dirty only that scope.
// Key reuses the scope pointer across keyed-list rebuilds.
type ScopeProps struct {
	Key   string
	Value any
}

// ScopeBuild builds one scope's element tree.
type ScopeBuild func() Element

// Scope is one cached subtree of a ranch frame. The runtime owns its graph and
// schedules rebuilds; the application keeps the pointer returned by NewScope so
// a keyed list or a nested component can reuse it across frames.
type Scope struct {
	owner *Runtime
	build ScopeBuild
	props ScopeProps

	parent   *Scope
	children []*Scope
	keyed    map[string]*Scope

	dirty        bool
	built        bool
	built2       bool
	removed      bool
	implicit     bool
	measure      element.Size
	measureValid bool
	constraints  element.Constraints
	tree         Element
	deps         *depIndex
	rect         element.Rect
	cells        []renderer.Cell
	marks        []string
	effects      scopeEffects
	payload      any
}

type scopeEffects struct {
	images  []imageUse
	animate bool
	motions []*MotionValue
}

type imageUse struct {
	id       uint32
	sequence string
}

// NewScope returns a stable scope. Keep the pointer and return it from Render
// or from a parent scope callback.
func NewScope(build ScopeBuild, props ...ScopeProps) *Scope {
	var p ScopeProps
	if len(props) > 0 {
		p = props[0]
	}
	return &Scope{build: build, props: p, dirty: true}
}

// NewScope creates a scope owned by r.
func (r *Runtime) NewScope(build ScopeBuild, props ...ScopeProps) *Scope {
	s := NewScope(build, props...)
	if r != nil {
		s.owner = r
	}
	return s
}

// NewScope creates a child scope owned by s.
func (s *Scope) NewScope(build ScopeBuild, props ...ScopeProps) *Scope {
	child := NewScope(build, props...)
	if s != nil {
		child.owner = s.owner
		child.parent = s
		s.children = append(s.children, child)
	}
	return child
}

// ChildScope reuses or creates a keyed child scope. A stable key keeps the same
// pointer across reorders; keys that disappear stop waking and damaging.
func (s *Scope) ChildScope(key string, build ScopeBuild, props ...ScopeProps) *Scope {
	if s == nil {
		return nil
	}
	if s.keyed == nil {
		s.keyed = make(map[string]*Scope)
	}
	child := s.keyed[key]
	if child == nil {
		child = &Scope{owner: s.owner, parent: s, build: build, dirty: true}
		s.keyed[key] = child
		s.children = append(s.children, child)
	} else {
		child.build = build
		if !slices.Contains(s.children, child) {
			s.children = append(s.children, child)
		}
	}
	var p ScopeProps
	if len(props) > 0 {
		p = props[0]
	}
	if p.Key == "" {
		p.Key = key
	}
	if !child.built2 || !reflect.DeepEqual(child.props.Value, p.Value) {
		child.dirty = true
	}
	child.removed = false
	child.props = p
	return child
}

// Build evaluates fn in s's hook session and stores it as the scope's rebuild
// callback. Use it inside Render or a parent scope callback so UseState,
// UseStore, and UseMotion reads attach to this scope.
func (s *Scope) Build(fn func() Element) Element {
	if s == nil {
		return nil
	}
	s.build = fn
	return s
}

// MarkDirty asks the runtime to rebuild s on the next frame.
func (s *Scope) MarkDirty() {
	if s == nil {
		return
	}
	s.dirty = true
	if s.owner != nil && s.owner.engine != nil {
		s.owner.engine.WakeState()
	}
}

// scopePlaceholder renders a rebuilt scope inside a cached parent tree.
type scopePlaceholder struct{ scope *Scope }

func (p *scopePlaceholder) Measure(c element.Constraints) element.Size {
	return p.scope.Measure(c)
}

func (p *scopePlaceholder) Paint(painter *Painter) {
	p.scope.Paint(painter)
}

// sameConstraints compares the layout inputs that affect a scope's measure.
func sameConstraints(a, b element.Constraints) bool {
	return a.MaxWidth == b.MaxWidth && a.MaxHeight == b.MaxHeight &&
		a.Env.Terminal == b.Env.Terminal && a.Env.Element == b.Env.Element &&
		a.Env.Parent == b.Env.Parent && a.Env.Graphics.Protocol == b.Env.Graphics.Protocol &&
		a.Env.Graphics.Placeholders == b.Env.Graphics.Placeholders
}

// Measure implements Element. A clean scope returns its cached size. A rebuild
// invalidates the cached measure of the scope and its ancestors.
func (s *Scope) Measure(c element.Constraints) element.Size {
	if s == nil {
		return element.Size{}
	}
	if s.built && !s.dirty && s.measureValid && sameConstraints(s.constraints, c) {
		return s.measure
	}
	s.constraints = c
	if s.tree != nil {
		s.measure = s.tree.Measure(c)
	} else {
		s.measure = element.Size{}
	}
	if !s.dirty {
		s.measureValid = true
	}
	return s.measure
}

// invalidateMeasure clears the cached measure on s and its ancestors.
func (s *Scope) invalidateMeasure() {
	for current := s; current != nil; current = current.parent {
		current.measureValid = false
	}
}

// Paint implements Element. It paints the current tree and retains its cells.
// The implicit root scope never retains cells. Only explicit scopes are cached
// subtrees, and copying a whole frame per paint would defeat the cache.
func (s *Scope) Paint(p *Painter) {
	if s == nil {
		return
	}
	s.rect = p.Rect()
	if s.tree == nil {
		return
	}
	s.tree.Paint(p)
	s.rect = s.rect.Intersect(p.ClipRect())
	if s.implicit {
		s.cells, s.marks = nil, nil
		return
	}
	s.captureCells(p.Frame())
	s.captureEffects()
}

func (s *Scope) captureCells(frame element.Frame) {
	count := s.rect.Width * s.rect.Height
	if count <= 0 {
		s.cells, s.marks = nil, nil
		return
	}
	source, ok := frame.(interface {
		Cell(x, y int) renderer.Cell
		MarksAt(x, y int) string
	})
	if !ok {
		s.cells, s.marks = nil, nil
		return
	}
	if cap(s.cells) < count {
		s.cells = make([]renderer.Cell, count)
	} else {
		s.cells = s.cells[:count]
	}
	if cap(s.marks) < count {
		s.marks = make([]string, count)
	} else {
		s.marks = s.marks[:count]
		clear(s.marks)
	}
	for y := 0; y < s.rect.Height; y++ {
		for x := 0; x < s.rect.Width; x++ {
			at := y*s.rect.Width + x
			s.cells[at] = source.Cell(s.rect.X+x, s.rect.Y+y)
			s.marks[at] = source.MarksAt(s.rect.X+x, s.rect.Y+y)
		}
	}
}

func (s *Scope) captureEffects() {
	s.effects = scopeEffects{}
	s.effects.animate = containsAnimate(s.tree)
	if s.deps != nil {
		for _, d := range s.deps.deps {
			if d.motion != nil {
				s.effects.motions = append(s.effects.motions, d.motion)
			}
		}
	}
}

func containsAnimate(tree Element) bool {
	switch value := tree.(type) {
	case Animate:
		return len(value.Children) > 0 && value.DurationMs > 0 && value.Transition != TransitionInstant
	case *Animate:
		return value != nil && len(value.Children) > 0 && value.DurationMs > 0 && value.Transition != TransitionInstant
	case Box:
		for _, child := range value.Children {
			if containsAnimate(child) {
				return true
			}
		}
	}
	return false
}

// scopeFrame is the mutable state of one incremental frame.
type scopeFrame struct {
	owner    *Runtime
	env      element.Env
	viewport element.Size
	rect     element.Rect
	rebuilds []*Scope
	damage   []element.Rect
	full     bool
}

// prepareScopes checks the scope graph and returns the cached tree and damage
// plan. The implicit root scope always builds its tree through rootBuild, so
// returning it to the engine lets a frame repaint without calling Render again.
func (r *Runtime) prepareScopes(frame engine.Frame) engine.PrepareResult {
	if r.component == nil {
		needs := r.last == nil || r.last.needsFrame()
		return engine.PrepareResult{Frames: needs, Full: needs}
	}
	if r.scopeRoot == nil {
		r.scopeRoot = &Scope{owner: r, implicit: true, dirty: true, build: r.rootBuild()}
	}
	root := r.scopeRoot
	if root.build == nil {
		root.build = r.rootBuild()
	}
	r.scopeGeneration++
	env := element.Env{Terminal: frame.Viewport, Element: frame.Rect.Size()}
	sf := &scopeFrame{owner: r, env: env, viewport: frame.Viewport,
		rect: element.Rect{Width: frame.Rect.Width, Height: frame.Rect.Height}}
	previous := currentSession()
	session := beginFrame(env, r.rootStates)
	session.motions = r.motions
	defer func() { endFrame(); frameSession.Store(previous) }()
	if r.motions != nil {
		r.motions.beginFrame()
	}

	rootChanged := !root.built
	previousRects := scopeRects(root)
	if r.lastSize != frame.Viewport || r.navRevision != r.nav.revision() {
		sf.full = true
		r.markScopesDirty(root)
		rootChanged = true
	}
	r.lastSize = frame.Viewport
	r.navRevision = r.nav.revision()
	force := r.forceRoot.Swap(false)
	if force {
		root.dirty = true
	}
	if !r.usesScopes && root.built && (root.deps == nil || len(root.deps.deps) == 0) {
		// Components without recorded dependencies always render.
		root.dirty = true
	}
	if rootChanged {
		root.dirty = true
	}
	r.checkScopes(root, sf)
	r.rebuildDirty(root, sf)
	if r.motions != nil {
		r.retainScopeMotions(root)
		r.motions.endFrame()
	}
	r.last = currentSession()
	// Return the cached element tree so the root node keeps its focus and hit-test identity.
	r.cachedTree = root.tree
	r.preparedTree = root.tree
	frames := len(sf.rebuilds) > 0 || sf.full || rootChanged
	if !sf.full {
		sf.damage = append(sf.damage, movedScopeRects(previousRects, root)...)
	}
	full := sf.full || rootChanged
	result := engine.PrepareResult{
		Frames: frames,
		Full:   full,
		Tree:   root.tree,
		Rects:  slices.Clone(sf.damage),
	}
	if !full && len(sf.rebuilds) > 0 {
		result.Retained = r.retainedScopes(root, sf)
	}
	return result
}

// rootBuild returns the implicit root scope's build callback. It runs inside
// the root scope session, so Render and route hooks record into root.deps.
func (r *Runtime) rootBuild() ScopeBuild {
	return func() Element {
		rendered := r.component.Render()
		if rendered == nil {
			return nil
		}
		return r.nav.view(rendered)
	}
}

// retainScopeMotions re-registers motion values of cached scopes so the motion
// set does not drop them when a clean scope skips its build.
func (r *Runtime) retainScopeMotions(s *Scope) {
	if s == nil || s.removed {
		return
	}
	for _, motion := range s.effects.motions {
		r.motions.register(motion)
	}
	for _, child := range s.children {
		r.retainScopeMotions(child)
	}
}

// scopeRects snapshots the painted rect of every built scope before a frame
// rebuilds its tree. The snapshot is compared with the new rects to damage
// cells an old scope owned and cells its resized or moved tree now owns.
func scopeRects(root *Scope) map[*Scope]element.Rect {
	out := make(map[*Scope]element.Rect)
	var walk func(*Scope)
	walk = func(s *Scope) {
		if s == nil {
			return
		}
		if s.built2 && !s.rect.Empty() {
			out[s] = s.rect
		}
		for _, child := range s.children {
			walk(child)
		}
	}
	walk(root)
	return out
}

// movedScopeRects reports old and new rects for scopes whose geometry changed.
// It runs after the rebuild pass, so the current rect is already up to date.
func movedScopeRects(previous map[*Scope]element.Rect, root *Scope) []element.Rect {
	var damage []element.Rect
	seen := make(map[*Scope]bool, len(previous))
	var walk func(*Scope)
	walk = func(s *Scope) {
		if s == nil || s.removed {
			return
		}
		seen[s] = true
		if s.built2 && !s.rect.Empty() {
			old, existed := previous[s]
			if !existed || old != s.rect {
				if existed {
					damage = append(damage, old)
				}
				damage = append(damage, s.rect)
			}
		}
		for _, child := range s.children {
			walk(child)
		}
	}
	walk(root)
	for s, rect := range previous {
		if !seen[s] {
			damage = append(damage, rect)
		}
	}
	return damage
}

func (r *Runtime) checkScopes(s *Scope, sf *scopeFrame) {
	if s == nil || s.removed {
		return
	}
	if !s.dirty && s.built && s.deps != nil && s.deps.changed() {
		s.dirty = true
	}
	for _, child := range s.children {
		r.checkScopes(child, sf)
	}
}

func (r *Runtime) rebuildDirty(s *Scope, sf *scopeFrame) {
	if s == nil || s.removed {
		return
	}
	if s.dirty {
		r.rebuildScope(s, sf)
	}
	for _, child := range s.children {
		r.rebuildDirty(child, sf)
	}
}

// collectRemovedScopes prunes keyed children whose keys the latest build did
// not ask for. A removed scope stops waking, contributing damage, and retaining
// its subtree; the application's pointer to it remains valid and reusable.
func (r *Runtime) collectRemovedScopes(root *Scope) {
	if root == nil {
		return
	}
	seen := make(map[*Scope]bool, len(root.children))
	for _, child := range root.children {
		seen[child] = true
	}
	for key, child := range root.keyed {
		if !seen[child] {
			delete(root.keyed, key)
			if !child.removed {
				markRemoved(child)
			}
		}
	}
	for _, child := range root.children {
		r.collectRemovedScopes(child)
	}
}

// markRemoved releases a scope and every descendant it owns.
func markRemoved(s *Scope) {
	if s == nil {
		return
	}
	s.removed = true
	releaseScope(s)
	for _, child := range s.children {
		markRemoved(child)
	}
}

// releaseScope clears a scope's retained tree, cells, and dependency
// subscriptions so an unmounted subtree does not keep children or state alive.
func releaseScope(s *Scope) {
	if s == nil {
		return
	}
	s.deps = nil
	s.tree = nil
	s.cells = nil
	s.marks = nil
	s.effects = scopeEffects{}
	s.payload = nil
	s.rect = element.Rect{}
	s.dirty = false
	s.built, s.built2 = false, false
	s.measureValid = false
	s.measure = element.Size{}
}

// liveScope reports whether a scope still belongs to the runtime's graph.
func liveScope(s *Scope) bool {
	return s != nil && !s.removed
}

func (r *Runtime) rebuildScope(s *Scope, sf *scopeFrame) {
	if !s.rect.Empty() {
		sf.damage = append(sf.damage, s.rect)
	}
	s.dirty = false
	s.built = true
	s.built2 = true
	s.invalidateMeasure()
	env := r.frameEnv()
	env.Element = s.measure
	session := beginScopeSession(s, env)
	func() {
		// Restore the enclosing session even when the build panics, so the
		// recovered render loop does not leave a stale scope session active.
		defer endScopeSession(session)
		if s.build != nil {
			s.tree = s.build()
		}
	}()
	s.deps, s.payload = session.takeScopeReads()
	if s.build != nil {
		r.adoptScopeChildren(s)
	}
	sf.rebuilds = append(sf.rebuilds, s)
}

// adoptScopeChildren discovers the child scopes a rebuilt scope's tree returns
// and drops the children it no longer contains. Discovery lets a clean parent
// keep a dirty child's scope pointer in its cached tree while the runtime
// walks the scope graph to rebuild that child.
func (r *Runtime) adoptScopeChildren(s *Scope) {
	old := s.children
	var found []*Scope
	seen := make(map[*Scope]bool, len(old))
	collectScopeChildren(s.tree, &found, seen)
	for _, child := range found {
		child.owner = s.owner
		child.parent = s
		if child.removed || !child.built {
			child.removed = false
			child.dirty = true
		}
	}
	s.children = found
	for _, child := range old {
		if seen[child] {
			continue
		}
		for key, keyed := range s.keyed {
			if keyed == child {
				delete(s.keyed, key)
			}
		}
		if !child.removed {
			markRemoved(child)
		}
	}
	if len(found) > 0 {
		r.usesScopes = true
	}
	r.collectRemovedScopes(s)
}

// collectScopeChildren appends the scopes directly owned by tree, descending
// through the built-in containers that can carry them without entering a child
// scope's own tree.
func collectScopeChildren(tree Element, out *[]*Scope, seen map[*Scope]bool) {
	switch value := tree.(type) {
	case nil:
		return
	case *Scope:
		if value == nil || seen[value] {
			return
		}
		seen[value] = true
		*out = append(*out, value)
	case Box:
		for _, child := range value.Children {
			collectScopeChildren(child, out, seen)
		}
	case *Box:
		if value != nil {
			for _, child := range value.Children {
				collectScopeChildren(child, out, seen)
			}
		}
	case Animate:
		for _, child := range value.Children {
			collectScopeChildren(child, out, seen)
		}
	case *Animate:
		if value != nil {
			for _, child := range value.Children {
				collectScopeChildren(child, out, seen)
			}
		}
	case ScrollView:
		collectScopeChildren(value.Child, out, seen)
	case *ScrollView:
		if value != nil {
			collectScopeChildren(value.Child, out, seen)
		}
	case navLayers:
		for _, layer := range value.layers {
			collectScopeChildren(layer, out, seen)
		}
	case *navLayers:
		if value != nil {
			for _, layer := range value.layers {
				collectScopeChildren(layer, out, seen)
			}
		}
	case modalLayer:
		collectScopeChildren(value.child, out, seen)
	case *modalLayer:
		if value != nil {
			collectScopeChildren(value.child, out, seen)
		}
	case *scopePlaceholder:
		if value != nil {
			collectScopeChildren(value.scope, out, seen)
		}
	}
}

func (r *Runtime) markScopesDirty(s *Scope) {
	if s == nil {
		return
	}
	s.dirty = true
	for _, child := range s.children {
		r.markScopesDirty(child)
	}
}

func (r *Runtime) retainedScopes(root *Scope, sf *scopeFrame) []engine.RetainedCells {
	var out []engine.RetainedCells
	var walk func(*Scope)
	walk = func(s *Scope) {
		if s == nil || s.removed {
			return
		}
		if s.built2 && !s.implicit && !s.rect.Empty() {
			rebuilt := false
			for _, b := range sf.rebuilds {
				if b == s {
					rebuilt = true
					break
				}
			}
			if !rebuilt && len(s.cells) >= s.rect.Width*s.rect.Height {
				out = append(out, engine.RetainedCells{
					Rect: s.rect, Width: s.rect.Width, Cells: s.cells, Marks: s.marks,
				})
			}
		}
		for _, child := range s.children {
			walk(child)
		}
	}
	walk(root)
	return out
}
