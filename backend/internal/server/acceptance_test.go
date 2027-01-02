package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/catalog"
	"github.com/clocktower/clocktower/internal/config"
	"github.com/clocktower/clocktower/internal/prefs"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
)

type openAPIValidator struct {
	doc    *openapi3.T
	router routers.Router
}

var registerCSSDecoderOnce sync.Once

func newOpenAPIValidator(t *testing.T) *openAPIValidator {
	t.Helper()
	registerCSSDecoderOnce.Do(func() {
		if dec := openapi3filter.RegisteredBodyDecoder("text/plain"); dec != nil {
			openapi3filter.RegisterBodyDecoder("text/css", dec)
		}
	})

	doc, err := api.GetSpec()
	if err != nil {
		t.Fatalf("api.GetSwagger: %v", err)
	}
	// Relative server "/" must be cleared for routers/legacy to match arbitrary
	// httptest server host URLs (e.g., http://127.0.0.1:<port>/api/v1/me).
	doc.Servers = nil

	router, err := legacy.NewRouter(doc, openapi3.EnableExamplesValidation())
	if err != nil {
		t.Fatalf("legacy.NewRouter: %v", err)
	}
	return &openAPIValidator{doc: doc, router: router}
}

type httpResult struct {
	req    *http.Request
	status int
	header http.Header
	body   []byte
}

func (v *openAPIValidator) validateHTTPResponse(t *testing.T, res httpResult) {
	t.Helper()
	route, pathParams, err := v.router.FindRoute(res.req)
	if err != nil {
		t.Fatalf("FindRoute(%s %s): %v", res.req.Method, res.req.URL.Path, err)
	}

	reqInput := &openapi3filter.RequestValidationInput{
		Request:    res.req,
		PathParams: pathParams,
		Route:      route,
	}
	respInput := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: reqInput,
		Status:                 res.status,
		Header:                 res.header,
		Body:                   io.NopCloser(bytes.NewReader(res.body)),
		Options: &openapi3filter.Options{
			IncludeResponseStatus: true,
		},
	}
	if err := openapi3filter.ValidateResponse(context.Background(), respInput); err != nil {
		t.Fatalf("OpenAPI response validation failed for %s %s (status=%d, body=%s): %v",
			res.req.Method, res.req.URL.Path, res.status, string(res.body), err)
	}
}

func (v *openAPIValidator) validateErrorSchema(t *testing.T, res httpResult, wantStatus int, wantCode string) {
	t.Helper()
	if res.status != wantStatus {
		t.Fatalf("status = %d, want %d (body=%s)", res.status, wantStatus, string(res.body))
	}
	if ct := res.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json (body=%s)", ct, string(res.body))
	}

	var decoded any
	if err := json.Unmarshal(res.body, &decoded); err != nil {
		t.Fatalf("invalid JSON ErrorResponse: %v (body=%s)", err, string(res.body))
	}
	schemaRef, ok := v.doc.Components.Schemas["ErrorResponse"]
	if !ok || schemaRef.Value == nil {
		t.Fatal("ErrorResponse schema missing from OpenAPI components")
	}
	if err := schemaRef.Value.VisitJSON(decoded, openapi3.EnableJSONSchema2020()); err != nil {
		t.Fatalf("ErrorResponse schema mismatch (body=%s): %v", string(res.body), err)
	}

	if wantCode != "" {
		var errResp api.ErrorResponse
		if err := json.Unmarshal(res.body, &errResp); err != nil {
			t.Fatalf("decode ErrorResponse: %v", err)
		}
		if errResp.Code != wantCode {
			t.Fatalf("error code = %q, want %q", errResp.Code, wantCode)
		}
	}
}

func doHTTPRequest(t *testing.T, client *http.Client, method, url string, headers map[string]string) httpResult {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, url, nil)
	if err != nil {
		t.Fatalf("NewRequest(%s %s): %v", method, url, err)
	}
	for k, val := range headers {
		req.Header.Set(k, val)
	}
	resp, err := client.Do(req) // #nosec G704 -- black-box acceptance test targeting local httptest/ephemeral server
	if err != nil {
		t.Fatalf("Do(%s %s): %v", method, url, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll(%s %s): %v", method, url, err)
	}
	return httpResult{
		req:    req,
		status: resp.StatusCode,
		header: resp.Header.Clone(),
		body:   body,
	}
}

