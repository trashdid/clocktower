package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/auth"
	"github.com/clocktower/clocktower/internal/config"
	"github.com/go-chi/chi/v5"
)

func fixturesRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Clean(filepath.Join("..", "..", "..", "fixtures"))
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("fixtures directory not found at %s: %v", root, err)
	}
	return root
}

func newTestMockServer(t *testing.T, mutate func(*Options)) (*httptest.Server, *time.Time) {
	t.Helper()
	fix := fixturesRoot(t)
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	opts := Options{
		AuthDir:              filepath.Join(fix, "auth"),
		DockerContainersFile: filepath.Join(fix, "docker", "containers.json"),
		WeatherFile:          filepath.Join(fix, "weather", "openmeteo-forecast.json"),
		ClientID:             "clocktower-oidc",
		Now:                  func() time.Time { return now },
	}
	if mutate != nil {
		mutate(&opts)
	}
	handler, err := NewHandler(opts)
	if err != nil {
		t.Fatalf("NewHandler failed: %v", err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv, &now
}

func pkcePair(verifier string) (string, string) {
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func noRedirectClient(t *testing.T) *http.Client {
	t.Helper()
	return &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func TestHealthzAndDiscoveryAndJWKS(t *testing.T) {
	srv, _ := newTestMockServer(t, nil)

	// /healthz
	resp, err := srv.Client().Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", resp.StatusCode)
	}
	var health map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatalf("decode /healthz: %v", err)
	}
	if health["status"] != "ok" {
		t.Fatalf("unexpected health status: %v", health)
	}

	// /.well-known/openid-configuration (derived from r.Host)
	discResp, err := srv.Client().Get(srv.URL + "/.well-known/openid-configuration")
	if err != nil {
		t.Fatalf("GET discovery: %v", err)
	}
	defer func() { _ = discResp.Body.Close() }()
	if discResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on discovery, got %d", discResp.StatusCode)
	}
	var doc struct {
		Issuer                string `json:"issuer"`
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		TokenEndpoint         string `json:"token_endpoint"`
		UserInfoEndpoint      string `json:"userinfo_endpoint"`
		JWKSURI               string `json:"jwks_uri"`
		EndSessionEndpoint    string `json:"end_session_endpoint"`
	}
	if err := json.NewDecoder(discResp.Body).Decode(&doc); err != nil {
		t.Fatalf("decode discovery: %v", err)
	}
	if doc.Issuer != srv.URL {
		t.Fatalf("expected issuer %q, got %q", srv.URL, doc.Issuer)
	}
	if doc.AuthorizationEndpoint != srv.URL+"/authorize" ||
		doc.TokenEndpoint != srv.URL+"/token" ||
		doc.UserInfoEndpoint != srv.URL+"/userinfo" ||
		doc.JWKSURI != srv.URL+"/jwks" ||
		doc.EndSessionEndpoint != srv.URL+"/end-session" {
		t.Fatalf("unexpected discovery endpoints: %+v", doc)
	}

	// /jwks
	jwksResp, err := srv.Client().Get(doc.JWKSURI)
	if err != nil {
		t.Fatalf("GET /jwks: %v", err)
	}
	defer func() { _ = jwksResp.Body.Close() }()
	if jwksResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /jwks, got %d", jwksResp.StatusCode)
	}
	var jwks struct {
		Keys []struct {
			Kty string `json:"kty"`
			Use string `json:"use"`
			Kid string `json:"kid"`
			Alg string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(jwksResp.Body).Decode(&jwks); err != nil {
		t.Fatalf("decode /jwks: %v", err)
	}
	if len(jwks.Keys) != 1 || jwks.Keys[0].Kty != "RSA" || jwks.Keys[0].Alg != "RS256" || jwks.Keys[0].Kid == "" || jwks.Keys[0].N == "" || jwks.Keys[0].E == "" {
		t.Fatalf("unexpected JWKS payload: %+v", jwks)
	}
}

func TestIssuerResolutionFallbackAndOverride(t *testing.T) {
	// Configured IssuerURL overrides request Host
	h1, err := NewHandler(Options{IssuerURL: "https://idp.example.test/"})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	req1 := httptest.NewRequest(http.MethodGet, "/.well-known/openid-configuration", nil)
	req1.Host = "ignored.local:18080"
	rec1 := httptest.NewRecorder()
	h1.ServeHTTP(rec1, req1)
	var doc1 map[string]any
	if err := json.Unmarshal(rec1.Body.Bytes(), &doc1); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if doc1["issuer"] != "https://idp.example.test" {
		t.Fatalf("expected overridden issuer, got %v", doc1["issuer"])
	}

	// Empty IssuerURL and empty r.Host falls back to listener addr
	h2, err := NewHandler(Options{Addr: ":19090"})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	req2 := httptest.NewRequest(http.MethodGet, "/.well-known/openid-configuration", nil)
	req2.Host = ""
	rec2 := httptest.NewRecorder()
	h2.ServeHTTP(rec2, req2)
	var doc2 map[string]any
	if err := json.Unmarshal(rec2.Body.Bytes(), &doc2); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if doc2["issuer"] != "http://127.0.0.1:19090" {
		t.Fatalf("expected listener fallback issuer, got %v", doc2["issuer"])
	}
}

func TestOIDCFlowAuthorizeTokenUserInfoAndPKCE(t *testing.T) {
	srv, now := newTestMockServer(t, nil)
	client := noRedirectClient(t)

	for _, tc := range []struct {
		queryUser    string
		expectedUser string
		expectedSub  string
	}{
		{queryUser: "", expectedUser: "alice", expectedSub: "00000000-0000-0000-0000-000000000001"},
		{queryUser: "bob", expectedUser: "bob", expectedSub: "00000000-0000-0000-0000-000000000002"},
	} {
		verifier, challenge := pkcePair("test-verifier-" + tc.expectedUser + "-0123456789abcdef")
		authURL, _ := url.Parse(srv.URL + "/authorize")
		q := authURL.Query()
		q.Set("response_type", "code")
		q.Set("client_id", "clocktower-oidc")
		q.Set("redirect_uri", "http://127.0.0.1:8080/auth/callback")
		q.Set("state", "state-123")
		q.Set("nonce", "nonce-456")
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", "S256")
		if tc.queryUser != "" {
			q.Set("user", tc.queryUser)
		}
		authURL.RawQuery = q.Encode()

		authResp, err := client.Get(authURL.String())
		if err != nil {
			t.Fatalf("GET /authorize (%s): %v", tc.expectedUser, err)
		}
		_ = authResp.Body.Close()
		if authResp.StatusCode != http.StatusFound {
			t.Fatalf("expected 302 from /authorize, got %d", authResp.StatusCode)
		}
		loc, err := url.Parse(authResp.Header.Get("Location"))
		if err != nil {
			t.Fatalf("parse Location: %v", err)
		}
		if loc.Query().Get("state") != "state-123" {
			t.Fatalf("expected state=state-123, got %q", loc.Query().Get("state"))
		}
		code := loc.Query().Get("code")
		if code == "" {
			t.Fatal("missing authorization code in redirect")
		}

		// Exchange code
		form := url.Values{
			"grant_type":    {"authorization_code"},
			"code":          {code},
			"redirect_uri":  {"http://127.0.0.1:8080/auth/callback"},
			"client_id":     {"clocktower-oidc"},
			"code_verifier": {verifier},
		}
		tokResp, err := client.PostForm(srv.URL+"/token", form)
		if err != nil {
			t.Fatalf("POST /token: %v", err)
		}
		defer func() { _ = tokResp.Body.Close() }()
		if tokResp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(tokResp.Body)
			t.Fatalf("expected 200 on /token, got %d: %s", tokResp.StatusCode, string(body))
		}
		var tok struct {
			AccessToken string `json:"access_token"`
			TokenType   string `json:"token_type"`
			ExpiresIn   int64  `json:"expires_in"`
			IDToken     string `json:"id_token"`
		}
		if err := json.NewDecoder(tokResp.Body).Decode(&tok); err != nil {
			t.Fatalf("decode /token: %v", err)
		}
		if tok.TokenType != "Bearer" || tok.AccessToken == "" || tok.IDToken == "" {
			t.Fatalf("unexpected token response: %+v", tok)
		}

		// Verify id_token RS256 signature against /jwks
		verifyJWTWithServerJWKS(t, srv, tok.IDToken, srv.URL, "clocktower-oidc", "nonce-456", tc.expectedUser, tc.expectedSub)

		// Single-use code replay must fail with 400 invalid_grant
		replayResp, err := client.PostForm(srv.URL+"/token", form)
		if err != nil {
			t.Fatalf("replay POST /token: %v", err)
		}
		func() {
			defer func() { _ = replayResp.Body.Close() }()
			assertOAuthError(t, replayResp, http.StatusBadRequest, "invalid_grant")
		}()

		// /userinfo with Bearer token
		uiReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/userinfo", nil)
		uiReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		uiResp, err := client.Do(uiReq)
		if err != nil {
			t.Fatalf("GET /userinfo: %v", err)
		}
		defer func() { _ = uiResp.Body.Close() }()
		if uiResp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 on /userinfo, got %d", uiResp.StatusCode)
		}
		var ui map[string]any
		if err := json.NewDecoder(uiResp.Body).Decode(&ui); err != nil {
			t.Fatalf("decode /userinfo: %v", err)
		}
		if ui["preferred_username"] != tc.expectedUser {
			t.Fatalf("expected userinfo preferred_username=%s, got %v", tc.expectedUser, ui["preferred_username"])
		}
	}

	// PKCE mismatch and expired code checks
	_, challenge := pkcePair("correct-verifier-0123456789abcdef")
	authResp, err := client.Get(srv.URL + "/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=" + url.QueryEscape("http://127.0.0.1:8080/auth/callback") + "&code_challenge=" + url.QueryEscape(challenge) + "&code_challenge_method=S256")
	if err != nil {
		t.Fatalf("GET /authorize: %v", err)
	}
	_ = authResp.Body.Close()
	loc, _ := url.Parse(authResp.Header.Get("Location"))
	code := loc.Query().Get("code")

	badPKCEResp, err := client.PostForm(srv.URL+"/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {"http://127.0.0.1:8080/auth/callback"},
		"client_id":     {"clocktower-oidc"},
		"code_verifier": {"wrong-verifier"},
	})
	if err != nil {
		t.Fatalf("POST /token bad PKCE: %v", err)
	}
	defer func() { _ = badPKCEResp.Body.Close() }()
	assertOAuthError(t, badPKCEResp, http.StatusBadRequest, "invalid_grant")

	// Expired code
	authResp2, err := client.Get(srv.URL + "/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=" + url.QueryEscape("http://127.0.0.1:8080/auth/callback") + "&code_challenge=" + url.QueryEscape(challenge) + "&code_challenge_method=S256")
	if err != nil {
		t.Fatalf("GET /authorize 2: %v", err)
	}
	_ = authResp2.Body.Close()
	loc2, _ := url.Parse(authResp2.Header.Get("Location"))
	*now = now.Add(10 * time.Minute)
	expResp, err := client.PostForm(srv.URL+"/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {loc2.Query().Get("code")},
		"redirect_uri":  {"http://127.0.0.1:8080/auth/callback"},
		"client_id":     {"clocktower-oidc"},
		"code_verifier": {"correct-verifier-0123456789abcdef"},
	})
	if err != nil {
		t.Fatalf("POST /token expired: %v", err)
	}
	defer func() { _ = expResp.Body.Close() }()
	assertOAuthError(t, expResp, http.StatusBadRequest, "invalid_grant")
}

