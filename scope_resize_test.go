package ranch

import (
	"testing"

	"github.com/bluespada/ranch/internal/engine"
)

func resizedEngineFrame() engine.Frame {
	frame := testEngineFrame()
	frame.Resized = true
	return frame
}

func TestScopeRebuildOnResizedFrame(t *testing.T) {
	t.Run("should_rebuild_every_scope_when_the_frame_reports_a_resize", func(t *testing.T) {
		store := NewStore(0)
		scope := &countedWidget{store: store, label: "a"}
		app := componentFunc(func() Element { return Column(Mount(scope)) })
		runtime := mountRuntime(t, app)
		prepare := runtime.prepareFrame()

		prepare(testEngineFrame())
		result := prepare(resizedEngineFrame())

		if scope.renders != 2 {
			t.Fatalf("renders = %d, want 2 after a resized frame", scope.renders)
		}
		if !result.Full {
			t.Fatal("Full = false, want true for a resized frame")
		}
	})

	t.Run("should_not_rebuild_again_when_the_next_frame_is_not_resized", func(t *testing.T) {
		store := NewStore(0)
		scope := &countedWidget{store: store, label: "a"}
		app := componentFunc(func() Element { return Column(Mount(scope)) })
		runtime := mountRuntime(t, app)
		prepare := runtime.prepareFrame()

		prepare(testEngineFrame())
		prepare(resizedEngineFrame())
		result := prepare(testEngineFrame())

		if scope.renders != 2 {
			t.Fatalf("renders = %d, want 2 without a new resize", scope.renders)
		}
		if result.Full {
			t.Fatal("Full = true, want false once the resize frame is past")
		}
	})
}