func TestOpenAPIContractAcceptance(t *testing.T) {
	validator := newOpenAPIValidator(t)

	// Prepare an isolated icons directory containing fixtures + .png/.webp + escaping symlink.
	tmpRoot := t.TempDir()
	iconsDir := filepath.Join(tmpRoot, "icons")
	if err := os.MkdirAll(iconsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	svgBytes, err := os.ReadFile(filepath.Join(fixturesDir(), "icons", "jellyfin.svg"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconsDir, "jellyfin.svg"), svgBytes, 0o600); err != nil { // #nosec G703 -- iconsDir is created via t.TempDir()
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconsDir, "sample.png"), []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconsDir, "sample.webp"), []byte("RIFF\x00\x00\x00\x00WEBP"), 0o600); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(tmpRoot, "services.yaml")
	if err := os.WriteFile(outsideFile, []byte("SECRET_OUTSIDE"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(iconsDir, "escape.svg")); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(newTestRouter(t, func(d *Dependencies) {
		d.Config.AuthProfileURL = "https://idp.home.example.test/account"
		d.Config.IconsDir = iconsDir
		d.Config.CustomCSSPath = filepath.Join(fixturesDir(), "custom.css")
		d.Config.AdminMetricsURL = "https://metrics.home.example.test"
		d.Config.AdminLogsURL = "https://logs.home.example.test"
	}))
	defer srv.Close()

	client := srv.Client()
	aliceHdr := map[string]string{
		config.DefaultAuthHeaderUser:   "alice",
		config.DefaultAuthHeaderName:   "Alice Admin",
		config.DefaultAuthHeaderEmail:  "alice@example.test",
		config.DefaultAuthHeaderAvatar: "https://idp.home.example.test/avatars/alice-fixture.png",
		config.DefaultAuthHeaderGroups: "admins|artcraft",
	}
	bobHdr := map[string]string{
		config.DefaultAuthHeaderUser:   "bob",
		config.DefaultAuthHeaderName:   "Bob Member",
		config.DefaultAuthHeaderGroups: "media-users",
	}

	// Validate all 13 OpenAPI operations (200/500/401/403/400/404) against api/openapi.yaml.
	contractCases := []struct {
		name       string
		method     string
		path       string
		headers    map[string]string
		wantStatus int
		wantMIME   string
	}{
		{"healthz", http.MethodGet, "/healthz", nil, http.StatusOK, "application/json"},
		{"icon svg", http.MethodGet, "/icons/jellyfin.svg", nil, http.StatusOK, "image/svg+xml"},
		{"icon png", http.MethodGet, "/icons/sample.png", nil, http.StatusOK, "image/png"},
		{"icon webp", http.MethodGet, "/icons/sample.webp", nil, http.StatusOK, "image/webp"},
		{"icon bad ext 400", http.MethodGet, "/icons/bad.txt", nil, http.StatusBadRequest, "application/json"},
		{"icon dotdot 400", http.MethodGet, "/icons/a..b.svg", nil, http.StatusBadRequest, "application/json"},
		{"icon missing 404", http.MethodGet, "/icons/does-not-exist.svg", nil, http.StatusNotFound, "application/json"},
		{"icon symlink escape 404", http.MethodGet, "/icons/escape.svg", nil, http.StatusNotFound, "application/json"},
		{"custom css", http.MethodGet, "/custom.css", nil, http.StatusOK, "text/css"},
		{"me 401", http.MethodGet, "/api/v1/me", nil, http.StatusUnauthorized, "application/json"},
		{"me alice 200", http.MethodGet, "/api/v1/me", aliceHdr, http.StatusOK, "application/json"},
		{"me bob 200", http.MethodGet, "/api/v1/me", bobHdr, http.StatusOK, "application/json"},
		{"preferences 401", http.MethodGet, "/api/v1/preferences", nil, http.StatusUnauthorized, "application/json"},
		{"preferences alice 200", http.MethodGet, "/api/v1/preferences", aliceHdr, http.StatusOK, "application/json"},
		{"services 401", http.MethodGet, "/api/v1/services", nil, http.StatusUnauthorized, "application/json"},
		{"services alice 200", http.MethodGet, "/api/v1/services", aliceHdr, http.StatusOK, "application/json"},
		{"services bob 200", http.MethodGet, "/api/v1/services", bobHdr, http.StatusOK, "application/json"},
		{"telemetry 401", http.MethodGet, "/api/v1/telemetry", nil, http.StatusUnauthorized, "application/json"},
		{"telemetry bob 403", http.MethodGet, "/api/v1/telemetry", bobHdr, http.StatusForbidden, "application/json"},
		{"telemetry alice 200", http.MethodGet, "/api/v1/telemetry", aliceHdr, http.StatusOK, "application/json"},
		{"weather 401", http.MethodGet, "/api/v1/weather", nil, http.StatusUnauthorized, "application/json"},
		{"weather bob 200", http.MethodGet, "/api/v1/weather", bobHdr, http.StatusOK, "application/json"},
		{"media highlights 401", http.MethodGet, "/api/v1/media/highlights", nil, http.StatusUnauthorized, "application/json"},
		{"media highlights bob 200", http.MethodGet, "/api/v1/media/highlights", bobHdr, http.StatusOK, "application/json"},
		{"admin security 401", http.MethodGet, "/api/v1/admin/security", nil, http.StatusUnauthorized, "application/json"},
		{"admin security 403", http.MethodGet, "/api/v1/admin/security", bobHdr, http.StatusForbidden, "application/json"},
		{"admin security 200", http.MethodGet, "/api/v1/admin/security", aliceHdr, http.StatusOK, "application/json"},
		{"admin backups 401", http.MethodGet, "/api/v1/admin/backups", nil, http.StatusUnauthorized, "application/json"},
		{"admin backups 403", http.MethodGet, "/api/v1/admin/backups", bobHdr, http.StatusForbidden, "application/json"},
		{"admin backups 200", http.MethodGet, "/api/v1/admin/backups", aliceHdr, http.StatusOK, "application/json"},
		{"admin updates 401", http.MethodGet, "/api/v1/admin/updates", nil, http.StatusUnauthorized, "application/json"},
		{"admin updates 403", http.MethodGet, "/api/v1/admin/updates", bobHdr, http.StatusForbidden, "application/json"},
		{"admin updates 200", http.MethodGet, "/api/v1/admin/updates", aliceHdr, http.StatusOK, "application/json"},
		{"admin updates refresh 401", http.MethodPost, "/api/v1/admin/updates/refresh", nil, http.StatusUnauthorized, "application/json"},
		{"admin updates refresh 403", http.MethodPost, "/api/v1/admin/updates/refresh", bobHdr, http.StatusForbidden, "application/json"},
		{"admin updates refresh 500", http.MethodPost, "/api/v1/admin/updates/refresh", aliceHdr, http.StatusInternalServerError, "application/json"},
		{"admin shortcuts 401", http.MethodGet, "/api/v1/admin/shortcuts", nil, http.StatusUnauthorized, "application/json"},
		{"admin shortcuts 403", http.MethodGet, "/api/v1/admin/shortcuts", bobHdr, http.StatusForbidden, "application/json"},
		{"admin shortcuts 200", http.MethodGet, "/api/v1/admin/shortcuts", aliceHdr, http.StatusOK, "application/json"},
	}

	for _, tc := range contractCases {
		t.Run(tc.name, func(t *testing.T) {
			res := doHTTPRequest(t, client, tc.method, srv.URL+tc.path, tc.headers)
			if res.status != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body=%s)", res.status, tc.wantStatus, string(res.body))
			}
			if ct := res.header.Get("Content-Type"); !strings.HasPrefix(ct, tc.wantMIME) {
				t.Fatalf("Content-Type = %q, want prefix %q", ct, tc.wantMIME)
			}
			if strings.Contains(string(res.body), "SECRET_OUTSIDE") {
				t.Fatalf("response leaked outside file content")
			}
			validator.validateHTTPResponse(t, res)
		})
	}

	// Also validate 202 and 429 on POST /api/v1/admin/updates/refresh via adapter hook.
	updSrv := httptest.NewServer(newTestRouter(t, func(d *Dependencies) {
		d.Updates = &spyUpdatesAdapter{
			refreshFn: func(_ context.Context, requestedBy string) (*api.UpdateRefreshResponse, int, *api.ErrorResponse) {
				if requestedBy == "alice" {
					return &api.UpdateRefreshResponse{
						Status:      api.UpdateRefreshResponseStatusAccepted,
						RequestedAt: time.Now().UTC(),
						Message:     "Accepted",
					}, http.StatusAccepted, nil
				}
				return nil, http.StatusTooManyRequests, &api.ErrorResponse{
					Code:    "cooldown_active",
					Message: "Cooldown active",
				}
			},
		}
		d.Config.AdminUser = "throttled-admin"
	}))
	defer updSrv.Close()

	res202 := doHTTPRequest(t, updSrv.Client(), http.MethodPost, updSrv.URL+"/api/v1/admin/updates/refresh", aliceHdr)
	if res202.status != http.StatusAccepted {
		t.Fatalf("expected 202, got %d (%s)", res202.status, string(res202.body))
	}
	validator.validateHTTPResponse(t, res202)

	res429 := doHTTPRequest(t, updSrv.Client(), http.MethodPost, updSrv.URL+"/api/v1/admin/updates/refresh", map[string]string{
		config.DefaultAuthHeaderUser: "throttled-admin",
	})
	if res429.status != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d (%s)", res429.status, string(res429.body))
	}
	validator.validateHTTPResponse(t, res429)

	// Validate custom.css fallback when unset and empty shortcuts slice against OpenAPI schema.
	fallbackSrv := httptest.NewServer(newTestRouter(t, func(d *Dependencies) {
		d.Config.CustomCSSPath = ""
		d.Config.ServicesConfigPath = filepath.Join(tmpRoot, "nonexistent-services.yaml")
	}))
	defer fallbackSrv.Close()

	resCSS := doHTTPRequest(t, fallbackSrv.Client(), http.MethodGet, fallbackSrv.URL+"/custom.css", nil)
	validator.validateHTTPResponse(t, resCSS)

	resCSS304 := doHTTPRequest(t, fallbackSrv.Client(), http.MethodGet, fallbackSrv.URL+"/custom.css", map[string]string{
		"If-None-Match": resCSS.header.Get("ETag"),
	})
	if resCSS304.status != http.StatusNotModified {
		t.Fatalf("expected 304 on /custom.css If-None-Match, got %d", resCSS304.status)
	}
	validator.validateHTTPResponse(t, resCSS304)

	resSC := doHTTPRequest(t, fallbackSrv.Client(), http.MethodGet, fallbackSrv.URL+"/api/v1/admin/shortcuts", aliceHdr)
	validator.validateHTTPResponse(t, resSC)

	// Validate ErrorResponse schemas on non-route/fallback 400, 401, 403, 404, 405, and 503 responses.
	errorCases := []struct {
		name       string
		baseURL    string
		method     string
		path       string
		headers    map[string]string
		wantStatus int
		wantCode   string
	}{
		{"icons root 404", srv.URL, http.MethodGet, "/icons", nil, http.StatusNotFound, "icon_not_found"},
		{"icons slash 404", srv.URL, http.MethodGet, "/icons/", nil, http.StatusNotFound, "icon_not_found"},
		{"icons nested 400", srv.URL, http.MethodGet, "/icons/sub/a.svg", nil, http.StatusBadRequest, "invalid_icon_filename"},
		{"icons traversal 400", srv.URL, http.MethodGet, "/icons/../services.yaml", nil, http.StatusBadRequest, "invalid_icon_filename"},
		{"unknown api 401", srv.URL, http.MethodGet, "/api/v1/does-not-exist", nil, http.StatusUnauthorized, "unauthorized"},
		{"unknown api 404", srv.URL, http.MethodGet, "/api/v1/does-not-exist", bobHdr, http.StatusNotFound, "not_found"},
		{"unknown admin api 401", srv.URL, http.MethodGet, "/api/v1/admin/does-not-exist", nil, http.StatusUnauthorized, "unauthorized"},
		{"unknown admin api 403", srv.URL, http.MethodGet, "/api/v1/admin/does-not-exist", bobHdr, http.StatusForbidden, "forbidden"},
		{"unknown admin api 404", srv.URL, http.MethodGet, "/api/v1/admin/does-not-exist", aliceHdr, http.StatusNotFound, "not_found"},
		{"method not allowed me 405", srv.URL, http.MethodPost, "/api/v1/me", bobHdr, http.StatusMethodNotAllowed, "method_not_allowed"},
		{"method not allowed admin 403", srv.URL, http.MethodDelete, "/api/v1/admin/security", bobHdr, http.StatusForbidden, "forbidden"},
		{"method not allowed admin 405", srv.URL, http.MethodDelete, "/api/v1/admin/security", aliceHdr, http.StatusMethodNotAllowed, "method_not_allowed"},
		{"missing services catalog 503", fallbackSrv.URL, http.MethodGet, "/api/v1/services", aliceHdr, http.StatusServiceUnavailable, "catalog_unavailable"},
	}

	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			res := doHTTPRequest(t, srv.Client(), tc.method, tc.baseURL+tc.path, tc.headers)
			validator.validateErrorSchema(t, res, tc.wantStatus, tc.wantCode)
		})
	}
}

