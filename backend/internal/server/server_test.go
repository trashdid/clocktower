package server

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/adapters"
	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/auth"
	"github.com/clocktower/clocktower/internal/catalog"
	"github.com/clocktower/clocktower/internal/config"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func fixturesDir() string {
	return filepath.Join("..", "..", "..", "fixtures")
}

type spySecurityAdapter struct {
	called atomic.Int32
}

func (s *spySecurityAdapter) GetStatus(_ context.Context) api.SecurityStatusResponse {
	s.called.Add(1)
	return adapters.StubSecurityAdapter{}.GetStatus(context.Background())
}

type spyBackupAdapter struct {
	called atomic.Int32
}

func (s *spyBackupAdapter) GetStatus(_ context.Context) api.BackupStatusResponse {
	s.called.Add(1)
	return adapters.StubBackupAdapter{}.GetStatus(context.Background())
}

type spyUpdatesAdapter struct {
	getCalled     atomic.Int32
	refreshCalled atomic.Int32
	refreshFn     func(ctx context.Context, requestedBy string) (*api.UpdateRefreshResponse, int, *api.ErrorResponse)
}

func (s *spyUpdatesAdapter) GetStatus(_ context.Context) api.UpdatesStatusResponse {
	s.getCalled.Add(1)
	return adapters.StubUpdatesAdapter{}.GetStatus(context.Background())
}

func (s *spyUpdatesAdapter) TriggerRefresh(ctx context.Context, requestedBy string) (*api.UpdateRefreshResponse, int, *api.ErrorResponse) {
	s.refreshCalled.Add(1)
	if s.refreshFn != nil {
		return s.refreshFn(ctx, requestedBy)
	}
	return adapters.StubUpdatesAdapter{}.TriggerRefresh(ctx, requestedBy)
}

func newTestRouter(t *testing.T, opts ...func(*Dependencies)) http.Handler {
	t.Helper()
	cfg := config.Config{
		AuthMode:            config.AuthModeForwardAuth,
		AdminGroup:          config.DefaultAdminGroup,
		AdminUser:           "designated-admin",
		AuthSignOutURL:      config.DefaultForwardAuthSignOutURL,
		AuthHeaderUser:      config.DefaultAuthHeaderUser,
		AuthHeaderGroups:    config.DefaultAuthHeaderGroups,
		AuthHeaderName:      config.DefaultAuthHeaderName,
		AuthHeaderEmail:     config.DefaultAuthHeaderEmail,
		AuthHeaderAvatar:    config.DefaultAuthHeaderAvatar,
		AuthGroupDelimiters: config.DefaultAuthGroupDelimiters,
		ServicesConfigPath:  filepath.Join(fixturesDir(), "services.yaml"),
		IconsDir:            filepath.Join(fixturesDir(), "icons"),
		WeatherLocationName: config.DefaultWeatherLocationName,
	}
	deps := Dependencies{
		Config: cfg,
		Logger: discardLogger(),
	}
	for _, opt := range opts {
		opt(&deps)
	}
	return NewRouter(deps)
}

func assertJSONError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) api.ErrorResponse {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body=%s)", rec.Code, wantStatus, rec.Body.String())
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json (body=%s)", ct, rec.Body.String())
	}
	var errResp api.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("invalid JSON ErrorResponse: %v (body=%s)", err, rec.Body.String())
	}
	if errResp.Code == "" || errResp.Message == "" {
		t.Fatalf("expected non-empty error code and message, got %+v", errResp)
	}
	if wantCode != "" && errResp.Code != wantCode {
		t.Fatalf("error code = %q, want %q", errResp.Code, wantCode)
	}
	return errResp
}

func TestPublicEndpointsWithoutAuth(t *testing.T) {
	fixedTime := time.Date(2026, 12, 28, 22, 30, 0, 0, time.UTC)
	router := newTestRouter(t, func(d *Dependencies) {
		d.Now = func() time.Time { return fixedTime }
		d.Config.ServicesConfigPath = filepath.Join(t.TempDir(), "secret-services.yaml")
	})

	recHealth := httptest.NewRecorder()
	router.ServeHTTP(recHealth, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recHealth.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d, want 200", recHealth.Code)
	}
	if strings.Contains(recHealth.Body.String(), "secret-services") {
		t.Fatalf("/healthz leaked internal config path: %s", recHealth.Body.String())
	}
	var health api.HealthResponse
	if err := json.Unmarshal(recHealth.Body.Bytes(), &health); err != nil {
		t.Fatalf("decode healthz: %v", err)
	}
	if health.Status != api.HealthResponseStatusOk || !health.Timestamp.Equal(fixedTime) {
		t.Fatalf("unexpected healthz payload: %+v", health)
	}

	recIcon := httptest.NewRecorder()
	router.ServeHTTP(recIcon, httptest.NewRequest(http.MethodGet, "/icons/jellyfin.svg", nil))
	if recIcon.Code != http.StatusOK {
		t.Fatalf("GET /icons/jellyfin.svg = %d, want 200", recIcon.Code)
	}
	if got := recIcon.Header().Get("Content-Type"); got != "image/svg+xml" {
		t.Errorf("icon Content-Type = %q, want image/svg+xml", got)
	}
	if got := recIcon.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("icon X-Content-Type-Options = %q, want nosniff", got)
	}

	recCSS := httptest.NewRecorder()
	router.ServeHTTP(recCSS, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
	if recCSS.Code != http.StatusOK {
		t.Fatalf("GET /custom.css = %d, want 200", recCSS.Code)
	}
	if recCSS.Body.String() != catalog.CustomCSSFallback {
		t.Errorf("unexpected custom.css body: %q", recCSS.Body.String())
	}

	for _, p := range []string{"/", "/settings"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", p, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `data-ct-theme="default"`) {
			t.Errorf("GET %s missing default theme attribute: %s", p, rec.Body.String())
		}
	}
	recKeep := httptest.NewRecorder()
	router.ServeHTTP(recKeep, httptest.NewRequest(http.MethodGet, "/.gitkeep", nil))
	if recKeep.Code != http.StatusNotFound {
		t.Errorf("GET /.gitkeep = %d, want 404", recKeep.Code)
	}
}

