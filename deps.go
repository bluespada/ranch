package ranch

import (
	"reflect"
	"slices"
)

// maxSnapshotDepth bounds how deep a UseState value is copied. A value nested
// deeper, or one that contains a cycle, is recorded as volatile and always
// requests a frame instead of being compared wrongly.
const maxSnapshotDepth = 64

// stateRead records one UseState read: the pointer it read and a snapshot of
// the value. The snapshot is a deep copy so a mutation through a slice or map
// changes the current value while leaving the snapshot untouched.
type stateRead struct {
	ptr      any
	value    any
	volatile bool
}

// changed reports whether the field still holds the value the frame read.
func (r stateRead) changed() bool {
	if r.volatile {
		return true
	}
	if equal, ok := scalarEqual[bool](r.ptr, r.value); ok {
		return !equal
	}
	if equal, ok := scalarEqual[string](r.ptr, r.value); ok {
		return !equal
	}
	if equal, ok := scalarEqual[int](r.ptr, r.value); ok {
		return !equal
	}
	if equal, ok := scalarEqual[int32](r.ptr, r.value); ok {
		return !equal
	}
	if equal, ok := scalarEqual[int64](r.ptr, r.value); ok {
		return !equal
	}
	if equal, ok := scalarEqual[uint32](r.ptr, r.value); ok {
		return !equal
	}
	if equal, ok := scalarEqual[uint64](r.ptr, r.value); ok {
		return !equal
	}
	if equal, ok := scalarEqual[float32](r.ptr, r.value); ok {
		return !equal
	}
	if equal, ok := scalarEqual[float64](r.ptr, r.value); ok {
		return !equal
	}
	if equal, ok := sliceEqual[string](r.ptr, r.value); ok {
		return !equal
	}
	if equal, ok := sliceEqual[byte](r.ptr, r.value); ok {
		return !equal
	}
	if equal, ok := sliceEqual[int](r.ptr, r.value); ok {
		return !equal
	}
	elem := reflect.ValueOf(r.ptr).Elem()
	if !elem.IsValid() || !elem.CanInterface() {
		return true
	}
	return !reflect.DeepEqual(r.value, elem.Interface())
}

// scalarEqual compares a pointer to a scalar with its recorded snapshot. The
// boolean reports whether the read uses a supported fast path.
func scalarEqual[T comparable](ptr, snapshot any) (bool, bool) {
	value, ok := ptr.(*T)
	if !ok {
		return false, false
	}
	want, ok := snapshot.(T)
	if !ok {
		return false, false
	}
	return *value == want, true
}

// sliceEqual compares a pointer to a slice of comparable values with its
// recorded snapshot, keeping the nil distinction reflect.DeepEqual makes.
func sliceEqual[T comparable](ptr, snapshot any) (bool, bool) {
	value, ok := ptr.(*[]T)
	if !ok {
		return false, false
	}
	want, ok := snapshot.([]T)
	if !ok {
		return false, false
	}
	if (*value == nil) != (want == nil) {
		return false, true
	}
	return slices.Equal(*value, want), true
}

// motionRead records one MotionValue.Current read and the value it returned.
type motionRead struct {
	value   *MotionValue
	current float64
}

// changed reports whether the motion value moved since the frame read it.
func (r motionRead) changed() bool {
	if r.value == nil {
		return false
	}
	return r.value.value() != r.current
}

// snapshotValue copies value so later mutations cannot alter the snapshot. It
// reports false for a value it cannot copy safely; such a read stays volatile
// and always requests a frame.
func snapshotValue(value any) (any, bool) {
	switch v := value.(type) {
	case nil:
		return nil, true
	case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, uintptr, float32, float64, complex64, complex128, string:
		return v, true
	case []string:
		return slices.Clone(v), true
	case []byte:
		return slices.Clone(v), true
	case []int:
		return slices.Clone(v), true
	}
	cloned, ok := cloneValue(reflect.ValueOf(value), 0, map[cloneKey]bool{})
	if !ok {
		return nil, false
	}
	return cloned.Interface(), true
}

// cloneKey identifies a pointer-like value on the path being copied, so a cycle
// is reported as unsupported instead of recursing until the depth limit.
type cloneKey struct {
	typ reflect.Type
	ptr uintptr
	len int
}

