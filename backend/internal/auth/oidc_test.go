package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/config"
	"github.com/go-chi/chi/v5"
)

type mockOIDCIdP struct {
	t   *testing.T
	srv *httptest.Server

	mu            sync.Mutex
	alg           string
	kid           string
	rsaKey        *rsa.PrivateKey
	ecKey         *ecdsa.PrivateKey
	edPriv        ed25519.PrivateKey
	edPub         ed25519.PublicKey
	jwks          []jwkKey
	idClaims      map[string]any
	userInfo      map[string]any
	userInfoErr   bool
	expectedCode  string
	lastChallenge string
	lastVerifier  string
	jwksHits      atomic.Int32
}

func newMockOIDCIdP(t *testing.T) *mockOIDCIdP {
	t.Helper()
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ec key: %v", err)
	}
	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ed25519 key: %v", err)
	}

	idp := &mockOIDCIdP{
		t:            t,
		alg:          "RS256",
		kid:          "rsa-1",
		rsaKey:       rsaKey,
		ecKey:        ecKey,
		edPriv:       edPriv,
		edPub:        edPub,
		expectedCode: "auth-code-123",
	}
	idp.jwks = []jwkKey{idp.rsaJWK("rsa-1"), idp.ecJWK("ec-1"), idp.edJWK("ed-1")}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(oidcDiscoveryDocument{
			Issuer:                idp.srv.URL,
			AuthorizationEndpoint: idp.srv.URL + "/authorize",
			TokenEndpoint:         idp.srv.URL + "/token",
			UserInfoEndpoint:      idp.srv.URL + "/userinfo",
			JWKSURI:               idp.srv.URL + "/jwks",
			EndSessionEndpoint:    idp.srv.URL + "/end-session",
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		idp.jwksHits.Add(1)
		idp.mu.Lock()
		keys := append([]jwkKey(nil), idp.jwks...)
		idp.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwksDocument{Keys: keys})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Form.Get("code") != idp.expectedCode {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		verifier := r.Form.Get("code_verifier")
		idp.mu.Lock()
		idp.lastVerifier = verifier
		challenge := idp.lastChallenge
		claims := make(map[string]any, len(idp.idClaims))
		for k, v := range idp.idClaims {
			claims[k] = v
		}
		alg := idp.alg
		kid := idp.kid
		idp.mu.Unlock()

		if challenge != "" {
			sum := sha256.Sum256([]byte(verifier))
			gotChallenge := base64.RawURLEncoding.EncodeToString(sum[:])
			if gotChallenge != challenge {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}

		tokenStr := idp.signJWT(alg, kid, claims)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(oidcTokenResponse{ // #nosec G117 -- mock OIDC IdP token response in unit test
			AccessToken: "mock-access-token",
			TokenType:   "Bearer",
			IDToken:     tokenStr,
			ExpiresIn:   3600,
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer mock-access-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		idp.mu.Lock()
		fail := idp.userInfoErr
		ui := idp.userInfo
		idp.mu.Unlock()
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ui)
	})

	idp.srv = httptest.NewServer(mux)
	t.Cleanup(idp.srv.Close)
	return idp
}

func (m *mockOIDCIdP) rsaJWK(kid string) jwkKey {
	return jwkKey{
		Kty: "RSA",
		Use: "sig",
		Kid: kid,
		N:   base64.RawURLEncoding.EncodeToString(m.rsaKey.N.Bytes()),
		E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(m.rsaKey.E)).Bytes()),
	}
}

func (m *mockOIDCIdP) ecJWK(kid string) jwkKey {
	xBytes := make([]byte, 32)
	yBytes := make([]byte, 32)
	m.ecKey.X.FillBytes(xBytes)
	m.ecKey.Y.FillBytes(yBytes)
	return jwkKey{
		Kty: "EC",
		Use: "sig",
		Kid: kid,
		Crv: "P-256",
		X:   base64.RawURLEncoding.EncodeToString(xBytes),
		Y:   base64.RawURLEncoding.EncodeToString(yBytes),
	}
}

func (m *mockOIDCIdP) edJWK(kid string) jwkKey {
	return jwkKey{
		Kty: "OKP",
		Use: "sig",
		Kid: kid,
		Crv: "Ed25519",
		X:   base64.RawURLEncoding.EncodeToString(m.edPub),
	}
}

