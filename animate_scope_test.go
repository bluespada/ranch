package ranch

import "testing"

func TestAnimateShouldNotRevalidateItsParents(t *testing.T) {
	t.Run("should_keep_a_stateless_root_cached_on_animation_frames", func(t *testing.T) {
		builds := 0
		app := componentFunc(func() Element {
			builds++
			return Animate{
				Children:   []Element{Text{Child: "a"}, Text{Child: "b"}},
				DurationMs: 100,
			}
		})
		runtime := mountRuntime(t, app)
		prepare := runtime.prepareFrame()

		prepare(testEngineFrame())
		if builds != 1 {
			t.Fatalf("builds after first frame = %d, want 1", builds)
		}

		animationFrame := testEngineFrame()
		animationFrame.AnimationOnly = true
		for i := 0; i < 5; i++ {
			result := prepare(animationFrame)
			if result.Frames {
				t.Fatalf("animation frame %d reported Frames = true, want cached", i)
			}
		}
		if builds != 1 {
			t.Fatalf("builds after animation frames = %d, want 1; Animate must not revalidate the parent", builds)
		}
		allocs := testing.AllocsPerRun(50, func() {
			prepare(animationFrame)
		})
		if allocs != 0 {
			t.Fatalf("animation-only prepare allocated %v times, want 0", allocs)
		}

		result := prepare(testEngineFrame())
		if !result.Frames {
			t.Fatal("normal frame reported Frames = false, want the stateless root to render again")
		}
		if builds != 2 {
			t.Fatalf("builds after a normal frame = %d, want 2", builds)
		}
	})
}
