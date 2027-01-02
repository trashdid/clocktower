package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/clocktower/clocktower/internal/adapters"
	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/auth"
	"github.com/clocktower/clocktower/internal/catalog"
	"github.com/clocktower/clocktower/internal/config"
	"github.com/clocktower/clocktower/internal/prefs"
	"github.com/clocktower/clocktower/internal/widgets"
)

// Handler implements api.ServerInterface for all 16 OpenAPI operations.
type Handler struct {
	cfg       config.Config
	logger    *slog.Logger
	auth      auth.Authenticator
	catalog   *catalog.Catalog
	icons     *catalog.IconHandler
	customCSS *catalog.CustomCSSHandler
	health    adapters.ContainerHealthProvider
	telemetry adapters.TelemetryProvider
	weather   adapters.WeatherProvider
	media     adapters.MediaHighlightsAdapter
	security  adapters.SecurityAdapter
	backup    adapters.BackupAdapter
	updates   adapters.UpdatesAdapter
	actions   adapters.AdminActionsAdapter
	prefs     *prefs.Store
	widgets   *widgets.Engine
	now       func() time.Time
}

var _ api.ServerInterface = (*Handler)(nil)

// NewHandler creates a Handler wired with the supplied Dependencies.
func NewHandler(deps Dependencies) *Handler {
	deps = withDefaults(deps)
	return &Handler{
		cfg:       deps.Config,
		logger:    deps.Logger,
		auth:      deps.Auth,
		catalog:   deps.Catalog,
		icons:     deps.Icons,
		customCSS: deps.CustomCSS,
		health:    deps.ContainerHealth,
		telemetry: deps.Telemetry,
		weather:   deps.Weather,
		media:     deps.MediaHighlights,
		security:  deps.Security,
		backup:    deps.Backup,
		updates:   deps.Updates,
		actions:   deps.AdminActions,
		prefs:     deps.Prefs,
		widgets:   deps.Widgets,
		now:       deps.Now,
	}
}

// GetHealthz handles GET /healthz (unauthenticated).
func (h *Handler) GetHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, r, http.StatusOK, api.HealthResponse{
		Status:    api.HealthResponseStatusOk,
		Timestamp: h.now().UTC(),
	})
}

// GetIcon handles GET /icons/{filename} (unauthenticated).
func (h *Handler) GetIcon(w http.ResponseWriter, r *http.Request, filename string) {
	h.icons.ServeIcon(w, r, filename)
}

// GetCustomCss handles GET /custom.css (unauthenticated).
func (h *Handler) GetCustomCss(w http.ResponseWriter, r *http.Request) {
	h.customCSS.ServeHTTP(w, r)
}

// GetMe handles GET /api/v1/me.
func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	id, ok := requireAuthenticatedIdentity(w, r)
	if !ok {
		return
	}

	displayName := strings.TrimSpace(id.DisplayName)
	if displayName == "" {
		displayName = id.Username
	}
	initials := auth.ComputeInitials(displayName, id.Username)

	groups := id.Groups
	if groups == nil {
		groups = []string{}
	}

	var emailPtr *string
	if v := strings.TrimSpace(id.Email); v != "" {
		emailPtr = &v
	}

	var avatarPtr *string
	if v := strings.TrimSpace(id.AvatarURL); v != "" {
		avatarPtr = &v
	}

	var profileURL *string
	if h.auth != nil {
		if v := strings.TrimSpace(h.auth.ProfileURL()); v != "" {
			profileURL = &v
		}
	} else if v := strings.TrimSpace(h.cfg.AuthProfileURL); v != "" {
		profileURL = &v
	}

	signOutURL := strings.TrimSpace(h.cfg.AuthSignOutURL)
	if h.auth != nil {
		if v := strings.TrimSpace(h.auth.SignOutURL()); v != "" {
			signOutURL = v
		}
	}
	if signOutURL == "" {
		signOutURL = config.DefaultForwardAuthSignOutURL
	}

	writeJSON(w, r, http.StatusOK, api.MeResponse{
		Username:         id.Username,
		DisplayName:      displayName,
		Email:            emailPtr,
		Groups:           groups,
		IsAdmin:          id.IsAdmin,
		CanViewTelemetry: id.CanViewTelemetry || id.IsAdmin,
		AvatarUrl:        avatarPtr,
		Initials:         initials,
		ProfileUrl:       profileURL,
		SignOutUrl:       signOutURL,
	})
}