func TestFailClosedRBACAcrossAllAPIRoutes(t *testing.T) {
	secSpy := &spySecurityAdapter{}
	bakSpy := &spyBackupAdapter{}
	updSpy := &spyUpdatesAdapter{}

	router := newTestRouter(t, func(d *Dependencies) {
		d.Security = secSpy
		d.Backup = bakSpy
		d.Updates = updSpy
	})

	allAPIRoutes := []struct {
		method    string
		path      string
		admin     bool
		telemetry bool
	}{
		{http.MethodGet, "/api/v1/me", false, false},
		{http.MethodGet, "/api/v1/services", false, false},
		{http.MethodGet, "/api/v1/telemetry", false, true},
		{http.MethodGet, "/api/v1/weather", false, false},
		{http.MethodGet, "/api/v1/media/highlights", false, false},
		{http.MethodGet, "/api/v1/admin/security", true, false},
		{http.MethodGet, "/api/v1/admin/backups", true, false},
		{http.MethodGet, "/api/v1/admin/updates", true, false},
		{http.MethodPost, "/api/v1/admin/updates/refresh", true, false},
		{http.MethodGet, "/api/v1/admin/shortcuts", true, false},
	}

	for _, route := range allAPIRoutes {
		for _, hdrVal := range []string{"", "   \t "} {
			req := httptest.NewRequest(route.method, route.path, nil)
			if hdrVal != "" {
				req.Header.Set(config.DefaultAuthHeaderUser, hdrVal)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			assertJSONError(t, rec, http.StatusUnauthorized, "unauthorized")
		}
	}

	for _, route := range allAPIRoutes {
		req := httptest.NewRequest(route.method, route.path, nil)
		req.Header.Set(config.DefaultAuthHeaderUser, "bob")
		req.Header.Set(config.DefaultAuthHeaderGroups, "media-users")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if route.admin || route.telemetry {
			assertJSONError(t, rec, http.StatusForbidden, "forbidden")
		} else if rec.Code != http.StatusOK {
			t.Fatalf("bob %s %s = %d, want 200 (body=%s)", route.method, route.path, rec.Code, rec.Body.String())
		}
	}

	if secSpy.called.Load() != 0 || bakSpy.called.Load() != 0 || updSpy.getCalled.Load() != 0 || updSpy.refreshCalled.Load() != 0 {
		t.Fatalf("admin adapters were invoked for non-admin user: sec=%d bak=%d updGet=%d updRef=%d",
			secSpy.called.Load(), bakSpy.called.Load(), updSpy.getCalled.Load(), updSpy.refreshCalled.Load())
	}

	for _, caller := range []struct {
		user   string
		groups string
	}{
		{"alice", "admins|artcraft"},
		{"designated-admin", "media-users"},
	} {
		for _, route := range allAPIRoutes {
			if !route.admin {
				continue
			}
			req := httptest.NewRequest(route.method, route.path, nil)
			req.Header.Set(config.DefaultAuthHeaderUser, caller.user)
			req.Header.Set(config.DefaultAuthHeaderGroups, caller.groups)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if route.path == "/api/v1/admin/updates/refresh" {
				assertJSONError(t, rec, http.StatusInternalServerError, "updates_refresh_unavailable")
			} else if rec.Code != http.StatusOK {
				t.Fatalf("admin %q %s %s = %d, want 200 (body=%s)", caller.user, route.method, route.path, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestUndefinedAPIRoutesAndMethodNotAllowedIsolation(t *testing.T) {
	router := newTestRouter(t)

	for _, path := range []string{"/api", "/api/", "/api/v1/does-not-exist"} {
		recUnauth := httptest.NewRecorder()
		router.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodGet, path, nil))
		assertJSONError(t, recUnauth, http.StatusUnauthorized, "unauthorized")

		reqAuth := httptest.NewRequest(http.MethodGet, path, nil)
		reqAuth.Header.Set(config.DefaultAuthHeaderUser, "bob")
		reqAuth.Header.Set(config.DefaultAuthHeaderGroups, "media-users")
		recAuth := httptest.NewRecorder()
		router.ServeHTTP(recAuth, reqAuth)
		assertJSONError(t, recAuth, http.StatusNotFound, "not_found")
	}

	for _, path := range []string{"/api/v1/admin", "/api/v1/admin/", "/api/v1/admin/does-not-exist"} {
		recUnauth := httptest.NewRecorder()
		router.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodGet, path, nil))
		assertJSONError(t, recUnauth, http.StatusUnauthorized, "unauthorized")

		reqBob := httptest.NewRequest(http.MethodGet, path, nil)
		reqBob.Header.Set(config.DefaultAuthHeaderUser, "bob")
		reqBob.Header.Set(config.DefaultAuthHeaderGroups, "media-users")
		recBob := httptest.NewRecorder()
		router.ServeHTTP(recBob, reqBob)
		assertJSONError(t, recBob, http.StatusForbidden, "forbidden")

		reqAlice := httptest.NewRequest(http.MethodGet, path, nil)
		reqAlice.Header.Set(config.DefaultAuthHeaderUser, "alice")
		reqAlice.Header.Set(config.DefaultAuthHeaderGroups, "admins")
		recAlice := httptest.NewRecorder()
		router.ServeHTTP(recAlice, reqAlice)
		assertJSONError(t, recAlice, http.StatusNotFound, "not_found")
	}

	// Unmatched /auth/* returns 404 JSON instead of SPA HTML.
	recAuthNotFound := httptest.NewRecorder()
	router.ServeHTTP(recAuthNotFound, httptest.NewRequest(http.MethodGet, "/auth/unknown", nil))
	assertJSONError(t, recAuthNotFound, http.StatusNotFound, "not_found")

	rec405Unauth := httptest.NewRecorder()
	router.ServeHTTP(rec405Unauth, httptest.NewRequest(http.MethodPost, "/api/v1/me", nil))
	assertJSONError(t, rec405Unauth, http.StatusUnauthorized, "unauthorized")

	reqMePostBob := httptest.NewRequest(http.MethodPost, "/api/v1/me", nil)
	reqMePostBob.Header.Set(config.DefaultAuthHeaderUser, "bob")
	rec405Bob := httptest.NewRecorder()
	router.ServeHTTP(rec405Bob, reqMePostBob)
	assertJSONError(t, rec405Bob, http.StatusMethodNotAllowed, "method_not_allowed")

	reqAdminPostBob := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/security", nil)
	reqAdminPostBob.Header.Set(config.DefaultAuthHeaderUser, "bob")
	reqAdminPostBob.Header.Set(config.DefaultAuthHeaderGroups, "media-users")
	recAdmin403 := httptest.NewRecorder()
	router.ServeHTTP(recAdmin403, reqAdminPostBob)
	assertJSONError(t, recAdmin403, http.StatusForbidden, "forbidden")

	reqAdminPostAlice := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/security", nil)
	reqAdminPostAlice.Header.Set(config.DefaultAuthHeaderUser, "alice")
	reqAdminPostAlice.Header.Set(config.DefaultAuthHeaderGroups, "admins")
	recAdmin405 := httptest.NewRecorder()
	router.ServeHTTP(recAdmin405, reqAdminPostAlice)
	assertJSONError(t, recAdmin405, http.StatusMethodNotAllowed, "method_not_allowed")

	recHealth405 := httptest.NewRecorder()
	router.ServeHTTP(recHealth405, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	assertJSONError(t, recHealth405, http.StatusMethodNotAllowed, "method_not_allowed")
}

func TestGetMeForwardAuthAndNativeOIDCEndToEnd(t *testing.T) {
	t.Run("forward_auth headers with avatar and fallback", func(t *testing.T) {
		router := newTestRouter(t, func(d *Dependencies) {
			d.Config.AuthProfileURL = "https://idp.home.example.test/account"
			d.Config.AuthSignOutURL = "/logout"
		})

		reqAlice := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		reqAlice.Header.Set(config.DefaultAuthHeaderUser, "alice")
		reqAlice.Header.Set(config.DefaultAuthHeaderName, "Alice Admin")
		reqAlice.Header.Set(config.DefaultAuthHeaderEmail, "alice@example.test")
		reqAlice.Header.Set(config.DefaultAuthHeaderAvatar, "https://idp.home.example.test/avatars/alice.png")
		reqAlice.Header.Set(config.DefaultAuthHeaderGroups, "admins|artcraft")
		recAlice := httptest.NewRecorder()
		router.ServeHTTP(recAlice, reqAlice)
		if recAlice.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/me alice = %d, want 200 (%s)", recAlice.Code, recAlice.Body.String())
		}
		var meAlice api.MeResponse
		if err := json.Unmarshal(recAlice.Body.Bytes(), &meAlice); err != nil {
			t.Fatal(err)
		}
		if !meAlice.IsAdmin || meAlice.Initials != "AA" || meAlice.AvatarUrl == nil || *meAlice.AvatarUrl != "https://idp.home.example.test/avatars/alice.png" {
			t.Fatalf("unexpected alice MeResponse: %+v", meAlice)
		}
		if meAlice.ProfileUrl == nil || *meAlice.ProfileUrl != "https://idp.home.example.test/account" {
			t.Errorf("unexpected ProfileUrl: %v", meAlice.ProfileUrl)
		}
		if meAlice.SignOutUrl != "/logout" {
			t.Errorf("unexpected SignOutUrl: %q", meAlice.SignOutUrl)
		}

		reqBob := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		reqBob.Header.Set(config.DefaultAuthHeaderUser, "bob")
		reqBob.Header.Set(config.DefaultAuthHeaderName, "Bob Member")
		recBob := httptest.NewRecorder()
		router.ServeHTTP(recBob, reqBob)
		if recBob.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/me bob = %d", recBob.Code)
		}
		if strings.Contains(recBob.Body.String(), `"groups":null`) {
			t.Fatalf("groups must serialize as [], not null: %s", recBob.Body.String())
		}
		var meBob api.MeResponse
		if err := json.Unmarshal(recBob.Body.Bytes(), &meBob); err != nil {
			t.Fatal(err)
		}
		if meBob.IsAdmin || meBob.AvatarUrl != nil || meBob.Initials != "BM" {
			t.Fatalf("unexpected bob MeResponse: %+v", meBob)
		}
	})

	t.Run("native oidc mode full router flow", func(t *testing.T) {
		rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		aliceUI, err := os.ReadFile(filepath.Join(fixturesDir(), "auth", "userinfo-alice.json"))
		if err != nil {
			t.Fatal(err)
		}

		var lastNonce string
		var idpURL string
		idpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/.well-known/openid-configuration":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"issuer":                 idpURL,
					"authorization_endpoint": idpURL + "/authorize",
					"token_endpoint":         idpURL + "/token",
					"userinfo_endpoint":      idpURL + "/userinfo",
					"jwks_uri":               idpURL + "/jwks",
					"end_session_endpoint":   idpURL + "/end-session",
				})
			case "/jwks":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"keys": []map[string]any{{
						"kty": "RSA",
						"use": "sig",
						"kid": "k1",
						"n":   base64.RawURLEncoding.EncodeToString(rsaKey.N.Bytes()),
						"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(rsaKey.E)).Bytes()),
					}},
				})
			case "/token":
				hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1"})
				pay, _ := json.Marshal(map[string]any{
					"iss":                idpURL,
					"sub":                "00000000-0000-0000-0000-000000000001",
					"aud":                "clocktower-oidc",
					"exp":                time.Now().Add(10 * time.Minute).Unix(),
					"nonce":              lastNonce,
					"preferred_username": "alice",
				})
				signingInput := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(pay)
				sum := sha256.Sum256([]byte(signingInput))
				sig, _ := rsa.SignPKCS1v15(rand.Reader, rsaKey, crypto.SHA256, sum[:])
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token": "tok-alice",
					"token_type":   "Bearer",
					"id_token":     signingInput + "." + base64.RawURLEncoding.EncodeToString(sig),
				})
			case "/userinfo":
				_, _ = w.Write(aliceUI)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer idpSrv.Close()
		idpURL = idpSrv.URL

		router := newTestRouter(t, func(d *Dependencies) {
			d.Config.AuthMode = config.AuthModeOIDC
			d.Config.OIDCIssuerURL = idpURL
			d.Config.OIDCClientID = "clocktower-oidc"
			d.Config.OIDCRedirectURL = "http://localhost:3000/auth/callback"
			d.Config.OIDCSessionSecret = "router-oidc-test-secret"
			d.Config.AuthSignOutURL = config.DefaultOIDCSignOutURL
			d.Config.AdminGroup = "admins"
		})

		// Unauthenticated API request fails closed with 401 JSON (never 302 redirect).
		recUnauth := httptest.NewRecorder()
		router.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
		assertJSONError(t, recUnauth, http.StatusUnauthorized, "unauthorized")

		// Login -> Callback -> Session cookie -> /api/v1/me + /api/v1/admin/security.
		recLogin := httptest.NewRecorder()
		router.ServeHTTP(recLogin, httptest.NewRequest(http.MethodGet, "/auth/login", nil))
		if recLogin.Code != http.StatusFound {
			t.Fatalf("GET /auth/login = %d, want 302", recLogin.Code)
		}
		loc, _ := url.Parse(recLogin.Header().Get("Location"))
		lastNonce = loc.Query().Get("nonce")

		cbReq := httptest.NewRequest(http.MethodGet, "/auth/callback?code=ok&state="+url.QueryEscape(loc.Query().Get("state")), nil)
		for _, c := range recLogin.Result().Cookies() {
			cbReq.AddCookie(c)
		}
		recCB := httptest.NewRecorder()
		router.ServeHTTP(recCB, cbReq)
		if recCB.Code != http.StatusFound {
			t.Fatalf("GET /auth/callback = %d, want 302 (%s)", recCB.Code, recCB.Body.String())
		}

		var sessCookie *http.Cookie
		for _, c := range recCB.Result().Cookies() {
			if c.Name == config.DefaultOIDCCookieName && c.Value != "" {
				sessCookie = c
			}
		}
		if sessCookie == nil {
			t.Fatal("missing OIDC session cookie")
		}

		reqMe := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		reqMe.AddCookie(sessCookie)
		recMe := httptest.NewRecorder()
		router.ServeHTTP(recMe, reqMe)
		if recMe.Code != http.StatusOK {
			t.Fatalf("OIDC GET /api/v1/me = %d (%s)", recMe.Code, recMe.Body.String())
		}
		var me api.MeResponse
		if err := json.Unmarshal(recMe.Body.Bytes(), &me); err != nil {
			t.Fatal(err)
		}
		if me.Username != "alice" || !me.IsAdmin || me.SignOutUrl != "/auth/logout" || me.AvatarUrl == nil {
			t.Fatalf("unexpected OIDC MeResponse: %+v", me)
		}

		reqAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/admin/security", nil)
		reqAdmin.AddCookie(sessCookie)
		recAdmin := httptest.NewRecorder()
		router.ServeHTTP(recAdmin, reqAdmin)
		if recAdmin.Code != http.StatusOK {
			t.Fatalf("OIDC GET /api/v1/admin/security = %d, want 200", recAdmin.Code)
		}
	})
}

