package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/config"
)

func TestResolveHealthcheckURL(t *testing.T) {
	cases := []struct {
		addr string
		want string
	}{
		{"", "http://127.0.0.1:3000/healthz"},
		{":3000", "http://127.0.0.1:3000/healthz"},
		{"0.0.0.0:8080", "http://127.0.0.1:8080/healthz"},
		{"[::]:3000", "http://127.0.0.1:3000/healthz"},
		{"127.0.0.1:9090", "http://127.0.0.1:9090/healthz"},
		{"[::1]:9090", "http://[::1]:9090/healthz"},
		{"localhost:3000", "http://localhost:3000/healthz"},
	}

	for _, tc := range cases {
		if got := resolveHealthcheckURL(tc.addr); got != tc.want {
			t.Errorf("resolveHealthcheckURL(%q) = %q, want %q", tc.addr, got, tc.want)
		}
	}
}

func TestRunHealthcheckFlag(t *testing.T) {
	t.Run("exits 0 against healthy server", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/healthz" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(api.HealthResponse{
				Status:    api.HealthResponseStatusOk,
				Timestamp: time.Now().UTC(),
			})
		}))
		defer srv.Close()

		addr := strings.TrimPrefix(srv.URL, "http://")
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"--healthcheck"}, func(k string) (string, bool) {
			if k == "CLOCKTOWER_ADDR" {
				return addr, true
			}
			return "", false
		}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("run(--healthcheck) = %d, want 0 (stderr=%s)", code, stderr.String())
		}
	})

	t.Run("exits 1 against unhealthy status or bad body", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			status int
			body   string
		}{
			{"non-200", http.StatusServiceUnavailable, `{"status":"ok"}`},
			{"invalid json", http.StatusOK, `{bad`},
			{"wrong status field", http.StatusOK, `{"status":"degraded"}`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
				}))
				defer srv.Close()

				addr := strings.TrimPrefix(srv.URL, "http://")
				var stdout, stderr bytes.Buffer
				code := run(context.Background(), []string{"--healthcheck"}, func(k string) (string, bool) {
					if k == "CLOCKTOWER_ADDR" {
						return addr, true
					}
					return "", false
				}, &stdout, &stderr)
				if code != 1 {
					t.Fatalf("%s: run(--healthcheck) = %d, want 1", tc.name, code)
				}
			})
		}
	})

	t.Run("exits 1 when unreachable", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		addr := strings.TrimPrefix(srv.URL, "http://")
		srv.Close()

		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"--healthcheck"}, func(k string) (string, bool) {
			if k == "CLOCKTOWER_ADDR" {
				return addr, true
			}
			return "", false
		}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("unreachable run(--healthcheck) = %d, want 1", code)
		}
	})

	t.Run("invalid flag exits 2", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"--unknown-flag"}, func(string) (string, bool) {
			return "", false
		}, &stdout, &stderr)
		if code != 2 {
			t.Fatalf("invalid flag exit = %d, want 2", code)
		}
	})
}

