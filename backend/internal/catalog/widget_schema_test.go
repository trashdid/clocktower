package catalog

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/adapters"
)

func TestWidgetRBACIntersection(t *testing.T) {
	w := Widget{
		ID:                         "svc-w",
		Title:                      "Service Widget",
		Type:                       "file",
		Template:                   "stat-badges",
		Placement:                  "service-card",
		ServiceID:                  "svc",
		ParentGroupAllowedGroups:   []string{"eng", "ops"},
		ParentServiceAllowedGroups: []string{"eng", "media"},
		AllowedGroups:              []string{"eng"},
	}

	if !w.IsVisibleTo([]string{"eng"}, false) {
		t.Errorf("expected eng member to see widget")
	}
	if w.IsVisibleTo([]string{"ops"}, false) {
		t.Errorf("expected ops-only member to be denied by service/widget intersection")
	}
	if w.IsVisibleTo([]string{"media"}, false) {
		t.Errorf("expected media-only member to be denied by group/widget intersection")
	}
	if !w.IsVisibleTo([]string{}, true) {
		t.Errorf("expected admin to see non-admin-only widget")
	}

	adminOnly := w
	adminOnly.AdminOnly = true
	if adminOnly.IsVisibleTo([]string{"eng"}, false) {
		t.Errorf("expected admin_only widget to deny non-admin even in allowed groups")
	}
	if !adminOnly.IsVisibleTo([]string{}, true) {
		t.Errorf("expected admin_only widget to allow admin")
	}
}

func TestWidgetEnvInterpolationUnconfiguredAndLogRedaction(t *testing.T) {
	yamlData := []byte(`version: 1
groups:
  - id: "docs"
    name: "Docs"
    services:
      - id: "paperless"
        name: "Paperless"
        description: "Documents"
        url: "https://docs.example.test"
        icon: "paperless.svg"
        widget:
          type: "http"
          template: "stat-badges"
          http:
            url: "${API_BASE}/stats"
            headers:
              Authorization: "Token ${API_TOKEN}"
            fields:
              - label: "Inbox"
                path: "$.count"
                tone: "warning-if-gt-0"
`)

	// Missing env vars mark widget unconfigured without failing parse.
	snapUnconf, err := ParseAndValidateWithEnv(yamlData, time.Now(), int64(len(yamlData)), func(string) (string, bool) {
		return "", false
	})
	if err != nil {
		t.Fatalf("expected graceful unconfigured parse, got error: %v", err)
	}
	pw, ok := snapUnconf.WidgetsByID["service-paperless"]
	if !ok {
		t.Fatalf("expected defaulted id service-paperless")
	}
	if !pw.Unconfigured || pw.HTTP != nil {
		t.Fatalf("expected Unconfigured=true and nil HTTP config, got %+v", pw)
	}

	// Present env vars resolve and redact completely in slog output.
	const secret = "top-secret-token-xyz"
	const baseURL = "https://paperless.internal.example.test"
	env := map[string]string{"API_BASE": baseURL, "API_TOKEN": secret}
	snapOK, err := ParseAndValidateWithEnv(yamlData, time.Now(), int64(len(yamlData)), func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	})
	if err != nil {
		t.Fatalf("unexpected parse error with env set: %v", err)
	}
	pwOK := snapOK.WidgetsByID["service-paperless"]
	if pwOK.Unconfigured || pwOK.HTTP == nil || pwOK.HTTP.URL != baseURL+"/stats" {
		t.Fatalf("expected resolved HTTP widget, got unconfigured=%v", pwOK.Unconfigured)
	}

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	logger.Info("widget dump", slog.Any("widget", pwOK), slog.Any("http", *pwOK.HTTP))
	if strings.Contains(buf.String(), secret) || strings.Contains(buf.String(), baseURL) {
		t.Fatalf("slog output leaked widget URL or secret: %s", buf.String())
	}
}

