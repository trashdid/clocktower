package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/config"
)

type spyContainerHealthProvider struct {
	mu     sync.Mutex
	called []string
}

func (s *spyContainerHealthProvider) StatusFor(_ context.Context, containerName string) api.ContainerStatus {
	s.mu.Lock()
	s.called = append(s.called, containerName)
	s.mu.Unlock()
	return api.ContainerStatusHealthy
}

func (s *spyContainerHealthProvider) calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.called))
	copy(out, s.called)
	return out
}

func TestRegressionMultipleForwardAuthGroupsHeaders(t *testing.T) {
	router := newTestRouter(t)

	// Per RFC 9110 §5.3, proxies may emit multiple groups header lines
	// instead of a single delimited value.
	reqMe := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	reqMe.Header.Set(config.DefaultAuthHeaderUser, "alice")
	reqMe.Header.Add(config.DefaultAuthHeaderGroups, "media-users")
	reqMe.Header.Add(config.DefaultAuthHeaderGroups, "admins")

	recMe := httptest.NewRecorder()
	router.ServeHTTP(recMe, reqMe)
	if recMe.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/me = %d, want 200 (body=%s)", recMe.Code, recMe.Body.String())
	}

	var me api.MeResponse
	if err := json.Unmarshal(recMe.Body.Bytes(), &me); err != nil {
		t.Fatalf("decode /api/v1/me: %v", err)
	}
	if !me.IsAdmin {
		t.Errorf("expected IsAdmin=true when second groups header is %q, got groups=%v",
			"admins", me.Groups)
	}
	if !slices.Contains(me.Groups, "media-users") || !slices.Contains(me.Groups, "admins") {
		t.Errorf("expected both groups from multiple headers, got %v", me.Groups)
	}

	reqAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/admin/security", nil)
	reqAdmin.Header.Set(config.DefaultAuthHeaderUser, "alice")
	reqAdmin.Header.Add(config.DefaultAuthHeaderGroups, "media-users")
	reqAdmin.Header.Add(config.DefaultAuthHeaderGroups, "admins")

	recAdmin := httptest.NewRecorder()
	router.ServeHTTP(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/admin/security with multiple groups headers = %d, want 200 (body=%s)",
			recAdmin.Code, recAdmin.Body.String())
	}
}

func TestRegressionHEADPublicEndpoints(t *testing.T) {
	router := newTestRouter(t, func(d *Dependencies) {
		d.Config.CustomCSSPath = filepath.Join(fixturesDir(), "custom.css")
	})

	cases := []struct {
		path        string
		wantCT      string
		wantNosniff bool
		wantETag    bool
	}{
		{path: "/healthz", wantCT: "application/json"},
		{path: "/icons/jellyfin.svg", wantCT: "image/svg+xml", wantNosniff: true},
		{path: "/custom.css", wantCT: "text/css", wantNosniff: true, wantETag: true},
	}

	for _, tc := range cases {
		t.Run("HEAD "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("HEAD %s = %d, want 200 (body=%s)", tc.path, rec.Code, rec.Body.String())
			}
			if rec.Body.Len() != 0 {
				t.Errorf("HEAD %s returned %d body bytes, want 0", tc.path, rec.Body.Len())
			}
			if tc.wantNosniff && rec.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("HEAD %s missing X-Content-Type-Options: nosniff", tc.path)
			}
			if tc.wantETag && rec.Header().Get("ETag") == "" {
				t.Errorf("HEAD %s missing ETag header", tc.path)
			}
			if ct := rec.Header().Get("Content-Type"); tc.wantCT != "" && !strings.HasPrefix(ct, tc.wantCT) {
				t.Errorf("HEAD %s Content-Type = %q, want prefix %q", tc.path, ct, tc.wantCT)
			}
		})
	}
}

func TestRegressionDoubleSlashAssetAndHealthRoutes(t *testing.T) {
	router := newTestRouter(t, func(d *Dependencies) {
		d.Config.CustomCSSPath = filepath.Join(fixturesDir(), "custom.css")
	})

	for _, tc := range []struct {
		path   string
		wantCT string
	}{
		{path: "//healthz", wantCT: "application/json"},
		{path: "//custom.css", wantCT: "text/css"},
	} {
		t.Run("GET "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			ct := rec.Header().Get("Content-Type")
			if strings.HasPrefix(ct, "text/html") {
				t.Fatalf("GET %s fell through to SPA HTML (%d %s)", tc.path, rec.Code, ct)
			}
			if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
				t.Fatalf("GET %s = %d, want 200 or 404", tc.path, rec.Code)
			}
			if rec.Code == http.StatusOK && !strings.HasPrefix(ct, tc.wantCT) {
				t.Errorf("GET %s Content-Type = %q, want prefix %q", tc.path, ct, tc.wantCT)
			}
		})
	}
}

func TestRegressionContainerHealthOnlyForVisibleServices(t *testing.T) {
	spy := &spyContainerHealthProvider{}
	router := newTestRouter(t, func(d *Dependencies) {
		d.ContainerHealth = spy
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/services", nil)
	req.Header.Set(config.DefaultAuthHeaderUser, "bob")
	req.Header.Set(config.DefaultAuthHeaderGroups, "media-users")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/services = %d, want 200", rec.Code)
	}

	called := spy.calls()
	if len(called) != 8 {
		t.Errorf("expected StatusFor to be called 8 times for bob's visible services, got %d (%v)", len(called), called)
	}
	if !slices.Contains(called, "jellyfin") {
		t.Errorf("expected StatusFor to be called for visible container jellyfin; got %v", called)
	}
	for _, hidden := range []string{"restic-browser", "artcraft-penpot", "artcraft-forgejo", "artcraft-flamenco"} {
		if slices.Contains(called, hidden) {
			t.Errorf("StatusFor was called for hidden/unauthorized container %q: %v", hidden, called)
		}
	}
}
