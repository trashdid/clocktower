package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/clocktower/clocktower/internal/config"
	"github.com/go-chi/chi/v5"
)

// ForwardAuthAuthenticator resolves user identity from configurable reverse-proxy
// Forward Auth HTTP headers (compatible with Authelia, Authentik, oauth2-proxy,
// Pomerium, Traefik, Caddy, Nginx, etc.).
type ForwardAuthAuthenticator struct {
	headerUser      string
	headerGroups    string
	headerName      string
	headerEmail     string
	headerAvatar    string
	groupDelimiters string
	adminGroup      string
	adminUser       string
	telemetryGroups []string
	profileURL      string
	signOutURL      string
}

var _ Authenticator = (*ForwardAuthAuthenticator)(nil)

// NewForwardAuthAuthenticator creates a provider-agnostic Forward Auth authenticator from cfg.
func NewForwardAuthAuthenticator(cfg config.Config) *ForwardAuthAuthenticator {
	headerUser := strings.TrimSpace(cfg.AuthHeaderUser)
	if headerUser == "" {
		headerUser = config.DefaultAuthHeaderUser
	}
	headerGroups := strings.TrimSpace(cfg.AuthHeaderGroups)
	if headerGroups == "" {
		headerGroups = config.DefaultAuthHeaderGroups
	}
	headerName := strings.TrimSpace(cfg.AuthHeaderName)
	if headerName == "" {
		headerName = config.DefaultAuthHeaderName
	}
	headerEmail := strings.TrimSpace(cfg.AuthHeaderEmail)
	if headerEmail == "" {
		headerEmail = config.DefaultAuthHeaderEmail
	}
	headerAvatar := strings.TrimSpace(cfg.AuthHeaderAvatar)
	if headerAvatar == "" {
		headerAvatar = config.DefaultAuthHeaderAvatar
	}
	delims := cfg.AuthGroupDelimiters
	if delims == "" {
		delims = config.DefaultAuthGroupDelimiters
	}
	signOutURL := strings.TrimSpace(cfg.AuthSignOutURL)
	if signOutURL == "" {
		signOutURL = config.DefaultForwardAuthSignOutURL
	}

	return &ForwardAuthAuthenticator{
		headerUser:      headerUser,
		headerGroups:    headerGroups,
		headerName:      headerName,
		headerEmail:     headerEmail,
		headerAvatar:    headerAvatar,
		groupDelimiters: delims,
		adminGroup:      cfg.AdminGroup,
		adminUser:       strings.TrimSpace(cfg.AdminUser),
		telemetryGroups: append([]string(nil), cfg.TelemetryGroups...),
		profileURL:      strings.TrimSpace(cfg.AuthProfileURL),
		signOutURL:      signOutURL,
	}
}

// Authenticate extracts and validates configured Forward Auth headers from r.
func (a *ForwardAuthAuthenticator) Authenticate(_ context.Context, r *http.Request) (Identity, error) {
	if r == nil {
		return Identity{}, ErrUnauthenticated
	}

	username := strings.TrimSpace(r.Header.Get(a.headerUser))
	if username == "" {
		return Identity{}, ErrUnauthenticated
	}

	groups := splitDelimitedGroups(r.Header.Values(a.headerGroups), a.groupDelimiters)
	name := strings.TrimSpace(r.Header.Get(a.headerName))
	email := strings.TrimSpace(r.Header.Get(a.headerEmail))
	avatar := strings.TrimSpace(r.Header.Get(a.headerAvatar))

	displayName := name
	if displayName == "" {
		displayName = username
	}

	isAdmin := ComputeIsAdmin(username, groups, a.adminGroup, a.adminUser)

	return Identity{
		Username:         username,
		DisplayName:      displayName,
		Email:            email,
		AvatarURL:        avatar,
		Groups:           groups,
		IsAdmin:          isAdmin,
		CanViewTelemetry: ComputeCanViewTelemetry(isAdmin, groups, a.telemetryGroups),
	}, nil
}

// RegisterRoutes is a no-op for stateless proxy-managed Forward Auth.
func (a *ForwardAuthAuthenticator) RegisterRoutes(_ chi.Router) {}

// SignOutURL returns the configured sign-out URL.
func (a *ForwardAuthAuthenticator) SignOutURL() string { return a.signOutURL }

// ProfileURL returns the optional external profile URL.
func (a *ForwardAuthAuthenticator) ProfileURL() string { return a.profileURL }

// LoginURL returns empty string because login is initiated by the upstream reverse proxy.
func (a *ForwardAuthAuthenticator) LoginURL() string { return "" }

// Mode returns "forward_auth".
func (a *ForwardAuthAuthenticator) Mode() string { return config.AuthModeForwardAuth }

func splitDelimitedGroups(values []string, delimiters string) []string {
	groups := make([]string, 0, len(values))
	seen := make(map[string]struct{})
	for _, raw := range values {
		parts := strings.FieldsFunc(raw, func(r rune) bool {
			return strings.ContainsRune(delimiters, r)
		})
		for _, part := range parts {
			trimmed := strings.TrimSpace(part)
			if trimmed == "" {
				continue
			}
			if _, exists := seen[trimmed]; exists {
				continue
			}
			seen[trimmed] = struct{}{}
			groups = append(groups, trimmed)
		}
	}
	return groups
}
