package config

import (
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	emptyLookup := func(string) (string, bool) { return "", false }

	cfg, err := LoadFromEnv(emptyLookup)
	if err != nil {
		t.Fatalf("LoadFromEnv returned unexpected error: %v", err)
	}

	if cfg.Addr != ":3000" {
		t.Errorf("Addr = %q, want %q", cfg.Addr, ":3000")
	}
	if cfg.AuthMode != AuthModeForwardAuth {
		t.Errorf("AuthMode = %q, want %q", cfg.AuthMode, AuthModeForwardAuth)
	}
	if cfg.AuthSignOutURL != DefaultForwardAuthSignOutURL {
		t.Errorf("AuthSignOutURL = %q, want %q", cfg.AuthSignOutURL, DefaultForwardAuthSignOutURL)
	}
	if cfg.AdminGroup != "admins" {
		t.Errorf("AdminGroup = %q, want %q", cfg.AdminGroup, "admins")
	}
	if cfg.AdminUser != "" {
		t.Errorf("AdminUser = %q, want empty", cfg.AdminUser)
	}
	if cfg.AuthHeaderUser != "Remote-User" || cfg.AuthHeaderGroups != "Remote-Groups" ||
		cfg.AuthHeaderName != "Remote-Name" || cfg.AuthHeaderEmail != "Remote-Email" ||
		cfg.AuthHeaderAvatar != "Remote-Avatar" {
		t.Errorf("unexpected default forward-auth headers: %+v", cfg)
	}
	if cfg.AuthGroupDelimiters != "|," {
		t.Errorf("AuthGroupDelimiters = %q, want %q", cfg.AuthGroupDelimiters, "|,")
	}
	if cfg.OIDCSessionTTL != 12*time.Hour {
		t.Errorf("OIDCSessionTTL = %v, want 12h", cfg.OIDCSessionTTL)
	}
	if cfg.ServicesConfigPath != "/config/services.yaml" {
		t.Errorf("ServicesConfigPath = %q, want %q", cfg.ServicesConfigPath, "/config/services.yaml")
	}
	if cfg.IconsDir != "/config/icons" {
		t.Errorf("IconsDir = %q, want %q", cfg.IconsDir, "/config/icons")
	}
	if cfg.CustomCSSPath != "" {
		t.Errorf("CustomCSSPath = %q, want empty", cfg.CustomCSSPath)
	}
	if cfg.AdminContainerLogsURLTemplate != "" {
		t.Errorf("AdminContainerLogsURLTemplate = %q, want empty", cfg.AdminContainerLogsURLTemplate)
	}
	if cfg.WeatherLocationName != "Home Server" {
		t.Errorf("WeatherLocationName = %q, want %q", cfg.WeatherLocationName, "Home Server")
	}
	if cfg.WidgetsDir != DefaultWidgetsDir {
		t.Errorf("WidgetsDir = %q, want %q", cfg.WidgetsDir, DefaultWidgetsDir)
	}
	if cfg.PrefsDir != DefaultPrefsDir {
		t.Errorf("PrefsDir = %q, want %q", cfg.PrefsDir, DefaultPrefsDir)
	}
	if cfg.WidgetDefaultStaleAfter != 24*time.Hour {
		t.Errorf("WidgetDefaultStaleAfter = %v, want 24h", cfg.WidgetDefaultStaleAfter)
	}
	if cfg.WidgetDefaultTTL != 60*time.Second {
		t.Errorf("WidgetDefaultTTL = %v, want 60s", cfg.WidgetDefaultTTL)
	}
	if cfg.WidgetHTTPTimeout != 3*time.Second {
		t.Errorf("WidgetHTTPTimeout = %v, want 3s", cfg.WidgetHTTPTimeout)
	}
	if cfg.WidgetMaxBodyBytes != 512*1024 {
		t.Errorf("WidgetMaxBodyBytes = %d, want 524288", cfg.WidgetMaxBodyBytes)
	}
	if cfg.WidgetMediaMaxBytes != 2*1024*1024 {
		t.Errorf("WidgetMediaMaxBytes = %d, want 2097152", cfg.WidgetMediaMaxBytes)
	}
	if cfg.WidgetMediaCacheBytes != 16*1024*1024 {
		t.Errorf("WidgetMediaCacheBytes = %d, want 16777216", cfg.WidgetMediaCacheBytes)
	}
}