func TestFixturesServicesYAMLWidgetsAndRBAC(t *testing.T) {
	cat := NewCatalogWithEnv(filepath.Join("..", "..", "..", "fixtures", "services.yaml"), discardLogger(), func(string) (string, bool) {
		return "", false
	})
	snap, err := cat.Get(context.Background())
	if err != nil {
		t.Fatalf("cat.Get fixtures: %v", err)
	}
	if len(snap.Widgets) < 6 {
		t.Fatalf("expected >= 6 widgets in fixtures/services.yaml, got %d", len(snap.Widgets))
	}

	// Bob (non-admin) must NOT see restic-summary or admin-ops-queue, nor widgetId on restricted services.
	bobResp := FilterForUser(snap, []string{"media-users"}, false, context.Background(), adapters.StubContainerHealthProvider{})
	for _, g := range bobResp.Groups {
		for _, s := range g.Services {
			if s.Id == "restic-browser" {
				t.Fatalf("bob should not see restic-browser")
			}
			if s.Id == "paperless" && (s.WidgetId == nil || *s.WidgetId != "paperless-inbox") {
				t.Errorf("bob should see paperless widgetId=paperless-inbox, got %v", s.WidgetId)
			}
		}
	}
	if snap.WidgetsByID["restic-summary"].IsVisibleTo([]string{"media-users"}, false) {
		t.Errorf("bob must not be authorized for restic-summary (parent service is admins-only)")
	}
	if !snap.WidgetsByID["restic-summary"].IsVisibleTo([]string{"admins"}, true) {
		t.Errorf("admin must be authorized for restic-summary")
	}
}

func TestWidgetHotReloadOnAtomicRename(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "services.yaml")
	write := func(content string) {
		tmpPath := cfgPath + ".tmp"
		if err := os.WriteFile(tmpPath, []byte(content), 0o600); err != nil {
			t.Fatalf("write tmp: %v", err)
		}
		if err := os.Rename(tmpPath, cfgPath); err != nil {
			t.Fatalf("rename: %v", err)
		}
	}

	write(`version: 1
groups:
  - id: "g"
    name: "Group"
    services:
      - id: "s"
        name: "Svc"
        description: "Desc"
        url: "https://s.example.test"
        icon: "jellyfin.svg"
widgets:
  - id: "w1"
    title: "First"
    type: "file"
    template: "stat-badges"
    placement: "sidebar"
`)

	cat := NewCatalog(cfgPath, discardLogger())
	s1, err := cat.Get(context.Background())
	if err != nil {
		t.Fatalf("first Get: %v", err)
	}
	if _, ok := s1.WidgetsByID["w1"]; !ok {
		t.Fatalf("expected w1 in initial snapshot")
	}

	write(`version: 1
groups:
  - id: "g"
    name: "Group"
    services:
      - id: "s"
        name: "Svc"
        description: "Desc"
        url: "https://s.example.test"
        icon: "jellyfin.svg"
widgets:
  - id: "w2"
    title: "Second"
    type: "file"
    template: "kv"
    placement: "top"
`)

	s2, err := cat.Get(context.Background())
	if err != nil {
		t.Fatalf("second Get: %v", err)
	}
	if _, ok := s2.WidgetsByID["w2"]; !ok {
		t.Fatalf("expected w2 after atomic rename reload")
	}
	if _, ok := s2.WidgetsByID["w1"]; ok {
		t.Fatalf("expected w1 removed after atomic rename reload")
	}
}

func TestWidgetValidationRejections(t *testing.T) {
	cases := []struct {
		name string
		yaml string
	}{
		{
			name: "per_user with http",
			yaml: "version: 1\nwidgets:\n  - id: w\n    title: W\n    type: http\n    template: kv\n    placement: sidebar\n    per_user: true\n    http:\n      url: https://a.example.test\n      fields:\n        - label: A\n          path: $.a\n",
		},
		{
			name: "duplicate widget id across top-level and service",
			yaml: "version: 1\ngroups:\n  - id: g\n    name: G\n    services:\n      - id: s\n        name: S\n        description: D\n        url: https://s.example.test\n        icon: jellyfin.svg\n        widget:\n          id: dup\n          type: file\nwidgets:\n  - id: dup\n    title: Dup\n    type: file\n    template: kv\n    placement: sidebar\n",
		},
		{
			name: "traversal widget id",
			yaml: "version: 1\nwidgets:\n  - id: ../evil\n    title: Evil\n    type: file\n    template: kv\n    placement: sidebar\n",
		},
		{
			name: "http block on file widget",
			yaml: "version: 1\nwidgets:\n  - id: bad\n    title: Bad\n    type: file\n    template: kv\n    placement: sidebar\n    http:\n      url: https://a.example.test\n      fields:\n        - label: A\n          path: $.a\n",
		},
		{
			name: "conflicting placement on service.widget",
			yaml: "version: 1\ngroups:\n  - id: g\n    name: G\n    services:\n      - id: s\n        name: S\n        description: D\n        url: https://s.example.test\n        icon: jellyfin.svg\n        widget:\n          type: file\n          placement: sidebar\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseAndValidateWithEnv([]byte(tc.yaml), time.Now(), int64(len(tc.yaml)), nil); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}
}
