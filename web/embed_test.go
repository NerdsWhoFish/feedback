package web

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"testing"
)

func TestEmbeddedPortal(t *testing.T) {
	index, err := assets.ReadFile("dist/index.html")
	if errors.Is(err, fs.ErrNotExist) && os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("build the portal with pnpm --dir web build to test the embedded bundle")
	}
	if err != nil {
		t.Fatal(err)
	}
	bundle := regexp.MustCompile(`<script[^>]+src="(/assets/[^"]+\.js)"`).FindSubmatch(index)
	if bundle == nil {
		t.Fatal("portal index does not reference a JavaScript bundle")
	}
	bundlePath := string(bundle[1])
	handler := Handler()
	for _, path := range []string{"/", "/s/example-status-token"} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), index) {
				t.Errorf("GET %s returned %d, want 200 with the embedded portal index", path, response.Code)
			}
			if cache := response.Header().Get("Cache-Control"); cache != "no-store" {
				t.Errorf("GET %s Cache-Control = %q, want no-store", path, cache)
			}
		})
	}
	t.Run("javascript bundle", func(t *testing.T) {
		want, err := assets.ReadFile("dist" + bundlePath)
		if err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, bundlePath, nil))
		if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), want) {
			t.Errorf("GET %s returned %d, want 200 with the embedded JavaScript bundle", bundlePath, response.Code)
		}
		if cache := response.Header().Get("Cache-Control"); cache != "public, max-age=31536000, immutable" {
			t.Errorf("GET %s Cache-Control = %q, want a one-year immutable cache", bundlePath, cache)
		}
	})
}
