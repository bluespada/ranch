package ranch

import (
	"reflect"
	"slices"
)

// dependency is one field, store version, or motion value a scope read.
type dependency struct {
	ptr any
	// snapshot is the value read from ptr, copied so later mutations do not
	// change what the scope recorded.
	snapshot any
	volatile bool
	store    interface{ Version() uint64 }
	field    interface{ Version() uint64 }
	version  uint64
	motion   *MotionValue
	current  float64
}

// stateDep turns one UseState read into a dependency. A state field is a stable
// pointer to a variable in a state struct; taking a pointer to an element of a
// slice is unsafe because a later append or reallocation can move it, leaving
// the dependency watching an orphaned copy.
func stateDep(ptr any, value any) dependency {
	snapshot, ok := snapshotValue(value)
	return dependency{ptr: ptr, snapshot: snapshot, volatile: !ok}
}

// changed reports whether the dependency differs from its recorded value.
func (d dependency) changed() bool {
	if d.store != nil {
		return d.store.Version() != d.version
	}
	if d.field != nil {
		return d.field.Version() != d.version
	}
	if d.motion != nil {
		return d.motion.value() != d.current
	}
	if d.volatile {
		return true
	}
	if d.ptr == nil {
		return false
	}
	if equal, ok := scalarEqual[bool](d.ptr, d.snapshot); ok {
		return !equal
	}
	if equal, ok := scalarEqual[string](d.ptr, d.snapshot); ok {
		return !equal
	}
	if equal, ok := scalarEqual[int](d.ptr, d.snapshot); ok {
		return !equal
	}
	if equal, ok := scalarEqual[int32](d.ptr, d.snapshot); ok {
		return !equal
	}
	if equal, ok := scalarEqual[int64](d.ptr, d.snapshot); ok {
		return !equal
	}
	if equal, ok := scalarEqual[uint32](d.ptr, d.snapshot); ok {
		return !equal
	}
	if equal, ok := scalarEqual[uint64](d.ptr, d.snapshot); ok {
		return !equal
	}
	if equal, ok := scalarEqual[float32](d.ptr, d.snapshot); ok {
		return !equal
	}
	if equal, ok := scalarEqual[float64](d.ptr, d.snapshot); ok {
		return !equal
	}
	if equal, ok := sliceEqual[string](d.ptr, d.snapshot); ok {
		return !equal
	}
	if equal, ok := sliceEqual[byte](d.ptr, d.snapshot); ok {
		return !equal
	}
	if equal, ok := sliceEqual[int](d.ptr, d.snapshot); ok {
		return !equal
	}
	value := reflect.ValueOf(d.ptr)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return true
	}
	elem := value.Elem()
	if !elem.IsValid() || !elem.CanInterface() {
		return true
	}
	return !reflect.DeepEqual(d.snapshot, elem.Interface())
}

// depIndex holds the dependencies read during one scope rebuild, with one entry
// per field pointer or store so repeated reads compare one snapshot. Motion
// values keep one entry per value.
type depIndex struct {
	deps    []dependency
	fields  map[any]int
	stores  map[any]int
	version map[any]int
	motions map[*MotionValue]int
}

func newDepIndex() *depIndex {
	return &depIndex{
		fields:  make(map[any]int),
		stores:  make(map[any]int),
		version: make(map[any]int),
		motions: make(map[*MotionValue]int),
	}
}

func (i *depIndex) add(d dependency) {
	key := d.field
	if d.store != nil {
		key = d.store
	}
	switch {
	case d.ptr != nil:
		if at, ok := i.fields[d.ptr]; ok {
			i.deps[at].volatile = i.deps[at].volatile || d.volatile
			return
		}
		i.fields[d.ptr] = len(i.deps)
	case key != nil:
		if at, ok := i.version[key]; ok {
			i.deps[at].version = d.version
			return
		}
		i.version[key] = len(i.deps)
	case d.motion != nil:
		if at, ok := i.motions[d.motion]; ok {
			i.deps[at].current = d.current
			return
		}
		i.motions[d.motion] = len(i.deps)
	}
	i.deps = append(i.deps, d)
}

func (i *depIndex) changed() bool {
	for _, d := range i.deps {
		if d.changed() {
			return true
		}
	}
	return false
}

func (i *depIndex) clone() *depIndex {
	next := &depIndex{
		deps:    slices.Clone(i.deps),
		fields:  make(map[any]int, len(i.fields)),
		version: make(map[any]int, len(i.version)),
		motions: make(map[*MotionValue]int, len(i.motions)),
	}
	for ptr, at := range i.fields {
		next.fields[ptr] = at
	}
	for key, at := range i.version {
		next.version[key] = at
	}
	for value, at := range i.motions {
		next.motions[value] = at
	}
	return next
}
