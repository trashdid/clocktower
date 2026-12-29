package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/config"
	"github.com/go-chi/chi/v5"
)

func TestForwardAuthAuthenticator(t *testing.T) {
	cfg := config.Config{
		AuthMode:       config.AuthModeForwardAuth,
		AdminGroup:     "admins",
		AdminUser:      "superadmin",
		AuthProfileURL: "https://idp.example.test/account",
		AuthSignOutURL: "/custom-logout",
	}
	authenticator := NewForwardAuthAuthenticator(cfg)

	if authenticator.Mode() != config.AuthModeForwardAuth {
		t.Fatalf("Mode() = %q, want forward_auth", authenticator.Mode())
	}
	if authenticator.ProfileURL() != "https://idp.example.test/account" {
		t.Errorf("ProfileURL() = %q", authenticator.ProfileURL())
	}
	if authenticator.SignOutURL() != "/custom-logout" {
		t.Errorf("SignOutURL() = %q", authenticator.SignOutURL())
	}
	if authenticator.LoginURL() != "" {
		t.Errorf("LoginURL() = %q, want empty", authenticator.LoginURL())
	}

	t.Run("missing or blank username fails closed", func(t *testing.T) {
		if _, err := authenticator.Authenticate(context.Background(), nil); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("nil request err = %v, want ErrUnauthenticated", err)
		}

		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		if _, err := authenticator.Authenticate(context.Background(), req); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("missing header err = %v, want ErrUnauthenticated", err)
		}

		req.Header.Set(config.DefaultAuthHeaderUser, "   \t  ")
		if _, err := authenticator.Authenticate(context.Background(), req); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("blank header err = %v, want ErrUnauthenticated", err)
		}
	})

	t.Run("default headers with pipe/comma groups and avatar", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		req.Header.Set(config.DefaultAuthHeaderUser, " alice ")
		req.Header.Set(config.DefaultAuthHeaderGroups, " media-users | , admins | media-users , artcraft |  ")
		req.Header.Set(config.DefaultAuthHeaderName, " Alice Admin ")
		req.Header.Set(config.DefaultAuthHeaderEmail, " alice@example.test ")
		req.Header.Set(config.DefaultAuthHeaderAvatar, " https://idp.example.test/avatars/alice.png ")

		id, err := authenticator.Authenticate(context.Background(), req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if id.Username != "alice" || id.DisplayName != "Alice Admin" || id.Email != "alice@example.test" || id.AvatarURL != "https://idp.example.test/avatars/alice.png" {
			t.Errorf("unexpected identity: %+v", id)
		}
		wantGroups := []string{"media-users", "admins", "artcraft"}
		if !slices.Equal(id.Groups, wantGroups) {
			t.Errorf("Groups = %#v, want %#v", id.Groups, wantGroups)
		}
		if !id.IsAdmin {
			t.Errorf("IsAdmin = false, want true via AdminGroup")
		}
	})

	t.Run("multiple groups headers per RFC 9110", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		req.Header.Set(config.DefaultAuthHeaderUser, "alice")
		req.Header.Add(config.DefaultAuthHeaderGroups, "media-users")
		req.Header.Add(config.DefaultAuthHeaderGroups, "admins | media-users , artcraft")

		id, err := authenticator.Authenticate(context.Background(), req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !id.IsAdmin {
			t.Errorf("IsAdmin = false, want true across multiple group headers")
		}
		wantGroups := []string{"media-users", "admins", "artcraft"}
		if !slices.Equal(id.Groups, wantGroups) {
			t.Errorf("Groups = %#v, want %#v", id.Groups, wantGroups)
		}
	})

	t.Run("custom reverse-proxy headers and custom delimiters work natively", func(t *testing.T) {
		customAuth := NewForwardAuthAuthenticator(config.Config{
			AuthHeaderUser:      "X-Forwarded-User",
			AuthHeaderGroups:    "X-Forwarded-Groups",
			AuthHeaderName:      "X-Forwarded-Name",
			AuthHeaderEmail:     "X-Forwarded-Email",
			AuthHeaderAvatar:    "X-Forwarded-Picture",
			AuthGroupDelimiters: ";",
			AdminGroup:          "ops-admins",
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		req.Header.Set("X-Forwarded-User", "carol")
		req.Header.Set("X-Forwarded-Groups", "dev;ops-admins;dev")
		req.Header.Set("X-Forwarded-Name", "Carol Ops")
		req.Header.Set("X-Forwarded-Email", "carol@example.test")
		req.Header.Set("X-Forwarded-Picture", "https://cdn.example.test/carol.png")

		id, err := customAuth.Authenticate(context.Background(), req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if id.Username != "carol" || id.DisplayName != "Carol Ops" || id.Email != "carol@example.test" || id.AvatarURL != "https://cdn.example.test/carol.png" || !id.IsAdmin {
			t.Errorf("unexpected custom header identity: %+v", id)
		}
		if !slices.Equal(id.Groups, []string{"dev", "ops-admins"}) {
			t.Errorf("Groups = %v, want [dev ops-admins]", id.Groups)
		}
	})

	t.Run("empty groups yields non-nil slice and displayName falls back to username", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		req.Header.Set(config.DefaultAuthHeaderUser, "bob")

		id, err := authenticator.Authenticate(context.Background(), req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if id.Groups == nil || len(id.Groups) != 0 {
			t.Fatalf("Groups = %#v, want non-nil empty slice", id.Groups)
		}
		if id.DisplayName != "bob" || id.IsAdmin {
			t.Errorf("unexpected identity: %+v", id)
		}
	})

	t.Run("admin matching via AdminUser vs case-sensitive group", func(t *testing.T) {
		reqUser := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		reqUser.Header.Set(config.DefaultAuthHeaderUser, "superadmin")
		reqUser.Header.Set(config.DefaultAuthHeaderGroups, "media-users")
		idUser, err := authenticator.Authenticate(context.Background(), reqUser)
		if err != nil || !idUser.IsAdmin {
			t.Fatalf("expected IsAdmin=true for AdminUser match, got id=%+v err=%v", idUser, err)
		}

		reqCase := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		reqCase.Header.Set(config.DefaultAuthHeaderUser, "bob")
		reqCase.Header.Set(config.DefaultAuthHeaderGroups, "Admins")
		idCase, err := authenticator.Authenticate(context.Background(), reqCase)
		if err != nil || idCase.IsAdmin {
			t.Fatalf("expected IsAdmin=false on case mismatch, got id=%+v err=%v", idCase, err)
		}
	})

	t.Run("context round trip", func(t *testing.T) {
		want := Identity{Username: "alice", IsAdmin: true, Groups: []string{"admins"}}
		ctx := ContextWithIdentity(context.Background(), want)
		got, ok := IdentityFromContext(ctx)
		if !ok || got.Username != want.Username || !got.IsAdmin {
			t.Fatalf("IdentityFromContext = (%+v, %v), want %+v", got, ok, want)
		}
		if _, ok := IdentityFromContext(context.Background()); ok {
			t.Fatalf("expected missing identity in empty context")
		}
	})
}

func TestNewAuthenticatorFactory(t *testing.T) {
	fa, err := NewAuthenticator(config.Config{AuthMode: ""})
	if err != nil || fa.Mode() != config.AuthModeForwardAuth {
		t.Fatalf("default NewAuthenticator = (%v, %v), want forward_auth", fa, err)
	}

	oidcAuth, err := NewAuthenticator(config.Config{ // #nosec G101 -- test fixture secret
		AuthMode:          config.AuthModeOIDC,
		OIDCIssuerURL:     "https://idp.example.test",
		OIDCClientID:      "clocktower",
		OIDCRedirectURL:   "https://home.example.test/auth/callback",
		OIDCSessionSecret: "test-secret",
	})
	if err != nil || oidcAuth.Mode() != config.AuthModeOIDC {
		t.Fatalf("oidc NewAuthenticator = (%v, %v), want oidc", oidcAuth, err)
	}

	if _, err := NewAuthenticator(config.Config{AuthMode: "invalid"}); err == nil {
		t.Fatal("expected error for unsupported auth mode")
	}
}

func TestComputeInitials(t *testing.T) {
	cases := []struct {
		name        string
		displayName string
		username    string
		want        string
	}{
		{name: "two words", displayName: "Alice Admin", username: "alice", want: "AA"},
		{name: "bob member", displayName: "Bob Member", username: "bob", want: "BM"},
		{name: "three words uses first and last", displayName: "Jean Luc Picard", username: "jpicard", want: "JP"},
		{name: "dot separator", displayName: "alice.admin", username: "alice", want: "AA"},
		{name: "underscore separator", displayName: "bob_member", username: "bob", want: "BM"},
		{name: "hyphen separator", displayName: "charlie-ops", username: "charlie", want: "CO"},
		{name: "trailing dot single subtoken", displayName: "alice.", username: "alice", want: "AL"},
		{name: "single word >=2 chars", displayName: "alice", username: "alice", want: "AL"},
		{name: "single char", displayName: "a", username: "a", want: "A"},
		{name: "fallback to username", displayName: "   ", username: "john.doe", want: "JD"},
		{name: "both empty", displayName: " ", username: "", want: "?"},
		{name: "unicode names", displayName: "Åsa Öberg", username: "asa", want: "ÅÖ"},
		{name: "punctuation prefixed token", displayName: "(Admin) Alice", username: "alice", want: "AA"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ComputeInitials(tc.displayName, tc.username); got != tc.want {
				t.Errorf("ComputeInitials(%q, %q) = %q, want %q", tc.displayName, tc.username, got, tc.want)
			}
		})
	}
}

func TestMiddlewareAndOpenAPISecurity(t *testing.T) {
	authenticator := NewForwardAuthAuthenticator(config.Config{
		AdminGroup: "admins",
		AdminUser:  "designated-admin",
	})

	r := chi.NewRouter()
	mw := OpenAPISecurityMiddleware(authenticator)

	okHandler := func(name string) http.Handler {
		return mw(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(name))
		}))
	}

	r.Get("/healthz", okHandler("healthz").ServeHTTP)
	r.Get("/icons/{filename}", okHandler("icons").ServeHTTP)
	r.Get("/custom.css", okHandler("css").ServeHTTP)
	r.Get("/api/v1/me", okHandler("me").ServeHTTP)
	r.Get("/api/v1/services", okHandler("services").ServeHTTP)
	r.Get("/api/v1/admin/security", okHandler("admin-security").ServeHTTP)
	r.Post("/api/v1/admin/updates/refresh", okHandler("admin-refresh").ServeHTTP)

	assertErrorJSON := func(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) {
		t.Helper()
		if rec.Code != wantStatus {
			t.Fatalf("status = %d, want %d (body=%s)", rec.Code, wantStatus, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("Content-Type = %q, want application/json", ct)
		}
		var errResp api.ErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
			t.Fatalf("invalid error JSON: %v (body=%s)", err, rec.Body.String())
		}
		if errResp.Code != wantCode {
			t.Errorf("error code = %q, want %q", errResp.Code, wantCode)
		}
	}

	for _, path := range []string{"/healthz", "/icons/jellyfin.svg", "/custom.css"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s without auth = %d, want 200", path, rec.Code)
		}
	}

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/me"},
		{http.MethodGet, "/api/v1/services"},
		{http.MethodGet, "/api/v1/admin/security"},
		{http.MethodPost, "/api/v1/admin/updates/refresh"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		assertErrorJSON(t, rec, http.StatusUnauthorized, "unauthorized")
	}

	for _, path := range []string{"/api/v1/me", "/api/v1/services"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(config.DefaultAuthHeaderUser, "bob")
		req.Header.Set(config.DefaultAuthHeaderGroups, "media-users")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("bob GET %s = %d, want 200", path, rec.Code)
		}
	}
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/admin/security"},
		{http.MethodPost, "/api/v1/admin/updates/refresh"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set(config.DefaultAuthHeaderUser, "bob")
		req.Header.Set(config.DefaultAuthHeaderGroups, "media-users")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		assertErrorJSON(t, rec, http.StatusForbidden, "forbidden")
	}

	for _, hdr := range []struct {
		user   string
		groups string
	}{
		{user: "alice", groups: "admins|artcraft"},
		{user: "designated-admin", groups: "media-users"},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/updates/refresh", nil)
		req.Header.Set(config.DefaultAuthHeaderUser, hdr.user)
		req.Header.Set(config.DefaultAuthHeaderGroups, hdr.groups)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("admin %q POST refresh = %d, want 200", hdr.user, rec.Code)
		}
	}

	// Nil authenticator fails closed with 401.
	nilAuthMW := RequireAuth(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not be reached with nil authenticator")
	}))
	recNilAuth := httptest.NewRecorder()
	nilAuthMW.ServeHTTP(recNilAuth, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
	assertErrorJSON(t, recNilAuth, http.StatusUnauthorized, "unauthorized")

	// RequireAdmin without prior RequireAuth fails closed with 401.
	directAdmin := RequireAdmin()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not be reached without identity")
	}))
	recNoCtx := httptest.NewRecorder()
	directAdmin.ServeHTTP(recNoCtx, httptest.NewRequest(http.MethodGet, "/api/v1/admin/security", nil))
	assertErrorJSON(t, recNoCtx, http.StatusUnauthorized, "unauthorized")

	// OpenAPISecurityMiddleware without chi RouteContext fails closed with 401.
	recNoChi := httptest.NewRecorder()
	mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not be reached without chi route context and auth")
	})).ServeHTTP(recNoChi, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	assertErrorJSON(t, recNoChi, http.StatusUnauthorized, "unauthorized")
}

