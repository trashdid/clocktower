package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	AuthModeForwardAuth = "forward_auth"
	AuthModeOIDC        = "oidc"

	DefaultAddr = ":3000"

	// Provider-agnostic auth defaults
	DefaultAuthMode              = AuthModeForwardAuth
	DefaultAdminGroup            = "admins"
	DefaultForwardAuthSignOutURL = "/logout"
	DefaultOIDCSignOutURL        = "/auth/logout"
	DefaultAuthHeaderUser        = "Remote-User"
	DefaultAuthHeaderGroups      = "Remote-Groups"
	DefaultAuthHeaderName        = "Remote-Name"
	DefaultAuthHeaderEmail       = "Remote-Email"
	DefaultAuthHeaderAvatar      = "Remote-Avatar"
	DefaultAuthGroupDelimiters   = "|,"

	// Native OIDC defaults
	DefaultOIDCScopes       = "openid profile email groups"
	DefaultOIDCSessionTTL   = 12 * time.Hour
	DefaultOIDCCookieName   = "clocktower_session"
	DefaultOIDCCookieSecure = "auto"
	DefaultOIDCClaimUser    = "preferred_username"
	DefaultOIDCClaimGroups  = "groups"
	DefaultOIDCClaimName    = "name"
	DefaultOIDCClaimEmail   = "email"
	DefaultOIDCClaimAvatar  = "picture"
	DefaultOIDCHTTPTimeout  = 10 * time.Second

	// Catalog, icons, telemetry & Phase 3 defaults
	DefaultServicesConfigPath     = "/config/services.yaml"
	DefaultIconsDir               = "/config/icons"
	DefaultWeatherLocationName    = "Home Server"
	DefaultDockerProxyURL         = "http://docker-proxy:2375"
	DefaultDockerCacheTTL         = 15 * time.Second
	DefaultProcPath               = "/proc"
	DefaultStorageProbePath       = "/mnt/storage"
	DefaultThermalPath            = "/sys/class/thermal"
	DefaultNetStatsPath           = "/host/net-stats"
	DefaultWeatherURL             = "https://api.open-meteo.com/v1/forecast"
	DefaultWeatherCacheTTL        = 15 * time.Minute
	DefaultMediaHighlightsDir     = "/status/media"
	DefaultMediaStaleAfter        = 24 * time.Hour
	DefaultSecurityStatusPath     = "/status/security.json"
	DefaultSecurityStaleAfter     = 2 * time.Hour
	DefaultBackupStatusPath       = "/status/backups.json"
	DefaultBackupStaleAfter       = 26 * time.Hour
	DefaultUpdatesStatusPath      = "/status/updates.json"
	DefaultUpdatesStaleAfter      = 24 * time.Hour
	DefaultUpdatesTriggerPath     = "/triggers/updates-refresh.trigger"
	DefaultUpdatesTriggerCooldown = 60 * time.Second

	// Phase 11: generalized admin trigger actions & extended host telemetry
	DefaultTriggersDir              = "/triggers"
	DefaultTelemetryExtraJSONPath   = "/status/telemetry-extra.json"
	DefaultTelemetryExtraStaleAfter = 10 * time.Minute
	// Optional per-user preferences directory (empty = in-memory fallback)
	DefaultPrefsDir = ""

	// Phase 8: Pluggable Widget Engine & Media Proxy defaults
	DefaultWidgetsDir            = "/status/widgets"
	DefaultWidgetStaleAfter      = 24 * time.Hour
	DefaultWidgetTTL             = 60 * time.Second
	DefaultWidgetHTTPTimeout     = 3 * time.Second
	DefaultWidgetMaxBodyBytes    = int64(512 * 1024)       // 512 KiB
	DefaultWidgetMediaMaxBytes   = int64(2 * 1024 * 1024)  // 2 MiB
	DefaultWidgetMediaCacheBytes = int64(16 * 1024 * 1024) // 16 MiB
)