func TestConcurrentLiveReloadHTTP(t *testing.T) {
	dir := t.TempDir()
	svcPath := filepath.Join(dir, "services.yaml")
	cssPath := filepath.Join(dir, "custom.css")
	iconsDir := filepath.Join(dir, "icons")
	if err := os.MkdirAll(iconsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconsDir, "app.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o600); err != nil {
		t.Fatal(err)
	}

	buildServicesYAML := func(extraService bool) string {
		doc := `version: 1
title: "Concurrent"
groups:
  - id: "media"
    name: "Media"
    services:
      - id: "public-app"
        name: "Public App"
        description: "Visible to everyone"
        url: "https://public.example.test"
        icon: "app.svg"
  - id: "admin-only"
    name: "Admin Only"
    allowed_groups:
      - "admins"
    services:
      - id: "secret-app"
        name: "Secret App"
        description: "Admin only"
        url: "https://secret.example.test"
        icon: "app.svg"
`
		if extraService {
			doc += `  - id: "ops"
    name: "Ops"
    services:
      - id: "live-added"
        name: "Live Added"
        description: "Added at runtime"
        url: "https://live.example.test"
        icon: "app.svg"
`
		}
		return doc
	}

	baseTime := time.Date(2026, 12, 28, 18, 0, 0, 0, time.UTC)
	if err := os.WriteFile(svcPath, []byte(buildServicesYAML(false)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(svcPath, baseTime, baseTime); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cssPath, []byte(":root { --ct-accent-primary: #a855f7; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(cssPath, baseTime, baseTime); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(newTestRouter(t, func(d *Dependencies) {
		d.Config.ServicesConfigPath = svcPath
		d.Config.CustomCSSPath = cssPath
		d.Config.IconsDir = iconsDir
	}))
	defer srv.Close()

	client := srv.Client()
	const readers = 8
	const iters = 25

	var wg sync.WaitGroup
	errCh := make(chan error, readers*iters+10)

	// Writer goroutine performing live mtime updates (valid -> invalid/oversized -> final valid).
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 1; i <= 6; i++ {
			ts := baseTime.Add(time.Duration(i) * time.Second)
			switch i {
			case 2:
				// Transient invalid YAML: server must retain last valid catalog without 500/503.
				if err := os.WriteFile(svcPath, []byte(":::invalid:::"), 0o600); err != nil {
					errCh <- err
					return
				}
				// Transient oversized CSS: server must fall back cleanly to 200 OK comment.
				if err := os.WriteFile(cssPath, bytes.Repeat([]byte("x"), catalog.MaxCustomCSSBytes+1), 0o600); err != nil {
					errCh <- err
					return
				}
			default:
				if err := os.WriteFile(svcPath, []byte(buildServicesYAML(i%2 == 1 || i == 6)), 0o600); err != nil {
					errCh <- err
					return
				}
				cssBody := fmt.Sprintf(":root { --ct-accent-primary: #00000%d; }\n", i)
				if err := os.WriteFile(cssPath, []byte(cssBody), 0o600); err != nil {
					errCh <- err
					return
				}
			}
			if err := os.Chtimes(svcPath, ts, ts); err != nil {
				errCh <- err
				return
			}
			if err := os.Chtimes(cssPath, ts, ts); err != nil {
				errCh <- err
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()

	for r := range readers {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for range iters {
				// 1. /api/v1/services as non-admin bob (must never see secret-app)
				reqSvc, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/api/v1/services", nil)
				if err != nil {
					errCh <- err
					return
				}
				reqSvc.Header.Set(config.DefaultAuthHeaderUser, "bob")
				reqSvc.Header.Set(config.DefaultAuthHeaderGroups, "media-users")
				respSvc, err := client.Do(reqSvc) // #nosec G704 -- local httptest server
				if err != nil {
					errCh <- err
					return
				}
				bodySvc, readErr := io.ReadAll(respSvc.Body)
				_ = respSvc.Body.Close()
				if readErr != nil {
					errCh <- readErr
					return
				}
				if respSvc.StatusCode != http.StatusOK {
					errCh <- fmt.Errorf("worker %d /api/v1/services status=%d body=%s", workerID, respSvc.StatusCode, string(bodySvc))
					return
				}
				if strings.Contains(string(bodySvc), "secret-app") {
					errCh <- fmt.Errorf("worker %d leaked admin service to bob: %s", workerID, string(bodySvc))
					return
				}
				var parsed api.ServicesResponse
				if err := json.Unmarshal(bodySvc, &parsed); err != nil {
					errCh <- fmt.Errorf("worker %d invalid services JSON: %w", workerID, err)
					return
				}

				// 2. /custom.css
				reqCSS, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/custom.css", nil)
				if err != nil {
					errCh <- err
					return
				}
				respCSS, err := client.Do(reqCSS) // #nosec G704 -- local httptest server
				if err != nil {
					errCh <- err
					return
				}
				bodyCSS, readErr := io.ReadAll(respCSS.Body)
				_ = respCSS.Body.Close()
				if readErr != nil {
					errCh <- readErr
					return
				}
				if respCSS.StatusCode != http.StatusOK || len(bodyCSS) > catalog.MaxCustomCSSBytes {
					errCh <- fmt.Errorf("worker %d /custom.css status=%d len=%d", workerID, respCSS.StatusCode, len(bodyCSS))
					return
				}

				// 3. /icons/app.svg
				reqIcon, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/icons/app.svg", nil)
				if err != nil {
					errCh <- err
					return
				}
				respIcon, err := client.Do(reqIcon) // #nosec G704 -- local httptest server
				if err != nil {
					errCh <- err
					return
				}
				_, _ = io.Copy(io.Discard, respIcon.Body)
				_ = respIcon.Body.Close()
				if respIcon.StatusCode != http.StatusOK {
					errCh <- fmt.Errorf("worker %d /icons/app.svg status=%d", workerID, respIcon.StatusCode)
					return
				}

				// 4. /api/v1/me
				reqMe, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/api/v1/me", nil)
				if err != nil {
					errCh <- err
					return
				}
				reqMe.Header.Set(config.DefaultAuthHeaderUser, "alice")
				reqMe.Header.Set(config.DefaultAuthHeaderGroups, "admins")
				respMe, err := client.Do(reqMe) // #nosec G704 -- local httptest server
				if err != nil {
					errCh <- err
					return
				}
				_, _ = io.Copy(io.Discard, respMe.Body)
				_ = respMe.Body.Close()
				if respMe.StatusCode != http.StatusOK {
					errCh <- fmt.Errorf("worker %d /api/v1/me status=%d", workerID, respMe.StatusCode)
					return
				}
			}
		}(r)
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}

	// Verify final live-reloaded state settled on version 6.
	resFinalSvc := doHTTPRequest(t, client, http.MethodGet, srv.URL+"/api/v1/services", map[string]string{
		config.DefaultAuthHeaderUser:   "alice",
		config.DefaultAuthHeaderGroups: "admins",
	})
	if resFinalSvc.status != http.StatusOK || !strings.Contains(string(resFinalSvc.body), "live-added") {
		t.Fatalf("expected live-added service in final reloaded catalog, got status=%d body=%s", resFinalSvc.status, string(resFinalSvc.body))
	}

	resFinalCSS := doHTTPRequest(t, client, http.MethodGet, srv.URL+"/custom.css", nil)
	if resFinalCSS.status != http.StatusOK || !strings.Contains(string(resFinalCSS.body), "#000006") {
		t.Fatalf("expected final custom.css #000006, got status=%d body=%s", resFinalCSS.status, string(resFinalCSS.body))
	}
}

func TestCompiledBinaryLiveHealthcheckAndSIGTERM(t *testing.T) {
	binPath := filepath.Join(t.TempDir(), "clocktower")
	buildCtx, buildCancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer buildCancel()

	buildCmd := exec.CommandContext(buildCtx, "go", "build", "-o", binPath, "../../cmd/clocktower") // #nosec G204 -- compiles local cmd/clocktower into t.TempDir()
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ../../cmd/clocktower failed: %v\n%s", err, string(out))
	}

	// Reserve and release an ephemeral localhost TCP port.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	// 1. --healthcheck against closed port MUST exit non-zero (1).
	failHC := exec.CommandContext(context.Background(), binPath, "--healthcheck") // #nosec G204 -- test binary built in t.TempDir()
	failHC.Env = append(os.Environ(), "CLOCKTOWER_ADDR="+addr)
	if err := failHC.Run(); err == nil {
		t.Fatal("expected --healthcheck against closed port to fail")
	} else {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			t.Fatalf("expected exit code 1 on failed --healthcheck, got %v", err)
		}
	}

	// 2. Run compiled binary with real TCP listener.
	procCtx, procCancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer procCancel()

	cmd := exec.CommandContext(procCtx, binPath) // #nosec G204 -- test binary built in t.TempDir()
	cmd.Env = append(os.Environ(),
		"CLOCKTOWER_ADDR="+addr,
		"CLOCKTOWER_SERVICES_CONFIG_PATH="+filepath.Join(fixturesDir(), "services.yaml"),
		"CLOCKTOWER_ICONS_DIR="+filepath.Join(fixturesDir(), "icons"),
		"CLOCKTOWER_CUSTOM_CSS_PATH="+filepath.Join(fixturesDir(), "custom.css"),
		"CLOCKTOWER_ADMIN_METRICS_URL=https://metrics.home.example.test",
	)
	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		t.Fatalf("failed to start compiled binary: %v", err)
	}

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})

	// Poll --healthcheck until it exits 0.
	deadline := time.Now().Add(5 * time.Second)
	healthy := false
	for time.Now().Before(deadline) {
		hcCmd := exec.CommandContext(context.Background(), binPath, "--healthcheck") // #nosec G204 -- test binary built in t.TempDir()
		hcCmd.Env = append(os.Environ(), "CLOCKTOWER_ADDR="+addr)
		if err := hcCmd.Run(); err == nil {
			healthy = true
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !healthy {
		_ = cmd.Process.Kill()
		t.Fatalf("compiled binary never passed --healthcheck (stdout=%s stderr=%s)", stdoutBuf.String(), stderrBuf.String())
	}

	// Verify live HTTP endpoints on the compiled binary.
	baseURL := "http://" + addr
	client := &http.Client{Timeout: 3 * time.Second}

	resHealth := doHTTPRequest(t, client, http.MethodGet, baseURL+"/healthz", nil)
	if resHealth.status != http.StatusOK || !strings.Contains(string(resHealth.body), `"status":"ok"`) {
		t.Fatalf("live /healthz = %d %s", resHealth.status, string(resHealth.body))
	}

	resUnauth := doHTTPRequest(t, client, http.MethodGet, baseURL+"/api/v1/me", nil)
	if resUnauth.status != http.StatusUnauthorized {
		t.Fatalf("live unauth /api/v1/me = %d, want 401", resUnauth.status)
	}

	resAliceMe := doHTTPRequest(t, client, http.MethodGet, baseURL+"/api/v1/me", map[string]string{
		config.DefaultAuthHeaderUser:   "alice",
		config.DefaultAuthHeaderGroups: "admins|artcraft",
	})
	if resAliceMe.status != http.StatusOK || !strings.Contains(string(resAliceMe.body), `"isAdmin":true`) {
		t.Fatalf("live alice /api/v1/me = %d %s", resAliceMe.status, string(resAliceMe.body))
	}

	resBobSec := doHTTPRequest(t, client, http.MethodGet, baseURL+"/api/v1/admin/security", map[string]string{
		config.DefaultAuthHeaderUser:   "bob",
		config.DefaultAuthHeaderGroups: "media-users",
	})
	if resBobSec.status != http.StatusForbidden {
		t.Fatalf("live bob /api/v1/admin/security = %d, want 403", resBobSec.status)
	}

	resIcon := doHTTPRequest(t, client, http.MethodGet, baseURL+"/icons/jellyfin.svg", nil)
	if resIcon.status != http.StatusOK {
		t.Fatalf("live /icons/jellyfin.svg = %d, want 200", resIcon.status)
	}

	resCSS := doHTTPRequest(t, client, http.MethodGet, baseURL+"/custom.css", nil)
	if resCSS.status != http.StatusOK || !strings.Contains(string(resCSS.body), "--ct-accent-primary") {
		t.Fatalf("live /custom.css = %d %s", resCSS.status, string(resCSS.body))
	}

	// 3. Send SIGTERM and verify clean exit 0 + graceful shutdown log.
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("failed to send SIGTERM: %v", err)
	}

	select {
	case waitErr := <-waitDone:
		if waitErr != nil {
			t.Fatalf("compiled binary exited with error on SIGTERM: %v\nstdout=%s\nstderr=%s",
				waitErr, stdoutBuf.String(), stderrBuf.String())
		}
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("timed out waiting for compiled binary graceful SIGTERM shutdown")
	}

	if !strings.Contains(stdoutBuf.String(), "clocktower server stopped cleanly") {
		t.Errorf("expected graceful shutdown log in stdout, got: %s", stdoutBuf.String())
	}
}

