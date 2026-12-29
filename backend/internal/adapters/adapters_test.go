package adapters

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

func TestStubContainerHealthProvider(t *testing.T) {
	ctx := context.Background()
	p := StubContainerHealthProvider{}

	if got := p.StatusFor(ctx, ""); got != api.ContainerStatusNone {
		t.Errorf("StatusFor(\"\") = %q, want %q", got, api.ContainerStatusNone)
	}
	if got := p.StatusFor(ctx, "   "); got != api.ContainerStatusNone {
		t.Errorf("StatusFor(\"   \") = %q, want %q", got, api.ContainerStatusNone)
	}
	if got := p.StatusFor(ctx, "jellyfin"); got != api.ContainerStatusUnknown {
		t.Errorf("StatusFor(\"jellyfin\") = %q, want %q", got, api.ContainerStatusUnknown)
	}
}

func TestStubTelemetryProvider(t *testing.T) {
	fixed := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	p := StubTelemetryProvider{Now: func() time.Time { return fixed }}

	resp := p.GetTelemetry(context.Background())
	if resp.SourceState != api.SourceStateMissing {
		t.Errorf("SourceState = %q, want %q", resp.SourceState, api.SourceStateMissing)
	}
	if !resp.CollectedAt.Equal(fixed) {
		t.Errorf("CollectedAt = %v, want %v", resp.CollectedAt, fixed)
	}
	if len(resp.DegradedReasons) == 0 {
		t.Fatal("expected non-empty DegradedReasons")
	}

	raw := mustMarshalJSON(t, resp)
	assertNotContainsNullArray(t, raw, "degradedReasons")

	// Also test default clock path when Now is nil.
	respDefault := (StubTelemetryProvider{}).GetTelemetry(context.Background())
	if respDefault.CollectedAt.IsZero() {
		t.Error("expected non-zero CollectedAt with default clock")
	}
}

func TestStubWeatherProvider(t *testing.T) {
	ctx := context.Background()

	respDefault := (StubWeatherProvider{}).GetWeather(ctx, nil, nil)
	if respDefault.LocationName != "Home Server" {
		t.Errorf("default LocationName = %q, want Home Server", respDefault.LocationName)
	}
	if respDefault.SourceState != api.SourceStateMissing {
		t.Errorf("SourceState = %q, want missing", respDefault.SourceState)
	}
	if respDefault.DegradedReason == nil || *respDefault.DegradedReason == "" {
		t.Error("expected non-empty DegradedReason")
	}

	respCustom := (StubWeatherProvider{LocationName: "  Portland  "}).GetWeather(ctx, nil, nil)
	if respCustom.LocationName != "Portland" {
		t.Errorf("LocationName = %q, want Portland", respCustom.LocationName)
	}

	lat, lon := 42.33, -83.05
	respBrowser := (StubWeatherProvider{LocationName: "  Portland  "}).GetWeather(ctx, &lat, &lon)
	if respBrowser.LocationName != "Current Location" {
		t.Errorf("LocationName = %q, want Current Location", respBrowser.LocationName)
	}
}

func TestStubMediaHighlightsAdapter(t *testing.T) {
	resp := (StubMediaHighlightsAdapter{}).GetForUser(context.Background(), "bob")
	if resp.SourceState != api.SourceStateMissing {
		t.Errorf("SourceState = %q, want missing", resp.SourceState)
	}
	if resp.Username != "bob" {
		t.Errorf("Username = %q, want bob", resp.Username)
	}
	if resp.DegradedReason == nil || *resp.DegradedReason == "" {
		t.Error("expected non-empty DegradedReason")
	}
}

func TestStubSecurityAdapter(t *testing.T) {
	resp := (StubSecurityAdapter{}).GetStatus(context.Background())
	if resp.SourceState != api.SourceStateMissing {
		t.Errorf("SourceState = %q, want missing", resp.SourceState)
	}
	if resp.ThreatLevel != api.SecurityStatusResponseThreatLevelUnknown {
		t.Errorf("ThreatLevel = %q, want unknown", resp.ThreatLevel)
	}
	if resp.Jails == nil || resp.RecentEvents == nil {
		t.Fatal("expected non-nil slices for Jails and RecentEvents")
	}

	raw := mustMarshalJSON(t, resp)
	assertNotContainsNullArray(t, raw, "jails")
	assertNotContainsNullArray(t, raw, "recentEvents")
}

func TestStubBackupAdapter(t *testing.T) {
	resp := (StubBackupAdapter{}).GetStatus(context.Background())
	if resp.SourceState != api.SourceStateMissing {
		t.Errorf("SourceState = %q, want missing", resp.SourceState)
	}
	if resp.OverallStatus != api.BackupStatusResponseOverallStatusMissing {
		t.Errorf("OverallStatus = %q, want missing", resp.OverallStatus)
	}
	if resp.VerifyStatus != api.BackupStatusResponseVerifyStatusUnknown {
		t.Errorf("VerifyStatus = %q, want unknown", resp.VerifyStatus)
	}
	if resp.Repositories == nil || resp.Errors == nil {
		t.Fatal("expected non-nil slices for Repositories and Errors")
	}

	raw := mustMarshalJSON(t, resp)
	assertNotContainsNullArray(t, raw, "repositories")
	assertNotContainsNullArray(t, raw, "errors")
}

func TestStubUpdatesAdapter(t *testing.T) {
	ctx := context.Background()
	a := StubUpdatesAdapter{}

	status := a.GetStatus(ctx)
	if status.SourceState != api.SourceStateMissing {
		t.Errorf("SourceState = %q, want missing", status.SourceState)
	}
	if status.Items == nil {
		t.Fatal("expected non-nil Items slice")
	}
	raw := mustMarshalJSON(t, status)
	assertNotContainsNullArray(t, raw, "items")

	ref, code, errResp := a.TriggerRefresh(ctx, "alice")
	if ref != nil {
		t.Errorf("expected nil UpdateRefreshResponse, got %+v", ref)
	}
	if code != http.StatusInternalServerError {
		t.Errorf("status code = %d, want 500", code)
	}
	if errResp == nil || errResp.Code != "updates_refresh_unavailable" {
		t.Errorf("unexpected ErrorResponse: %+v", errResp)
	}
}

func mustMarshalJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	return string(b)
}

func assertNotContainsNullArray(t *testing.T, rawJSON, field string) {
	t.Helper()
	needle := `"` + field + `":null`
	if strings.Contains(rawJSON, needle) {
		t.Fatalf("JSON contains null for array field %q: %s", field, rawJSON)
	}
}
