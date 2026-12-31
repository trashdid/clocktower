package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/adapters"
	"github.com/clocktower/clocktower/internal/api"
)

type stubHealthProvider struct {
	statuses map[string]api.ContainerStatus
}

func (s stubHealthProvider) StatusFor(_ context.Context, containerName string) api.ContainerStatus {
	if st, ok := s.statuses[containerName]; ok {
		return st
	}
	return api.ContainerStatusUnknown
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestFixturesCatalogRBAC(t *testing.T) {
	cat := NewCatalog(filepath.Join("..", "..", "..", "fixtures", "services.yaml"), discardLogger())
	ctx := context.Background()

	snap, err := cat.Get(ctx)
	if err != nil {
		t.Fatalf("cat.Get failed: %v", err)
	}
	if snap.Title != "Clocktower" {
		t.Errorf("Title = %q, want Clocktower", snap.Title)
	}

	health := adapters.StubContainerHealthProvider{}

	// alice: admin + artcraft -> all 3 groups, 25 services.
	aliceResp := FilterForUser(snap, []string{"admins", "artcraft"}, true, ctx, health)
	if len(aliceResp.Groups) != 3 {
		t.Fatalf("alice group count = %d, want 3", len(aliceResp.Groups))
	}
	aliceCount := 0
	foundRestic := false
	foundArtcraft := false
	for _, g := range aliceResp.Groups {
		aliceCount += len(g.Services)
		if g.Id == "artcraft-creative-suite" {
			foundArtcraft = true
			if !g.Collapsed {
				t.Errorf("expected artcraft-creative-suite to be collapsed=true")
			}
		}
		for _, s := range g.Services {
			if s.Id == "restic-browser" {
				foundRestic = true
			}
			if !s.OpenInNewTab {
				t.Errorf("service %q OpenInNewTab = false, want true", s.Id)
			}
		}
	}
	if aliceCount != 25 {
		t.Errorf("alice service count = %d, want 25", aliceCount)
	}
	if !foundRestic || !foundArtcraft {
		t.Errorf("alice missing expected restricted items: restic=%v artcraft=%v", foundRestic, foundArtcraft)
	}

	// bob: media-users only -> 2 groups (media, cloud-storage), 8 services, zero leaked restricted IDs/URLs.
	bobResp := FilterForUser(snap, []string{"media-users"}, false, ctx, health)
	if len(bobResp.Groups) != 2 {
		t.Fatalf("bob group count = %d, want 2", len(bobResp.Groups))
	}
	if bobResp.Groups[0].Id != "media" || bobResp.Groups[1].Id != "cloud-storage" {
		t.Errorf("bob groups = [%s, %s], want [media, cloud-storage]", bobResp.Groups[0].Id, bobResp.Groups[1].Id)
	}
	bobCount := 0
	for _, g := range bobResp.Groups {
		bobCount += len(g.Services)
	}
	if bobCount != 8 {
		t.Errorf("bob service count = %d, want 8", bobCount)
	}

	rawBobJSON, err := json.Marshal(bobResp)
	if err != nil {
		t.Fatalf("json.Marshal(bobResp): %v", err)
	}
	bobBody := string(rawBobJSON)
	for _, forbidden := range []string{
		"restic-browser",
		"restic.home.example.test",
		"artcraft-creative-suite",
		"penpot.home.example.test",
		"forgejo",
	} {
		if strings.Contains(bobBody, forbidden) {
			t.Errorf("bob response leaked restricted value %q: %s", forbidden, bobBody)
		}
	}

	// Non-admin user with artcraft group sees artcraft-creative-suite, still not restic-browser.
	artistResp := FilterForUser(snap, []string{"artcraft"}, false, ctx, health)
	if len(artistResp.Groups) != 3 {
		t.Fatalf("artist group count = %d, want 3", len(artistResp.Groups))
	}
	artistRaw, _ := json.Marshal(artistResp)
	if strings.Contains(string(artistRaw), "restic-browser") {
		t.Errorf("non-admin artist should not see restic-browser")
	}
}

func TestCatalogEmptyGroupStrippingAndDefaults(t *testing.T) {
	yamlDoc := `
version: 1
title: "   "
groups:
  - id: "admin-only-services"
    name: "Admin Tools"
    description: "   "
    icon: ""
    services:
      - id: "secret-tool"
        name: "Secret Tool"
        description: "Only admins"
        url: "https://secret.example.test"
        icon: "secret.svg"
        allowed_groups:
          - "admins"
  - id: "public-tools"
    name: "Public Tools"
    description: "Visible tools"
    icon: "tools.svg"
    services:
      - id: "health-app"
        name: "Health App"
        description: "Linked container"
        url: "http://health.example.test:8080"
        icon: "health.png"
        container: "health-ctr"
      - id: "same-tab"
        name: "Same Tab"
        description: "Explicit false"
        url: "https://same.example.test"
        icon: "same.webp"
        open_in_new_tab: false
`
	snap, err := ParseAndValidate([]byte(yamlDoc), time.Now(), int64(len(yamlDoc)))
	if err != nil {
		t.Fatalf("ParseAndValidate failed: %v", err)
	}
	if snap.Title != DefaultTitle {
		t.Errorf("Title = %q, want %q", snap.Title, DefaultTitle)
	}
	if snap.Groups[0].Description != nil {
		t.Errorf("expected nil Description for whitespace-only description, got %q", *snap.Groups[0].Description)
	}
	if snap.Groups[0].Icon != nil {
		t.Errorf("expected nil Icon for empty icon, got %q", *snap.Groups[0].Icon)
	}
	if snap.Groups[1].Description == nil || *snap.Groups[1].Description != "Visible tools" {
		t.Errorf("unexpected group[1] description: %v", snap.Groups[1].Description)
	}
	if snap.Groups[1].Icon == nil || *snap.Groups[1].Icon != "tools.svg" {
		t.Errorf("unexpected group[1] icon: %v", snap.Groups[1].Icon)
	}

	health := stubHealthProvider{
		statuses: map[string]api.ContainerStatus{
			"health-ctr": api.ContainerStatusHealthy,
		},
	}

	// Regular user: admin-only-services has 0 visible services -> stripped!
	userResp := FilterForUser(snap, []string{"users"}, false, context.Background(), health)
	if len(userResp.Groups) != 1 {
		t.Fatalf("userResp groups = %d, want 1 (empty group stripped)", len(userResp.Groups))
	}
	g := userResp.Groups[0]
	if g.Id != "public-tools" || len(g.Services) != 2 {
		t.Fatalf("unexpected group: %+v", g)
	}
	if !g.Services[0].OpenInNewTab {
		t.Errorf("omitted open_in_new_tab should default to true")
	}
	if g.Services[0].Container == nil || *g.Services[0].Container != "health-ctr" {
		t.Errorf("unexpected Container: %v", g.Services[0].Container)
	}
	if g.Services[0].ContainerStatus != api.ContainerStatusHealthy {
		t.Errorf("ContainerStatus = %q, want healthy", g.Services[0].ContainerStatus)
	}
	if g.Services[1].OpenInNewTab {
		t.Errorf("explicit open_in_new_tab=false should remain false")
	}
	if g.Services[1].Container != nil {
		t.Errorf("unlinked Container should be nil, got %q", *g.Services[1].Container)
	}
	if g.Services[1].ContainerStatus != api.ContainerStatusNone {
		t.Errorf("unlinked ContainerStatus = %q, want none", g.Services[1].ContainerStatus)
	}

	// Admin user with nil health provider -> ContainerStatusUnknown for linked, none for unlinked.
	adminResp := FilterForUser(snap, nil, true, context.Background(), nil)
	if len(adminResp.Groups) != 2 {
		t.Fatalf("adminResp groups = %d, want 2", len(adminResp.Groups))
	}
	if adminResp.Groups[0].Description != nil || adminResp.Groups[0].Icon != nil {
		t.Errorf("expected nil Description/Icon on admin-only-services")
	}
	if adminResp.Groups[1].Services[0].ContainerStatus != api.ContainerStatusUnknown {
		t.Errorf("expected unknown status with nil health provider, got %q", adminResp.Groups[1].Services[0].ContainerStatus)
	}

	// Nil snapshot -> non-nil empty slice.
	nilResp := FilterForUser(nil, nil, false, context.Background(), nil)
	rawNil, err := json.Marshal(nilResp)
	if err != nil {
		t.Fatalf("json.Marshal(nilResp): %v", err)
	}
	if strings.Contains(string(rawNil), `"groups":null`) {
		t.Errorf("Groups must serialize as [], not null: %s", rawNil)
	}
}

func TestCatalogLiveReloadAndGracefulFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "services.yaml")

	// 1. Missing initial file returns error.
	cat := NewCatalog(path, discardLogger())
	if _, err := cat.Get(context.Background()); err == nil {
		t.Fatal("expected error when initial services.yaml does not exist")
	}

	// 2. Write invalid initial file -> returns error.
	if err := os.WriteFile(path, []byte("version: 2\ngroups: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := cat.Get(context.Background()); err == nil {
		t.Fatal("expected error for invalid initial services.yaml")
	}

	// 3. Write valid v1 file -> loads cleanly.
	v1 := `
version: 1
title: "Home"
groups:
  - id: "core"
    name: "Core"
    services:
      - id: "svc1"
        name: "Service 1"
        description: "First"
        url: "https://svc1.example.test"
        icon: "svc1.svg"
`
	t1 := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	if err := os.WriteFile(path, []byte(v1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, t1, t1); err != nil {
		t.Fatal(err)
	}

	snap1, err := cat.Get(context.Background())
	if err != nil {
		t.Fatalf("initial valid load failed: %v", err)
	}
	if len(snap1.Groups) != 1 || len(snap1.Groups[0].Services) != 1 {
		t.Fatalf("unexpected initial snapshot: %+v", snap1)
	}

	// Repeated Get with unchanged mtime/size returns cached snapshot pointer.
	snap1Again, err := cat.Get(context.Background())
	if err != nil {
		t.Fatalf("cached Get failed: %v", err)
	}
	if snap1Again != snap1 {
		t.Errorf("expected cached snapshot pointer reuse when mtime/size unchanged")
	}

	// 4. Update mtime with a new service -> reloads automatically.
	v2 := `
version: 1
title: "Home Updated"
groups:
  - id: "core"
    name: "Core"
    services:
      - id: "svc1"
        name: "Service 1"
        description: "First"
        url: "https://svc1.example.test"
        icon: "svc1.svg"
      - id: "svc2"
        name: "Service 2"
        description: "Second"
        url: "https://svc2.example.test"
        icon: "svc2.png"
`
	t2 := t1.Add(5 * time.Second)
	if err := os.WriteFile(path, []byte(v2), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, t2, t2); err != nil {
		t.Fatal(err)
	}

	snap2, err := cat.Get(context.Background())
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if snap2.Title != "Home Updated" || len(snap2.Groups[0].Services) != 2 {
		t.Fatalf("expected reloaded snapshot with 2 services, got %+v", snap2)
	}

	// 5. Corrupt YAML with newer mtime -> logs warning and retains last valid snapshot.
	t3 := t2.Add(5 * time.Second)
	if err := os.WriteFile(path, []byte(":::not-valid-yaml:::"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, t3, t3); err != nil {
		t.Fatal(err)
	}

	snapFallback, err := cat.Get(context.Background())
	if err != nil {
		t.Fatalf("expected graceful fallback to last valid snapshot, got error: %v", err)
	}
	if snapFallback != snap2 {
		t.Errorf("expected retained snapshot snap2 after invalid reload")
	}

	// 6. Canceled context returns context error.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := cat.Get(canceledCtx); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

func TestCatalogValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		yaml string
	}{
		{
			name: "invalid yaml syntax",
			yaml: "version: [1",
		},
		{
			name: "wrong version",
			yaml: "version: 2\ngroups: []\n",
		},
		{
			name: "blank group id",
			yaml: "version: 1\ngroups:\n  - id: \" \"\n    name: \"G\"\n",
		},
		{
			name: "duplicate group id",
			yaml: "version: 1\ngroups:\n  - id: \"g1\"\n    name: \"G1\"\n  - id: \"g1\"\n    name: \"G2\"\n",
		},
		{
			name: "blank group name",
			yaml: "version: 1\ngroups:\n  - id: \"g1\"\n    name: \"\"\n",
		},
		{
			name: "duplicate group name",
			yaml: "version: 1\ngroups:\n  - id: \"g1\"\n    name: \"Same\"\n  - id: \"g2\"\n    name: \"Same\"\n",
		},
		{
			name: "invalid group icon",
			yaml: "version: 1\ngroups:\n  - id: \"g1\"\n    name: \"G1\"\n    icon: \"../evil.svg\"\n",
		},
		{
			name: "blank service id",
			yaml: "version: 1\ngroups:\n  - id: \"g1\"\n    name: \"G1\"\n    services:\n      - id: \"\"\n        name: \"S\"\n        description: \"D\"\n        url: \"https://a.test\"\n        icon: \"a.svg\"\n",
		},
		{
			name: "duplicate service id across groups",
			yaml: "version: 1\ngroups:\n  - id: \"g1\"\n    name: \"G1\"\n    services:\n      - id: \"dup\"\n        name: \"S1\"\n        description: \"D\"\n        url: \"https://a.test\"\n        icon: \"a.svg\"\n  - id: \"g2\"\n    name: \"G2\"\n    services:\n      - id: \"dup\"\n        name: \"S2\"\n        description: \"D\"\n        url: \"https://b.test\"\n        icon: \"b.svg\"\n",
		},
		{
			name: "missing service description",
			yaml: "version: 1\ngroups:\n  - id: \"g1\"\n    name: \"G1\"\n    services:\n      - id: \"s1\"\n        name: \"S1\"\n        description: \"  \"\n        url: \"https://a.test\"\n        icon: \"a.svg\"\n",
		},
		{
			name: "invalid service url scheme",
			yaml: "version: 1\ngroups:\n  - id: \"g1\"\n    name: \"G1\"\n    services:\n      - id: \"s1\"\n        name: \"S1\"\n        description: \"D\"\n        url: \"javascript:alert(1)\"\n        icon: \"a.svg\"\n",
		},
		{
			name: "missing service icon",
			yaml: "version: 1\ngroups:\n  - id: \"g1\"\n    name: \"G1\"\n    services:\n      - id: \"s1\"\n        name: \"S1\"\n        description: \"D\"\n        url: \"https://a.test\"\n        icon: \"\"\n",
		},
		{
			name: "unsupported service icon ext",
			yaml: "version: 1\ngroups:\n  - id: \"g1\"\n    name: \"G1\"\n    services:\n      - id: \"s1\"\n        name: \"S1\"\n        description: \"D\"\n        url: \"https://a.test\"\n        icon: \"a.html\"\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseAndValidate([]byte(tc.yaml), time.Now(), 10); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}
}

func TestValidateIconFilename(t *testing.T) {
	valid := map[string]string{
		"jellyfin.svg":                    "image/svg+xml",
		"icon-1_2.PNG":                    "image/png",
		"photo.webp":                      "image/webp",
		strings.Repeat("a", 124) + ".svg": "image/svg+xml",
	}
	for name, wantMIME := range valid {
		gotMIME, ok := ValidateIconFilename(name)
		if !ok || gotMIME != wantMIME {
			t.Errorf("ValidateIconFilename(%q) = (%q, %v), want (%q, true)", name, gotMIME, ok, wantMIME)
		}
	}

	invalid := []string{
		"",
		".",
		"..",
		"../secret.svg",
		"a..b.svg",
		"sub/a.svg",
		`foo\bar.svg`,
		"bad\x00.svg",
		"bad.txt",
		"bad.html",
		"bad.json",
		"noext",
		strings.Repeat("a", 125) + ".svg", // 129 chars
	}
	for _, name := range invalid {
		if mime, ok := ValidateIconFilename(name); ok {
			t.Errorf("ValidateIconFilename(%q) = (%q, true), want false", name, mime)
		}
	}
}

func TestIconHandlerServingAndSecurity(t *testing.T) {
	// 1. Real fixtures/icons/jellyfin.svg
	fixtureIcons := filepath.Join("..", "..", "..", "fixtures", "icons")
	fh := NewIconHandler(fixtureIcons, discardLogger())
	req := httptest.NewRequest(http.MethodGet, "/icons/jellyfin.svg", nil)
	rec := httptest.NewRecorder()
	fh.ServeIcon(rec, req, "jellyfin.svg")
	if rec.Code != http.StatusOK {
		t.Fatalf("fixture jellyfin.svg status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/svg+xml" {
		t.Errorf("Content-Type = %q, want image/svg+xml", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
	if !strings.Contains(rec.Body.String(), "<svg") {
		t.Errorf("expected SVG content, got: %s", rec.Body.String())
	}

	// 2. Temp dir with .png, .webp, symlink inside dir, symlink escaping dir, subdir named foo.svg
	root := t.TempDir()
	iconsDir := filepath.Join(root, "icons")
	if err := os.MkdirAll(iconsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(root, "secret.svg")
	if err := os.WriteFile(outsideFile, []byte("<svg>SECRET</svg>"), 0o600); err != nil {
		t.Fatal(err)
	}

	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47}
	webpBytes := []byte("RIFF\x00\x00\x00\x00WEBP")
	if err := os.WriteFile(filepath.Join(iconsDir, "logo.png"), pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconsDir, "hero.webp"), webpBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(iconsDir, "dir.svg"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(iconsDir, "escape.svg")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(iconsDir, "logo.png"), filepath.Join(iconsDir, "alias.png")); err != nil {
		t.Fatal(err)
	}

	h := NewIconHandler(iconsDir, discardLogger())

	// Valid .png and .webp and internal symlink
	for _, tc := range []struct {
		name     string
		wantMIME string
		wantBody []byte
	}{
		{"logo.png", "image/png", pngBytes},
		{"hero.webp", "image/webp", webpBytes},
		{"alias.png", "image/png", pngBytes},
	} {
		r := httptest.NewRequest(http.MethodGet, "/icons/"+tc.name, nil)
		w := httptest.NewRecorder()
		h.ServeIcon(w, r, tc.name)
		if w.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", tc.name, w.Code)
		}
		if w.Header().Get("Content-Type") != tc.wantMIME {
			t.Errorf("%s Content-Type = %q, want %q", tc.name, w.Header().Get("Content-Type"), tc.wantMIME)
		}
		if !bytes.Equal(w.Body.Bytes(), tc.wantBody) {
			t.Errorf("%s body mismatch", tc.name)
		}
	}

	// Bad filenames -> 400 JSON ErrorResponse
	for _, bad := range []string{"../secret.svg", "sub/a.svg", `a\b.svg`, ".", "..", "bad.txt", "bad.html", "bad.json"} {
		r := httptest.NewRequest(http.MethodGet, "/icons/bad", nil)
		w := httptest.NewRecorder()
		h.ServeIcon(w, r, bad)
		if w.Code != http.StatusBadRequest {
			t.Errorf("bad filename %q status = %d, want 400", bad, w.Code)
		}
		var errResp api.ErrorResponse
		if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
			t.Errorf("bad filename %q invalid JSON error: %v", bad, err)
		}
	}

	// Escaped symlink, directory, missing file -> 404 JSON ErrorResponse without leaking secret
	for _, nf := range []string{"escape.svg", "dir.svg", "missing.svg"} {
		r := httptest.NewRequest(http.MethodGet, "/icons/"+nf, nil)
		w := httptest.NewRecorder()
		h.ServeIcon(w, r, nf)
		if w.Code != http.StatusNotFound {
			t.Errorf("not-found case %q status = %d, want 404", nf, w.Code)
		}
		if strings.Contains(w.Body.String(), "SECRET") {
			t.Fatalf("symlink escape %q leaked outside file contents!", nf)
		}
		var errResp api.ErrorResponse
		if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
			t.Errorf("not-found case %q invalid JSON error: %v", nf, err)
		}
	}

	// Missing icons directory -> 404 JSON ErrorResponse
	missingDirHandler := NewIconHandler(filepath.Join(root, "does-not-exist"), discardLogger())
	w := httptest.NewRecorder()
	missingDirHandler.ServeIcon(w, httptest.NewRequest(http.MethodGet, "/icons/a.svg", nil), "a.svg")
	if w.Code != http.StatusNotFound {
		t.Errorf("missing dir status = %d, want 404", w.Code)
	}
}

func TestCustomCSSHandler(t *testing.T) {
	// 1. Unset path -> 200 OK fallback comment
	unset := NewCustomCSSHandler("", discardLogger())
	w := httptest.NewRecorder()
	unset.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("unset status = %d, want 200", w.Code)
	}
	if w.Body.String() != CustomCSSFallback {
		t.Errorf("unset body = %q, want %q", w.Body.String(), CustomCSSFallback)
	}
	if got := w.Header().Get("Content-Type"); got != "text/css; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/css; charset=utf-8", got)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
	if w.Header().Get("ETag") == "" {
		t.Errorf("expected non-empty ETag")
	}

	// 2. Real fixtures/custom.css + If-None-Match 304
	fixCSS := NewCustomCSSHandler(filepath.Join("..", "..", "..", "fixtures", "custom.css"), discardLogger())
	w2 := httptest.NewRecorder()
	fixCSS.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
	if w2.Code != http.StatusOK {
		t.Fatalf("fixtures/custom.css status = %d, want 200", w2.Code)
	}
	if !strings.Contains(w2.Body.String(), "--ct-accent-primary") {
		t.Errorf("expected fixtures/custom.css contents")
	}
	etag := w2.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag header")
	}

	r304 := httptest.NewRequest(http.MethodGet, "/custom.css", nil)
	r304.Header.Set("If-None-Match", etag)
	w304 := httptest.NewRecorder()
	fixCSS.ServeHTTP(w304, r304)
	if w304.Code != http.StatusNotModified {
		t.Errorf("If-None-Match status = %d, want 304", w304.Code)
	}
	if w304.Body.Len() != 0 {
		t.Errorf("expected empty 304 body, got %d bytes", w304.Body.Len())
	}
	if w304.Header().Get("X-Content-Type-Options") != "nosniff" || w304.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("304 missing required cache/nosniff headers")
	}

	// 3. Live mtime reload + missing + directory + exact 524,288B + oversized 524,289B
	dir := t.TempDir()
	cssPath := filepath.Join(dir, "custom.css")
	h := NewCustomCSSHandler(cssPath, discardLogger())

	// Missing file -> 200 fallback
	wMissing := httptest.NewRecorder()
	h.ServeHTTP(wMissing, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
	if wMissing.Code != http.StatusOK || wMissing.Body.String() != CustomCSSFallback {
		t.Errorf("missing file got code=%d body=%q", wMissing.Code, wMissing.Body.String())
	}

	// Write v1
	t1 := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	if err := os.WriteFile(cssPath, []byte(":root { --ct-accent-primary: #111111; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(cssPath, t1, t1); err != nil {
		t.Fatal(err)
	}
	wv1 := httptest.NewRecorder()
	h.ServeHTTP(wv1, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
	if wv1.Code != http.StatusOK || !strings.Contains(wv1.Body.String(), "#111111") {
		t.Fatalf("v1 unexpected: code=%d body=%q", wv1.Code, wv1.Body.String())
	}
	etag1 := wv1.Header().Get("ETag")

	// Update file with newer mtime -> reloads and changes ETag
	t2 := t1.Add(3 * time.Second)
	if err := os.WriteFile(cssPath, []byte(":root { --ct-accent-primary: #222222; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(cssPath, t2, t2); err != nil {
		t.Fatal(err)
	}
	wv2 := httptest.NewRecorder()
	h.ServeHTTP(wv2, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
	if wv2.Code != http.StatusOK || !strings.Contains(wv2.Body.String(), "#222222") {
		t.Fatalf("v2 unexpected: code=%d body=%q", wv2.Code, wv2.Body.String())
	}
	if wv2.Header().Get("ETag") == etag1 {
		t.Errorf("expected ETag change after custom.css modification")
	}

	// Exact boundary: 524,288 bytes -> served in full
	exact := bytes.Repeat([]byte("a"), MaxCustomCSSBytes)
	t3 := t2.Add(3 * time.Second)
	if err := os.WriteFile(cssPath, exact, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(cssPath, t3, t3); err != nil {
		t.Fatal(err)
	}
	wExact := httptest.NewRecorder()
	h.ServeHTTP(wExact, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
	if wExact.Code != http.StatusOK || wExact.Body.Len() != MaxCustomCSSBytes {
		t.Fatalf("exact 512 KiB boundary got code=%d len=%d, want 200 and %d", wExact.Code, wExact.Body.Len(), MaxCustomCSSBytes)
	}

	// Oversized: 524,289 bytes -> 200 fallback comment
	over := bytes.Repeat([]byte("b"), MaxCustomCSSBytes+1)
	t4 := t3.Add(3 * time.Second)
	if err := os.WriteFile(cssPath, over, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(cssPath, t4, t4); err != nil {
		t.Fatal(err)
	}
	wOver := httptest.NewRecorder()
	h.ServeHTTP(wOver, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
	if wOver.Code != http.StatusOK || wOver.Body.String() != CustomCSSFallback {
		t.Fatalf("oversized file got code=%d body=%q, want 200 fallback", wOver.Code, wOver.Body.String())
	}

	// Directory path -> 200 fallback comment
	dirHandler := NewCustomCSSHandler(dir, discardLogger())
	wDir := httptest.NewRecorder()
	dirHandler.ServeHTTP(wDir, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
	if wDir.Code != http.StatusOK || wDir.Body.String() != CustomCSSFallback {
		t.Fatalf("directory path got code=%d body=%q, want 200 fallback", wDir.Code, wDir.Body.String())
	}
}

func TestConcurrentCatalogAndCustomCSS(t *testing.T) {
	cat := NewCatalog(filepath.Join("..", "..", "..", "fixtures", "services.yaml"), discardLogger())
	css := NewCustomCSSHandler(filepath.Join("..", "..", "..", "fixtures", "custom.css"), discardLogger())

	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			snap, err := cat.Get(context.Background())
			if err != nil {
				t.Errorf("concurrent cat.Get error: %v", err)
				return
			}
			resp := FilterForUser(snap, []string{"media-users"}, false, context.Background(), adapters.StubContainerHealthProvider{})
			if len(resp.Groups) != 2 {
				t.Errorf("concurrent FilterForUser groups = %d, want 2", len(resp.Groups))
			}

			w := httptest.NewRecorder()
			css.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
			if w.Code != http.StatusOK {
				t.Errorf("concurrent custom.css status = %d", w.Code)
			}
		})
	}
	wg.Wait()
}

func TestIconHandlerETagAndNotModified(t *testing.T) {
	dir := t.TempDir()
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><circle cx="8" cy="8" r="6"/></svg>`
	if err := os.WriteFile(filepath.Join(dir, "test.svg"), []byte(svg), 0o600); err != nil {
		t.Fatal(err)
	}

	h := NewIconHandler(dir, discardLogger())

	w1 := httptest.NewRecorder()
	h.ServeIcon(w1, httptest.NewRequest(http.MethodGet, "/icons/test.svg", nil), "test.svg")
	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w1.Code)
	}
	etag := w1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected non-empty ETag header")
	}
	if got := w1.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("expected Cache-Control no-cache, got %q", got)
	}
	if got := w1.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected nosniff, got %q", got)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/icons/test.svg", nil)
	req2.Header.Set("If-None-Match", etag)
	w2 := httptest.NewRecorder()
	h.ServeIcon(w2, req2, "test.svg")
	if w2.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", w2.Code)
	}
	if w2.Body.Len() != 0 {
		t.Fatalf("expected empty body on 304, got %d bytes", w2.Body.Len())
	}
}

func TestCatalogAndCustomCSSAtomicRenameReload(t *testing.T) {
	dir := t.TempDir()
	fixedTime := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	// 1. Atomic rename replacement of services.yaml with identical mtime AND identical byte size.
	servicesPath := filepath.Join(dir, "services.yaml")
	v1 := "version: 1\ntitle: \"Alpha1\"\ngroups:\n  - id: \"core\"\n    name: \"Core\"\n    services:\n      - id: \"svc-a\"\n        name: \"App One\"\n        description: \"First\"\n        url: \"https://a.example.test\"\n        icon: \"a.svg\"\n"
	v2 := "version: 1\ntitle: \"Bravo2\"\ngroups:\n  - id: \"core\"\n    name: \"Core\"\n    services:\n      - id: \"svc-b\"\n        name: \"App Two\"\n        description: \"Pairs\"\n        url: \"https://b.example.test\"\n        icon: \"b.svg\"\n"
	if len(v1) != len(v2) {
		t.Fatalf("test setup error: len(v1)=%d != len(v2)=%d", len(v1), len(v2))
	}

	if err := os.WriteFile(servicesPath, []byte(v1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(servicesPath, fixedTime, fixedTime); err != nil {
		t.Fatal(err)
	}

	cat := NewCatalog(servicesPath, discardLogger())
	snap1, err := cat.Get(context.Background())
	if err != nil {
		t.Fatalf("initial catalog load failed: %v", err)
	}
	if snap1.Title != "Alpha1" || snap1.Groups[0].Services[0].ID != "svc-a" {
		t.Fatalf("unexpected snap1: title=%q service=%q", snap1.Title, snap1.Groups[0].Services[0].ID)
	}

	tmpServices := filepath.Join(dir, ".services.yaml.tmp")
	if err := os.WriteFile(tmpServices, []byte(v2), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(tmpServices, fixedTime, fixedTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmpServices, servicesPath); err != nil {
		t.Fatal(err)
	}

	snap2, err := cat.Get(context.Background())
	if err != nil {
		t.Fatalf("catalog reload after atomic rename failed: %v", err)
	}
	if snap2.Title != "Bravo2" || snap2.Groups[0].Services[0].ID != "svc-b" {
		t.Fatalf("stale catalog read after atomic rename: title=%q service=%q", snap2.Title, snap2.Groups[0].Services[0].ID)
	}

	// 2. Atomic rename replacement of custom.css with identical mtime AND identical byte size.
	cssPath := filepath.Join(dir, "custom.css")
	css1 := ":root { --ct-accent-primary: #112233; }\n"
	css2 := ":root { --ct-accent-primary: #445566; }\n"
	if len(css1) != len(css2) {
		t.Fatalf("test setup error: len(css1)=%d != len(css2)=%d", len(css1), len(css2))
	}

	if err := os.WriteFile(cssPath, []byte(css1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(cssPath, fixedTime, fixedTime); err != nil {
		t.Fatal(err)
	}

	cssHandler := NewCustomCSSHandler(cssPath, discardLogger())
	w1 := httptest.NewRecorder()
	cssHandler.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
	if w1.Code != http.StatusOK || !strings.Contains(w1.Body.String(), "#112233") {
		t.Fatalf("initial custom.css unexpected: code=%d body=%q", w1.Code, w1.Body.String())
	}
	etag1 := w1.Header().Get("ETag")

	tmpCSS := filepath.Join(dir, ".custom.css.tmp")
	if err := os.WriteFile(tmpCSS, []byte(css2), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(tmpCSS, fixedTime, fixedTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmpCSS, cssPath); err != nil {
		t.Fatal(err)
	}

	w2 := httptest.NewRecorder()
	cssHandler.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/custom.css", nil))
	if w2.Code != http.StatusOK || !strings.Contains(w2.Body.String(), "#445566") {
		t.Fatalf("stale custom.css read after atomic rename: code=%d body=%q", w2.Code, w2.Body.String())
	}
	if w2.Header().Get("ETag") == etag1 {
		t.Fatalf("expected ETag change after atomic rename of custom.css")
	}
}
