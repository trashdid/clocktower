package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestEmbeddedStubHandler(t *testing.T) {
	h := NewHandler()

	t.Run("GET root returns minimal HTML shell", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Errorf("Content-Type = %q, want text/html", ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("Cache-Control = %q, want no-cache", cc)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `data-ct-theme="default"`) {
			t.Errorf("body missing data-ct-theme=\"default\": %s", body)
		}
		if !strings.Contains(body, `href="/custom.css"`) {
			t.Errorf("body missing /custom.css reference: %s", body)
		}
	})

	t.Run("HEAD root returns 200 with empty body", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodHead, "/", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("expected empty HEAD body, got %d bytes", rec.Body.Len())
		}
	})

	t.Run("blocks .gitkeep with 404", func(t *testing.T) {
		for _, target := range []string{"/.gitkeep", "/sub/.gitkeep", "/foo/../.gitkeep"} {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Errorf("GET %s status = %d, want 404", target, rec.Code)
			}
		}
	})

	t.Run("rejects non-GET/HEAD with 405", func(t *testing.T) {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
			req := httptest.NewRequest(method, "/", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s / status = %d, want 405", method, rec.Code)
			}
			if allow := rec.Header().Get("Allow"); allow != "GET, HEAD" {
				t.Errorf("%s Allow header = %q, want GET, HEAD", method, allow)
			}
		}
	})
}

func TestHandlerWithBuiltIndexHTML(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	fsys := fstest.MapFS{
		".gitkeep": {Data: []byte(""), ModTime: now},
		"index.html": {
			Data:    []byte(`<html data-ct-theme="default"><link rel="stylesheet" href="/custom.css"/></html>`),
			ModTime: now,
		},
		"assets/app.js": {
			Data:    []byte(`console.log("clocktower");`),
			ModTime: now,
		},
	}

	h := NewHandlerFromFS(fsys)

	t.Run("serves static asset", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "clocktower") {
			t.Errorf("unexpected asset body: %s", rec.Body.String())
		}
	})

	t.Run("serves index.html for SPA client routes", func(t *testing.T) {
		for _, route := range []string{"/", "/index.html", "/settings/profile"} {
			req := httptest.NewRequest(http.MethodGet, route, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("GET %s status = %d, want 200", route, rec.Code)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
				t.Errorf("GET %s Cache-Control = %q, want no-cache", route, cc)
			}
			if !strings.Contains(rec.Body.String(), `data-ct-theme="default"`) {
				t.Errorf("GET %s did not return index.html", route)
			}
		}
	})

	t.Run("still blocks .gitkeep even when index.html exists", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/.gitkeep", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET /.gitkeep status = %d, want 404", rec.Code)
		}
	})
}