func TestAuthorizePromptSelectAndValidation(t *testing.T) {
	srv, _ := newTestMockServer(t, func(o *Options) {
		o.RedirectURI = "http://127.0.0.1:8080/auth/callback"
	})
	client := noRedirectClient(t)

	// prompt=select renders HTML picker with alice & bob links
	_, challenge := pkcePair("verifier-select-0123456789")
	selectURL := srv.URL + "/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=" +
		url.QueryEscape("http://127.0.0.1:8080/auth/callback") +
		"&code_challenge=" + url.QueryEscape(challenge) +
		"&code_challenge_method=S256&prompt=select&state=abc"
	resp, err := client.Get(selectURL)
	if err != nil {
		t.Fatalf("GET /authorize?prompt=select: %v", err)
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on prompt=select, got %d", resp.StatusCode)
	}
	body := string(bodyBytes)
	if !strings.Contains(body, "user=alice") || !strings.Contains(body, "user=bob") {
		t.Fatalf("expected alice and bob links in picker HTML, got:\n%s", body)
	}

	// Validation error cases on /authorize
	badCases := []string{
		"/authorize?response_type=token&client_id=clocktower-oidc&redirect_uri=http://127.0.0.1:8080/auth/callback&code_challenge=abc&code_challenge_method=S256",
		"/authorize?response_type=code&client_id=wrong&redirect_uri=http://127.0.0.1:8080/auth/callback&code_challenge=abc&code_challenge_method=S256",
		"/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=javascript:alert(1)&code_challenge=abc&code_challenge_method=S256",
		"/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=http://evil.example/cb&code_challenge=abc&code_challenge_method=S256",
		"/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=" + url.QueryEscape("http://127.0.0.1:8080/auth/callback\t") + "&code_challenge=abc&code_challenge_method=S256",
		"/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=" + url.QueryEscape("http://127.0.0.1:8080/auth/callback\x00") + "&code_challenge=abc&code_challenge_method=S256",
		"/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=http://127.0.0.1:8080/auth/callback&code_challenge=abc&code_challenge_method=plain",
		"/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=http://127.0.0.1:8080/auth/callback&code_challenge=abc&code_challenge_method=S256&user=eve",
	}
	for _, path := range badCases {
		r, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		_ = r.Body.Close()
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d", path, r.StatusCode)
		}
	}

	// Control characters in redirect_uri also rejected when allowlist is empty
	openSrv, _ := newTestMockServer(t, nil)
	for _, badRedirect := range []string{
		"http://evil.test/\tfoo",
		"http://evil.test/\x00foo",
		"http://evil.test/\x7ffoo",
		"\thttp://evil.test/cb",
	} {
		u := openSrv.URL + "/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=" +
			url.QueryEscape(badRedirect) + "&code_challenge=abc&code_challenge_method=S256"
		r, err := client.Get(u)
		if err != nil {
			t.Fatalf("GET /authorize (%q): %v", badRedirect, err)
		}
		_ = r.Body.Close()
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for redirect_uri %q, got %d", badRedirect, r.StatusCode)
		}
	}
}