// Config holds runtime configuration loaded exclusively from environment variables.
type Config struct {
	// Server
	Addr string

	// Provider-agnostic Auth & RBAC
	AuthMode        string
	AdminGroup      string
	AdminUser       string
	TelemetryGroups []string
	AuthProfileURL  string
	AuthSignOutURL  string

	// Generic Forward Auth headers (used when AuthMode == "forward_auth")
	AuthHeaderUser      string
	AuthHeaderGroups    string
	AuthHeaderName      string
	AuthHeaderEmail     string
	AuthHeaderAvatar    string
	AuthGroupDelimiters string

	// Native OIDC Relying Party (used when AuthMode == "oidc")
	OIDCIssuerURL             string
	OIDCClientID              string
	OIDCClientSecret          string
	OIDCRedirectURL           string
	OIDCScopes                []string
	OIDCSessionSecret         string
	OIDCSessionTTL            time.Duration
	OIDCCookieName            string
	OIDCCookieSecure          string
	OIDCClaimUser             string
	OIDCClaimGroups           string
	OIDCClaimName             string
	OIDCClaimEmail            string
	OIDCClaimAvatar           string
	OIDCSkipUserInfo          bool
	OIDCPostLogoutRedirectURL string
	OIDCHTTPTimeout           time.Duration

	// Catalog, Icons & Theme Override
	ServicesConfigPath string
	IconsDir           string
	CustomCSSPath      string

	// Admin Shortcuts
	AdminMetricsURL               string
	AdminLogsURL                  string
	AdminContainerLogsURLTemplate string

	// Phase 3: Docker Socket Proxy
	DockerProxyURL string
	DockerCacheTTL time.Duration

	// Phase 3: Host Telemetry & Weather
	ProcPath            string
	StorageProbePath    string
	ThermalPath         string
	NetStatsPath        string
	TelemetryJSONPath   string
	WeatherURL          string
	WeatherLat          string
	WeatherLon          string
	WeatherLocationName string
	WeatherCacheTTL     time.Duration

	// Phase 3: Media & Admin Status / Triggers
	MediaHighlightsDir     string
	MediaStaleAfter        time.Duration
	MediaStatsURL          string
	MediaWrappedURL        string
	SecurityStatusPath     string
	SecurityStaleAfter     time.Duration
	BackupStatusPath       string
	BackupStaleAfter       time.Duration
	UpdatesStatusPath      string
	UpdatesStaleAfter      time.Duration
	UpdatesTriggerPath     string
	UpdatesTriggerCooldown time.Duration

	// Phase 11: generalized admin trigger actions & extended host telemetry
	TriggersDir              string
	TelemetryExtraJSONPath   string
	TelemetryExtraStaleAfter time.Duration

	// Optional per-user preferences directory (empty = in-memory fallback)
	PrefsDir string

	// Phase 8: Pluggable Widget Engine & Media Proxy
	WidgetsDir              string
	WidgetDefaultStaleAfter time.Duration
	WidgetDefaultTTL        time.Duration
	WidgetHTTPTimeout       time.Duration
	WidgetMaxBodyBytes      int64
	WidgetMediaMaxBytes     int64
	WidgetMediaCacheBytes   int64
}

