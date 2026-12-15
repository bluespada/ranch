package element

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestImageErrors(t *testing.T) {
	t.Run("should_classify_data_url_failures", func(t *testing.T) {
		cases := []struct {
			name string
			data string
			want error
		}{
			{name: "missing comma", data: "data:image/png;base64", want: ErrImageMalformedDataURL},
			{name: "not base64", data: "data:image/png,plain", want: ErrImageDataURLNotBase64},
			{name: "invalid payload", data: "not base64!", want: ErrImageInvalidBase64},
		}
		for _, test := range cases {
			t.Run(test.name, func(t *testing.T) {
				if _, err := decodeBase64Image(test.data); !errors.Is(err, test.want) {
					t.Fatalf("decodeBase64Image() error = %v, want %v", err, test.want)
				}
			})
		}
	})

	t.Run("should_classify_a_decode_failure", func(t *testing.T) {
		if _, err := decodeImageBytes([]byte("not an image")); !errors.Is(err, ErrImageDecode) {
			t.Fatalf("decodeImageBytes() error = %v, want ErrImageDecode", err)
		}
	})

	t.Run("should_classify_placeholder_box_failures", func(t *testing.T) {
		img := patternedImage(2, 2)
		if _, err := kittyTransmission(img, 1, 0, 1); !errors.Is(err, ErrImageEmptyBox) {
			t.Fatalf("empty box error = %v, want ErrImageEmptyBox", err)
		}
		if _, err := kittyTransmission(img, 1, len(kittyDiacritics)+1, 1); !errors.Is(err, ErrImageBoxTooLarge) {
			t.Fatalf("oversized box error = %v, want ErrImageBoxTooLarge", err)
		}
	})

	t.Run("should_carry_the_http_status_code", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "nope", http.StatusServiceUnavailable)
		}))
		defer server.Close()

		_, err := ImageNetwork(server.URL).Resolve()
		if !errors.Is(err, ErrImageHTTPStatus) {
			t.Fatalf("Resolve() error = %v, want ErrImageHTTPStatus", err)
		}
		var status *ImageHTTPError
		if !errors.As(err, &status) {
			t.Fatalf("Resolve() error = %v, want *ImageHTTPError", err)
		}
		if status.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("StatusCode = %d, want %d", status.StatusCode, http.StatusServiceUnavailable)
		}
	})
}