func TestUserInfoAndEndSessionValidation(t *testing.T) {
	srv, _ := newTestMockServer(t, nil)
	client := noRedirectClient(t)

	// /userinfo without token -> 401
	r1, err := client.Get(srv.URL + "/userinfo")
	if err != nil {
		t.Fatalf("GET /userinfo: %v", err)
	}
	_ = r1.Body.Close()
	if r1.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", r1.StatusCode)
	}

	// /userinfo with invalid bearer -> 401
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/userinfo", nil)
	req.Header.Set("Authorization", "Bearer bogus-token")
	r2, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET /userinfo bogus: %v", err)
	}
	_ = r2.Body.Close()
	if r2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on bogus token, got %d", r2.StatusCode)
	}

	// /end-session without post_logout_redirect_uri -> 200 HTML
	r3, err := client.Get(srv.URL + "/end-session")
	if err != nil {
		t.Fatalf("GET /end-session: %v", err)
	}
	_ = r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /end-session, got %d", r3.StatusCode)
	}

	// /end-session valid relative & http URLs -> 302
	for _, target := range []string{"/signed-out", "http://127.0.0.1:8080/"} {
		r, err := client.Get(srv.URL + "/end-session?post_logout_redirect_uri=" + url.QueryEscape(target))
		if err != nil {
			t.Fatalf("GET /end-session (%s): %v", target, err)
		}
		_ = r.Body.Close()
		if r.StatusCode != http.StatusFound || r.Header.Get("Location") != target {
			t.Fatalf("expected 302 to %q, got %d -> %q", target, r.StatusCode, r.Header.Get("Location"))
		}
	}

	// /end-session invalid redirect URIs -> 400
	for _, bad := range []string{
		"//evil.test",
		"javascript:alert(1)",
		"ftp://example.com",
		"noslash",
		"/\t/evil.test",
		"/\x00/evil.test",
		"/\x01/evil.test",
		"/\x7f/evil.test",
		"\t/signed-out",
		"http://evil.test/\tfoo",
		"http://evil.test/\x00foo",
	} {
		r, err := client.Get(srv.URL + "/end-session?post_logout_redirect_uri=" + url.QueryEscape(bad))
		if err != nil {
			t.Fatalf("GET /end-session (%s): %v", bad, err)
		}
		_ = r.Body.Close()
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid post_logout_redirect_uri %q, got %d", bad, r.StatusCode)
		}
	}
}