// LogValue redacts sensitive secrets when Config is logged via slog.
func (c Config) LogValue() slog.Value {
	clientSecretState := "<unset>"
	if c.OIDCClientSecret != "" {
		clientSecretState = "<redacted>"
	}
	sessionSecretState := "<unset>"
	if c.OIDCSessionSecret != "" {
		sessionSecretState = "<redacted>"
	}
	return slog.GroupValue(
		slog.String("addr", c.Addr),
		slog.String("auth_mode", c.AuthMode),
		slog.String("admin_group", c.AdminGroup),
		slog.String("admin_user", c.AdminUser),
		slog.String("telemetry_groups", strings.Join(c.TelemetryGroups, ",")),
		slog.String("auth_header_user", c.AuthHeaderUser),
		slog.String("oidc_issuer_url", c.OIDCIssuerURL),
		slog.String("oidc_client_id", c.OIDCClientID),
		slog.String("oidc_client_secret", clientSecretState),
		slog.String("oidc_session_secret", sessionSecretState),
		slog.Duration("oidc_session_ttl", c.OIDCSessionTTL),
		slog.String("services_config_path", c.ServicesConfigPath),
		slog.String("icons_dir", c.IconsDir),
		slog.String("custom_css_path", c.CustomCSSPath),
		slog.String("prefs_dir", c.PrefsDir),
		slog.String("triggers_dir", c.TriggersDir),
		slog.String("telemetry_extra_json_path", c.TelemetryExtraJSONPath),
		slog.String("widgets_dir", c.WidgetsDir),
		slog.Duration("widget_default_stale_after", c.WidgetDefaultStaleAfter),
		slog.Duration("widget_default_ttl", c.WidgetDefaultTTL),
		slog.Duration("widget_http_timeout", c.WidgetHTTPTimeout),
		slog.Int64("widget_max_body_bytes", c.WidgetMaxBodyBytes),
		slog.Int64("widget_media_max_bytes", c.WidgetMediaMaxBytes),
		slog.Int64("widget_media_cache_bytes", c.WidgetMediaCacheBytes),
	)
}

// Load reads configuration from process environment variables and validates settings.
func Load() (Config, error) {
	return LoadFromEnv(os.LookupEnv)
}