func TestServerTimeoutsAndLifecycle(t *testing.T) {
	srv := newHTTPServer(":3000", http.NewServeMux())
	if srv.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 5s", srv.ReadHeaderTimeout)
	}
	if srv.ReadTimeout != 15*time.Second {
		t.Errorf("ReadTimeout = %v, want 15s", srv.ReadTimeout)
	}
	if srv.WriteTimeout != 30*time.Second {
		t.Errorf("WriteTimeout = %v, want 30s", srv.WriteTimeout)
	}
	if srv.IdleTimeout != 60*time.Second {
		t.Errorf("IdleTimeout = %v, want 60s", srv.IdleTimeout)
	}

	// Invalid config fails cleanly with exit code 1.
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), nil, func(k string) (string, bool) {
		if k == "CLOCKTOWER_AUTH_MODE" {
			return "unsupported-mode", true
		}
		return "", false
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("invalid config exit = %d, want 1", code)
	}

	// Live run with ephemeral port + --healthcheck + graceful shutdown on context cancel.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan int, 1)
	go func() {
		var out, errBuf bytes.Buffer
		done <- run(ctx, nil, func(k string) (string, bool) {
			if k == "CLOCKTOWER_ADDR" {
				return addr, true
			}
			return "", false
		}, &out, &errBuf)
	}()

	// Poll /healthz briefly until server is listening, then verify --healthcheck returns 0.
	deadline := time.Now().Add(3 * time.Second)
	hcCode := 1
	for time.Now().Before(deadline) {
		var out, errBuf bytes.Buffer
		hcCode = run(context.Background(), []string{"--healthcheck"}, func(k string) (string, bool) {
			if k == "CLOCKTOWER_ADDR" {
				return addr, true
			}
			return "", false
		}, &out, &errBuf)
		if hcCode == 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if hcCode != 0 {
		cancel()
		t.Fatalf("live server never passed --healthcheck")
	}

	cancel()
	select {
	case exitCode := <-done:
		if exitCode != 0 {
			t.Fatalf("graceful shutdown exit = %d, want 0", exitCode)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for graceful shutdown")
	}

	// Direct serveWithGracefulShutdown test with discard logger and immediate cancel.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	code2 := serveWithGracefulShutdown(ctx2, newHTTPServer("127.0.0.1:0", http.NewServeMux()), logger, time.Second)
	if code2 != 0 {
		t.Fatalf("serveWithGracefulShutdown canceled exit = %d, want 0", code2)
	}
}

func TestBuildRouterLiveIntegrations(t *testing.T) {
	fixturesDir := findFixturesDir(t)
	dockerPayload, err := os.ReadFile(filepath.Join(fixturesDir, "docker", "containers.json")) // #nosec G304 -- test fixture path
	if err != nil {
		t.Fatalf("read docker fixture: %v", err)
	}
	weatherPayload, err := os.ReadFile(filepath.Join(fixturesDir, "weather", "openmeteo-forecast.json")) // #nosec G304 -- test fixture path
	if err != nil {
		t.Fatalf("read weather fixture: %v", err)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/containers/json":
			_, _ = w.Write(dockerPayload)
		case "/v1/forecast":
			_, _ = w.Write(weatherPayload)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	tmpDir := t.TempDir()
	mediaDir := filepath.Join(tmpDir, "media")
	triggersDir := filepath.Join(tmpDir, "triggers")
	if err := os.MkdirAll(mediaDir, 0o750); err != nil {
		t.Fatalf("mkdir media: %v", err)
	}
	if err := os.MkdirAll(triggersDir, 0o750); err != nil {
		t.Fatalf("mkdir triggers: %v", err)
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)
	copyWithFreshTimestamp(t, filepath.Join(fixturesDir, "status", "media", "alice.json"), filepath.Join(mediaDir, "alice.json"), "lastUpdated", nowStr)
	secPath := filepath.Join(tmpDir, "security.json")
	copyWithFreshTimestamp(t, filepath.Join(fixturesDir, "status", "security-ok.json"), secPath, "generatedAt", nowStr)
	backupPath := filepath.Join(tmpDir, "backups.json")
	copyWithFreshTimestamp(t, filepath.Join(fixturesDir, "status", "backups-ok.json"), backupPath, "generatedAt", nowStr)
	updatesPath := filepath.Join(tmpDir, "updates.json")
	copyWithFreshTimestamp(t, filepath.Join(fixturesDir, "status", "updates-ok.json"), updatesPath, "generatedAt", nowStr)
	triggerPath := filepath.Join(triggersDir, "updates-refresh.trigger")

	env := map[string]string{
		"CLOCKTOWER_AUTH_MODE":                "forward_auth",
		"CLOCKTOWER_SERVICES_CONFIG_PATH":     filepath.Join(fixturesDir, "services.yaml"),
		"CLOCKTOWER_ICONS_DIR":                filepath.Join(fixturesDir, "icons"),
		"CLOCKTOWER_CUSTOM_CSS_PATH":          filepath.Join(fixturesDir, "custom.css"),
		"CLOCKTOWER_DOCKER_PROXY_URL":         upstream.URL,
		"CLOCKTOWER_DOCKER_CACHE_TTL":         "15s",
		"CLOCKTOWER_TELEMETRY_JSON_PATH":      filepath.Join(fixturesDir, "telemetry", "host-metrics.json"),
		"CLOCKTOWER_WEATHER_URL":              upstream.URL + "/v1/forecast",
		"CLOCKTOWER_WEATHER_LAT":              "40.7128",
		"CLOCKTOWER_WEATHER_LON":              "-74.006",
		"CLOCKTOWER_WEATHER_LOCATION_NAME":    "Test Home",
		"CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR":     mediaDir,
		"CLOCKTOWER_SECURITY_STATUS_PATH":     secPath,
		"CLOCKTOWER_BACKUP_STATUS_PATH":       backupPath,
		"CLOCKTOWER_UPDATES_STATUS_PATH":      updatesPath,
		"CLOCKTOWER_UPDATES_TRIGGER_PATH":     triggerPath,
		"CLOCKTOWER_UPDATES_TRIGGER_COOLDOWN": "60s",
	}
	cfg, err := config.LoadFromEnv(func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	})
	if err != nil {
		t.Fatalf("LoadFromEnv: %v", err)
	}

	router, err := buildRouter(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("buildRouter: %v", err)
	}

	doReq := func(method, path, user, groups string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		if user != "" {
			req.Header.Set("Remote-User", user)
		}
		if groups != "" {
			req.Header.Set("Remote-Groups", groups)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Standard user bob: RBAC filtered services + live container health.
	rec := doReq(http.MethodGet, "/api/v1/services", "bob", "media-users")
	if rec.Code != http.StatusOK {
		t.Fatalf("bob /api/v1/services status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	var bobSvc api.ServicesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &bobSvc); err != nil {
		t.Fatalf("decode bob services: %v", err)
	}
	if len(bobSvc.Groups) != 2 {
		t.Fatalf("bob groups = %d, want 2", len(bobSvc.Groups))
	}
	statuses := make(map[string]api.ContainerStatus)
	for _, g := range bobSvc.Groups {
		for _, s := range g.Services {
			statuses[s.Id] = s.ContainerStatus
		}
	}
	if statuses["jellyfin"] != api.ContainerStatusHealthy {
		t.Errorf("jellyfin status = %q, want healthy", statuses["jellyfin"])
	}
	if statuses["audiobookshelf"] != api.ContainerStatusUnhealthy {
		t.Errorf("audiobookshelf status = %q, want unhealthy", statuses["audiobookshelf"])
	}
	if statuses["streamystats"] != api.ContainerStatusRunning {
		t.Errorf("streamystats status = %q, want running", statuses["streamystats"])
	}
	if _, ok := statuses["restic-browser"]; ok {
		t.Errorf("bob unexpectedly saw admin-only restic-browser")
	}

	// Admin user alice: all 25 services including exited comfyui (container artcraft-comfyui).
	rec = doReq(http.MethodGet, "/api/v1/services", "alice", "admins,artcraft")
	if rec.Code != http.StatusOK {
		t.Fatalf("alice /api/v1/services status = %d, want 200", rec.Code)
	}
	var aliceSvc api.ServicesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &aliceSvc); err != nil {
		t.Fatalf("decode alice services: %v", err)
	}
	aliceCount := 0
	var comfyStatus api.ContainerStatus
	for _, g := range aliceSvc.Groups {
		aliceCount += len(g.Services)
		for _, s := range g.Services {
			if s.Id == "comfyui" {
				comfyStatus = s.ContainerStatus
			}
		}
	}
	if aliceCount != 25 {
		t.Errorf("alice service count = %d, want 25", aliceCount)
	}
	if comfyStatus != api.ContainerStatusExited {
		t.Errorf("comfyui status = %q, want exited", comfyStatus)
	}

	// Telemetry: restricted to admins (or CLOCKTOWER_TELEMETRY_GROUPS) by default.
	rec = doReq(http.MethodGet, "/api/v1/telemetry", "bob", "media-users")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bob /api/v1/telemetry status = %d, want 403", rec.Code)
	}
	rec = doReq(http.MethodGet, "/api/v1/telemetry", "alice", "admins,artcraft")
	if rec.Code != http.StatusOK {
		t.Fatalf("alice /api/v1/telemetry status = %d, want 200", rec.Code)
	}
	var tel api.TelemetryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &tel); err != nil {
		t.Fatalf("decode telemetry: %v", err)
	}
	if tel.SourceState != api.SourceStateOk {
		t.Errorf("telemetry sourceState = %q, want ok", tel.SourceState)
	}
	if tel.RootDisk == nil || tel.StorageDisk == nil || tel.CpuPercent == nil {
		t.Errorf("expected non-nil telemetry metrics, got %+v", tel)
	}

	// Weather.
	rec = doReq(http.MethodGet, "/api/v1/weather", "bob", "media-users")
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/v1/weather status = %d, want 200", rec.Code)
	}
	var weather api.WeatherResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &weather); err != nil {
		t.Fatalf("decode weather: %v", err)
	}
	if weather.SourceState != api.SourceStateOk || weather.LocationName != "Test Home" {
		t.Errorf("weather = %+v, want ok & Test Home", weather)
	}
	if weather.ConditionLabel == nil || *weather.ConditionLabel != "Partly cloudy" {
		t.Errorf("weather conditionLabel = %v, want Partly cloudy", weather.ConditionLabel)
	}

	// Per-user media highlights: bob missing, alice ok.
	rec = doReq(http.MethodGet, "/api/v1/media/highlights", "bob", "media-users")
	if rec.Code != http.StatusOK {
		t.Fatalf("bob media status = %d, want 200", rec.Code)
	}
	var bobMedia api.MediaHighlightsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &bobMedia); err != nil {
		t.Fatalf("decode bob media: %v", err)
	}
	if bobMedia.SourceState != api.SourceStateMissing || bobMedia.Username != "bob" {
		t.Errorf("bob media = %+v, want missing/bob", bobMedia)
	}

	rec = doReq(http.MethodGet, "/api/v1/media/highlights", "alice", "admins")
	if rec.Code != http.StatusOK {
		t.Fatalf("alice media status = %d, want 200", rec.Code)
	}
	var aliceMedia api.MediaHighlightsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &aliceMedia); err != nil {
		t.Fatalf("decode alice media: %v", err)
	}
	if aliceMedia.SourceState != api.SourceStateOk || aliceMedia.Username != "alice" {
		t.Errorf("alice media = %+v, want ok/alice", aliceMedia)
	}

	// Admin endpoints: bob gets 403, alice gets 200 + live payloads.
	for _, p := range []string{"/api/v1/admin/security", "/api/v1/admin/backups", "/api/v1/admin/updates"} {
		if r := doReq(http.MethodGet, p, "bob", "media-users"); r.Code != http.StatusForbidden {
			t.Errorf("bob GET %s = %d, want 403", p, r.Code)
		}
	}

	rec = doReq(http.MethodGet, "/api/v1/admin/security", "alice", "admins")
	if rec.Code != http.StatusOK {
		t.Fatalf("admin security status = %d, want 200", rec.Code)
	}
	var sec api.SecurityStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &sec); err != nil {
		t.Fatalf("decode security: %v", err)
	}
	if sec.SourceState != api.SourceStateOk || sec.ThreatLevel != api.SecurityStatusResponseThreatLevelLow {
		t.Errorf("security = %+v, want ok/low", sec)
	}

	rec = doReq(http.MethodGet, "/api/v1/admin/backups", "alice", "admins")
	if rec.Code != http.StatusOK {
		t.Fatalf("admin backups status = %d, want 200", rec.Code)
	}
	var backups api.BackupStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &backups); err != nil {
		t.Fatalf("decode backups: %v", err)
	}
	if backups.SourceState != api.SourceStateOk || backups.OverallStatus != api.BackupStatusResponseOverallStatusOk {
		t.Errorf("backups = %+v, want ok/ok", backups)
	}

	rec = doReq(http.MethodGet, "/api/v1/admin/updates", "alice", "admins")
	if rec.Code != http.StatusOK {
		t.Fatalf("admin updates status = %d, want 200", rec.Code)
	}
	var updates api.UpdatesStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &updates); err != nil {
		t.Fatalf("decode updates: %v", err)
	}
	if updates.SourceState != api.SourceStateOk || updates.PendingCount != 0 {
		t.Errorf("updates = %+v, want ok/0", updates)
	}

	// Updates refresh trigger: 1st 202 + file written; 2nd 429 cooldown.
	rec = doReq(http.MethodPost, "/api/v1/admin/updates/refresh", "alice", "admins")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("1st POST refresh = %d, want 202 (body=%s)", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(triggerPath); err != nil {
		t.Fatalf("expected trigger file on disk at %s: %v", triggerPath, err)
	}

	rec = doReq(http.MethodPost, "/api/v1/admin/updates/refresh", "alice", "admins")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("2nd POST refresh = %d, want 429", rec.Code)
	}
}