func TestPreferencesEndpointContractAndPersistence(t *testing.T) {
	prefsDir := filepath.Join(t.TempDir(), "prefs")
	srv := httptest.NewServer(newTestRouter(t, func(d *Dependencies) {
		d.Config.PrefsDir = prefsDir
		d.Prefs = prefs.NewStore(prefs.Options{Dir: prefsDir})
	}))
	defer srv.Close()

	aliceHdr := map[string]string{
		config.DefaultAuthHeaderUser:   "alice",
		config.DefaultAuthHeaderGroups: "admins",
	}
	bobHdr := map[string]string{
		config.DefaultAuthHeaderUser:   "bob",
		config.DefaultAuthHeaderGroups: "users",
	}

	doPatch := func(headers map[string]string, body string) httpResult {
		t.Helper()
		req, err := http.NewRequest(http.MethodPatch, srv.URL+"/api/v1/preferences", bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return httpResult{req: req, status: resp.StatusCode, header: resp.Header, body: raw}
	}

	// Unauthenticated PATCH fails closed with 401
	if res := doPatch(nil, `{"favorites":["jellyfin"]}`); res.status != http.StatusUnauthorized {
		t.Fatalf("unauth PATCH status = %d, want 401", res.status)
	}

	// Initial GET returns empty defaults with updatedAt=null
	getRes := doHTTPRequest(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/preferences", aliceHdr)
	if getRes.status != http.StatusOK {
		t.Fatalf("GET /api/v1/preferences = %d %s", getRes.status, string(getRes.body))
	}
	var initial api.UserPreferencesResponse
	if err := json.Unmarshal(getRes.body, &initial); err != nil {
		t.Fatalf("unmarshal initial prefs: %v", err)
	}
	if len(initial.Favorites) != 0 || initial.UpdatedAt != nil || initial.LandingPreference != api.Auto {
		t.Fatalf("unexpected initial prefs: %+v", initial)
	}

	// Valid PATCH merges favorites + privacyMode
	patchRes := doPatch(aliceHdr, `{"favorites":["jellyfin","immich"],"privacyMode":true}`)
	if patchRes.status != http.StatusOK {
		t.Fatalf("PATCH #1 status = %d %s", patchRes.status, string(patchRes.body))
	}

	// Second partial PATCH preserves favorites and privacyMode
	patchRes2 := doPatch(aliceHdr, `{"landingPreference":"apps","widgetOrder":["media","weather"]}`)
	if patchRes2.status != http.StatusOK {
		t.Fatalf("PATCH #2 status = %d %s", patchRes2.status, string(patchRes2.body))
	}
	var merged api.UserPreferencesResponse
	if err := json.Unmarshal(patchRes2.body, &merged); err != nil {
		t.Fatalf("unmarshal merged prefs: %v", err)
	}
	if len(merged.Favorites) != 2 || !merged.PrivacyMode || merged.LandingPreference != api.Apps || merged.UpdatedAt == nil {
		t.Fatalf("partial PATCH did not merge properly: %+v", merged)
	}

	// Bob is completely isolated from Alice
	bobRes := doHTTPRequest(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/preferences", bobHdr)
	var bobPrefs api.UserPreferencesResponse
	if err := json.Unmarshal(bobRes.body, &bobPrefs); err != nil {
		t.Fatalf("unmarshal bob prefs: %v", err)
	}
	if len(bobPrefs.Favorites) != 0 || bobPrefs.UpdatedAt != nil {
		t.Fatalf("bob leaked alice prefs: %+v", bobPrefs)
	}

	// Unknown JSON field rejected with 400
	if res := doPatch(aliceHdr, `{"unknownField":true}`); res.status != http.StatusBadRequest {
		t.Fatalf("unknown field PATCH status = %d, want 400", res.status)
	}

	// >8 favorites rejected with 400
	if res := doPatch(aliceHdr, `{"favorites":["a","b","c","d","e","f","g","h","i"]}`); res.status != http.StatusBadRequest {
		t.Fatalf(">8 favorites PATCH status = %d, want 400", res.status)
	}

	// Unwritable prefs path returns 503 Service Unavailable
	notADir := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(notADir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	badSrv := httptest.NewServer(newTestRouter(t, func(d *Dependencies) {
		d.Config.PrefsDir = notADir
		d.Prefs = prefs.NewStore(prefs.Options{Dir: notADir})
	}))
	defer badSrv.Close()
	req, err := http.NewRequest(http.MethodPatch, badSrv.URL+"/api/v1/preferences", bytes.NewBufferString(`{"favorites":["jellyfin"]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(config.DefaultAuthHeaderUser, "alice")
	req.Header.Set(config.DefaultAuthHeaderGroups, "admins")
	resp, err := badSrv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("unwritable prefs PATCH status = %d, want 503", resp.StatusCode)
	}
}