// LoadFromEnv reads configuration using the supplied lookup function (useful for tests).
func LoadFromEnv(lookup func(string) (string, bool)) (Config, error) {
	authMode := strings.ToLower(stringOrDefault(lookup, "CLOCKTOWER_AUTH_MODE", DefaultAuthMode))
	if authMode != AuthModeForwardAuth && authMode != AuthModeOIDC {
		return Config{}, fmt.Errorf("invalid CLOCKTOWER_AUTH_MODE %q: must be %q or %q", authMode, AuthModeForwardAuth, AuthModeOIDC)
	}

	oidcSessionTTL, err := parsePositiveDuration(lookup, "CLOCKTOWER_OIDC_SESSION_TTL", DefaultOIDCSessionTTL)
	if err != nil {
		return Config{}, err
	}
	oidcHTTPTimeout, err := parsePositiveDuration(lookup, "CLOCKTOWER_OIDC_HTTP_TIMEOUT", DefaultOIDCHTTPTimeout)
	if err != nil {
		return Config{}, err
	}
	oidcCookieSecure := strings.ToLower(stringOrDefault(lookup, "CLOCKTOWER_OIDC_COOKIE_SECURE", DefaultOIDCCookieSecure))
	switch oidcCookieSecure {
	case "auto", "true", "false":
	default:
		return Config{}, fmt.Errorf("invalid CLOCKTOWER_OIDC_COOKIE_SECURE %q: must be auto, true, or false", oidcCookieSecure)
	}
	oidcSkipUserInfo, err := parseBoolDefault(lookup, "CLOCKTOWER_OIDC_SKIP_USERINFO", false)
	if err != nil {
		return Config{}, err
	}

	dockerCacheTTL, err := parsePositiveDuration(lookup, "CLOCKTOWER_DOCKER_CACHE_TTL", DefaultDockerCacheTTL)
	if err != nil {
		return Config{}, err
	}
	weatherCacheTTL, err := parsePositiveDuration(lookup, "CLOCKTOWER_WEATHER_CACHE_TTL", DefaultWeatherCacheTTL)
	if err != nil {
		return Config{}, err
	}
	mediaStaleAfter, err := parsePositiveDuration(lookup, "CLOCKTOWER_MEDIA_STALE_AFTER", DefaultMediaStaleAfter)
	if err != nil {
		return Config{}, err
	}
	securityStaleAfter, err := parsePositiveDuration(lookup, "CLOCKTOWER_SECURITY_STALE_AFTER", DefaultSecurityStaleAfter)
	if err != nil {
		return Config{}, err
	}
	backupStaleAfter, err := parsePositiveDuration(lookup, "CLOCKTOWER_BACKUP_STALE_AFTER", DefaultBackupStaleAfter)
	if err != nil {
		return Config{}, err
	}
	updatesStaleAfter, err := parsePositiveDuration(lookup, "CLOCKTOWER_UPDATES_STALE_AFTER", DefaultUpdatesStaleAfter)
	if err != nil {
		return Config{}, err
	}
	updatesCooldown, err := parsePositiveDuration(lookup, "CLOCKTOWER_UPDATES_TRIGGER_COOLDOWN", DefaultUpdatesTriggerCooldown)
	if err != nil {
		return Config{}, err
	}
	telemetryExtraStaleAfter, err := parsePositiveDuration(lookup, "CLOCKTOWER_TELEMETRY_EXTRA_STALE_AFTER", DefaultTelemetryExtraStaleAfter)
	if err != nil {
		return Config{}, err
	}

	widgetDefaultStaleAfter, err := parsePositiveDuration(lookup, "CLOCKTOWER_WIDGET_DEFAULT_STALE_AFTER", DefaultWidgetStaleAfter)
	if err != nil {
		return Config{}, err
	}
	widgetDefaultTTL, err := parsePositiveDuration(lookup, "CLOCKTOWER_WIDGET_DEFAULT_TTL", DefaultWidgetTTL)
	if err != nil {
		return Config{}, err
	}
	widgetHTTPTimeout, err := parsePositiveDuration(lookup, "CLOCKTOWER_WIDGET_HTTP_TIMEOUT", DefaultWidgetHTTPTimeout)
	if err != nil {
		return Config{}, err
	}
	widgetMaxBodyBytes, err := parsePositiveInt64(lookup, "CLOCKTOWER_WIDGET_MAX_BODY_BYTES", DefaultWidgetMaxBodyBytes)
	if err != nil {
		return Config{}, err
	}
	widgetMediaMaxBytes, err := parsePositiveInt64(lookup, "CLOCKTOWER_WIDGET_MEDIA_MAX_BYTES", DefaultWidgetMediaMaxBytes)
	if err != nil {
		return Config{}, err
	}
	widgetMediaCacheBytes, err := parsePositiveInt64(lookup, "CLOCKTOWER_WIDGET_MEDIA_CACHE_BYTES", DefaultWidgetMediaCacheBytes)
	if err != nil {
		return Config{}, err
	}

	adminGroup := DefaultAdminGroup
	if raw, ok := lookup("CLOCKTOWER_ADMIN_GROUP"); ok {
		adminGroup = strings.TrimSpace(raw)
	}

	defaultSignOut := DefaultForwardAuthSignOutURL
	if authMode == AuthModeOIDC {
		defaultSignOut = DefaultOIDCSignOutURL
	}

	oidcIssuerURL := strings.TrimRight(stringOrDefault(lookup, "CLOCKTOWER_OIDC_ISSUER_URL", ""), "/")
	oidcClientID := stringOrDefault(lookup, "CLOCKTOWER_OIDC_CLIENT_ID", "")
	oidcRedirectURL := stringOrDefault(lookup, "CLOCKTOWER_OIDC_REDIRECT_URL", "")
	oidcScopes := parseScopes(stringOrDefault(lookup, "CLOCKTOWER_OIDC_SCOPES", DefaultOIDCScopes))

	if authMode == AuthModeOIDC {
		if oidcIssuerURL == "" {
			return Config{}, fmt.Errorf("CLOCKTOWER_OIDC_ISSUER_URL is required when CLOCKTOWER_AUTH_MODE=oidc")
		}
		if err := validateHTTPURL("CLOCKTOWER_OIDC_ISSUER_URL", oidcIssuerURL); err != nil {
			return Config{}, err
		}
		if oidcClientID == "" {
			return Config{}, fmt.Errorf("CLOCKTOWER_OIDC_CLIENT_ID is required when CLOCKTOWER_AUTH_MODE=oidc")
		}
		if oidcRedirectURL == "" {
			return Config{}, fmt.Errorf("CLOCKTOWER_OIDC_REDIRECT_URL is required when CLOCKTOWER_AUTH_MODE=oidc")
		}
		if err := validateHTTPURL("CLOCKTOWER_OIDC_REDIRECT_URL", oidcRedirectURL); err != nil {
			return Config{}, err
		}
	}

	adminContainerLogsURLTemplate := stringOrDefault(lookup, "CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE", "")
	if adminContainerLogsURLTemplate != "" {
		probeURL := strings.ReplaceAll(adminContainerLogsURLTemplate, "{container}", "container")
		if err := validateHTTPURL("CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE", probeURL); err != nil {
			return Config{}, err
		}
	}

	return Config{
		Addr:                          stringOrDefault(lookup, "CLOCKTOWER_ADDR", DefaultAddr),
		AuthMode:                      authMode,
		AdminGroup:                    adminGroup,
		AdminUser:                     stringOrDefault(lookup, "CLOCKTOWER_ADMIN_USER", ""),
		TelemetryGroups:               parseGroupList(stringOrDefault(lookup, "CLOCKTOWER_TELEMETRY_GROUPS", "")),
		AuthProfileURL:                stringOrDefault(lookup, "CLOCKTOWER_AUTH_PROFILE_URL", ""),
		AuthSignOutURL:                stringOrDefault(lookup, "CLOCKTOWER_AUTH_SIGNOUT_URL", defaultSignOut),
		AuthHeaderUser:                stringOrDefault(lookup, "CLOCKTOWER_AUTH_HEADER_USER", DefaultAuthHeaderUser),
		AuthHeaderGroups:              stringOrDefault(lookup, "CLOCKTOWER_AUTH_HEADER_GROUPS", DefaultAuthHeaderGroups),
		AuthHeaderName:                stringOrDefault(lookup, "CLOCKTOWER_AUTH_HEADER_NAME", DefaultAuthHeaderName),
		AuthHeaderEmail:               stringOrDefault(lookup, "CLOCKTOWER_AUTH_HEADER_EMAIL", DefaultAuthHeaderEmail),
		AuthHeaderAvatar:              stringOrDefault(lookup, "CLOCKTOWER_AUTH_HEADER_AVATAR", DefaultAuthHeaderAvatar),
		AuthGroupDelimiters:           stringOrDefault(lookup, "CLOCKTOWER_AUTH_GROUP_DELIMITERS", DefaultAuthGroupDelimiters),
		OIDCIssuerURL:                 oidcIssuerURL,
		OIDCClientID:                  oidcClientID,
		OIDCClientSecret:              stringOrDefault(lookup, "CLOCKTOWER_OIDC_CLIENT_SECRET", ""),
		OIDCRedirectURL:               oidcRedirectURL,
		OIDCScopes:                    oidcScopes,
		OIDCSessionSecret:             stringOrDefault(lookup, "CLOCKTOWER_OIDC_SESSION_SECRET", ""),
		OIDCSessionTTL:                oidcSessionTTL,
		OIDCCookieName:                stringOrDefault(lookup, "CLOCKTOWER_OIDC_COOKIE_NAME", DefaultOIDCCookieName),
		OIDCCookieSecure:              oidcCookieSecure,
		OIDCClaimUser:                 stringOrDefault(lookup, "CLOCKTOWER_OIDC_CLAIM_USER", DefaultOIDCClaimUser),
		OIDCClaimGroups:               stringOrDefault(lookup, "CLOCKTOWER_OIDC_CLAIM_GROUPS", DefaultOIDCClaimGroups),
		OIDCClaimName:                 stringOrDefault(lookup, "CLOCKTOWER_OIDC_CLAIM_NAME", DefaultOIDCClaimName),
		OIDCClaimEmail:                stringOrDefault(lookup, "CLOCKTOWER_OIDC_CLAIM_EMAIL", DefaultOIDCClaimEmail),
		OIDCClaimAvatar:               stringOrDefault(lookup, "CLOCKTOWER_OIDC_CLAIM_AVATAR", DefaultOIDCClaimAvatar),
		OIDCSkipUserInfo:              oidcSkipUserInfo,
		OIDCPostLogoutRedirectURL:     stringOrDefault(lookup, "CLOCKTOWER_OIDC_POST_LOGOUT_REDIRECT_URL", ""),
		OIDCHTTPTimeout:               oidcHTTPTimeout,
		ServicesConfigPath:            stringOrDefault(lookup, "CLOCKTOWER_SERVICES_CONFIG_PATH", DefaultServicesConfigPath),
		IconsDir:                      stringOrDefault(lookup, "CLOCKTOWER_ICONS_DIR", DefaultIconsDir),
		CustomCSSPath:                 stringOrDefault(lookup, "CLOCKTOWER_CUSTOM_CSS_PATH", ""),
		AdminMetricsURL:               stringOrDefault(lookup, "CLOCKTOWER_ADMIN_METRICS_URL", ""),
		AdminLogsURL:                  stringOrDefault(lookup, "CLOCKTOWER_ADMIN_LOGS_URL", ""),
		AdminContainerLogsURLTemplate: adminContainerLogsURLTemplate,
		DockerProxyURL:                strings.TrimRight(stringOrDefault(lookup, "CLOCKTOWER_DOCKER_PROXY_URL", DefaultDockerProxyURL), "/"),
		DockerCacheTTL:                dockerCacheTTL,
		ProcPath:                      stringOrDefault(lookup, "CLOCKTOWER_PROC_PATH", DefaultProcPath),
		StorageProbePath:              stringOrDefault(lookup, "CLOCKTOWER_STORAGE_PROBE_PATH", DefaultStorageProbePath),
		ThermalPath:                   stringOrDefault(lookup, "CLOCKTOWER_THERMAL_PATH", DefaultThermalPath),
		NetStatsPath:                  stringOrDefault(lookup, "CLOCKTOWER_NET_STATS_PATH", DefaultNetStatsPath),
		TelemetryJSONPath:             stringOrDefault(lookup, "CLOCKTOWER_TELEMETRY_JSON_PATH", ""),
		WeatherURL:                    strings.TrimRight(stringOrDefault(lookup, "CLOCKTOWER_WEATHER_URL", DefaultWeatherURL), "/"),
		WeatherLat:                    stringOrDefault(lookup, "CLOCKTOWER_WEATHER_LAT", ""),
		WeatherLon:                    stringOrDefault(lookup, "CLOCKTOWER_WEATHER_LON", ""),
		WeatherLocationName:           stringOrDefault(lookup, "CLOCKTOWER_WEATHER_LOCATION_NAME", DefaultWeatherLocationName),
		WeatherCacheTTL:               weatherCacheTTL,
		MediaHighlightsDir:            stringOrDefault(lookup, "CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR", DefaultMediaHighlightsDir),
		MediaStaleAfter:               mediaStaleAfter,
		MediaStatsURL:                 stringOrDefault(lookup, "CLOCKTOWER_MEDIA_STATS_URL", ""),
		MediaWrappedURL:               stringOrDefault(lookup, "CLOCKTOWER_MEDIA_WRAPPED_URL", ""),
		SecurityStatusPath:            stringOrDefault(lookup, "CLOCKTOWER_SECURITY_STATUS_PATH", DefaultSecurityStatusPath),
		SecurityStaleAfter:            securityStaleAfter,
		BackupStatusPath:              stringOrDefault(lookup, "CLOCKTOWER_BACKUP_STATUS_PATH", DefaultBackupStatusPath),
		BackupStaleAfter:              backupStaleAfter,
		UpdatesStatusPath:             stringOrDefault(lookup, "CLOCKTOWER_UPDATES_STATUS_PATH", DefaultUpdatesStatusPath),
		UpdatesStaleAfter:             updatesStaleAfter,
		UpdatesTriggerPath:            stringOrDefault(lookup, "CLOCKTOWER_UPDATES_TRIGGER_PATH", DefaultUpdatesTriggerPath),
		UpdatesTriggerCooldown:        updatesCooldown,
		TriggersDir:                   stringOrDefault(lookup, "CLOCKTOWER_TRIGGERS_DIR", DefaultTriggersDir),
		TelemetryExtraJSONPath:        stringOrDefault(lookup, "CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH", DefaultTelemetryExtraJSONPath),
		TelemetryExtraStaleAfter:      telemetryExtraStaleAfter,
		PrefsDir:                      stringOrDefault(lookup, "CLOCKTOWER_PREFS_DIR", DefaultPrefsDir),
		WidgetsDir:                    stringOrDefault(lookup, "CLOCKTOWER_WIDGETS_DIR", DefaultWidgetsDir),
		WidgetDefaultStaleAfter:       widgetDefaultStaleAfter,
		WidgetDefaultTTL:              widgetDefaultTTL,
		WidgetHTTPTimeout:             widgetHTTPTimeout,
		WidgetMaxBodyBytes:            widgetMaxBodyBytes,
		WidgetMediaMaxBytes:           widgetMediaMaxBytes,
		WidgetMediaCacheBytes:         widgetMediaCacheBytes,
	}, nil
}