// GetPreferences handles GET /api/v1/preferences.
func (h *Handler) GetPreferences(w http.ResponseWriter, r *http.Request) {
	id, ok := requireAuthenticatedIdentity(w, r)
	if !ok {
		return
	}
	if h.prefs == nil {
		auth.WriteError(w, http.StatusInternalServerError, "prefs_unavailable", "Preferences store is unavailable")
		return
	}

	resp, err := h.prefs.Get(r.Context(), id.Username)
	if err != nil {
		if errors.Is(err, prefs.ErrInvalidUsername) {
			auth.WriteError(w, http.StatusBadRequest, "invalid_username", "Invalid username for preferences")
			return
		}
		auth.WriteError(w, http.StatusInternalServerError, "prefs_read_failed", "Failed to load user preferences")
		return
	}
	writeJSON(w, r, http.StatusOK, resp)
}

// PatchPreferences handles PATCH /api/v1/preferences.
func (h *Handler) PatchPreferences(w http.ResponseWriter, r *http.Request) {
	id, ok := requireAuthenticatedIdentity(w, r)
	if !ok {
		return
	}
	if h.prefs == nil {
		auth.WriteError(w, http.StatusServiceUnavailable, "prefs_write_failed", "Preferences store is unavailable")
		return
	}

	raw, err := io.ReadAll(io.LimitReader(r.Body, prefs.MaxBodyBytes+1))
	if err != nil {
		auth.WriteError(w, http.StatusBadRequest, "invalid_body", "Failed to read request body")
		return
	}
	if len(raw) > prefs.MaxBodyBytes {
		auth.WriteError(w, http.StatusBadRequest, "payload_too_large", "Preferences payload exceeds maximum size")
		return
	}

	var req api.UserPreferencesUpdateRequest
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		auth.WriteError(w, http.StatusBadRequest, "invalid_json", "Invalid preferences JSON payload")
		return
	}
	if dec.More() {
		auth.WriteError(w, http.StatusBadRequest, "invalid_json", "Unexpected trailing data in preferences JSON payload")
		return
	}

	resp, err := h.prefs.Patch(r.Context(), id.Username, req)
	if err != nil {
		switch {
		case errors.Is(err, prefs.ErrInvalidUsername):
			auth.WriteError(w, http.StatusBadRequest, "invalid_username", "Invalid username for preferences")
		case errors.Is(err, prefs.ErrValidation):
			auth.WriteError(w, http.StatusBadRequest, "invalid_preferences", err.Error())
		case errors.Is(err, prefs.ErrStorageUnavailable):
			auth.WriteError(w, http.StatusServiceUnavailable, "prefs_write_failed", "Unable to persist user preferences")
		default:
			auth.WriteError(w, http.StatusInternalServerError, "prefs_write_failed", "Failed to update user preferences")
		}
		return
	}
	writeJSON(w, r, http.StatusOK, resp)
}

// GetServices handles GET /api/v1/services.
func (h *Handler) GetServices(w http.ResponseWriter, r *http.Request) {
	id, ok := requireAuthenticatedIdentity(w, r)
	if !ok {
		return
	}

	snap, err := h.catalog.Get(r.Context())
	if err != nil {
		h.logger.WarnContext(r.Context(), "service catalog unavailable", slog.String("error", err.Error()))
		auth.WriteError(w, http.StatusServiceUnavailable, "catalog_unavailable", "Service catalog is currently unavailable")
		return
	}

	resp := catalog.FilterForUser(snap, id.Groups, id.IsAdmin, r.Context(), h.health)
	if resp.Groups == nil {
		resp.Groups = []api.ServiceGroup{}
	}
	writeJSON(w, r, http.StatusOK, resp)
}

