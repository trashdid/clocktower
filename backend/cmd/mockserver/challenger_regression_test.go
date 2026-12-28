package main

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestChallengerMockserverOIDCSecurityAndIssuerAlignment(t *testing.T) {
	t.Parallel()

	t.Run("failed PKCE attempt still consumes single-use auth code", func(t *testing.T) {
		t.Parallel()
		srv, _ := newTestMockServer(t, nil)
		client := noRedirectClient(t)

		verifier, challenge := pkcePair("real-verifier-0123456789abcdef")
		authResp, err := client.Get(srv.URL + "/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=" +
			url.QueryEscape("http://127.0.0.1:8080/auth/callback") +
			"&code_challenge=" + url.QueryEscape(challenge) +
			"&code_challenge_method=S256")
		if err != nil {
			t.Fatalf("authorize: %v", err)
		}
		_ = authResp.Body.Close()
		loc, _ := url.Parse(authResp.Header.Get("Location"))
		code := loc.Query().Get("code")

		// Attempt 1: wrong PKCE verifier -> 400 invalid_grant
		r1, err := client.PostForm(srv.URL+"/token", url.Values{
			"grant_type":    {"authorization_code"},
			"code":          {code},
			"redirect_uri":  {"http://127.0.0.1:8080/auth/callback"},
			"client_id":     {"clocktower-oidc"},
			"code_verifier": {"wrong-verifier"},
		})
		if err != nil {
			t.Fatalf("token bad verifier: %v", err)
		}
		func() {
			defer func() { _ = r1.Body.Close() }()
			assertOAuthError(t, r1, http.StatusBadRequest, "invalid_grant")
		}()

		// Attempt 2: even with the real verifier, the code must already be burned -> 400 invalid_grant
		r2, err := client.PostForm(srv.URL+"/token", url.Values{
			"grant_type":    {"authorization_code"},
			"code":          {code},
			"redirect_uri":  {"http://127.0.0.1:8080/auth/callback"},
			"client_id":     {"clocktower-oidc"},
			"code_verifier": {verifier},
		})
		if err != nil {
			t.Fatalf("token replay after failed verifier: %v", err)
		}
		defer func() { _ = r2.Body.Close() }()
		assertOAuthError(t, r2, http.StatusBadRequest, "invalid_grant")
	})

	t.Run("end-session and authorize reject protocol-relative, backslash, and control-char open redirects", func(t *testing.T) {
		t.Parallel()
		srv, _ := newTestMockServer(t, nil)
		client := noRedirectClient(t)

		badRedirects := []string{
			"//evil.test",
			"///evil.test",
			`/\evil.test`,
			"/\t/evil.test",
			"/\x00/evil.test",
			"/\x7f/evil.test",
			"\t/\t/evil.test\t",
			"http://evil.test\r\nX: y",
			"http://127.0.0.1:8080/auth/callback\x00",
			"http://127.0.0.1:8080/\t/cb",
			"data:text/html,hi",
		}
		for b := byte(0x01); b < 0x20; b++ {
			badRedirects = append(badRedirects, "/"+string(b)+"/evil.test")
		}

		for _, bad := range badRedirects {
			r, err := client.Get(srv.URL + "/end-session?post_logout_redirect_uri=" + url.QueryEscape(bad))
			if err != nil {
				t.Fatalf("end-session %q: %v", bad, err)
			}
			_ = r.Body.Close()
			if r.StatusCode != http.StatusBadRequest {
				t.Errorf("end-session %q: status = %d, want 400", bad, r.StatusCode)
			}

			_, challenge := pkcePair("redirect-check-verifier-0123456789")
			authResp, err := client.Get(srv.URL + "/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=" +
				url.QueryEscape(bad) +
				"&code_challenge=" + url.QueryEscape(challenge) +
				"&code_challenge_method=S256")
			if err != nil {
				t.Fatalf("authorize %q: %v", bad, err)
			}
			_ = authResp.Body.Close()
			if authResp.StatusCode != http.StatusBadRequest {
				t.Errorf("authorize %q: status = %d, want 400", bad, authResp.StatusCode)
			}
		}
	})

	t.Run("issuer host alignment matches discovery and id_token iss when IssuerURL empty", func(t *testing.T) {
		t.Parallel()
		srv, _ := newTestMockServer(t, func(o *Options) {
			o.IssuerURL = ""
		})
		client := noRedirectClient(t)

		u, _ := url.Parse(srv.URL)
		port := u.Port()
		customHost := "localhost:" + port

		// Fetch discovery with Host: localhost:<port>
		discReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/.well-known/openid-configuration", nil)
		discReq.Host = customHost
		discResp, err := client.Do(discReq)
		if err != nil {
			t.Fatalf("discovery: %v", err)
		}
		defer func() { _ = discResp.Body.Close() }()
		var doc struct {
			Issuer string `json:"issuer"`
		}
		if err := json.NewDecoder(discResp.Body).Decode(&doc); err != nil {
			t.Fatalf("decode discovery: %v", err)
		}
		wantIssuer := "http://" + customHost
		if doc.Issuer != wantIssuer {
			t.Fatalf("discovery issuer = %q, want %q", doc.Issuer, wantIssuer)
		}

		// Authorize & exchange token with Host: localhost:<port>
		verifier, challenge := pkcePair("host-align-verifier-0123456789")
		authResp, err := client.Get(srv.URL + "/authorize?response_type=code&client_id=clocktower-oidc&redirect_uri=" +
			url.QueryEscape("http://127.0.0.1:8080/auth/callback") +
			"&code_challenge=" + url.QueryEscape(challenge) +
			"&code_challenge_method=S256")
		if err != nil {
			t.Fatalf("authorize: %v", err)
		}
		_ = authResp.Body.Close()
		loc, _ := url.Parse(authResp.Header.Get("Location"))
		code := loc.Query().Get("code")

		form := url.Values{
			"grant_type":    {"authorization_code"},
			"code":          {code},
			"redirect_uri":  {"http://127.0.0.1:8080/auth/callback"},
			"client_id":     {"clocktower-oidc"},
			"code_verifier": {verifier},
		}
		tokReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/token", strings.NewReader(form.Encode()))
		tokReq.Host = customHost
		tokReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		tokResp, err := client.Do(tokReq)
		if err != nil {
			t.Fatalf("token: %v", err)
		}
		defer func() { _ = tokResp.Body.Close() }()
		body, _ := io.ReadAll(tokResp.Body)
		if tokResp.StatusCode != http.StatusOK {
			t.Fatalf("token status = %d: %s", tokResp.StatusCode, string(body))
		}
		var tok struct {
			IDToken string `json:"id_token"`
		}
		if err := json.Unmarshal(body, &tok); err != nil {
			t.Fatalf("decode token: %v", err)
		}
		parts := strings.Split(tok.IDToken, ".")
		payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			t.Fatalf("decode id_token payload: %v", err)
		}
		var claims map[string]any
		if err := json.Unmarshal(payloadBytes, &claims); err != nil {
			t.Fatalf("unmarshal claims: %v", err)
		}
		if claims["iss"] != wantIssuer {
			t.Fatalf("id_token iss = %v, want %q", claims["iss"], wantIssuer)
		}
	})
}
