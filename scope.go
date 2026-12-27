package ranch

import (
	"reflect"
	"slices"

	"github.com/bluespada/ranch/internal/engine"
	"github.com/bluespada/ranch/internal/renderer"
	"github.com/bluespada/ranch/pkg/element"
)

// scopeProps is the optional props argument of newScope. Equal props leave a
// scope clean when its parent rebuilds; changed props dirty only that scope.
type scopeProps struct {
	Key   string
	Value any
}

// scopeBuild builds one scope's element tree.
type scopeBuild func() Element

// Scope is one cached subtree of a ranch frame. The runtime owns its graph and
// schedules rebuilds; retained scopes are reused across frames.
type Scope struct {
	owner *Runtime
	build scopeBuild
	props scopeProps

	replayIndex    map[retainedKind]int
	retainedKeys   map[retainedKey]string
	usedGeneration uint64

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
	buildSession *session
	rect         element.Rect
	oldRect      element.Rect
	moveGen      uint64
	moveSeen     uint64
	cells        []renderer.RetainedCell
	marks        []string
	effects      scopeEffects
	payload      any
}

type scopeEffects struct {
	images  []imageUse
	motions []*motionValue
}

type imageUse struct {
	id       uint32
	sequence string
}

func newScope(build scopeBuild, props ...scopeProps) *Scope {
	var p scopeProps
	if len(props) > 0 {
		p = props[0]
	}
	return &Scope{build: build, props: p, dirty: true}
}

func (r *Runtime) newScope(build scopeBuild, props ...scopeProps) *Scope {
	s := newScope(build, props...)
	if r != nil {
		s.owner = r
	}
	return s
}

func (s *Scope) newScope(build scopeBuild, props ...scopeProps) *Scope {
	child := newScope(build, props...)
	if s != nil {
		child.owner = s.owner
		child.parent = s
		s.children = append(s.children, child)
	}
	return child
}

func (s *Scope) childScope(key string, build scopeBuild, props ...scopeProps) *Scope {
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
	var p scopeProps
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
	child.usedGeneration = s.runtimeGeneration()
	return child
}

