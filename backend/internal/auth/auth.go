package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/clocktower/clocktower/internal/config"
	"github.com/go-chi/chi/v5"
)

// ErrUnauthenticated indicates missing, expired, or invalid authentication credentials.
var ErrUnauthenticated = errors.New("unauthenticated: missing or invalid identity")

// Identity represents the canonical, provider-agnostic authenticated user identity
// and server-side RBAC attributes.
type Identity struct {
	Username         string
	DisplayName      string
	Email            string
	AvatarURL        string
	Groups           []string
	IsAdmin          bool
	CanViewTelemetry bool
}

// Authenticator is the provider-agnostic authentication contract implemented by
// all supported identity modes (e.g., generic Forward Auth and native OIDC).
type Authenticator interface {
	// Authenticate extracts and validates the caller's Identity from r.
	// Must fail closed (return ErrUnauthenticated) when no valid identity is present.
	Authenticate(ctx context.Context, r *http.Request) (Identity, error)

	// RegisterRoutes mounts any provider-owned HTTP endpoints (such as OIDC
	// /auth/login, /auth/callback, /auth/logout) on r.
	RegisterRoutes(r chi.Router)

	// SignOutURL returns the URL clients should navigate to in order to sign out.
	SignOutURL() string

	// ProfileURL returns the optional external account profile/settings URL.
	ProfileURL() string

	// LoginURL returns the login initiation route for interactive providers (e.g. "/auth/login"),
	// or empty string for proxy-managed providers.
	LoginURL() string

	// Mode returns the provider mode identifier ("forward_auth" or "oidc").
	Mode() string
}

// Option configures optional runtime collaborators on constructed Authenticators.
type Option func(*options)

type options struct {
	logger     *slog.Logger
	httpClient *http.Client
	clock      func() time.Time
}

// WithLogger injects a structured logger into an Authenticator.
func WithLogger(logger *slog.Logger) Option {
	return func(o *options) {
		if logger != nil {
			o.logger = logger
		}
	}
}

// WithHTTPClient overrides the outbound HTTP client used by remote authenticators (OIDC).
func WithHTTPClient(client *http.Client) Option {
	return func(o *options) {
		if client != nil {
			o.httpClient = client
		}
	}
}

// WithClock overrides the clock function (primarily for deterministic session/token TTL tests).
func WithClock(clock func() time.Time) Option {
	return func(o *options) {
		if clock != nil {
			o.clock = clock
		}
	}
}

// NewAuthenticator instantiates the configured Authenticator implementation from cfg.
func NewAuthenticator(cfg config.Config, opts ...Option) (Authenticator, error) {
	mode := strings.ToLower(strings.TrimSpace(cfg.AuthMode))
	if mode == "" {
		mode = config.DefaultAuthMode
	}

	switch mode {
	case config.AuthModeForwardAuth:
		return NewForwardAuthAuthenticator(cfg), nil
	case config.AuthModeOIDC:
		return NewOIDCAuthenticator(cfg, opts...)
	default:
		return nil, fmt.Errorf("unsupported auth mode %q", cfg.AuthMode)
	}
}

type contextKey struct{}

// ContextWithIdentity stores the authenticated Identity in ctx.
func ContextWithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, contextKey{}, id)
}

// IdentityFromContext retrieves the authenticated Identity from ctx.
func IdentityFromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(contextKey{}).(Identity)
	return id, ok
}

// ComputeIsAdmin evaluates server-side admin privileges from canonical username and groups.
func ComputeIsAdmin(username string, groups []string, adminGroup, adminUser string) bool {
	return (adminGroup != "" && slices.Contains(groups, adminGroup)) ||
		(adminUser != "" && username == adminUser)
}

// ComputeCanViewTelemetry evaluates server-side telemetry access. Admins always
// have access; additional groups can be granted via CLOCKTOWER_TELEMETRY_GROUPS
// (or "*" to allow all authenticated users).
func ComputeCanViewTelemetry(isAdmin bool, groups []string, telemetryGroups []string) bool {
	if isAdmin {
		return true
	}
	if slices.Contains(telemetryGroups, "*") {
		return true
	}
	for _, g := range groups {
		if slices.Contains(telemetryGroups, g) {
			return true
		}
	}
	return false
}

// ComputeInitials derives 1-2 uppercase initials from displayName, falling back to username.
func ComputeInitials(displayName, username string) string {
	source := strings.TrimSpace(displayName)
	if source == "" {
		source = strings.TrimSpace(username)
	}
	if source == "" {
		return "?"
	}

	tokens := strings.Fields(source)
	if len(tokens) >= 2 {
		first := firstTokenRune(tokens[0])
		last := firstTokenRune(tokens[len(tokens)-1])
		res := combineRunes(first, last)
		if res != "" {
			return strings.ToUpper(res)
		}
		return "?"
	}

	token := tokens[0]
	if strings.ContainsAny(token, "-_.") {
		subtokens := strings.FieldsFunc(token, func(r rune) bool {
			return r == '-' || r == '_' || r == '.'
		})
		nonEmpty := make([]string, 0, len(subtokens))
		for _, sub := range subtokens {
			if sub != "" {
				nonEmpty = append(nonEmpty, sub)
			}
		}
		if len(nonEmpty) >= 2 {
			first := firstTokenRune(nonEmpty[0])
			second := firstTokenRune(nonEmpty[1])
			res := combineRunes(first, second)
			if res != "" {
				return strings.ToUpper(res)
			}
			return "?"
		}
		if len(nonEmpty) == 1 {
			token = nonEmpty[0]
		}
	}

	runes := []rune(token)
	if len(runes) == 0 {
		return "?"
	}
	if len(runes) == 1 {
		return strings.ToUpper(string(runes[0]))
	}
	return strings.ToUpper(string(runes[:2]))
}

func firstTokenRune(token string) rune {
	var fallback rune
	for _, r := range token {
		if fallback == 0 {
			fallback = r
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
	}
	return fallback
}

func combineRunes(a, b rune) string {
	switch {
	case a != 0 && b != 0:
		return string([]rune{a, b})
	case a != 0:
		return string(a)
	case b != 0:
		return string(b)
	default:
		return ""
	}
}