// GetTelemetry handles GET /api/v1/telemetry.
func (h *Handler) GetTelemetry(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireTelemetryIdentity(w, r); !ok {
		return
	}

	resp := h.telemetry.GetTelemetry(r.Context())
	if resp.DegradedReasons == nil {
		resp.DegradedReasons = []string{}
	}
	writeJSON(w, r, http.StatusOK, resp)
}

// GetWeather handles GET /api/v1/weather.
func (h *Handler) GetWeather(w http.ResponseWriter, r *http.Request, params api.GetWeatherParams) {
	if _, ok := requireAuthenticatedIdentity(w, r); !ok {
		return
	}

	if (params.Lat != nil) != (params.Lon != nil) {
		auth.WriteError(w, http.StatusBadRequest, "invalid_coordinates", "Both lat and lon query parameters are required")
		return
	}
	if params.Lat != nil && params.Lon != nil {
		lat, lon := *params.Lat, *params.Lon
		if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lon) || math.IsInf(lon, 0) ||
			lat < -90 || lat > 90 || lon < -180 || lon > 180 {
			auth.WriteError(w, http.StatusBadRequest, "invalid_coordinates", "Coordinates must be valid finite latitude (-90..90) and longitude (-180..180)")
			return
		}
	}

	resp := h.weather.GetWeather(r.Context(), params.Lat, params.Lon)
	writeJSON(w, r, http.StatusOK, resp)
}

// GetMediaHighlights handles GET /api/v1/media/highlights.
func (h *Handler) GetMediaHighlights(w http.ResponseWriter, r *http.Request) {
	id, ok := requireAuthenticatedIdentity(w, r)
	if !ok {
		return
	}

	resp := h.media.GetForUser(r.Context(), id.Username)
	writeJSON(w, r, http.StatusOK, resp)
}

// GetAdminSecurity handles GET /api/v1/admin/security.
func (h *Handler) GetAdminSecurity(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdminIdentity(w, r); !ok {
		return
	}

	resp := h.security.GetStatus(r.Context())
	if resp.Jails == nil {
		resp.Jails = []api.SecurityJail{}
	}
	if resp.RecentEvents == nil {
		resp.RecentEvents = []api.SecurityEvent{}
	}
	writeJSON(w, r, http.StatusOK, resp)
}

// GetAdminBackups handles GET /api/v1/admin/backups.
func (h *Handler) GetAdminBackups(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdminIdentity(w, r); !ok {
		return
	}

	resp := h.backup.GetStatus(r.Context())
	if resp.Repositories == nil {
		resp.Repositories = []api.BackupRepository{}
	}
	if resp.Errors == nil {
		resp.Errors = []string{}
	}
	writeJSON(w, r, http.StatusOK, resp)
}

// GetAdminUpdates handles GET /api/v1/admin/updates.
func (h *Handler) GetAdminUpdates(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdminIdentity(w, r); !ok {
		return
	}

	resp := h.updates.GetStatus(r.Context())
	if resp.Items == nil {
		resp.Items = []api.UpdateItem{}
	}
	writeJSON(w, r, http.StatusOK, resp)
}

// PostAdminUpdatesRefresh handles POST /api/v1/admin/updates/refresh.
func (h *Handler) PostAdminUpdatesRefresh(w http.ResponseWriter, r *http.Request) {
	id, ok := requireAdminIdentity(w, r)
	if !ok {
		return
	}

	res, status, errResp := h.updates.TriggerRefresh(r.Context(), id.Username)
	if errResp != nil {
		if status == 0 {
			status = http.StatusInternalServerError
		}
		writeJSON(w, r, status, errResp)
		return
	}
	if res == nil {
		auth.WriteError(w, http.StatusInternalServerError, "updates_refresh_unavailable", "Updates refresh adapter returned no response")
		return
	}
	if status == 0 {
		status = http.StatusOK
	}
	writeJSON(w, r, status, res)
}

