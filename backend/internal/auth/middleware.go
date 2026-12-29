package auth

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/go-chi/chi/v5"
)

// WriteError writes a structured JSON api.ErrorResponse with the given HTTP status code.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(api.ErrorResponse{
		Code:    code,
		Message: message,
	})
}

// RequireAuth authenticates requests using the configured Authenticator and stores
// the canonical Identity in the request context. Missing or invalid credentials fail
// closed with 401 Unauthorized JSON ErrorResponse.
func RequireAuth(authenticator Authenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if authenticator == nil {
				WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
				return
			}
			id, err := authenticator.Authenticate(r.Context(), r)
			if err != nil {
				WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
				return
			}
			ctx := ContextWithIdentity(r.Context(), id)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireAdmin verifies that the authenticated Identity in context has IsAdmin == true.
// Must be chained after RequireAuth; fails closed with 401/403 JSON ErrorResponse.
func RequireAdmin() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := IdentityFromContext(r.Context())
			if !ok {
				WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
				return
			}
			if !id.IsAdmin {
				WriteError(w, http.StatusForbidden, "forbidden", "Admin privileges required")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireTelemetry verifies that the authenticated Identity in context has
// CanViewTelemetry == true (or IsAdmin == true). Must be chained after RequireAuth;
// fails closed with 401/403 JSON ErrorResponse.
func RequireTelemetry() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := IdentityFromContext(r.Context())
			if !ok {
				WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
				return
			}
			if !id.CanViewTelemetry && !id.IsAdmin {
				WriteError(w, http.StatusForbidden, "forbidden", "Telemetry privileges required")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// OpenAPISecurityMiddleware enforces fail-closed authentication and admin/telemetry RBAC
// on all OpenAPI routes except the explicitly unauthenticated public patterns.
func OpenAPISecurityMiddleware(authenticator Authenticator) func(http.Handler) http.Handler {
	requireAuth := RequireAuth(authenticator)
	requireAdmin := RequireAdmin()
	requireTelemetry := RequireTelemetry()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var pattern string
			if rctx := chi.RouteContext(r.Context()); rctx != nil {
				pattern = rctx.RoutePattern()
			}

			switch pattern {
			case "/healthz", "/icons/{filename}", "/custom.css":
				next.ServeHTTP(w, r)
				return
			}

			handler := next
			if pattern == "/api/v1/admin" || strings.HasPrefix(pattern, "/api/v1/admin/") {
				handler = requireAdmin(handler)
			} else if pattern == "/api/v1/telemetry" {
				handler = requireTelemetry(handler)
			}
			requireAuth(handler).ServeHTTP(w, r)
		})
	}
}
