package ranch

import (
	"fmt"
	"reflect"
)

// Mount retains one scope keyed by the component's pointer and its position under
// the current parent scope. The same component mounted twice gets distinct scopes.
func Mount(c Component) Element {
	if c == nil {
		return nil
	}
	identity := componentIdentity(c)
	if session := ownSession(); session != nil && session.scope != nil && session.scope.owner != nil {
		identity = session.scope.owner.mountIdentity(c)
	}
	return retainedChild(func() Element { return c.Render() }, "$mount:", identity)
}

// Widget retains a scope keyed by its call order within the current parent scope.
func Widget(build func() Element) Element {
	if build == nil {
		return nil
	}
	return retainedChild(build, "$widget", "")
}

// For retains one child scope per item key. Key order changes keep scopes with
// their keys, and keys that disappear lose their scopes.
func For[T any](items []T, key func(T) string, render func(T) Element) Element {
	if render == nil {
		return nil
	}
	box := Box{Children: make([]Element, 0, len(items))}
	for _, item := range items {
		item := item
		itemKey := ""
		if key != nil {
			itemKey = key(item)
		}
		box.Children = append(box.Children, retainedChild(func() Element {
			return render(item)
		}, "$for:", itemKey))
	}
	return box
}

func retainedChild(build func() Element, prefix, id string) Element {
	session := ownSession()
	if session == nil || session.scope == nil {
		return newScope(build)
	}
	return session.scope.retainedChild(build, prefix, id)
}

func componentIdentity(c Component) string {
	value := reflect.ValueOf(c)
	switch value.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		if !value.IsNil() {
			return fmt.Sprintf("%s:%x", value.Type(), value.Pointer())
		}
	}
	return fmt.Sprintf("%s:%v", value.Type(), c)
}

// mountIdentity caches the identity string of a pointer component so a steady
// Mount call does not format a new key every frame.
func (r *Runtime) mountIdentity(c Component) string {
	value := reflect.ValueOf(c)
	switch value.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		if value.IsNil() {
			break
		}
		key := value.Pointer()
		if cached, ok := r.mountIdentities[key]; ok {
			return cached
		}
		if r.mountIdentities == nil {
			r.mountIdentities = make(map[uintptr]string)
		}
		identity := fmt.Sprintf("%s:%x", value.Type(), key)
		r.mountIdentities[key] = identity
		return identity
	}
	return componentIdentity(c)
}

// retainedKind identifies one call site within a scope, and retainedKey adds
// the call position so a scope can cache its formatted child key across frames.
type retainedKind struct {
	prefix string
	id     string
}

type retainedKey struct {
	kind     retainedKind
	position int
}

func (s *Scope) retainedChild(build scopeBuild, prefix, id string) *Scope {
	if s.replayIndex == nil {
		s.replayIndex = make(map[retainedKind]int)
	}
	kind := retainedKind{prefix: prefix, id: id}
	position := s.replayIndex[kind]
	s.replayIndex[kind] = position + 1
	key := s.retainedKeys[retainedKey{kind: kind, position: position}]
	if key == "" {
		key = fmt.Sprintf("%s%s#%d", prefix, id, position)
		if s.retainedKeys == nil {
			s.retainedKeys = make(map[retainedKey]string)
		}
		s.retainedKeys[retainedKey{kind: kind, position: position}] = key
	}
	return s.childScope(key, build)
}