func TestComputeCanViewTelemetryAndRequireTelemetry(t *testing.T) {
	if !ComputeCanViewTelemetry(true, nil, nil) {
		t.Error("admins must always have telemetry access")
	}
	if ComputeCanViewTelemetry(false, []string{"media-users"}, nil) {
		t.Error("non-admin must not have telemetry access when telemetry groups are empty")
	}
	if !ComputeCanViewTelemetry(false, []string{"media-users", "ops"}, []string{"ops", "monitoring"}) {
		t.Error("user in configured telemetry group must have telemetry access")
	}
	if !ComputeCanViewTelemetry(false, []string{"anyone"}, []string{"*"}) {
		t.Error("wildcard '*' must grant telemetry access to authenticated users")
	}

	reqNoCtx := httptest.NewRequest(http.MethodGet, "/api/v1/telemetry", nil)
	recNoCtx := httptest.NewRecorder()
	RequireTelemetry()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("should not reach handler without identity")
	})).ServeHTTP(recNoCtx, reqNoCtx)
	if recNoCtx.Code != http.StatusUnauthorized {
		t.Fatalf("RequireTelemetry without identity = %d, want 401", recNoCtx.Code)
	}

	reqDenied := httptest.NewRequest(http.MethodGet, "/api/v1/telemetry", nil)
	reqDenied = reqDenied.WithContext(ContextWithIdentity(reqDenied.Context(), Identity{Username: "bob", IsAdmin: false, CanViewTelemetry: false}))
	recDenied := httptest.NewRecorder()
	RequireTelemetry()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("should not reach handler without telemetry privilege")
	})).ServeHTTP(recDenied, reqDenied)
	if recDenied.Code != http.StatusForbidden {
		t.Fatalf("RequireTelemetry without privilege = %d, want 403", recDenied.Code)
	}

	reqAllowed := httptest.NewRequest(http.MethodGet, "/api/v1/telemetry", nil)
	reqAllowed = reqAllowed.WithContext(ContextWithIdentity(reqAllowed.Context(), Identity{Username: "carol", IsAdmin: false, CanViewTelemetry: true}))
	recAllowed := httptest.NewRecorder()
	RequireTelemetry()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(recAllowed, reqAllowed)
	if recAllowed.Code != http.StatusOK {
		t.Fatalf("RequireTelemetry with privilege = %d, want 200", recAllowed.Code)
	}
}