// cloneValue returns a deep copy of v. Scalars are copied by value; slices,
// arrays, maps, structs, pointers, and interfaces are copied recursively.
// Values that cannot be copied safely, such as channels, functions, values
// with unexported fields, structures nested past maxSnapshotDepth, or cycles,
// report false.
func cloneValue(v reflect.Value, depth int, seen map[cloneKey]bool) (reflect.Value, bool) {
	if !v.IsValid() {
		return v, true
	}
	if depth > maxSnapshotDepth || !v.CanInterface() {
		return reflect.Value{}, false
	}
	switch v.Kind() {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.Complex64, reflect.Complex128,
		reflect.String:
		return v, true
	case reflect.Array:
		out := reflect.New(v.Type()).Elem()
		for i := 0; i < v.Len(); i++ {
			element, ok := cloneValue(v.Index(i), depth+1, seen)
			if !ok {
				return reflect.Value{}, false
			}
			out.Index(i).Set(element)
		}
		return out, true
	case reflect.Slice:
		if v.IsNil() {
			return reflect.Zero(v.Type()), true
		}
		key := cloneKey{typ: v.Type(), ptr: v.Pointer(), len: v.Len()}
		if seen[key] {
			return reflect.Value{}, false
		}
		seen[key] = true
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			element, ok := cloneValue(v.Index(i), depth+1, seen)
			if !ok {
				delete(seen, key)
				return reflect.Value{}, false
			}
			out.Index(i).Set(element)
		}
		delete(seen, key)
		return out, true
	case reflect.Map:
		if v.IsNil() {
			return reflect.Zero(v.Type()), true
		}
		key := cloneKey{typ: v.Type(), ptr: v.Pointer()}
		if seen[key] {
			return reflect.Value{}, false
		}
		seen[key] = true
		out := reflect.MakeMapWithSize(v.Type(), v.Len())
		iter := v.MapRange()
		for iter.Next() {
			mapKey, ok := cloneValue(iter.Key(), depth+1, seen)
			if !ok {
				delete(seen, key)
				return reflect.Value{}, false
			}
			value, ok := cloneValue(iter.Value(), depth+1, seen)
			if !ok {
				delete(seen, key)
				return reflect.Value{}, false
			}
			out.SetMapIndex(mapKey, value)
		}
		delete(seen, key)
		return out, true
	case reflect.Struct:
		out := reflect.New(v.Type()).Elem()
		for i := 0; i < v.NumField(); i++ {
			field := v.Field(i)
			if !field.CanInterface() || !out.Field(i).CanSet() {
				return reflect.Value{}, false
			}
			cloned, ok := cloneValue(field, depth+1, seen)
			if !ok {
				return reflect.Value{}, false
			}
			out.Field(i).Set(cloned)
		}
		return out, true
	case reflect.Pointer:
		if v.IsNil() {
			return reflect.Zero(v.Type()), true
		}
		key := cloneKey{typ: v.Type(), ptr: v.Pointer()}
		if seen[key] {
			return reflect.Value{}, false
		}
		seen[key] = true
		element, ok := cloneValue(v.Elem(), depth+1, seen)
		delete(seen, key)
		if !ok {
			return reflect.Value{}, false
		}
		out := reflect.New(v.Type().Elem())
		out.Elem().Set(element)
		return out, true
	case reflect.Interface:
		if v.IsNil() {
			return reflect.Zero(v.Type()), true
		}
		element, ok := cloneValue(v.Elem(), depth+1, seen)
		if !ok {
			return reflect.Value{}, false
		}
		out := reflect.New(v.Type()).Elem()
		out.Set(element)
		return out, true
	default:
		return reflect.Value{}, false
	}
}

// recordState records one UseState read for frame skipping.
func (s *session) recordState(ptr any, value any) {
	snapshot, ok := snapshotValue(value)
	s.stateReads = append(s.stateReads, stateRead{
		ptr:      ptr,
		value:    snapshot,
		volatile: !ok,
	})
}

// recordMotion records one MotionValue.Current read for frame skipping.
func (s *session) recordMotion(value *MotionValue, current float64) {
	s.motionReads = append(s.motionReads, motionRead{value: value, current: current})
}

// changed reports whether any recorded dependency still differs from the frame
// that read it.
func (s *session) changed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changedLocked()
}

// changedLocked is changed with the session lock already held.
func (s *session) changedLocked() bool {
	for _, read := range s.stateReads {
		if read.changed() {
			return true
		}
	}
	for _, read := range s.stores {
		if read.store.Version() != read.version {
			return true
		}
	}
	for _, read := range s.fields {
		if read.field.Version() != read.version {
			return true
		}
	}
	for _, read := range s.motionReads {
		if read.changed() {
			return true
		}
	}
	return false
}

// depsChanged reports whether a scope dependency recorded in this session
// changed. A session without a scope dependency index reports false.
func (s *session) depsChanged() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deps != nil && s.deps.changed()
}

// needsFrame reports whether the next frame has to be rendered. A frame that
// recorded no dependencies cannot be skipped, because the engine has nothing
// to compare against.
func (s *session) needsFrame() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.stateReads) == 0 && len(s.stores) == 0 && len(s.fields) == 0 && len(s.motionReads) == 0 {
		return true
	}
	return s.changedLocked()
}