func TestLoadForwardAuthAndOIDCOverrides(t *testing.T) {
	t.Run("forward_auth custom headers", func(t *testing.T) {
		env := map[string]string{
			"CLOCKTOWER_ADDR":                              " 127.0.0.1:4000 ",
			"CLOCKTOWER_AUTH_MODE":                         "FORWARD_AUTH",
			"CLOCKTOWER_AUTH_HEADER_USER":                  " X-Forwarded-User ",
			"CLOCKTOWER_AUTH_HEADER_GROUPS":                " X-Forwarded-Groups ",
			"CLOCKTOWER_AUTH_HEADER_NAME":                  " X-Forwarded-Preferred-Username ",
			"CLOCKTOWER_AUTH_HEADER_EMAIL":                 " X-Forwarded-Email ",
			"CLOCKTOWER_AUTH_HEADER_AVATAR":                " X-Forwarded-Avatar ",
			"CLOCKTOWER_AUTH_GROUP_DELIMITERS":             ",;",
			"CLOCKTOWER_AUTH_PROFILE_URL":                  " https://idp.example.com/account ",
			"CLOCKTOWER_AUTH_SIGNOUT_URL":                  "   ",
			"CLOCKTOWER_ADMIN_GROUP":                       "",
			"CLOCKTOWER_ADMIN_USER":                        "alice",
			"CLOCKTOWER_ADMIN_METRICS_URL":                 "https://grafana.example.com",
			"CLOCKTOWER_ADMIN_LOGS_URL":                    "https://dozzle.example.com",
			"CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE": " https://logs.example.test/container/{container} ",
		}

		cfg, err := LoadFromEnv(func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		})
		if err != nil {
			t.Fatalf("LoadFromEnv returned unexpected error: %v", err)
		}

		if cfg.Addr != "127.0.0.1:4000" {
			t.Errorf("Addr = %q, want 127.0.0.1:4000", cfg.Addr)
		}
		if cfg.AuthHeaderUser != "X-Forwarded-User" || cfg.AuthHeaderGroups != "X-Forwarded-Groups" || cfg.AuthHeaderAvatar != "X-Forwarded-Avatar" {
			t.Errorf("unexpected custom headers: user=%q groups=%q avatar=%q", cfg.AuthHeaderUser, cfg.AuthHeaderGroups, cfg.AuthHeaderAvatar)
		}
		if cfg.AuthSignOutURL != DefaultForwardAuthSignOutURL {
			t.Errorf("AuthSignOutURL = %q, want fallback %q", cfg.AuthSignOutURL, DefaultForwardAuthSignOutURL)
		}
		if cfg.AdminGroup != "" {
			t.Errorf("AdminGroup = %q, want empty when explicitly set to empty string", cfg.AdminGroup)
		}
		if cfg.AdminUser != "alice" {
			t.Errorf("AdminUser = %q, want alice", cfg.AdminUser)
		}
		if cfg.AdminMetricsURL != "https://grafana.example.com" || cfg.AdminLogsURL != "https://dozzle.example.com" {
			t.Errorf("unexpected admin shortcut URLs: metrics=%q logs=%q", cfg.AdminMetricsURL, cfg.AdminLogsURL)
		}
		if cfg.AdminContainerLogsURLTemplate != "https://logs.example.test/container/{container}" {
			t.Errorf("AdminContainerLogsURLTemplate = %q, want trimmed template", cfg.AdminContainerLogsURLTemplate)
		}
	})

	t.Run("oidc config and secret redaction", func(t *testing.T) {
		env := map[string]string{
			"CLOCKTOWER_AUTH_MODE":                     "oidc",
			"CLOCKTOWER_OIDC_ISSUER_URL":               " https://idp.example.com/realms/home/// ",
			"CLOCKTOWER_OIDC_CLIENT_ID":                " clocktower-client ",
			"CLOCKTOWER_OIDC_CLIENT_SECRET":            " super-secret-oidc-client ",
			"CLOCKTOWER_OIDC_REDIRECT_URL":             " https://home.example.com/auth/callback ",
			"CLOCKTOWER_OIDC_SCOPES":                   "profile, email, roles",
			"CLOCKTOWER_OIDC_SESSION_SECRET":           " super-secret-session-key ",
			"CLOCKTOWER_OIDC_SESSION_TTL":              "4h",
			"CLOCKTOWER_OIDC_COOKIE_NAME":              "ct_sess",
			"CLOCKTOWER_OIDC_COOKIE_SECURE":            "true",
			"CLOCKTOWER_OIDC_CLAIM_GROUPS":             "realm_access.roles",
			"CLOCKTOWER_OIDC_SKIP_USERINFO":            "true",
			"CLOCKTOWER_OIDC_POST_LOGOUT_REDIRECT_URL": "https://home.example.com/",
			"CLOCKTOWER_OIDC_HTTP_TIMEOUT":             "5s",
		}

		cfg, err := LoadFromEnv(func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		})
		if err != nil {
			t.Fatalf("LoadFromEnv(oidc) error: %v", err)
		}

		if cfg.AuthMode != AuthModeOIDC {
			t.Errorf("AuthMode = %q, want oidc", cfg.AuthMode)
		}
		if cfg.OIDCIssuerURL != "https://idp.example.com/realms/home" {
			t.Errorf("OIDCIssuerURL = %q, want trailing slashes trimmed", cfg.OIDCIssuerURL)
		}
		if cfg.AuthSignOutURL != DefaultOIDCSignOutURL {
			t.Errorf("AuthSignOutURL = %q, want %q", cfg.AuthSignOutURL, DefaultOIDCSignOutURL)
		}
		wantScopes := []string{"openid", "profile", "email", "roles"}
		if !slices.Equal(cfg.OIDCScopes, wantScopes) {
			t.Errorf("OIDCScopes = %v, want %v", cfg.OIDCScopes, wantScopes)
		}
		if cfg.OIDCSessionTTL != 4*time.Hour || cfg.OIDCHTTPTimeout != 5*time.Second || !cfg.OIDCSkipUserInfo {
			t.Errorf("unexpected OIDC timing/userinfo config: ttl=%v timeout=%v skip=%v", cfg.OIDCSessionTTL, cfg.OIDCHTTPTimeout, cfg.OIDCSkipUserInfo)
		}
		if cfg.OIDCClaimGroups != "realm_access.roles" {
			t.Errorf("OIDCClaimGroups = %q, want realm_access.roles", cfg.OIDCClaimGroups)
		}

		logVal := cfg.LogValue().String()
		if strings.Contains(logVal, "super-secret-oidc-client") || strings.Contains(logVal, "super-secret-session-key") {
			t.Fatalf("LogValue leaked secrets: %s", logVal)
		}
		if strings.Count(logVal, "<redacted>") != 2 {
			t.Errorf("expected two <redacted> markers in LogValue, got: %s", logVal)
		}
		if slog.Any("cfg", cfg).Value.Resolve().Kind() != slog.KindGroup {
			t.Errorf("expected Config to implement slog.LogValuer returning Group")
		}
	})
}

func TestLoadValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
	}{
		{
			name: "unsupported auth mode",
			env:  map[string]string{"CLOCKTOWER_AUTH_MODE": "saml"},
		},
		{
			name: "oidc missing issuer",
			env: map[string]string{
				"CLOCKTOWER_AUTH_MODE":         "oidc",
				"CLOCKTOWER_OIDC_CLIENT_ID":    "cid",
				"CLOCKTOWER_OIDC_REDIRECT_URL": "https://app.example.test/auth/callback",
			},
		},
		{
			name: "oidc invalid issuer url",
			env: map[string]string{
				"CLOCKTOWER_AUTH_MODE":         "oidc",
				"CLOCKTOWER_OIDC_ISSUER_URL":   "ftp://idp.example.test",
				"CLOCKTOWER_OIDC_CLIENT_ID":    "cid",
				"CLOCKTOWER_OIDC_REDIRECT_URL": "https://app.example.test/auth/callback",
			},
		},
		{
			name: "oidc missing client id",
			env: map[string]string{
				"CLOCKTOWER_AUTH_MODE":         "oidc",
				"CLOCKTOWER_OIDC_ISSUER_URL":   "https://idp.example.test",
				"CLOCKTOWER_OIDC_REDIRECT_URL": "https://app.example.test/auth/callback",
			},
		},
		{
			name: "oidc missing redirect url",
			env: map[string]string{
				"CLOCKTOWER_AUTH_MODE":       "oidc",
				"CLOCKTOWER_OIDC_ISSUER_URL": "https://idp.example.test",
				"CLOCKTOWER_OIDC_CLIENT_ID":  "cid",
			},
		},
		{
			name: "oidc invalid redirect url",
			env: map[string]string{
				"CLOCKTOWER_AUTH_MODE":         "oidc",
				"CLOCKTOWER_OIDC_ISSUER_URL":   "https://idp.example.test",
				"CLOCKTOWER_OIDC_CLIENT_ID":    "cid",
				"CLOCKTOWER_OIDC_REDIRECT_URL": "/auth/callback",
			},
		},
		{
			name: "invalid oidc session ttl",
			env:  map[string]string{"CLOCKTOWER_OIDC_SESSION_TTL": "not-a-duration"},
		},
		{
			name: "zero oidc http timeout",
			env:  map[string]string{"CLOCKTOWER_OIDC_HTTP_TIMEOUT": "0s"},
		},
		{
			name: "invalid cookie secure setting",
			env:  map[string]string{"CLOCKTOWER_OIDC_COOKIE_SECURE": "sometimes"},
		},
		{
			name: "invalid skip userinfo bool",
			env:  map[string]string{"CLOCKTOWER_OIDC_SKIP_USERINFO": "maybe"},
		},
		{
			name: "invalid docker cache ttl",
			env:  map[string]string{"CLOCKTOWER_DOCKER_CACHE_TTL": "abc"},
		},
		{
			name: "non-positive updates trigger cooldown",
			env:  map[string]string{"CLOCKTOWER_UPDATES_TRIGGER_COOLDOWN": "0s"},
		},
		{
			name: "invalid admin container logs url template scheme",
			env:  map[string]string{"CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE": "javascript:alert(1)"},
		},
		{
			name: "invalid admin container logs url template missing host",
			env:  map[string]string{"CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE": "/container/{container}"},
		},
		{
			name: "invalid widget http timeout",
			env:  map[string]string{"CLOCKTOWER_WIDGET_HTTP_TIMEOUT": "0s"},
		},
		{
			name: "invalid widget max body bytes",
			env:  map[string]string{"CLOCKTOWER_WIDGET_MAX_BODY_BYTES": "-1"},
		},
		{
			name: "non-numeric widget media cache bytes",
			env:  map[string]string{"CLOCKTOWER_WIDGET_MEDIA_CACHE_BYTES": "16m"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadFromEnv(func(k string) (string, bool) {
				v, ok := tc.env[k]
				return v, ok
			})
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestLoadProcessEnv(t *testing.T) {
	t.Setenv("CLOCKTOWER_ADDR", ":4123")
	t.Setenv("CLOCKTOWER_OIDC_SESSION_TTL", "6h")
	t.Setenv("CLOCKTOWER_TELEMETRY_GROUPS", "ops, monitoring | ops")
	t.Setenv("CLOCKTOWER_PREFS_DIR", " /data/prefs ")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Addr != ":4123" || cfg.OIDCSessionTTL != 6*time.Hour {
		t.Errorf("unexpected process env config: addr=%q ttl=%v", cfg.Addr, cfg.OIDCSessionTTL)
	}
	if cfg.PrefsDir != "/data/prefs" {
		t.Errorf("PrefsDir = %q, want %q", cfg.PrefsDir, "/data/prefs")
	}
	wantTelemetryGroups := []string{"ops", "monitoring"}
	if !slices.Equal(cfg.TelemetryGroups, wantTelemetryGroups) {
		t.Errorf("TelemetryGroups = %v, want %v", cfg.TelemetryGroups, wantTelemetryGroups)
	}
}

func TestLoadPhase11TriggersAndTelemetryExtra(t *testing.T) {
	cfg, err := LoadFromEnv(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatalf("LoadFromEnv: %v", err)
	}
	if cfg.TriggersDir != DefaultTriggersDir || cfg.TelemetryExtraJSONPath != DefaultTelemetryExtraJSONPath ||
		cfg.TelemetryExtraStaleAfter != DefaultTelemetryExtraStaleAfter {
		t.Errorf("unexpected defaults: %q %q %s", cfg.TriggersDir, cfg.TelemetryExtraJSONPath, cfg.TelemetryExtraStaleAfter)
	}

	env := map[string]string{
		"CLOCKTOWER_TRIGGERS_DIR":                "/tmp/trg",
		"CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH":   "/tmp/extra.json",
		"CLOCKTOWER_TELEMETRY_EXTRA_STALE_AFTER": "2m",
	}
	cfg, err = LoadFromEnv(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	if err != nil {
		t.Fatalf("LoadFromEnv overrides: %v", err)
	}
	if cfg.TriggersDir != "/tmp/trg" || cfg.TelemetryExtraJSONPath != "/tmp/extra.json" || cfg.TelemetryExtraStaleAfter != 2*time.Minute {
		t.Errorf("unexpected overrides: %+v", cfg)
	}

	env["CLOCKTOWER_TELEMETRY_EXTRA_STALE_AFTER"] = "-1s"
	if _, err := LoadFromEnv(func(k string) (string, bool) { v, ok := env[k]; return v, ok }); err == nil {
		t.Error("expected error for non-positive stale-after")
	}
}