func TestBuildRouterDegradedGraceful(t *testing.T) {
	fixturesDir := findFixturesDir(t)
	closedSrv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closedURL := closedSrv.URL
	closedSrv.Close()

	absentBase := filepath.Join(t.TempDir(), "absent")
	env := map[string]string{
		"CLOCKTOWER_AUTH_MODE":            "forward_auth",
		"CLOCKTOWER_SERVICES_CONFIG_PATH": filepath.Join(fixturesDir, "services.yaml"),
		"CLOCKTOWER_ICONS_DIR":            filepath.Join(fixturesDir, "icons"),
		"CLOCKTOWER_DOCKER_PROXY_URL":     closedURL,
		"CLOCKTOWER_DOCKER_CACHE_TTL":     "50ms",
		"CLOCKTOWER_PROC_PATH":            filepath.Join(absentBase, "proc"),
		"CLOCKTOWER_STORAGE_PROBE_PATH":   filepath.Join(absentBase, "storage"),
		"CLOCKTOWER_THERMAL_PATH":         filepath.Join(absentBase, "thermal"),
		"CLOCKTOWER_NET_STATS_PATH":       filepath.Join(absentBase, "net"),
		"CLOCKTOWER_WEATHER_LAT":          "",
		"CLOCKTOWER_WEATHER_LON":          "",
		"CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR": filepath.Join(absentBase, "media"),
		"CLOCKTOWER_SECURITY_STATUS_PATH": filepath.Join(absentBase, "security.json"),
		"CLOCKTOWER_BACKUP_STATUS_PATH":   filepath.Join(absentBase, "backups.json"),
		"CLOCKTOWER_UPDATES_STATUS_PATH":  filepath.Join(absentBase, "updates.json"),
		"CLOCKTOWER_UPDATES_TRIGGER_PATH": filepath.Join(absentBase, "triggers", "updates.trigger"),
	}
	cfg, err := config.LoadFromEnv(func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	})
	if err != nil {
		t.Fatalf("LoadFromEnv: %v", err)
	}

	router, err := buildRouter(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("buildRouter: %v", err)
	}

	doAdmin := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Remote-User", "alice")
		req.Header.Set("Remote-Groups", "admins")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Unreachable docker-proxy degrades container statuses to unknown without erroring /api/v1/services.
	rec := doAdmin(http.MethodGet, "/api/v1/services")
	if rec.Code != http.StatusOK {
		t.Fatalf("degraded /api/v1/services = %d, want 200", rec.Code)
	}
	var svc api.ServicesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &svc); err != nil {
		t.Fatalf("decode services: %v", err)
	}
	if len(svc.Groups) == 0 || len(svc.Groups[0].Services) == 0 || svc.Groups[0].Services[0].ContainerStatus != api.ContainerStatusUnknown {
		t.Errorf("expected ContainerStatusUnknown on unreachable docker-proxy")
	}

	// Missing /proc + mounts -> 200 with SourceStateError.
	rec = doAdmin(http.MethodGet, "/api/v1/telemetry")
	if rec.Code != http.StatusOK {
		t.Fatalf("degraded /api/v1/telemetry = %d, want 200", rec.Code)
	}
	var tel api.TelemetryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &tel); err != nil {
		t.Fatalf("decode telemetry: %v", err)
	}
	if tel.SourceState != api.SourceStateError || len(tel.DegradedReasons) == 0 {
		t.Errorf("expected SourceStateError with reasons, got %+v", tel)
	}

	// Unconfigured weather -> 200 SourceStateMissing.
	rec = doAdmin(http.MethodGet, "/api/v1/weather")
	if rec.Code != http.StatusOK {
		t.Fatalf("degraded /api/v1/weather = %d, want 200", rec.Code)
	}
	var weather api.WeatherResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &weather); err != nil {
		t.Fatalf("decode weather: %v", err)
	}
	if weather.SourceState != api.SourceStateMissing {
		t.Errorf("weather sourceState = %q, want missing", weather.SourceState)
	}

	// Missing status files -> 200 SourceStateMissing.
	rec = doAdmin(http.MethodGet, "/api/v1/media/highlights")
	if rec.Code != http.StatusOK {
		t.Fatalf("degraded media = %d, want 200", rec.Code)
	}
	var media api.MediaHighlightsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &media); err != nil {
		t.Fatalf("decode media: %v", err)
	}
	if media.SourceState != api.SourceStateMissing {
		t.Errorf("media sourceState = %q, want missing", media.SourceState)
	}

	rec = doAdmin(http.MethodGet, "/api/v1/admin/security")
	if rec.Code != http.StatusOK {
		t.Fatalf("degraded security = %d, want 200", rec.Code)
	}
	var sec api.SecurityStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &sec); err != nil {
		t.Fatalf("decode security: %v", err)
	}
	if sec.SourceState != api.SourceStateMissing {
		t.Errorf("security sourceState = %q, want missing", sec.SourceState)
	}

	rec = doAdmin(http.MethodGet, "/api/v1/admin/backups")
	if rec.Code != http.StatusOK {
		t.Fatalf("degraded backups = %d, want 200", rec.Code)
	}
	var backups api.BackupStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &backups); err != nil {
		t.Fatalf("decode backups: %v", err)
	}
	if backups.SourceState != api.SourceStateMissing {
		t.Errorf("backups sourceState = %q, want missing", backups.SourceState)
	}

	rec = doAdmin(http.MethodGet, "/api/v1/admin/updates")
	if rec.Code != http.StatusOK {
		t.Fatalf("degraded updates = %d, want 200", rec.Code)
	}
	var updates api.UpdatesStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &updates); err != nil {
		t.Fatalf("decode updates: %v", err)
	}
	if updates.SourceState != api.SourceStateMissing {
		t.Errorf("updates sourceState = %q, want missing", updates.SourceState)
	}

	// Missing trigger directory -> 500 trigger_write_failed.
	rec = doAdmin(http.MethodPost, "/api/v1/admin/updates/refresh")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("degraded POST refresh = %d, want 500", rec.Code)
	}
}

func findFixturesDir(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for range 6 {
		candidate := filepath.Join(dir, "fixtures")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Fatalf("unable to locate fixtures directory")
	return ""
}

func copyWithFreshTimestamp(t *testing.T, src, dst, field, value string) {
	t.Helper()
	raw, err := os.ReadFile(src) // #nosec G304 -- test fixture path
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("unmarshal %s: %v", src, err)
	}
	obj[field] = value
	updated, err := json.Marshal(obj)
	if err != nil {
		t.Fatalf("marshal %s: %v", dst, err)
	}
	if err := os.WriteFile(dst, updated, 0o600); err != nil {
		t.Fatalf("write %s: %v", dst, err)
	}
}
