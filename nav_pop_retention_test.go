package ranch

import (
	"runtime"
	"testing"
)

// Contract for a popped route: the navigator drops its references to the route
// component, so a popped component can be garbage collected. The route slice
// backpointer and the deferred close callbacks must not retain it.
func TestPoppedRouteReleasesComponent(t *testing.T) {
	t.Run("should_let_a_popped_component_be_collected", func(t *testing.T) {
		rt := newNavRuntime(t, &navRoot{})
		collected := make(chan struct{})
		func() {
			page := &navTestPage{label: "page"}
			runtime.SetFinalizer(page, func(*navTestPage) { close(collected) })
			rt.nav.pushRoute(page, nil, navPage, nil)
			rt.nav.snapshot()
			rt.nav.closeTop(nil)
			rt.nav.prepare()
		}()
		for i := 0; i < 10; i++ {
			runtime.GC()
			select {
			case <-collected:
				return
			default:
				runtime.Gosched()
			}
		}
		t.Fatal("popped route component was not collected: navigator still holds a reference")
	})
}