// markDirty asks the runtime to rebuild s on the next frame.
func (s *Scope) markDirty() {
	if s == nil {
		return
	}
	s.dirty = true
	if s.owner != nil && s.owner.engine != nil {
		s.owner.engine.WakeState()
	}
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

// Paint implements Element and retains the cells of an explicit scope.
func (s *Scope) Paint(p *Painter) {
	if s == nil {
		return
	}
	s.rect = p.Rect()
	if s.tree == nil {
		s.cells, s.marks = nil, nil
		s.rect = element.Rect{}
		return
	}
	p.Child(s.tree, Rect{Width: s.rect.Width, Height: s.rect.Height})
	s.rect = s.rect.Intersect(p.ClipRect())
	if s.implicit {
		s.cells, s.marks = nil, nil
		return
	}
	s.captureCells(p.Advanced().Frame())
	s.captureEffects()
}

func (s *Scope) captureCells(frame element.Frame) {
	count := s.rect.Width * s.rect.Height
	if count <= 0 {
		s.cells, s.marks = nil, nil
		return
	}
	if cap(s.cells) < count {
		s.cells = make([]renderer.RetainedCell, count)
	} else {
		s.cells = s.cells[:count]
	}
	if source, ok := frame.(interface {
		CaptureRaw(rect element.Rect, dst []renderer.RetainedCell, marks []string) bool
	}); ok {
		hasMarks := false
		if reporter, ok := frame.(interface{ HasMarks() bool }); ok {
			hasMarks = reporter.HasMarks()
		}
		if hasMarks {
			if cap(s.marks) < count {
				s.marks = make([]string, count)
			} else {
				s.marks = s.marks[:count]
			}
		} else {
			s.marks = nil
		}
		source.CaptureRaw(s.rect, s.cells, s.marks)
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
	if cap(s.marks) < count {
		s.marks = make([]string, count)
	} else {
		s.marks = s.marks[:count]
		clear(s.marks)
	}
	for y := 0; y < s.rect.Height; y++ {
		for x := 0; x < s.rect.Width; x++ {
			at := y*s.rect.Width + x
			s.cells[at] = renderer.RetainedCellFrom(source.Cell(s.rect.X+x, s.rect.Y+y))
			s.marks[at] = source.MarksAt(s.rect.X+x, s.rect.Y+y)
		}
	}
}

func (s *Scope) captureEffects() {
	s.effects = scopeEffects{}
	if s.deps != nil {
		s.deps.each(func(d dependency) {
			if motion, ok := d.store.(*motionValue); ok {
				s.effects.motions = append(s.effects.motions, motion)
			}
		})
	}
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
	env := element.WithDrag(element.Env{Terminal: frame.Viewport, Element: frame.Rect.Size()}, frame.Drag)
	sf := &r.frameState
	sf.owner = r
	sf.env = env
	sf.viewport = frame.Viewport
	sf.rect = element.Rect{Width: frame.Rect.Width, Height: frame.Rect.Height}
	sf.rebuilds = sf.rebuilds[:0]
	sf.damage = sf.damage[:0]
	sf.full = false
	previous := currentSession()
	session := beginFrameReuse(env, r.frameSession)
	r.frameSession = session
	session.setWake(r.wake)
	session.motions = r.motions
	defer func() { endFrame(); frameSession.Store(previous) }()
	if r.motions != nil {
		r.motions.beginFrame()
	}

	rootChanged := !root.built
	previousRects := r.scopeRects(root, r.scopeGeneration)
	if r.lastSize != frame.Viewport || r.navRevision != r.nav.revision() || r.lastMode != frame.Mode {
		sf.full = true
		r.markScopesDirty(root)
		rootChanged = true
	}
	r.lastSize = frame.Viewport
	r.lastMode = frame.Mode
	r.navRevision = r.nav.revision()
	force := r.forceRoot.Swap(false)
	if force {
		root.dirty = true
	}
	if r.revalidate.Swap(false) {
		r.markScopesDirty(root)
		sf.full = true
		rootChanged = true
		// An inline frame has no scroll offset to repaint: the rows above the
		// screen window are already in the terminal's scrollback and never
		// written again. A rebuild can change those rows (an expanded tool row
		// rewraps the whole transcript), so print the frame again the way a
		// width change does.
		r.engine.RequestReflow()
	}
	if !frame.AnimationOnly && !r.usesScopes && root.built && (root.deps == nil || root.deps.empty()) {
		// Components without recorded dependencies always render, except on a
		// frame that only advances an Animate; the cached tree keeps the Animate
		// child and its parents from revalidating.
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
		sf.damage = movedScopeRects(previousRects, root, r.scopeGeneration, sf.damage)
	}
	full := sf.full || rootChanged
	r.rectsScratch = append(r.rectsScratch[:0], sf.damage...)
	result := engine.PrepareResult{
		Frames: frames,
		Full:   full,
		Stable: len(sf.rebuilds) == 0 && !full,
		Tree:   root.tree,
		Rects:  r.rectsScratch,
	}
	if !full && len(sf.rebuilds) > 0 {
		result.Retained = r.retainedScopes(root, sf)
	}
	return result
}

// rootBuild returns the implicit root scope's build callback. It runs inside
// the root scope session, so Render and route hooks record into root.deps.
func (r *Runtime) rootBuild() scopeBuild {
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

type scopeRect struct {
	scope *Scope
	rect  element.Rect
}

// scopeRects snapshots the painted rect of every built scope before a frame
// rebuilds its tree. The snapshot is compared with the new rects to damage
// cells an old scope owned and cells its resized or moved tree now owns.
func (r *Runtime) scopeRects(root *Scope, generation uint64) []scopeRect {
	out := r.prevScopeRects[:0]
	var walk func(*Scope)
	walk = func(s *Scope) {
		if s == nil {
			return
		}
		if s.built2 && !s.rect.Empty() {
			s.oldRect = s.rect
			s.moveGen = generation
			out = append(out, scopeRect{scope: s, rect: s.rect})
		}
		for _, child := range s.children {
			walk(child)
		}
	}
	walk(root)
	r.prevScopeRects = out
	return out
}

// movedScopeRects appends old and new rects for scopes whose geometry changed.
// It runs after the rebuild pass, so the current rect is already up to date.
func movedScopeRects(previous []scopeRect, root *Scope, generation uint64, damage []element.Rect) []element.Rect {
	var walk func(*Scope)
	walk = func(s *Scope) {
		if s == nil || s.removed {
			return
		}
		if s.built2 && !s.rect.Empty() {
			s.moveSeen = generation
			if s.moveGen == generation {
				if s.oldRect != s.rect {
					damage = append(damage, s.oldRect, s.rect)
				}
			} else {
				damage = append(damage, s.rect)
			}
		}
		for _, child := range s.children {
			walk(child)
		}
	}
	walk(root)
	for _, entry := range previous {
		if entry.scope.moveSeen != generation {
			damage = append(damage, entry.rect)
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

// pruneUnusedKeys drops retained keys whose scopes the last build did not use.
func (s *Scope) pruneUnusedKeys() {
	for key, child := range s.keyed {
		if child.usedGeneration != s.runtimeGeneration() {
			if !child.removed {
				markRemoved(child)
			}
			delete(s.keyed, key)
		}
	}
}

func (s *Scope) runtimeGeneration() uint64 {
	if s.owner == nil {
		return 0
	}
	return s.owner.scopeGeneration
}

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
	s.buildSession = nil
	s.retainedKeys = nil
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
	oldMeasure := s.measure
	previousValid := s.measureValid
	previousConstraints := s.constraints
	if !s.rect.Empty() {
		sf.damage = append(sf.damage, s.rect)
	}
	s.dirty = false
	s.built = true
	s.built2 = true
	clear(s.replayIndex)
	env := r.frameEnv()
	if s.parent != nil {
		env.Element = s.measure
		env.Parent = s.parent.measure
	}
	session := beginScopeSessionReuse(s, env, s.buildSession)
	s.buildSession = session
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
	if previousValid && s.tree != nil {
		// A rebuilt subtree whose measured size did not change leaves every
		// ancestor's layout valid, so a text-only change repaints without
		// relaying out the frame.
		s.constraints = previousConstraints
		s.measure = s.tree.Measure(previousConstraints)
		if s.measure == oldMeasure {
			s.measureValid = true
		} else {
			s.invalidateMeasure()
		}
	} else {
		s.invalidateMeasure()
	}
	sf.rebuilds = append(sf.rebuilds, s)
}

// adoptScopeChildren discovers the child scopes a rebuilt tree returns and
// drops the children it no longer contains.
func (r *Runtime) adoptScopeChildren(s *Scope) {
	old := s.children
	var found []*Scope
	seen := collectScopeChildren(s.tree, &found, nil)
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
	s.pruneUnusedKeys()
	r.collectRemovedScopes(s)
}

// collectScopeChildren appends the scopes directly owned by tree, descending
// through the built-in containers that can carry them without entering a child
// scope's own tree.
func collectScopeChildren(tree Element, out *[]*Scope, seen map[*Scope]bool) map[*Scope]bool {
	switch value := tree.(type) {
	case nil:
		return seen
	case *Scope:
		if value == nil {
			return seen
		}
		if seen == nil {
			seen = make(map[*Scope]bool, 4)
		}
		if seen[value] {
			return seen
		}
		seen[value] = true
		*out = append(*out, value)
	case Box:
		for _, child := range value.Children {
			seen = collectScopeChildren(child, out, seen)
		}
	case *Box:
		if value != nil {
			for _, child := range value.Children {
				seen = collectScopeChildren(child, out, seen)
			}
		}
	case Animate:
		for _, child := range value.Children {
			seen = collectScopeChildren(child, out, seen)
		}
	case *Animate:
		if value != nil {
			for _, child := range value.Children {
				seen = collectScopeChildren(child, out, seen)
			}
		}
	case ScrollView:
		seen = collectScopeChildren(value.Child, out, seen)
	case *ScrollView:
		if value != nil {
			seen = collectScopeChildren(value.Child, out, seen)
		}
	case Split:
		seen = collectScopeChildren(value.First, out, seen)
		seen = collectScopeChildren(value.Second, out, seen)
	case *Split:
		if value != nil {
			seen = collectScopeChildren(value.First, out, seen)
			seen = collectScopeChildren(value.Second, out, seen)
		}
	case navLayers:
		for _, layer := range value.layers {
			seen = collectScopeChildren(layer, out, seen)
		}
	case *navLayers:
		if value != nil {
			for _, layer := range value.layers {
				seen = collectScopeChildren(layer, out, seen)
			}
		}
	case modalLayer:
		seen = collectScopeChildren(value.child, out, seen)
	case *modalLayer:
		if value != nil {
			seen = collectScopeChildren(value.child, out, seen)
		}
	}
	return seen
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
					Rect: s.rect, Width: s.rect.Width, Raw: s.cells, Marks: s.marks,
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