func TestDockerContainersAndWeatherEndpoints(t *testing.T) {
	srv, _ := newTestMockServer(t, nil)

	// /containers/json?all=true
	dResp, err := srv.Client().Get(srv.URL + "/containers/json?all=true")
	if err != nil {
		t.Fatalf("GET /containers/json: %v", err)
	}
	defer func() { _ = dResp.Body.Close() }()
	if dResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /containers/json, got %d", dResp.StatusCode)
	}
	var containers []map[string]any
	if err := json.NewDecoder(dResp.Body).Decode(&containers); err != nil {
		t.Fatalf("decode containers: %v", err)
	}
	if len(containers) == 0 {
		t.Fatal("expected non-empty containers fixture")
	}

	// /v1/forecast
	wResp, err := srv.Client().Get(srv.URL + "/v1/forecast?latitude=40.7128&longitude=-74.006")
	if err != nil {
		t.Fatalf("GET /v1/forecast: %v", err)
	}
	defer func() { _ = wResp.Body.Close() }()
	if wResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /v1/forecast, got %d", wResp.StatusCode)
	}
	var weather map[string]any
	if err := json.NewDecoder(wResp.Body).Decode(&weather); err != nil {
		t.Fatalf("decode weather: %v", err)
	}
	if weather["current"] == nil {
		t.Fatal("expected current weather object")
	}

	// Unconfigured / missing files return 503
	emptyHandler, err := NewHandler(Options{})
	if err != nil {
		t.Fatalf("NewHandler empty: %v", err)
	}
	emptySrv := httptest.NewServer(emptyHandler)
	t.Cleanup(emptySrv.Close)

	for _, path := range []string{"/containers/json", "/v1/forecast"} {
		r, err := emptySrv.Client().Get(emptySrv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		_ = r.Body.Close()
		if r.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 when unconfigured on %s, got %d", path, r.StatusCode)
		}
	}
}