// GetAdminActions handles GET /api/v1/admin/actions.
func (h *Handler) GetAdminActions(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdminIdentity(w, r); !ok {
		return
	}

	snap, err := h.catalog.Get(r.Context())
	if err != nil {
		h.logger.WarnContext(r.Context(), "service catalog unavailable for admin actions", slog.String("error", err.Error()))
		auth.WriteError(w, http.StatusServiceUnavailable, "catalog_unavailable", "Service catalog is currently unavailable")
		return
	}

	actions := make([]api.AdminAction, 0, len(snap.Actions))
	for _, a := range snap.Actions {
		item := api.AdminAction{
			Id:              a.ID,
			Label:           a.Label,
			Description:     a.Description,
			CooldownSeconds: int(a.Cooldown / time.Second),
			Confirm:         a.Confirm,
			AdminOnly:       true,
		}
		if h.actions != nil {
			item.LastTriggeredAt = h.actions.LastTriggeredAt(a.ID)
		}
		actions = append(actions, item)
	}
	writeJSON(w, r, http.StatusOK, api.AdminActionsResponse{Actions: actions})
}

// PostAdminActionTrigger handles POST /api/v1/admin/actions/{id}.
func (h *Handler) PostAdminActionTrigger(w http.ResponseWriter, r *http.Request, id string) {
	ident, ok := requireAdminIdentity(w, r)
	if !ok {
		return
	}

	snap, err := h.catalog.Get(r.Context())
	if err != nil {
		h.logger.WarnContext(r.Context(), "service catalog unavailable for admin action trigger", slog.String("error", err.Error()))
		auth.WriteError(w, http.StatusInternalServerError, "catalog_unavailable", "Service catalog is currently unavailable")
		return
	}
	action, found := snap.ActionsByID[id]
	if !found {
		auth.WriteError(w, http.StatusNotFound, "action_not_found", "Admin action not found")
		return
	}
	if h.actions == nil {
		auth.WriteError(w, http.StatusInternalServerError, "trigger_write_failed", "Admin actions adapter is unavailable")
		return
	}

	res, status, errResp := h.actions.TriggerAction(r.Context(), action.ID, action.TriggerFile, action.Cooldown, ident.Username)
	if errResp != nil {
		if status == 0 {
			status = http.StatusInternalServerError
		}
		writeJSON(w, r, status, errResp)
		return
	}
	if res == nil {
		auth.WriteError(w, http.StatusInternalServerError, "trigger_write_failed", "Admin actions adapter returned no response")
		return
	}
	if status == 0 {
		status = http.StatusAccepted
	}
	writeJSON(w, r, status, res)
}

// GetAdminShortcuts handles GET /api/v1/admin/shortcuts.
func (h *Handler) GetAdminShortcuts(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdminIdentity(w, r); !ok {
		return
	}

	shortcuts := make([]api.AdminShortcut, 0, 2)
	if metricsURL := strings.TrimSpace(h.cfg.AdminMetricsURL); metricsURL != "" {
		shortcuts = append(shortcuts, api.AdminShortcut{
			Id:          "metrics",
			Label:       "Host Metrics",
			Description: strPtr("Server performance and resource metrics"),
			Url:         metricsURL,
			Icon:        nil,
		})
	}
	if logsURL := strings.TrimSpace(h.cfg.AdminLogsURL); logsURL != "" {
		shortcuts = append(shortcuts, api.AdminShortcut{
			Id:          "logs",
			Label:       "Container Logs",
			Description: strPtr("Live container and system log viewer"),
			Url:         logsURL,
			Icon:        nil,
		})
	}

	var containerLogsTemplate *string
	if tmpl := strings.TrimSpace(h.cfg.AdminContainerLogsURLTemplate); tmpl != "" {
		containerLogsTemplate = strPtr(tmpl)
	}

	writeJSON(w, r, http.StatusOK, api.AdminShortcutsResponse{
		Shortcuts:                shortcuts,
		ContainerLogsUrlTemplate: containerLogsTemplate,
	})
}