func TestGetServicesRBACAndLiveReloadAnd503(t *testing.T) {
	router := newTestRouter(t)

	reqAlice := httptest.NewRequest(http.MethodGet, "/api/v1/services", nil)
	reqAlice.Header.Set(config.DefaultAuthHeaderUser, "alice")
	reqAlice.Header.Set(config.DefaultAuthHeaderGroups, "admins|artcraft")
	recAlice := httptest.NewRecorder()
	router.ServeHTTP(recAlice, reqAlice)
	if recAlice.Code != http.StatusOK {
		t.Fatalf("alice /api/v1/services = %d", recAlice.Code)
	}
	var aliceServices api.ServicesResponse
	if err := json.Unmarshal(recAlice.Body.Bytes(), &aliceServices); err != nil {
		t.Fatal(err)
	}
	aliceTotal := 0
	for _, g := range aliceServices.Groups {
		aliceTotal += len(g.Services)
	}
	if len(aliceServices.Groups) != 3 || aliceTotal != 25 {
		t.Fatalf("alice got %d groups / %d services, want 3 / 25", len(aliceServices.Groups), aliceTotal)
	}

	reqBob := httptest.NewRequest(http.MethodGet, "/api/v1/services", nil)
	reqBob.Header.Set(config.DefaultAuthHeaderUser, "bob")
	reqBob.Header.Set(config.DefaultAuthHeaderGroups, "media-users")
	recBob := httptest.NewRecorder()
	router.ServeHTTP(recBob, reqBob)
	if recBob.Code != http.StatusOK {
		t.Fatalf("bob /api/v1/services = %d", recBob.Code)
	}
	bobBody := recBob.Body.String()
	for _, forbidden := range []string{"restic-browser", "restic.home.example.test", "artcraft-creative-suite", "penpot.home.example.test"} {
		if strings.Contains(bobBody, forbidden) {
			t.Fatalf("bob /api/v1/services leaked %q: %s", forbidden, bobBody)
		}
	}

	dir := t.TempDir()
	missingPath := filepath.Join(dir, "missing-services.yaml")
	router503 := newTestRouter(t, func(d *Dependencies) {
		d.Config.ServicesConfigPath = missingPath
	})
	rec503 := httptest.NewRecorder()
	req503 := httptest.NewRequest(http.MethodGet, "/api/v1/services", nil)
	req503.Header.Set(config.DefaultAuthHeaderUser, "alice")
	router503.ServeHTTP(rec503, req503)
	assertJSONError(t, rec503, http.StatusServiceUnavailable, "catalog_unavailable")
	if strings.Contains(rec503.Body.String(), missingPath) {
		t.Fatalf("503 response leaked filesystem path: %s", rec503.Body.String())
	}

	svcPath := filepath.Join(dir, "services.yaml")
	v1 := `
version: 1
title: "Live"
groups:
  - id: "core"
    name: "Core"
    services:
      - id: "s1"
        name: "S1"
        description: "One"
        url: "https://s1.example.test"
        icon: "s1.svg"
`
	t1 := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	if err := os.WriteFile(svcPath, []byte(v1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(svcPath, t1, t1); err != nil {
		t.Fatal(err)
	}

	liveRouter := newTestRouter(t, func(d *Dependencies) {
		d.Config.ServicesConfigPath = svcPath
	})

	rec1 := httptest.NewRecorder()
	liveRouter.ServeHTTP(rec1, req503)
	if rec1.Code != http.StatusOK || !strings.Contains(rec1.Body.String(), `"s1"`) {
		t.Fatalf("v1 load unexpected: %d %s", rec1.Code, rec1.Body.String())
	}

	v2 := v1 + `
      - id: "s2"
        name: "S2"
        description: "Two"
        url: "https://s2.example.test"
        icon: "s2.svg"
`
	t2 := t1.Add(5 * time.Second)
	if err := os.WriteFile(svcPath, []byte(v2), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(svcPath, t2, t2); err != nil {
		t.Fatal(err)
	}
	rec2 := httptest.NewRecorder()
	liveRouter.ServeHTTP(rec2, req503)
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), `"s2"`) {
		t.Fatalf("v2 reload unexpected: %d %s", rec2.Code, rec2.Body.String())
	}
}

func TestIconsPathTraversalAndSymlinkRejectionViaRouter(t *testing.T) {
	root := t.TempDir()
	iconsDir := filepath.Join(root, "icons")
	if err := os.MkdirAll(iconsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "services.yaml")
	if err := os.WriteFile(outside, []byte("SECRET_YAML_CONTENT"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(iconsDir, "escape.svg")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconsDir, "ok.png"), []byte{0x89, 0x50, 0x4E, 0x47}, 0o600); err != nil {
		t.Fatal(err)
	}

	router := newTestRouter(t, func(d *Dependencies) {
		d.Config.IconsDir = iconsDir
	})

	recOK := httptest.NewRecorder()
	router.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/icons/ok.png", nil))
	if recOK.Code != http.StatusOK || recOK.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("GET /icons/ok.png = %d (%s)", recOK.Code, recOK.Header().Get("Content-Type"))
	}

	badPaths := []string{
		"/icons",
		"/icons/",
		"/icons/sub/a.svg",
		"/icons/../services.yaml",
		"/icons/..%2fservices.yaml",
		"/icons/foo%5cbar.svg",
		"/icons/.",
		"/icons/..",
		"/icons/bad.txt",
		"/icons/bad.html",
		"/icons/bad.json",
		"/icons/" + strings.Repeat("a", 125) + ".svg",
		"/icons/escape.svg",
		"/icons/%2e%2e.svg",
		"/icons/%2e%2e%2fservices.yaml",
		"/icons/%2e.svg",
	}

	for _, p := range badPaths {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 400 or 404 (body=%s)", p, rec.Code, rec.Body.String())
			continue
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("GET %s Content-Type = %q, want application/json", p, ct)
		}
		if strings.Contains(rec.Body.String(), "SECRET_YAML_CONTENT") || strings.Contains(rec.Body.String(), "<html") {
			t.Fatalf("GET %s leaked content or HTML: %s", p, rec.Body.String())
		}
		var errResp api.ErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
			t.Errorf("GET %s invalid JSON ErrorResponse: %v", p, err)
		}
	}

	badEscapeReq := httptest.NewRequest(http.MethodGet, "/icons/placeholder.svg", nil)
	badEscapeReq.URL.RawPath = "/icons/%zz.svg"
	recBadEscape := httptest.NewRecorder()
	router.ServeHTTP(recBadEscape, badEscapeReq)
	assertJSONError(t, recBadEscape, http.StatusBadRequest, "bad_request")
}

