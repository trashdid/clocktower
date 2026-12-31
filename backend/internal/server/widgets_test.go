package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/auth"
	"github.com/clocktower/clocktower/internal/catalog"
	"github.com/clocktower/clocktower/internal/config"
	"github.com/clocktower/clocktower/internal/widgets"
	"github.com/go-chi/chi/v5"
)

type stubModeAuthenticator struct {
	mode string
	mu   sync.Mutex
	id   auth.Identity
}

func (s *stubModeAuthenticator) setUser(username string, groups []string, isAdmin bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.id = auth.Identity{Username: username, DisplayName: username, Groups: groups, IsAdmin: isAdmin}
}

func (s *stubModeAuthenticator) Authenticate(_ context.Context, _ *http.Request) (auth.Identity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.id.Username == "" {
		return auth.Identity{}, auth.ErrUnauthenticated
	}
	return s.id, nil
}

func (s *stubModeAuthenticator) RegisterRoutes(_ chi.Router) {}
func (s *stubModeAuthenticator) SignOutURL() string          { return "/auth/logout" }
func (s *stubModeAuthenticator) ProfileURL() string          { return "" }
func (s *stubModeAuthenticator) LoginURL() string            { return "/auth/login" }
func (s *stubModeAuthenticator) Mode() string                { return s.mode }

func TestWidgetEndpointsAuthRBACAndZeroUpstreamLeak(t *testing.T) {
	var adminUpstreamHits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		adminUpstreamHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":5}`))
	}))
	defer upstream.Close()

	dir := t.TempDir()
	widgetsDir := filepath.Join(dir, "widgets")
	if err := os.MkdirAll(filepath.Join(widgetsDir, "personal"), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	if err := os.WriteFile(filepath.Join(widgetsDir, "personal", "alice.json"), []byte(`{"username":"alice","updatedAt":"`+nowStr+`","metrics":[{"label":"Fav","value":"3"}]}`), 0o600); err != nil {
		t.Fatalf("write alice widget: %v", err)
	}
	if err := os.WriteFile(filepath.Join(widgetsDir, "public-w.json"), []byte(`{"updatedAt":"`+nowStr+`","metrics":[{"label":"Up","value":"1"}]}`), 0o600); err != nil {
		t.Fatalf("write public widget: %v", err)
	}

	cfgPath := filepath.Join(dir, "services.yaml")
	yamlContent := `version: 1
groups:
  - id: "admin-grp"
    name: "Admin Group"
    allowed_groups: ["admins"]
    services:
      - id: "secret-svc"
        name: "Secret Service"
        description: "Admin only"
        url: "https://secret.example.test"
        icon: "jellyfin.svg"
        widget:
          id: "secret-http"
          title: "Secret HTTP"
          type: "http"
          template: "stat-badges"
          http:
            url: "` + upstream.URL + `/secret"
            fields:
              - label: "Count"
                path: "$.count"
widgets:
  - id: "public-w"
    title: "Public"
    type: "file"
    template: "stat-badges"
    placement: "sidebar"
  - id: "personal"
    title: "Personal"
    type: "file"
    template: "kv"
    placement: "sidebar"
    per_user: true
`
	if err := os.WriteFile(cfgPath, []byte(yamlContent), 0o600); err != nil {
		t.Fatalf("write services.yaml: %v", err)
	}

	eng, err := widgets.NewEngine(widgets.Options{
		WidgetsDir:     widgetsDir,
		MediaRefSecret: "server-test-secret",
	})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	router := newTestRouter(t, func(d *Dependencies) {
		d.Config.WidgetsDir = widgetsDir
		d.Catalog = catalog.NewCatalog(cfgPath, d.Logger)
		d.Widgets = eng
	})

	// Unauthenticated requests MUST fail closed with 401 (including media without ?ref=).
	for _, path := range []string{
		"/api/v1/widgets",
		"/api/v1/widgets/public-w",
		"/api/v1/widgets/public-w/media?ref=abc",
		"/api/v1/widgets/public-w/media",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("unauth GET %s = %d, want 401 (body=%s)", path, rec.Code, rec.Body.String())
		}
	}

	// Non-admin bob sees public-w + personal (missing), NEVER secret-http, and triggers ZERO upstream hits.
	reqBobList := httptest.NewRequest(http.MethodGet, "/api/v1/widgets", nil)
	reqBobList.Header.Set(config.DefaultAuthHeaderUser, "bob")
	reqBobList.Header.Set(config.DefaultAuthHeaderGroups, "media-users")
	recBobList := httptest.NewRecorder()
	router.ServeHTTP(recBobList, reqBobList)
	if recBobList.Code != http.StatusOK {
		t.Fatalf("bob GET /api/v1/widgets = %d, want 200 (body=%s)", recBobList.Code, recBobList.Body.String())
	}
	var bobList api.WidgetsResponse
	if err := json.Unmarshal(recBobList.Body.Bytes(), &bobList); err != nil {
		t.Fatalf("decode bob list: %v", err)
	}
	if len(bobList.Widgets) != 2 {
		t.Fatalf("bob widget count = %d, want 2", len(bobList.Widgets))
	}
	if adminUpstreamHits.Load() != 0 {
		t.Fatalf("bob triggered %d upstream hits on admin-only widget!", adminUpstreamHits.Load())
	}

	// Bob direct GET /api/v1/widgets/secret-http -> 403.
	reqBobSecret := httptest.NewRequest(http.MethodGet, "/api/v1/widgets/secret-http", nil)
	reqBobSecret.Header.Set(config.DefaultAuthHeaderUser, "bob")
	reqBobSecret.Header.Set(config.DefaultAuthHeaderGroups, "media-users")
	recBobSecret := httptest.NewRecorder()
	router.ServeHTTP(recBobSecret, reqBobSecret)
	if recBobSecret.Code != http.StatusForbidden {
		t.Errorf("bob GET secret-http = %d, want 403", recBobSecret.Code)
	}

	// Bob GET unknown widget -> 404.
	reqBobMissing := httptest.NewRequest(http.MethodGet, "/api/v1/widgets/does-not-exist", nil)
	reqBobMissing.Header.Set(config.DefaultAuthHeaderUser, "bob")
	recBobMissing := httptest.NewRecorder()
	router.ServeHTTP(recBobMissing, reqBobMissing)
	if recBobMissing.Code != http.StatusNotFound {
		t.Errorf("bob GET unknown = %d, want 404", recBobMissing.Code)
	}

	// Bob media on restricted widget -> 403.
	reqBobMedia := httptest.NewRequest(http.MethodGet, "/api/v1/widgets/secret-http/media?ref=anything", nil)
	reqBobMedia.Header.Set(config.DefaultAuthHeaderUser, "bob")
	recBobMedia := httptest.NewRecorder()
	router.ServeHTTP(recBobMedia, reqBobMedia)
	if recBobMedia.Code != http.StatusForbidden {
		t.Errorf("bob GET secret-http/media = %d, want 403", recBobMedia.Code)
	}

	// Admin alice sees all 3 widgets including secret-http.
	reqAliceList := httptest.NewRequest(http.MethodGet, "/api/v1/widgets", nil)
	reqAliceList.Header.Set(config.DefaultAuthHeaderUser, "alice")
	reqAliceList.Header.Set(config.DefaultAuthHeaderGroups, "admins")
	recAliceList := httptest.NewRecorder()
	router.ServeHTTP(recAliceList, reqAliceList)
	if recAliceList.Code != http.StatusOK {
		t.Fatalf("alice GET /api/v1/widgets = %d, want 200", recAliceList.Code)
	}
	var aliceList api.WidgetsResponse
	if err := json.Unmarshal(recAliceList.Body.Bytes(), &aliceList); err != nil {
		t.Fatalf("decode alice list: %v", err)
	}
	if len(aliceList.Widgets) != 3 {
		t.Fatalf("alice widget count = %d, want 3", len(aliceList.Widgets))
	}
	if adminUpstreamHits.Load() != 1 {
		t.Errorf("expected 1 upstream hit for admin, got %d", adminUpstreamHits.Load())
	}
}