func stringOrDefault(lookup func(string) (string, bool), key, def string) string {
	raw, ok := lookup(key)
	if !ok {
		return def
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return def
	}
	return trimmed
}

func parsePositiveInt64(lookup func(string) (string, bool), key string, def int64) (int64, error) {
	raw, ok := lookup(key)
	if !ok {
		return def, nil
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return def, nil
	}
	v, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid integer for %s: %w", key, err)
	}
	if v <= 0 {
		return 0, fmt.Errorf("invalid integer for %s: must be > 0 (got %d)", key, v)
	}
	return v, nil
}

func parsePositiveDuration(lookup func(string) (string, bool), key string, def time.Duration) (time.Duration, error) {
	raw, ok := lookup(key)
	if !ok {
		return def, nil
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return def, nil
	}
	d, err := time.ParseDuration(trimmed)
	if err != nil {
		return 0, fmt.Errorf("invalid duration for %s: %w", key, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("invalid duration for %s: must be > 0 (got %s)", key, d)
	}
	return d, nil
}

func parseBoolDefault(lookup func(string) (string, bool), key string, def bool) (bool, error) {
	raw, ok := lookup(key)
	if !ok {
		return def, nil
	}
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return def, nil
	}
	switch trimmed {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean for %s: %q", key, raw)
	}
}

func parseScopes(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t'
	})
	scopes := make([]string, 0, len(parts)+1)
	seen := make(map[string]struct{}, len(parts)+1)
	hasOpenID := false
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		if trimmed == "openid" {
			hasOpenID = true
		}
		seen[trimmed] = struct{}{}
		scopes = append(scopes, trimmed)
	}
	if !hasOpenID {
		scopes = append([]string{"openid"}, scopes...)
	}
	return scopes
}

func parseGroupList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '|' || r == ' ' || r == '\t'
	})
	groups := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		groups = append(groups, trimmed)
	}
	return groups
}

func validateHTTPURL(name, raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("invalid %s %q: must be an http:// or https:// URL", name, raw)
	}
	return nil
}