func TestCustomCSSViaRouterAndBoundary(t *testing.T) {
	dir := t.TempDir()
	cssPath := filepath.Join(dir, "custom.css")
	if err := os.WriteFile(cssPath, bytes.Repeat([]byte("x"), catalog.MaxCustomCSSBytes), 0o600); err != nil {
		t.Fatal(err)
	}

	router := newTestRouter(t, func(d *Dependencies) {
		d.Config.CustomCSSPath = cssPath
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
	if rec.Code != http.StatusOK || rec.Body.Len() != catalog.MaxCustomCSSBytes {
		t.Fatalf("GET /custom.css exact limit = %d (len=%d)", rec.Code, rec.Body.Len())
	}

	req304 := httptest.NewRequest(http.MethodGet, "/custom.css", nil)
	req304.Header.Set("If-None-Match", rec.Header().Get("ETag"))
	rec304 := httptest.NewRecorder()
	router.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("GET /custom.css If-None-Match = %d, want 304", rec304.Code)
	}
}

func TestAdminShortcutsAndUpdatesRefreshOutcomes(t *testing.T) {
	routerEmpty := newTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/shortcuts", nil)
	req.Header.Set(config.DefaultAuthHeaderUser, "alice")
	req.Header.Set(config.DefaultAuthHeaderGroups, "admins")
	recEmpty := httptest.NewRecorder()
	routerEmpty.ServeHTTP(recEmpty, req)
	if recEmpty.Code != http.StatusOK {
		t.Fatalf("empty shortcuts status = %d", recEmpty.Code)
	}
	if strings.Contains(recEmpty.Body.String(), `"shortcuts":null`) {
		t.Fatalf("shortcuts must serialize as [], not null: %s", recEmpty.Body.String())
	}
	var emptyResp api.AdminShortcutsResponse
	if err := json.Unmarshal(recEmpty.Body.Bytes(), &emptyResp); err != nil {
		t.Fatal(err)
	}
	if emptyResp.ContainerLogsUrlTemplate != nil {
		t.Fatalf("expected nil containerLogsUrlTemplate when unset, got %q", *emptyResp.ContainerLogsUrlTemplate)
	}

	upd := &spyUpdatesAdapter{
		refreshFn: func(_ context.Context, requestedBy string) (*api.UpdateRefreshResponse, int, *api.ErrorResponse) {
			if requestedBy == "rate-limited" {
				return nil, http.StatusTooManyRequests, &api.ErrorResponse{
					Code:    "cooldown_active",
					Message: "Please wait",
				}
			}
			return &api.UpdateRefreshResponse{
				Status:      api.UpdateRefreshResponseStatusAccepted,
				RequestedAt: time.Date(2026, 12, 28, 22, 30, 0, 0, time.UTC),
				Message:     "Queued",
			}, http.StatusOK, nil
		},
	}

	routerFull := newTestRouter(t, func(d *Dependencies) {
		d.Config.AdminMetricsURL = "https://metrics.home.example.test"
		d.Config.AdminLogsURL = "https://logs.home.example.test"
		d.Config.AdminContainerLogsURLTemplate = "https://logs.home.example.test/container/{container}"
		d.Config.AdminUser = "rate-limited"
		d.Updates = upd
	})

	recFull := httptest.NewRecorder()
	routerFull.ServeHTTP(recFull, req)
	if recFull.Code != http.StatusOK {
		t.Fatalf("configured shortcuts status = %d", recFull.Code)
	}
	var scResp api.AdminShortcutsResponse
	if err := json.Unmarshal(recFull.Body.Bytes(), &scResp); err != nil {
		t.Fatal(err)
	}
	if len(scResp.Shortcuts) != 2 || scResp.Shortcuts[0].Id != "metrics" || scResp.Shortcuts[1].Id != "logs" {
		t.Fatalf("unexpected shortcuts: %+v", scResp.Shortcuts)
	}
	if scResp.Shortcuts[0].Icon != nil || scResp.Shortcuts[0].Description == nil {
		t.Errorf("unexpected shortcut fields: %+v", scResp.Shortcuts[0])
	}
	if scResp.ContainerLogsUrlTemplate == nil || *scResp.ContainerLogsUrlTemplate != "https://logs.home.example.test/container/{container}" {
		t.Fatalf("unexpected containerLogsUrlTemplate: %v", scResp.ContainerLogsUrlTemplate)
	}

	reqNonAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/admin/shortcuts", nil)
	reqNonAdmin.Header.Set(config.DefaultAuthHeaderUser, "bob")
	reqNonAdmin.Header.Set(config.DefaultAuthHeaderGroups, "media-users")
	recNonAdmin := httptest.NewRecorder()
	routerFull.ServeHTTP(recNonAdmin, reqNonAdmin)
	assertJSONError(t, recNonAdmin, http.StatusForbidden, "forbidden")
	if strings.Contains(recNonAdmin.Body.String(), "container/{container}") {
		t.Fatalf("non-admin response leaked containerLogsUrlTemplate: %s", recNonAdmin.Body.String())
	}

	reqRefresh := httptest.NewRequest(http.MethodPost, "/api/v1/admin/updates/refresh", nil)
	reqRefresh.Header.Set(config.DefaultAuthHeaderUser, "alice")
	reqRefresh.Header.Set(config.DefaultAuthHeaderGroups, "admins")
	recOK := httptest.NewRecorder()
	routerFull.ServeHTTP(recOK, reqRefresh)
	if recOK.Code != http.StatusOK {
		t.Fatalf("refresh success status = %d, want 200", recOK.Code)
	}

	req429 := httptest.NewRequest(http.MethodPost, "/api/v1/admin/updates/refresh", nil)
	req429.Header.Set(config.DefaultAuthHeaderUser, "rate-limited")
	rec429 := httptest.NewRecorder()
	routerFull.ServeHTTP(rec429, req429)
	assertJSONError(t, rec429, http.StatusTooManyRequests, "cooldown_active")
}

func TestUserStubEndpointsAndHandlerDefenseInDepth(t *testing.T) {
	router := newTestRouter(t)

	for _, tc := range []struct {
		path   string
		user   string
		groups string
		want   string
	}{
		{"/api/v1/telemetry", "alice", "admins", `"sourceState":"missing"`},
		{"/api/v1/weather", "bob", "media-users", `"locationName":"Home Server"`},
		{"/api/v1/media/highlights", "bob", "media-users", `"username":"bob"`},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set(config.DefaultAuthHeaderUser, tc.user)
		req.Header.Set(config.DefaultAuthHeaderGroups, tc.groups)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", tc.path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("GET %s body %s missing %s", tc.path, rec.Body.String(), tc.want)
		}
	}

	// Telemetry group RBAC: optional CLOCKTOWER_TELEMETRY_GROUPS grants telemetry without admin privileges.
	routerOps := newTestRouter(t, func(d *Dependencies) {
		d.Config.TelemetryGroups = []string{"ops", "monitoring"}
		d.Auth = auth.NewForwardAuthAuthenticator(d.Config)
	})
	reqOpsMe := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	reqOpsMe.Header.Set(config.DefaultAuthHeaderUser, "carol")
	reqOpsMe.Header.Set(config.DefaultAuthHeaderGroups, "ops")
	recOpsMe := httptest.NewRecorder()
	routerOps.ServeHTTP(recOpsMe, reqOpsMe)
	if recOpsMe.Code != http.StatusOK || !strings.Contains(recOpsMe.Body.String(), `"canViewTelemetry":true`) || !strings.Contains(recOpsMe.Body.String(), `"isAdmin":false`) {
		t.Fatalf("ops /api/v1/me = %d %s", recOpsMe.Code, recOpsMe.Body.String())
	}

	reqOpsTel := httptest.NewRequest(http.MethodGet, "/api/v1/telemetry", nil)
	reqOpsTel.Header.Set(config.DefaultAuthHeaderUser, "carol")
	reqOpsTel.Header.Set(config.DefaultAuthHeaderGroups, "ops")
	recOpsTel := httptest.NewRecorder()
	routerOps.ServeHTTP(recOpsTel, reqOpsTel)
	if recOpsTel.Code != http.StatusOK {
		t.Fatalf("ops GET /api/v1/telemetry = %d, want 200", recOpsTel.Code)
	}

	reqOpsAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/admin/security", nil)
	reqOpsAdmin.Header.Set(config.DefaultAuthHeaderUser, "carol")
	reqOpsAdmin.Header.Set(config.DefaultAuthHeaderGroups, "ops")
	recOpsAdmin := httptest.NewRecorder()
	routerOps.ServeHTTP(recOpsAdmin, reqOpsAdmin)
	assertJSONError(t, recOpsAdmin, http.StatusForbidden, "forbidden")

	h := NewHandler(Dependencies{Logger: discardLogger()})
	for _, fn := range []func(http.ResponseWriter, *http.Request){
		h.GetMe,
		h.GetServices,
		h.GetTelemetry,
		func(w http.ResponseWriter, r *http.Request) { h.GetWeather(w, r, api.GetWeatherParams{}) },
		h.GetMediaHighlights,
		h.GetAdminSecurity,
		h.GetAdminBackups,
		h.GetAdminUpdates,
		h.PostAdminUpdatesRefresh,
		h.GetAdminShortcuts,
	} {
		rec := httptest.NewRecorder()
		fn(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		assertJSONError(t, rec, http.StatusUnauthorized, "unauthorized")
	}

	nonAdminCtx := auth.ContextWithIdentity(context.Background(), auth.Identity{
		Username: "bob",
		IsAdmin:  false,
	})
	for _, fn := range []func(http.ResponseWriter, *http.Request){
		h.GetAdminSecurity,
		h.GetAdminBackups,
		h.GetAdminUpdates,
		h.PostAdminUpdatesRefresh,
		h.GetAdminShortcuts,
	} {
		rec := httptest.NewRecorder()
		fn(rec, httptest.NewRequest(http.MethodGet, "/", nil).WithContext(nonAdminCtx))
		assertJSONError(t, rec, http.StatusForbidden, "forbidden")
	}
}

func TestWeatherQueryParamValidation(t *testing.T) {
	router := newTestRouter(t, func(d *Dependencies) {
		d.Weather = adapters.StubWeatherProvider{
			LocationName: "Home Server",
		}
	})

	for _, target := range []string{
		"/api/v1/weather?lat=42.3",
		"/api/v1/weather?lon=-83.0",
		"/api/v1/weather?lat=95&lon=0",
		"/api/v1/weather?lat=0&lon=190",
		"/api/v1/weather?lat=notanumber&lon=0",
	} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set(config.DefaultAuthHeaderUser, "bob")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d (%s)", target, rec.Code, rec.Body.String())
		}
	}

	reqOK := httptest.NewRequest(http.MethodGet, "/api/v1/weather?lat=42.33&lon=-83.05", nil)
	reqOK.Header.Set(config.DefaultAuthHeaderUser, "bob")
	recOK := httptest.NewRecorder()
	router.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("valid weather coords: expected 200, got %d (%s)", recOK.Code, recOK.Body.String())
	}
	var wr api.WeatherResponse
	if err := json.Unmarshal(recOK.Body.Bytes(), &wr); err != nil {
		t.Fatalf("unmarshal weather response: %v", err)
	}
	if wr.LocationName != "Current Location" {
		t.Errorf("expected LocationName 'Current Location', got %q", wr.LocationName)
	}
}