func TestWidgetEndpointsOIDCRBACParity(t *testing.T) {
	dir := t.TempDir()
	widgetsDir := filepath.Join(dir, "widgets")
	if err := os.MkdirAll(widgetsDir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	if err := os.WriteFile(filepath.Join(widgetsDir, "adm.json"), []byte(`{"updatedAt":"`+nowStr+`","metrics":[{"label":"A","value":"1"}]}`), 0o600); err != nil {
		t.Fatalf("write adm: %v", err)
	}
	cfgPath := filepath.Join(dir, "services.yaml")
	if err := os.WriteFile(cfgPath, []byte(`version: 1
widgets:
  - id: "adm"
    title: "Admin"
    type: "file"
    template: "stat-badges"
    placement: "sidebar"
    admin_only: true
`), 0o600); err != nil {
		t.Fatalf("write cfg: %v", err)
	}

	eng, err := widgets.NewEngine(widgets.Options{WidgetsDir: widgetsDir})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	// Verify handler enforces identical RBAC via injected auth.Identity regardless of auth mode.
	fakeAuth := &stubModeAuthenticator{mode: config.AuthModeOIDC}
	router := newTestRouter(t, func(d *Dependencies) {
		d.Auth = fakeAuth
		d.Catalog = catalog.NewCatalog(cfgPath, d.Logger)
		d.Widgets = eng
	})

	fakeAuth.setUser("bob", []string{"users"}, false)
	recBob := httptest.NewRecorder()
	router.ServeHTTP(recBob, httptest.NewRequest(http.MethodGet, "/api/v1/widgets/adm", nil))
	if recBob.Code != http.StatusForbidden {
		t.Errorf("oidc bob GET admin widget = %d, want 403", recBob.Code)
	}

	fakeAuth.setUser("alice", []string{"admins"}, true)
	recAlice := httptest.NewRecorder()
	router.ServeHTTP(recAlice, httptest.NewRequest(http.MethodGet, "/api/v1/widgets/adm", nil))
	if recAlice.Code != http.StatusOK {
		t.Errorf("oidc alice GET admin widget = %d, want 200", recAlice.Code)
	}
}

