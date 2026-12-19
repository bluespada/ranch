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
	return retainedChild(func() Element { return c.Render() }, fmt.Sprintf("$mount:%s", componentIdentity(c)))
}

// Widget retains a scope keyed by its call order within the current parent scope.
func Widget(build func() Element) Element {
	if build == nil {
		return nil
	}
	return retainedChild(build, "$widget")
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
		}, "$for:"+itemKey))
	}
	return box
}

func retainedChild(build func() Element, kind string) Element {
	session := currentSession()
	if session == nil || session.scope == nil {
		return newScope(build)
	}
	return session.scope.retainedChild(build, kind)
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

func (s *Scope) retainedChild(build func() Element, kind string) *Scope {
	if s.replayIndex == nil {
		s.replayIndex = make(map[string]int)
	}
	position := s.replayIndex[kind]
	s.replayIndex[kind] = position + 1
	return s.childScope(fmt.Sprintf("%s#%d", kind, position), build)
}