// GetWidgets handles GET /api/v1/widgets.
func (h *Handler) GetWidgets(w http.ResponseWriter, r *http.Request) {
	id, ok := requireAuthenticatedIdentity(w, r)
	if !ok {
		return
	}
	if h.widgets == nil {
		auth.WriteError(w, http.StatusServiceUnavailable, "widgets_unavailable", "Widget engine is currently unavailable")
		return
	}

	snap, err := h.catalog.Get(r.Context())
	if err != nil {
		h.logger.WarnContext(r.Context(), "service catalog unavailable for widgets", slog.String("error", err.Error()))
		auth.WriteError(w, http.StatusServiceUnavailable, "catalog_unavailable", "Service catalog is currently unavailable")
		return
	}

	resp := h.widgets.ListForUser(r.Context(), snap, id)
	writeJSON(w, r, http.StatusOK, resp)
}

// GetWidgetById handles GET /api/v1/widgets/{id}.
func (h *Handler) GetWidgetById(w http.ResponseWriter, r *http.Request, widgetID string) {
	id, ok := requireAuthenticatedIdentity(w, r)
	if !ok {
		return
	}
	if h.widgets == nil {
		auth.WriteError(w, http.StatusServiceUnavailable, "widgets_unavailable", "Widget engine is currently unavailable")
		return
	}

	snap, err := h.catalog.Get(r.Context())
	if err != nil {
		h.logger.WarnContext(r.Context(), "service catalog unavailable for widget lookup", slog.String("error", err.Error()))
		auth.WriteError(w, http.StatusServiceUnavailable, "catalog_unavailable", "Service catalog is currently unavailable")
		return
	}

	data, status, errResp := h.widgets.GetForUser(r.Context(), snap, id, widgetID)
	if errResp != nil {
		auth.WriteError(w, status, errResp.Code, errResp.Message)
		return
	}
	writeJSON(w, r, http.StatusOK, data)
}

// GetWidgetMedia handles GET /api/v1/widgets/{id}/media?ref=...
func (h *Handler) GetWidgetMedia(w http.ResponseWriter, r *http.Request, widgetID string, params api.GetWidgetMediaParams) {
	id, ok := requireAuthenticatedIdentity(w, r)
	if !ok {
		return
	}
	if h.widgets == nil {
		auth.WriteError(w, http.StatusServiceUnavailable, "widgets_unavailable", "Widget engine is currently unavailable")
		return
	}

	snap, err := h.catalog.Get(r.Context())
	if err != nil {
		h.logger.WarnContext(r.Context(), "service catalog unavailable for widget media", slog.String("error", err.Error()))
		auth.WriteError(w, http.StatusServiceUnavailable, "catalog_unavailable", "Service catalog is currently unavailable")
		return
	}

	h.widgets.ServeMedia(w, r, snap, id, widgetID, params.Ref)
}

func requireAuthenticatedIdentity(w http.ResponseWriter, r *http.Request) (auth.Identity, bool) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		auth.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return auth.Identity{}, false
	}
	return id, true
}

func requireAdminIdentity(w http.ResponseWriter, r *http.Request) (auth.Identity, bool) {
	id, ok := requireAuthenticatedIdentity(w, r)
	if !ok {
		return auth.Identity{}, false
	}
	if !id.IsAdmin {
		auth.WriteError(w, http.StatusForbidden, "forbidden", "Admin privileges required")
		return auth.Identity{}, false
	}
	return id, true
}

func requireTelemetryIdentity(w http.ResponseWriter, r *http.Request) (auth.Identity, bool) {
	id, ok := requireAuthenticatedIdentity(w, r)
	if !ok {
		return auth.Identity{}, false
	}
	if !id.CanViewTelemetry && !id.IsAdmin {
		auth.WriteError(w, http.StatusForbidden, "forbidden", "Telemetry privileges required")
		return auth.Identity{}, false
	}
	return id, true
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		auth.WriteError(w, http.StatusInternalServerError, "internal_error", "Failed to encode JSON response")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if r != nil && r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

func strPtr(s string) *string {
	return &s
}
