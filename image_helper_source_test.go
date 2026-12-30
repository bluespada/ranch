package ranch

import (
	"image"
	"sync"
	"testing"
)

// Contract for the image helper source: Resolve loads the picture once; a
// successful load returns it on every later call; a failed load records the
// fallback element and returns the same error on every later call. Resolve may
// be called from any goroutine, so the fields must be race-free without a mutex.
func TestImageHelperSourceResolve(t *testing.T) {
	t.Run("should_load_once_when_resolve_runs_twice", func(t *testing.T) {
		loads := 0
		source := &imageHelperSource{
			key: "bytes:x",
			load: func() (image.Image, error) {
				loads++
				return nil, ErrImageDecode
			},
		}

		_, _ = source.Resolve()
		_, _ = source.Resolve()

		if loads != 1 {
			t.Fatalf("load calls = %d, want 1 from the cache", loads)
		}
	})

	t.Run("should_return_the_same_error_on_every_call_after_a_failed_load", func(t *testing.T) {
		source := &imageHelperSource{
			key:  "bytes:bad",
			load: func() (image.Image, error) { return nil, ErrImageDecode },
		}
		_, firstErr := source.Resolve()

		_, secondErr := source.Resolve()

		if firstErr != ErrImageDecode {
			t.Fatalf("first Resolve() error = %v, want ErrImageDecode", firstErr)
		}
		if secondErr != firstErr {
			t.Fatalf("second Resolve() error = %v, want the exact cached %v", secondErr, firstErr)
		}
	})

	t.Run("should_return_the_same_cached_image_when_resolve_runs_twice", func(t *testing.T) {
		img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
		source := &imageHelperSource{
			key:  "bytes:ok",
			load: func() (image.Image, error) { return img, nil },
		}
		first, firstErr := source.Resolve()

		second, secondErr := source.Resolve()

		if firstErr != nil || secondErr != nil {
			t.Fatalf("Resolve() errors = %v, %v, want nil", firstErr, secondErr)
		}
		if first != img || second != first {
			t.Fatal("second Resolve() did not return the cached image")
		}
	})

	t.Run("should_be_race_free_when_two_goroutines_resolve_at_once", func(t *testing.T) {
		source := &imageHelperSource{
			key:  "bytes:race",
			load: func() (image.Image, error) { return nil, ErrImageDecode },
		}
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := 0; j < 100; j++ {
					_, _ = source.Resolve()
				}
			}()
		}
		wg.Wait()
	})
}