func mountOIDCRoutes(t *testing.T, rp *auth.OIDCAuthenticator) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	rp.RegisterRoutes(r)
	return r
}

func TestClocktowerOIDCRelyingPartyCompatibility(t *testing.T) {
	srv, now := newTestMockServer(t, nil)

	// #nosec G101 -- test OIDC client config without real credentials
	cfg := config.Config{
		AuthMode:        config.AuthModeOIDC,
		AdminGroup:      config.DefaultAdminGroup,
		OIDCIssuerURL:   srv.URL,
		OIDCClientID:    "clocktower-oidc",
		OIDCRedirectURL: "http://127.0.0.1:8080/auth/callback",
		OIDCSessionTTL:  time.Hour,
		OIDCCookieName:  config.DefaultOIDCCookieName,
		OIDCClaimUser:   config.DefaultOIDCClaimUser,
		OIDCClaimGroups: config.DefaultOIDCClaimGroups,
		OIDCClaimName:   config.DefaultOIDCClaimName,
		OIDCClaimEmail:  config.DefaultOIDCClaimEmail,
		OIDCClaimAvatar: config.DefaultOIDCClaimAvatar,
	}
	rp, err := auth.NewOIDCAuthenticator(cfg, auth.WithClock(func() time.Time { return *now }))
	if err != nil {
		t.Fatalf("NewOIDCAuthenticator: %v", err)
	}
	router := mountOIDCRoutes(t, rp)

	for _, tc := range []struct {
		user    string
		isAdmin bool
	}{
		{user: "alice", isAdmin: true},
		{user: "bob", isAdmin: false},
	} {
		// Step 1: Call RP /auth/login via chi router
		loginRec := httptest.NewRecorder()
		loginReq := httptest.NewRequest(http.MethodGet, "/auth/login", nil)
		router.ServeHTTP(loginRec, loginReq)
		if loginRec.Code != http.StatusFound {
			t.Fatalf("expected 302 from RP /auth/login, got %d: %s", loginRec.Code, loginRec.Body.String())
		}
		txCookies := loginRec.Result().Cookies()
		idpAuthURL := loginRec.Header().Get("Location") + "&user=" + tc.user

		// Step 2: Follow to mockserver /authorize
		client := noRedirectClient(t)
		idpResp, err := client.Get(idpAuthURL)
		if err != nil {
			t.Fatalf("GET mockserver /authorize: %v", err)
		}
		_ = idpResp.Body.Close()
		if idpResp.StatusCode != http.StatusFound {
			t.Fatalf("expected 302 from mockserver /authorize, got %d", idpResp.StatusCode)
		}
		callbackURL, err := url.Parse(idpResp.Header.Get("Location"))
		if err != nil {
			t.Fatalf("parse callback location: %v", err)
		}

		// Step 3: Call RP /auth/callback
		cbReq := httptest.NewRequest(http.MethodGet, "/auth/callback?"+callbackURL.RawQuery, nil)
		for _, c := range txCookies {
			cbReq.AddCookie(c)
		}
		cbRec := httptest.NewRecorder()
		router.ServeHTTP(cbRec, cbReq)
		if cbRec.Code != http.StatusFound {
			t.Fatalf("expected 302 from RP /auth/callback (%s), got %d: %s", tc.user, cbRec.Code, cbRec.Body.String())
		}

		// Step 4: Authenticate request using the sealed session cookie
		authReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		for _, c := range cbRec.Result().Cookies() {
			if c.Name == config.DefaultOIDCCookieName {
				authReq.AddCookie(c)
			}
		}
		id, err := rp.Authenticate(context.Background(), authReq)
		if err != nil {
			t.Fatalf("Authenticate (%s): %v", tc.user, err)
		}
		if id.Username != tc.user || id.IsAdmin != tc.isAdmin {
			t.Fatalf("unexpected identity for %s: %+v", tc.user, id)
		}

		// Step 5: Verify RP /auth/logout integrates with mockserver /end-session
		logoutReq := httptest.NewRequest(http.MethodGet, "/auth/logout", nil)
		logoutRec := httptest.NewRecorder()
		router.ServeHTTP(logoutRec, logoutReq)
		if logoutRec.Code != http.StatusFound {
			t.Fatalf("expected 302 from RP /auth/logout, got %d", logoutRec.Code)
		}
		endSessResp, err := client.Get(logoutRec.Header().Get("Location"))
		if err != nil {
			t.Fatalf("GET mockserver /end-session: %v", err)
		}
		_ = endSessResp.Body.Close()
		if endSessResp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 from /end-session without post_logout_redirect_uri, got %d", endSessResp.StatusCode)
		}
	}
}