func (m *mockOIDCIdP) signJWT(alg, kid string, claims map[string]any) string {
	m.t.Helper()
	hdrJSON, _ := json.Marshal(map[string]string{"alg": alg, "typ": "JWT", "kid": kid})
	payJSON, _ := json.Marshal(claims)
	input := base64.RawURLEncoding.EncodeToString(hdrJSON) + "." + base64.RawURLEncoding.EncodeToString(payJSON)

	var sig []byte
	var err error
	switch alg {
	case "RS256":
		sum := sha256.Sum256([]byte(input))
		sig, err = rsa.SignPKCS1v15(rand.Reader, m.rsaKey, crypto.SHA256, sum[:])
	case "PS256":
		sum := sha256.Sum256([]byte(input))
		sig, err = rsa.SignPSS(rand.Reader, m.rsaKey, crypto.SHA256, sum[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	case "ES256":
		sum := sha256.Sum256([]byte(input))
		rInt, sInt, signErr := ecdsa.Sign(rand.Reader, m.ecKey, sum[:])
		err = signErr
		if err == nil {
			sig = make([]byte, 64)
			rInt.FillBytes(sig[:32])
			sInt.FillBytes(sig[32:])
		}
	case "EdDSA":
		sig = ed25519.Sign(m.edPriv, []byte(input))
	case "none":
		sig = nil
	default:
		m.t.Fatalf("unsupported test alg %s", alg)
	}
	if err != nil {
		m.t.Fatalf("sign jwt (%s): %v", alg, err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func readAuthFixtureMap(t *testing.T, name string) map[string]any {
	t.Helper()
	fsys := os.DirFS(filepath.Join("..", "..", "..", "fixtures", "auth"))
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal fixture %s: %v", name, err)
	}
	return m
}

func TestOIDCFullFlowAllAlgorithmsAndFixtures(t *testing.T) {
	idp := newMockOIDCIdP(t)
	aliceFixture := readAuthFixtureMap(t, "userinfo-alice.json")
	bobFixture := readAuthFixtureMap(t, "userinfo-bob.json")

	now := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	for _, tc := range []struct {
		name string
		alg  string
		kid  string
	}{
		{"RS256", "RS256", "rsa-1"},
		{"PS256", "PS256", "rsa-1"},
		{"ES256", "ES256", "ec-1"},
		{"EdDSA", "EdDSA", "ed-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oidcAuth, err := NewOIDCAuthenticator(config.Config{ // #nosec G101 -- unit test fixture secrets
				AuthMode:                  config.AuthModeOIDC,
				OIDCIssuerURL:             idp.srv.URL,
				OIDCClientID:              "clocktower-app",
				OIDCClientSecret:          "client-secret-xyz",
				OIDCRedirectURL:           "http://localhost:3000/auth/callback",
				OIDCSessionSecret:         "stable-session-secret",
				OIDCSessionTTL:            2 * time.Hour,
				OIDCPostLogoutRedirectURL: "http://localhost:3000/",
				AdminGroup:                "admins",
			}, WithClock(clock), WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
			if err != nil {
				t.Fatalf("NewOIDCAuthenticator: %v", err)
			}

			r := chi.NewRouter()
			oidcAuth.RegisterRoutes(r)

			// 1. Login redirects to IdP authorize endpoint with PKCE + state + nonce.
			recLogin := httptest.NewRecorder()
			r.ServeHTTP(recLogin, httptest.NewRequest(http.MethodGet, "/auth/login?return_to=/settings", nil))
			if recLogin.Code != http.StatusFound {
				t.Fatalf("GET /auth/login = %d, want 302", recLogin.Code)
			}
			loc, err := url.Parse(recLogin.Header().Get("Location"))
			if err != nil {
				t.Fatalf("parse redirect Location: %v", err)
			}
			q := loc.Query()
			state := q.Get("state")
			nonce := q.Get("nonce")
			challenge := q.Get("code_challenge")
			if q.Get("code_challenge_method") != "S256" || state == "" || nonce == "" || challenge == "" {
				t.Fatalf("missing PKCE/state/nonce params: %v", q)
			}
			txCookies := recLogin.Result().Cookies()
			if len(txCookies) == 0 || !txCookies[0].HttpOnly {
				t.Fatalf("expected HttpOnly transaction cookie, got %+v", txCookies)
			}

			// Configure IdP ID token (minimal) + UserInfo (alice fixture enriches picture/groups).
			idp.mu.Lock()
			idp.alg = tc.alg
			idp.kid = tc.kid
			idp.lastChallenge = challenge
			idp.idClaims = map[string]any{
				"iss":                idp.srv.URL,
				"sub":                aliceFixture["sub"],
				"aud":                "clocktower-app",
				"exp":                float64(now.Add(10 * time.Minute).Unix()),
				"nonce":              nonce,
				"preferred_username": "alice",
			}
			idp.userInfo = aliceFixture
			idp.userInfoErr = false
			idp.mu.Unlock()

			// 2. Callback validates state, exchanges PKCE code, verifies JWS, merges UserInfo, sets session cookie.
			cbReq := httptest.NewRequest(http.MethodGet, "/auth/callback?code=auth-code-123&state="+url.QueryEscape(state), nil)
			for _, c := range txCookies {
				cbReq.AddCookie(c)
			}
			recCB := httptest.NewRecorder()
			r.ServeHTTP(recCB, cbReq)
			if recCB.Code != http.StatusFound {
				t.Fatalf("GET /auth/callback = %d, want 302 (body=%s)", recCB.Code, recCB.Body.String())
			}
			if got := recCB.Header().Get("Location"); got != "/settings" {
				t.Errorf("callback Location = %q, want /settings", got)
			}

			var sessionCookie *http.Cookie
			for _, c := range recCB.Result().Cookies() {
				if c.Name == config.DefaultOIDCCookieName && c.Value != "" {
					sessionCookie = c
				}
			}
			if sessionCookie == nil || !sessionCookie.HttpOnly {
				t.Fatalf("expected HttpOnly session cookie, got %+v", recCB.Result().Cookies())
			}

			// 3. Authenticate succeeds with canonical Identity populated from ID token + UserInfo.
			apiReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
			apiReq.AddCookie(sessionCookie)
			id, err := oidcAuth.Authenticate(context.Background(), apiReq)
			if err != nil {
				t.Fatalf("Authenticate failed: %v", err)
			}
			if id.Username != "alice" || id.DisplayName != "Alice Admin" || id.Email != "alice@example.test" ||
				id.AvatarURL != "https://idp.home.example.test/avatars/alice-fixture.png" || !id.IsAdmin {
				t.Errorf("unexpected authenticated identity: %+v", id)
			}
			if !slices.Equal(id.Groups, []string{"admins", "artcraft"}) {
				t.Errorf("Groups = %v, want [admins artcraft]", id.Groups)
			}

			// 4. Logout clears session cookie and redirects to IdP end_session_endpoint.
			recLogout := httptest.NewRecorder()
			logoutReq := httptest.NewRequest(http.MethodGet, "/auth/logout", nil)
			logoutReq.AddCookie(sessionCookie)
			r.ServeHTTP(recLogout, logoutReq)
			if recLogout.Code != http.StatusFound {
				t.Fatalf("GET /auth/logout = %d, want 302", recLogout.Code)
			}
			logoutLoc := recLogout.Header().Get("Location")
			if !strings.HasPrefix(logoutLoc, idp.srv.URL+"/end-session?") || !strings.Contains(logoutLoc, "client_id=clocktower-app") {
				t.Errorf("unexpected logout redirect: %q", logoutLoc)
			}
		})
	}

	// Verify bob fixture (null picture) and nested dot-path groups (e.g. Keycloak realm_access.roles) + UserInfo failure degradation.
	t.Run("nested claims and userinfo failure graceful degradation", func(t *testing.T) {
		oidcAuth, err := NewOIDCAuthenticator(config.Config{ // #nosec G101 -- unit test fixture secret
			AuthMode:          config.AuthModeOIDC,
			OIDCIssuerURL:     idp.srv.URL,
			OIDCClientID:      "clocktower-app",
			OIDCRedirectURL:   "http://localhost:3000/auth/callback",
			OIDCClaimGroups:   "realm_access.roles",
			AdminGroup:        "admins",
			OIDCSessionSecret: "nested-test-secret",
		}, WithClock(clock), WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
		if err != nil {
			t.Fatal(err)
		}

		r := chi.NewRouter()
		oidcAuth.RegisterRoutes(r)

		recLogin := httptest.NewRecorder()
		r.ServeHTTP(recLogin, httptest.NewRequest(http.MethodGet, "/auth/login?return_to=//evil.example.com", nil))
		loc, _ := url.Parse(recLogin.Header().Get("Location"))
		q := loc.Query()

		idp.mu.Lock()
		idp.alg = "RS256"
		idp.kid = "rsa-1"
		idp.lastChallenge = q.Get("code_challenge")
		idp.idClaims = map[string]any{
			"iss":                idp.srv.URL,
			"sub":                bobFixture["sub"],
			"aud":                []any{"clocktower-app", "other-aud"},
			"azp":                "clocktower-app",
			"exp":                float64(now.Add(10 * time.Minute).Unix()),
			"nonce":              q.Get("nonce"),
			"preferred_username": "bob",
			"name":               "Bob Member",
			"email":              "bob@example.test",
			"realm_access": map[string]any{
				"roles": []any{"media-users", "media-users"},
			},
		}
		idp.userInfoErr = true // UserInfo fails, must gracefully keep ID token claims
		idp.mu.Unlock()

		cbReq := httptest.NewRequest(http.MethodGet, "/auth/callback?code=auth-code-123&state="+url.QueryEscape(q.Get("state")), nil)
		for _, c := range recLogin.Result().Cookies() {
			cbReq.AddCookie(c)
		}
		recCB := httptest.NewRecorder()
		r.ServeHTTP(recCB, cbReq)
		if recCB.Code != http.StatusFound {
			t.Fatalf("callback failed on userinfo 500: %d %s", recCB.Code, recCB.Body.String())
		}
		// Open redirect "//evil.example.com" must be sanitized to "/".
		if got := recCB.Header().Get("Location"); got != "/" {
			t.Errorf("open redirect not sanitized: Location = %q, want /", got)
		}

		var sessCookie *http.Cookie
		for _, c := range recCB.Result().Cookies() {
			if c.Name == config.DefaultOIDCCookieName && c.Value != "" {
				sessCookie = c
			}
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		req.AddCookie(sessCookie)
		id, err := oidcAuth.Authenticate(context.Background(), req)
		if err != nil {
			t.Fatalf("Authenticate failed: %v", err)
		}
		if id.Username != "bob" || id.AvatarURL != "" || id.IsAdmin || !slices.Equal(id.Groups, []string{"media-users"}) {
			t.Errorf("unexpected bob identity: %+v", id)
		}
	})
}

func TestOIDCSecurityNegativePathsAndKeyRotation(t *testing.T) {
	idp := newMockOIDCIdP(t)
	var mu sync.Mutex
	now := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	oidcAuth, err := NewOIDCAuthenticator(config.Config{ // #nosec G101 -- unit test fixture secret
		AuthMode:          config.AuthModeOIDC,
		OIDCIssuerURL:     idp.srv.URL,
		OIDCClientID:      "clocktower-app",
		OIDCRedirectURL:   "https://home.example.test/auth/callback",
		OIDCSessionSecret: "negative-test-secret",
		OIDCSessionTTL:    10 * time.Minute,
	}, WithClock(clock), WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	if err != nil {
		t.Fatal(err)
	}

	if !oidcAuth.cookieSecure {
		t.Errorf("expected cookieSecure=true for https redirect URL in auto mode")
	}

	r := chi.NewRouter()
	oidcAuth.RegisterRoutes(r)

	// 1. Missing, tampered, and expired session cookies fail closed.
	if _, err := oidcAuth.Authenticate(context.Background(), httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)); err == nil {
		t.Fatal("expected error without cookie")
	}
	tamperedReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	tamperedReq.AddCookie(&http.Cookie{Name: config.DefaultOIDCCookieName, Value: "not-valid-ciphertext"}) // #nosec G124 -- simulated inbound request cookie in unit test
	if _, err := oidcAuth.Authenticate(context.Background(), tamperedReq); err == nil {
		t.Fatal("expected error for tampered cookie")
	}

	expiredToken, err := oidcAuth.sealJSON(oidcSession{
		Username:  "alice",
		ExpiresAt: clock().Add(-1 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	expiredReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	expiredReq.AddCookie(&http.Cookie{Name: config.DefaultOIDCCookieName, Value: expiredToken}) // #nosec G124 -- simulated inbound request cookie in unit test
	if _, err := oidcAuth.Authenticate(context.Background(), expiredReq); err == nil {
		t.Fatal("expected error for expired session cookie")
	}

	// 2. Callback error param, missing code/state, mismatched state fail closed.
	recErr := httptest.NewRecorder()
	r.ServeHTTP(recErr, httptest.NewRequest(http.MethodGet, "/auth/callback?error=access_denied", nil))
	if recErr.Code != http.StatusUnauthorized {
		t.Errorf("callback error param = %d, want 401", recErr.Code)
	}

	recMissing := httptest.NewRecorder()
	r.ServeHTTP(recMissing, httptest.NewRequest(http.MethodGet, "/auth/callback", nil))
	if recMissing.Code != http.StatusBadRequest {
		t.Errorf("callback missing code/state = %d, want 400", recMissing.Code)
	}

	recBadState := httptest.NewRecorder()
	r.ServeHTTP(recBadState, httptest.NewRequest(http.MethodGet, "/auth/callback?code=auth-code-123&state=wrong", nil))
	if recBadState.Code != http.StatusUnauthorized {
		t.Errorf("callback missing tx cookie = %d, want 401", recBadState.Code)
	}

	// 3. Reject alg=none, wrong nonce, wrong aud, expired exp.
	doc, err := oidcAuth.getDiscovery(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	validClaims := func() map[string]any {
		return map[string]any{
			"iss":   idp.srv.URL,
			"sub":   "u1",
			"aud":   "clocktower-app",
			"exp":   float64(clock().Add(5 * time.Minute).Unix()),
			"nonce": "expected-nonce",
		}
	}

	noneJWT := idp.signJWT("none", "rsa-1", validClaims())
	if _, err := oidcAuth.verifyIDToken(context.Background(), doc, noneJWT, "expected-nonce"); err == nil {
		t.Error("expected alg=none to be rejected")
	}

	badNonceClaims := validClaims()
	badNonceClaims["nonce"] = "wrong-nonce"
	if _, err := oidcAuth.verifyIDToken(context.Background(), doc, idp.signJWT("RS256", "rsa-1", badNonceClaims), "expected-nonce"); err == nil {
		t.Error("expected wrong nonce to be rejected")
	}

	badAudClaims := validClaims()
	badAudClaims["aud"] = "different-client"
	if _, err := oidcAuth.verifyIDToken(context.Background(), doc, idp.signJWT("RS256", "rsa-1", badAudClaims), "expected-nonce"); err == nil {
		t.Error("expected wrong aud to be rejected")
	}

	expiredClaims := validClaims()
	expiredClaims["exp"] = float64(clock().Add(-5 * time.Minute).Unix())
	if _, err := oidcAuth.verifyIDToken(context.Background(), doc, idp.signJWT("RS256", "rsa-1", expiredClaims), "expected-nonce"); err == nil {
		t.Error("expected expired exp to be rejected")
	}

	// 4. Key rotation triggers JWKS refresh after cooldown.
	if _, err := oidcAuth.verifyIDToken(context.Background(), doc, idp.signJWT("RS256", "rsa-1", validClaims()), "expected-nonce"); err != nil {
		t.Fatalf("initial valid token failed: %v", err)
	}
	newRSA, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	idp.mu.Lock()
	idp.rsaKey = newRSA
	idp.jwks = []jwkKey{idp.rsaJWK("rsa-rotated-2")}
	idp.mu.Unlock()

	advance(time.Minute)
	if _, err := oidcAuth.verifyIDToken(context.Background(), doc, idp.signJWT("RS256", "rsa-rotated-2", validClaims()), "expected-nonce"); err != nil {
		t.Fatalf("rotated key token failed to refresh JWKS: %v", err)
	}
	if idp.jwksHits.Load() < 2 {
		t.Errorf("expected JWKS to be fetched at least twice after key rotation, got %d", idp.jwksHits.Load())
	}

	// 5. Ephemeral key constructor, LoginURL/SignOutURL/ProfileURL, delimited string groups & return_to sanitization.
	ephemeralAuth, err := NewOIDCAuthenticator(config.Config{ // #nosec G101 -- unit test fixture config
		AuthMode:          config.AuthModeOIDC,
		OIDCIssuerURL:     idp.srv.URL,
		OIDCClientID:      "cid",
		OIDCRedirectURL:   "http://localhost:3000/auth/callback",
		OIDCCookieSecure:  "false",
		AuthProfileURL:    "https://idp.example.test/profile",
		OIDCClaimGroups:   "roles",
	}, WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	if err != nil {
		t.Fatalf("ephemeral NewOIDCAuthenticator: %v", err)
	}
	if ephemeralAuth.LoginURL() != "/auth/login" || ephemeralAuth.SignOutURL() != "/auth/logout" || ephemeralAuth.ProfileURL() != "https://idp.example.test/profile" {
		t.Errorf("unexpected OIDC metadata URLs: login=%q signout=%q profile=%q", ephemeralAuth.LoginURL(), ephemeralAuth.SignOutURL(), ephemeralAuth.ProfileURL())
	}
	if got := claimGroups(map[string]any{"roles": "admins,ops|admins"}, "roles", "|,"); !slices.Equal(got, []string{"admins", "ops"}) {
		t.Errorf("delimited claimGroups = %v, want [admins ops]", got)
	}
	for _, tc := range []struct{ in, want string }{
		{"", "/"},
		{"/dashboard?tab=1", "/dashboard?tab=1"},
		{"//evil.test", "/"},
		{"https://evil.test", "/"},
		{"/\\evil", "/"},
		{"/bad\r\nheader", "/"},
	} {
		if got := sanitizeReturnTo(tc.in); got != tc.want {
			t.Errorf("sanitizeReturnTo(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
