package element

import (
	stdimage "image"
	"sync"
	"testing"
)

// Contract for the cached image source: Resolve loads the picture once and
// returns the cached picture or error on every later call. Resolve may be called
// from any goroutine, so the lazy load and the cached result must be race-free
// without a mutex.
func TestCachedImageSourceResolve(t *testing.T) {
	t.Run("should_load_once_when_resolve_runs_twice", func(t *testing.T) {
		loads := 0
		source := &cachedImageSource{
			key: "x",
			load: func() (stdimage.Image, error) {
				loads++
				return nil, nil
			},
		}

		_, _ = source.Resolve()
		_, _ = source.Resolve()

		if loads != 1 {
			t.Fatalf("load calls = %d, want 1 from the cache", loads)
		}
	})

	t.Run("should_return_the_load_error_on_every_later_resolve", func(t *testing.T) {
		source := &cachedImageSource{
			key:  "err",
			load: func() (stdimage.Image, error) { return nil, ErrImageDecode },
		}
		_, first := source.Resolve()

		_, second := source.Resolve()

		if first != ErrImageDecode {
			t.Fatalf("first Resolve() error = %v, want ErrImageDecode", first)
		}
		if second != ErrImageDecode {
			t.Fatalf("second Resolve() error = %v, want the cached ErrImageDecode", second)
		}
	})

	t.Run("should_be_race_free_when_two_goroutines_resolve_at_once", func(t *testing.T) {
		source := &cachedImageSource{
			key: "race",
			load: func() (stdimage.Image, error) {
				return nil, nil
			},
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