func TestTokenValidationEdgeCasesAndEnvOptions(t *testing.T) {
	if _, err := NewHandler(Options{RedirectURI: "ftp://invalid.local/cb"}); err == nil {
		t.Fatal("expected error for invalid configured RedirectURI")
	}

	env := map[string]string{
		"MOCK_ADDR":              "127.0.0.1:19999",
		"MOCK_ISSUER_URL":        "http://127.0.0.1:19999",
		"MOCK_AUTH_DIR":          "/tmp/auth",
		"MOCK_DOCKER_CONTAINERS": "/tmp/containers.json",
		"MOCK_WEATHER_FILE":      "/tmp/weather.json",
		"MOCK_OIDC_CLIENT_ID":    "custom-client",
		"MOCK_OIDC_REDIRECT_URI": "http://127.0.0.1:8080/cb",
	}
	loaded := loadOptionsFromEnv(func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	})
	if loaded.Addr != "127.0.0.1:19999" || loaded.ClientID != "custom-client" || loaded.RedirectURI != "http://127.0.0.1:8080/cb" {
		t.Fatalf("unexpected loaded options: %+v", loaded)
	}

	srv, _ := newTestMockServer(t, nil)
	client := noRedirectClient(t)

	mintCode := func() string {
		_, challenge := pkcePair("edge-verifier-0123456789abcdef")
		r, err := client.Get(srv.URL + "/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=" +
			url.QueryEscape("http://127.0.0.1:8080/auth/callback") +
			"&code_challenge=" + url.QueryEscape(challenge) +
			"&code_challenge_method=S256")
		if err != nil {
			t.Fatalf("authorize: %v", err)
		}
		_ = r.Body.Close()
		loc, _ := url.Parse(r.Header.Get("Location"))
		return loc.Query().Get("code")
	}

	// Wrong grant_type
	r1, err := client.PostForm(srv.URL+"/token", url.Values{"grant_type": {"client_credentials"}})
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer func() { _ = r1.Body.Close() }()
	assertOAuthError(t, r1, http.StatusBadRequest, "invalid_grant")

	// Missing parameters
	r2, err := client.PostForm(srv.URL+"/token", url.Values{"grant_type": {"authorization_code"}, "code": {"abc"}})
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer func() { _ = r2.Body.Close() }()
	assertOAuthError(t, r2, http.StatusBadRequest, "invalid_grant")

	// client_id mismatch
	r3, err := client.PostForm(srv.URL+"/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {mintCode()},
		"redirect_uri":  {"http://127.0.0.1:8080/auth/callback"},
		"client_id":     {"wrong-client"},
		"code_verifier": {"edge-verifier-0123456789abcdef"},
	})
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer func() { _ = r3.Body.Close() }()
	assertOAuthError(t, r3, http.StatusBadRequest, "invalid_grant")

	// redirect_uri mismatch
	r4, err := client.PostForm(srv.URL+"/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {mintCode()},
		"redirect_uri":  {"http://127.0.0.1:8080/other"},
		"client_id":     {"clocktower-oidc"},
		"code_verifier": {"edge-verifier-0123456789abcdef"},
	})
	if err != nil {
		t.Fatalf("POST /token: %v", err)
	}
	defer func() { _ = r4.Body.Close() }()
	assertOAuthError(t, r4, http.StatusBadRequest, "invalid_grant")

	// Unconfigured AuthDir returns 503 on token exchange
	noAuthSrv, _ := newTestMockServer(t, func(o *Options) { o.AuthDir = "" })
	_, ch := pkcePair("no-auth-verifier-0123456789")
	ar, err := client.Get(noAuthSrv.URL + "/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=" +
		url.QueryEscape("http://127.0.0.1:8080/auth/callback") +
		"&code_challenge=" + url.QueryEscape(ch) +
		"&code_challenge_method=S256")
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}
	_ = ar.Body.Close()
	aloc, _ := url.Parse(ar.Header.Get("Location"))
	r5, err := client.PostForm(noAuthSrv.URL+"/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {aloc.Query().Get("code")},
		"redirect_uri":  {"http://127.0.0.1:8080/auth/callback"},
		"client_id":     {"clocktower-oidc"},
		"code_verifier": {"no-auth-verifier-0123456789"},
	})
	if err != nil {
		t.Fatalf("POST /token noAuth: %v", err)
	}
	defer func() { _ = r5.Body.Close() }()
	assertOAuthError(t, r5, http.StatusServiceUnavailable, "temporarily_unavailable")
}

func TestRunCLIAndGracefulShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	// Cancel shortly after startup to trigger graceful shutdown
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	var stdout, stderr bytes.Buffer
	code := run(ctx, []string{"--addr=127.0.0.1:0"}, func(string) (string, bool) {
		return "", false
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit 0 from run(), got %d; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	// Bad flag returns 2
	var out2, err2 bytes.Buffer
	if badCode := run(context.Background(), []string{"--unknown-flag"}, nil, &out2, &err2); badCode != 2 {
		t.Fatalf("expected exit 2 on unknown flag, got %d", badCode)
	}
}

func verifyJWTWithServerJWKS(t *testing.T, srv *httptest.Server, rawJWT, expectedIss, expectedAud, expectedNonce, expectedUser, expectedSub string) {
	t.Helper()
	parts := strings.Split(rawJWT, ".")
	if len(parts) != 3 {
		t.Fatalf("invalid JWT format")
	}

	jwksResp, err := srv.Client().Get(srv.URL + "/jwks")
	if err != nil {
		t.Fatalf("GET /jwks: %v", err)
	}
	defer func() { _ = jwksResp.Body.Close() }()
	var jwks struct {
		Keys []struct {
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(jwksResp.Body).Decode(&jwks); err != nil {
		t.Fatalf("decode jwks: %v", err)
	}
	nBytes, _ := base64.RawURLEncoding.DecodeString(jwks.Keys[0].N)
	eBytes, _ := base64.RawURLEncoding.DecodeString(jwks.Keys[0].E)
	pub := &rsa.PublicKey{
		N: new(big.Int).SetBytes(nBytes),
		E: int(new(big.Int).SetBytes(eBytes).Int64()),
	}

	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode sig: %v", err)
	}
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
		t.Fatalf("JWT signature verification failed: %v", err)
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		t.Fatalf("unmarshal claims: %v", err)
	}
	if claims["iss"] != expectedIss {
		t.Fatalf("expected iss=%q, got %v", expectedIss, claims["iss"])
	}
	if claims["aud"] != expectedAud {
		t.Fatalf("expected aud=%q, got %v", expectedAud, claims["aud"])
	}
	if claims["nonce"] != expectedNonce {
		t.Fatalf("expected nonce=%q, got %v", expectedNonce, claims["nonce"])
	}
	if claims["preferred_username"] != expectedUser || claims["sub"] != expectedSub {
		t.Fatalf("unexpected user claims: %+v", claims)
	}
}

func assertOAuthError(t *testing.T, resp *http.Response, wantStatus int, wantErr string) {
	t.Helper()
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != wantStatus {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected status %d, got %d: %s", wantStatus, resp.StatusCode, string(body))
	}
	var errBody map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&errBody); err != nil {
		t.Fatalf("decode error JSON: %v", err)
	}
	if errBody["error"] != wantErr {
		t.Fatalf("expected error %q, got %q", wantErr, errBody["error"])
	}
}
