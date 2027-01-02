package adapters

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

// ContainerHealthProvider resolves live container status for a named Docker container.
type ContainerHealthProvider interface {
	StatusFor(ctx context.Context, containerName string) api.ContainerStatus
}

// TelemetryProvider returns host CPU, memory, disk, thermal, network, and uptime telemetry.
type TelemetryProvider interface {
	GetTelemetry(ctx context.Context) api.TelemetryResponse
}

// WeatherProvider returns cached local weather forecast metadata.
// When lat and lon are both non-nil, providers fetch weather for those browser coordinates.
type WeatherProvider interface {
	GetWeather(ctx context.Context, lat, lon *float64) api.WeatherResponse
}

// MediaHighlightsAdapter returns per-user media playback highlights.
type MediaHighlightsAdapter interface {
	GetForUser(ctx context.Context, username string) api.MediaHighlightsResponse
}

// SecurityAdapter returns admin-only Security and IPS status.
type SecurityAdapter interface {
	GetStatus(ctx context.Context) api.SecurityStatusResponse
}

// BackupAdapter returns admin-only Backup and DR status.
type BackupAdapter interface {
	GetStatus(ctx context.Context) api.BackupStatusResponse
}

// UpdatesAdapter returns pending host/service updates and triggers refreshes.
type UpdatesAdapter interface {
	GetStatus(ctx context.Context) api.UpdatesStatusResponse
	TriggerRefresh(ctx context.Context, requestedBy string) (*api.UpdateRefreshResponse, int, *api.ErrorResponse)
}

// AdminActionsAdapter writes config-driven admin trigger files (Phase 11).
// Parameters are primitives so this package stays free of catalog imports.
type AdminActionsAdapter interface {
	LastTriggeredAt(actionID string) *time.Time
	TriggerAction(ctx context.Context, actionID, triggerFile string, cooldown time.Duration, requestedBy string) (*api.AdminActionTriggerResponse, int, *api.ErrorResponse)
}

// StubAdminActionsAdapter reports that admin actions are unavailable.
type StubAdminActionsAdapter struct{}

// LastTriggeredAt always returns nil.
func (StubAdminActionsAdapter) LastTriggeredAt(_ string) *time.Time { return nil }

// TriggerAction reports that action triggers are unavailable.
func (StubAdminActionsAdapter) TriggerAction(_ context.Context, _, _ string, _ time.Duration, _ string) (*api.AdminActionTriggerResponse, int, *api.ErrorResponse) {
	return nil, http.StatusInternalServerError, &api.ErrorResponse{
		Code:    "trigger_write_failed",
		Message: "Admin actions adapter is not enabled",
	}
}

// StubContainerHealthProvider is the Phase 2 stub for ContainerHealthProvider.
type StubContainerHealthProvider struct{}

// StatusFor returns ContainerStatusNone when unlinked or ContainerStatusUnknown when linked.
func (StubContainerHealthProvider) StatusFor(_ context.Context, containerName string) api.ContainerStatus {
	if strings.TrimSpace(containerName) == "" {
		return api.ContainerStatusNone
	}
	return api.ContainerStatusUnknown
}

// StubTelemetryProvider is the Phase 2 stub for TelemetryProvider.
type StubTelemetryProvider struct {
	Now func() time.Time
}

// GetTelemetry returns a gracefully degraded Phase 2 telemetry payload.
func (s StubTelemetryProvider) GetTelemetry(_ context.Context) api.TelemetryResponse {
	nowFn := s.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return api.TelemetryResponse{
		SourceState:     api.SourceStateMissing,
		CollectedAt:     nowFn().UTC(),
		DegradedReasons: []string{"telemetry provider not enabled"},
	}
}

// StubWeatherProvider is the Phase 2 stub for WeatherProvider.
type StubWeatherProvider struct {
	LocationName string
}

// GetWeather returns a gracefully degraded Phase 2 weather payload.
func (s StubWeatherProvider) GetWeather(_ context.Context, lat, lon *float64) api.WeatherResponse {
	loc := strings.TrimSpace(s.LocationName)
	if lat != nil && lon != nil {
		loc = "Current Location"
	} else if loc == "" {
		loc = "Home Server"
	}
	return api.WeatherResponse{
		SourceState:    api.SourceStateMissing,
		LocationName:   loc,
		DegradedReason: strPtr("weather provider not enabled"),
	}
}

// StubMediaHighlightsAdapter is the Phase 2 stub for MediaHighlightsAdapter.
type StubMediaHighlightsAdapter struct{}

// GetForUser returns a gracefully degraded Phase 2 per-user media highlights payload.
func (StubMediaHighlightsAdapter) GetForUser(_ context.Context, username string) api.MediaHighlightsResponse {
	return api.MediaHighlightsResponse{
		SourceState:    api.SourceStateMissing,
		Username:       username,
		DegradedReason: strPtr("media highlights adapter not enabled"),
	}
}

// StubSecurityAdapter is the Phase 2 stub for SecurityAdapter.
type StubSecurityAdapter struct{}

// GetStatus returns a gracefully degraded Phase 2 security status payload.
func (StubSecurityAdapter) GetStatus(_ context.Context) api.SecurityStatusResponse {
	return api.SecurityStatusResponse{
		SourceState:    api.SourceStateMissing,
		ThreatLevel:    api.SecurityStatusResponseThreatLevelUnknown,
		Jails:          []api.SecurityJail{},
		RecentEvents:   []api.SecurityEvent{},
		DegradedReason: strPtr("security adapter not enabled"),
	}
}

// StubBackupAdapter is the Phase 2 stub for BackupAdapter.
type StubBackupAdapter struct{}

// GetStatus returns a gracefully degraded Phase 2 backup status payload.
func (StubBackupAdapter) GetStatus(_ context.Context) api.BackupStatusResponse {
	return api.BackupStatusResponse{
		SourceState:    api.SourceStateMissing,
		OverallStatus:  api.BackupStatusResponseOverallStatusMissing,
		VerifyStatus:   api.BackupStatusResponseVerifyStatusUnknown,
		Repositories:   []api.BackupRepository{},
		Errors:         []string{},
		DegradedReason: strPtr("backup adapter not enabled"),
	}
}

// StubUpdatesAdapter is the Phase 2 stub for UpdatesAdapter.
type StubUpdatesAdapter struct{}

// GetStatus returns a gracefully degraded Phase 2 updates status payload.
func (StubUpdatesAdapter) GetStatus(_ context.Context) api.UpdatesStatusResponse {
	return api.UpdatesStatusResponse{
		SourceState:    api.SourceStateMissing,
		PendingCount:   0,
		Items:          []api.UpdateItem{},
		DegradedReason: strPtr("updates adapter not enabled"),
	}
}

// TriggerRefresh reports that on-demand update refresh is unavailable in Phase 2.
func (StubUpdatesAdapter) TriggerRefresh(_ context.Context, _ string) (*api.UpdateRefreshResponse, int, *api.ErrorResponse) {
	return nil, http.StatusInternalServerError, &api.ErrorResponse{
		Code:    "updates_refresh_unavailable",
		Message: "Updates refresh adapter is not enabled",
	}
}

func strPtr(s string) *string {
	return &s
}
