package auth

import (
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/clocktower/clocktower/internal/config"
	"github.com/go-chi/chi/v5"
)

const (
	oidcMaxResponseBytes = 1 << 20 // 1 MiB
	oidcTxCookieTTL      = 10 * time.Minute
	oidcClockSkew        = 30 * time.Second
	oidcJWKSMinRefresh   = 30 * time.Second
	oidcJWKSCacheTTL     = 1 * time.Hour
)

type oidcDiscoveryDocument struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserInfoEndpoint      string `json:"userinfo_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
	EndSessionEndpoint    string `json:"end_session_endpoint"`
}

type jwksDocument struct {
	Keys []jwkKey `json:"keys"`
}

type jwkKey struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	// RSA
	N string `json:"n"`
	E string `json:"e"`
	// EC
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type oidcTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	IDToken     string `json:"id_token"`
	ExpiresIn   int64  `json:"expires_in"`
}

type oidcTransaction struct {
	State        string `json:"s"`
	Nonce        string `json:"n"`
	CodeVerifier string `json:"v"`
	ReturnTo     string `json:"r,omitempty"`
	ExpiresAt    int64  `json:"e"`
}

type oidcSession struct {
	Username    string   `json:"u"`
	DisplayName string   `json:"d"`
	Email       string   `json:"m,omitempty"`
	AvatarURL   string   `json:"a,omitempty"`
	Groups      []string `json:"g"`
	ExpiresAt   int64    `json:"e"`
}

// OIDCAuthenticator implements a standards-compliant, provider-agnostic OpenID Connect
// Authorization Code + PKCE relying party using AES-256-GCM encrypted HttpOnly cookies.
type OIDCAuthenticator struct {
	issuerURL             string
	clientID              string
	clientSecret          string
	redirectURL           string
	scopes                []string
	sessionTTL            time.Duration
	cookieName            string
	txCookieName          string
	cookieSecure          bool
	claimUser             string
	claimGroups           string
	claimName             string
	claimEmail            string
	claimAvatar           string
	groupDelimiters       string
	skipUserInfo          bool
	adminGroup            string
	adminUser             string
	telemetryGroups       []string
	profileURL            string
	signOutURL            string
	postLogoutRedirectURL string

	aead       cipher.AEAD
	httpClient *http.Client
	clock      func() time.Time
	logger     *slog.Logger

	mu                sync.RWMutex
	discovery         *oidcDiscoveryDocument
	jwks              []jwkKey
	jwksFetchedAt     time.Time
	jwksLastForceSync time.Time
}

var _ Authenticator = (*OIDCAuthenticator)(nil)

// NewOIDCAuthenticator creates a native OIDC authenticator from cfg.
func NewOIDCAuthenticator(cfg config.Config, opts ...Option) (*OIDCAuthenticator, error) {
	issuer := strings.TrimRight(strings.TrimSpace(cfg.OIDCIssuerURL), "/")
	clientID := strings.TrimSpace(cfg.OIDCClientID)
	redirectURL := strings.TrimSpace(cfg.OIDCRedirectURL)
	if issuer == "" || clientID == "" || redirectURL == "" {
		return nil, errors.New("oidc mode requires CLOCKTOWER_OIDC_ISSUER_URL, CLOCKTOWER_OIDC_CLIENT_ID, and CLOCKTOWER_OIDC_REDIRECT_URL")
	}

	o := options{
		logger: slog.Default(),
		clock:  time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	if o.httpClient == nil {
		timeout := cfg.OIDCHTTPTimeout
		if timeout <= 0 {
			timeout = config.DefaultOIDCHTTPTimeout
		}
		o.httpClient = &http.Client{Timeout: timeout}
	}

	var key [32]byte
	if secret := strings.TrimSpace(cfg.OIDCSessionSecret); secret != "" {
		key = sha256.Sum256([]byte(secret))
	} else {
		if _, err := rand.Read(key[:]); err != nil {
			return nil, fmt.Errorf("generate ephemeral oidc session key: %w", err)
		}
		o.logger.Warn("CLOCKTOWER_OIDC_SESSION_SECRET is unset; generated ephemeral session key (sessions will not persist across restarts)")
	}

	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("init session cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init session gcm: %w", err)
	}

	sessionTTL := cfg.OIDCSessionTTL
	if sessionTTL <= 0 {
		sessionTTL = config.DefaultOIDCSessionTTL
	}
	cookieName := strings.TrimSpace(cfg.OIDCCookieName)
	if cookieName == "" {
		cookieName = config.DefaultOIDCCookieName
	}

	cookieSecure := strings.HasPrefix(strings.ToLower(redirectURL), "https://")
	switch strings.ToLower(strings.TrimSpace(cfg.OIDCCookieSecure)) {
	case "true":
		cookieSecure = true
	case "false":
		cookieSecure = false
	}

	scopes := cfg.OIDCScopes
	if len(scopes) == 0 {
		scopes = []string{"openid", "profile", "email", "groups"}
	}
	claimUser := strings.TrimSpace(cfg.OIDCClaimUser)
	if claimUser == "" {
		claimUser = config.DefaultOIDCClaimUser
	}
	claimGroups := strings.TrimSpace(cfg.OIDCClaimGroups)
	if claimGroups == "" {
		claimGroups = config.DefaultOIDCClaimGroups
	}
	claimName := strings.TrimSpace(cfg.OIDCClaimName)
	if claimName == "" {
		claimName = config.DefaultOIDCClaimName
	}
	claimEmail := strings.TrimSpace(cfg.OIDCClaimEmail)
	if claimEmail == "" {
		claimEmail = config.DefaultOIDCClaimEmail
	}
	claimAvatar := strings.TrimSpace(cfg.OIDCClaimAvatar)
	if claimAvatar == "" {
		claimAvatar = config.DefaultOIDCClaimAvatar
	}
	delims := cfg.AuthGroupDelimiters
	if delims == "" {
		delims = config.DefaultAuthGroupDelimiters
	}
	signOutURL := strings.TrimSpace(cfg.AuthSignOutURL)
	if signOutURL == "" {
		signOutURL = config.DefaultOIDCSignOutURL
	}

	return &OIDCAuthenticator{
		issuerURL:             issuer,
		clientID:              clientID,
		clientSecret:          strings.TrimSpace(cfg.OIDCClientSecret),
		redirectURL:           redirectURL,
		scopes:                scopes,
		sessionTTL:            sessionTTL,
		cookieName:            cookieName,
		txCookieName:          cookieName + "_tx",
		cookieSecure:          cookieSecure,
		claimUser:             claimUser,
		claimGroups:           claimGroups,
		claimName:             claimName,
		claimEmail:            claimEmail,
		claimAvatar:           claimAvatar,
		groupDelimiters:       delims,
		skipUserInfo:          cfg.OIDCSkipUserInfo,
		adminGroup:            cfg.AdminGroup,
		adminUser:             strings.TrimSpace(cfg.AdminUser),
		telemetryGroups:       append([]string(nil), cfg.TelemetryGroups...),
		profileURL:            strings.TrimSpace(cfg.AuthProfileURL),
		signOutURL:            signOutURL,
		postLogoutRedirectURL: strings.TrimSpace(cfg.OIDCPostLogoutRedirectURL),
		aead:                  aead,
		httpClient:            o.httpClient,
		clock:                 o.clock,
		logger:                o.logger,
	}, nil
}

// Authenticate decrypts and validates the caller's OIDC session cookie.
func (a *OIDCAuthenticator) Authenticate(_ context.Context, r *http.Request) (Identity, error) {
	if r == nil {
		return Identity{}, ErrUnauthenticated
	}
	cookie, err := r.Cookie(a.cookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return Identity{}, ErrUnauthenticated
	}

	var sess oidcSession
	if err := a.unsealJSON(cookie.Value, &sess); err != nil {
		return Identity{}, ErrUnauthenticated
	}
	if sess.Username == "" || a.clock().Unix() >= sess.ExpiresAt {
		return Identity{}, ErrUnauthenticated
	}

	groups := sess.Groups
	if groups == nil {
		groups = []string{}
	}
	displayName := sess.DisplayName
	if displayName == "" {
		displayName = sess.Username
	}

	isAdmin := ComputeIsAdmin(sess.Username, groups, a.adminGroup, a.adminUser)

	return Identity{
		Username:         sess.Username,
		DisplayName:      displayName,
		Email:            sess.Email,
		AvatarURL:        sess.AvatarURL,
		Groups:           groups,
		IsAdmin:          isAdmin,
		CanViewTelemetry: ComputeCanViewTelemetry(isAdmin, groups, a.telemetryGroups),
	}, nil
}

// RegisterRoutes mounts the native OIDC login, callback, and logout handlers.
func (a *OIDCAuthenticator) RegisterRoutes(r chi.Router) {
	r.Get("/auth/login", a.handleLogin)
	r.Get("/auth/callback", a.handleCallback)
	r.Get("/auth/logout", a.handleLogout)
	r.Post("/auth/logout", a.handleLogout)
}

// SignOutURL returns the sign-out route (default "/auth/logout").
func (a *OIDCAuthenticator) SignOutURL() string { return a.signOutURL }

// ProfileURL returns the optional external profile URL.
func (a *OIDCAuthenticator) ProfileURL() string { return a.profileURL }

// LoginURL returns "/auth/login".
func (a *OIDCAuthenticator) LoginURL() string { return "/auth/login" }

// Mode returns "oidc".
func (a *OIDCAuthenticator) Mode() string { return config.AuthModeOIDC }

func (a *OIDCAuthenticator) handleLogin(w http.ResponseWriter, r *http.Request) {
	doc, err := a.getDiscovery(r.Context())
	if err != nil {
		a.logger.WarnContext(r.Context(), "oidc discovery failed during login", slog.String("error", err.Error()))
		WriteError(w, http.StatusServiceUnavailable, "oidc_unavailable", "Identity provider is currently unavailable")
		return
	}

	state, err := randomURLToken(32)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "oidc_error", "Failed to initialize login flow")
		return
	}
	nonce, err := randomURLToken(32)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "oidc_error", "Failed to initialize login flow")
		return
	}
	verifier, err := randomURLToken(48)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "oidc_error", "Failed to initialize login flow")
		return
	}

	returnTo := sanitizeReturnTo(r.URL.Query().Get("return_to"))
	tx := oidcTransaction{
		State:        state,
		Nonce:        nonce,
		CodeVerifier: verifier,
		ReturnTo:     returnTo,
		ExpiresAt:    a.clock().Add(oidcTxCookieTTL).Unix(),
	}
	sealedTx, err := a.sealJSON(tx)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "oidc_error", "Failed to seal login transaction")
		return
	}

	a.setCookie(w, a.txCookieName, sealedTx, int(oidcTxCookieTTL.Seconds()), time.Time{})

	challengeBytes := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(challengeBytes[:])

	authURL, err := url.Parse(doc.AuthorizationEndpoint)
	if err != nil {
		WriteError(w, http.StatusServiceUnavailable, "oidc_unavailable", "Invalid identity provider authorization endpoint")
		return
	}
	q := authURL.Query()
	q.Set("response_type", "code")
	q.Set("client_id", a.clientID)
	q.Set("redirect_uri", a.redirectURL)
	q.Set("scope", strings.Join(a.scopes, " "))
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	authURL.RawQuery = q.Encode()

	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, authURL.String(), http.StatusFound)
}

func (a *OIDCAuthenticator) handleCallback(w http.ResponseWriter, r *http.Request) {
	a.clearCookie(w, a.txCookieName)

	if errParam := strings.TrimSpace(r.URL.Query().Get("error")); errParam != "" {
		a.logger.WarnContext(r.Context(), "oidc provider returned callback error", slog.String("oidc_error", errParam))
		WriteError(w, http.StatusUnauthorized, "oidc_callback_error", "Identity provider rejected authentication")
		return
	}

	code := strings.TrimSpace(r.URL.Query().Get("code"))
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	if code == "" || state == "" {
		WriteError(w, http.StatusBadRequest, "oidc_invalid_callback", "Missing authorization code or state")
		return
	}

	txCookie, err := r.Cookie(a.txCookieName)
	if err != nil || strings.TrimSpace(txCookie.Value) == "" {
		WriteError(w, http.StatusUnauthorized, "oidc_invalid_state", "Missing or expired login state")
		return
	}
	var tx oidcTransaction
	if err := a.unsealJSON(txCookie.Value, &tx); err != nil {
		WriteError(w, http.StatusUnauthorized, "oidc_invalid_state", "Invalid login state")
		return
	}
	if a.clock().Unix() >= tx.ExpiresAt || subtle.ConstantTimeCompare([]byte(tx.State), []byte(state)) != 1 {
		WriteError(w, http.StatusUnauthorized, "oidc_invalid_state", "Expired or mismatched login state")
		return
	}

	doc, err := a.getDiscovery(r.Context())
	if err != nil {
		a.logger.WarnContext(r.Context(), "oidc discovery failed during callback", slog.String("error", err.Error()))
		WriteError(w, http.StatusServiceUnavailable, "oidc_unavailable", "Identity provider is currently unavailable")
		return
	}

	tokResp, err := a.exchangeCode(r.Context(), doc.TokenEndpoint, code, tx.CodeVerifier)
	if err != nil {
		a.logger.WarnContext(r.Context(), "oidc token exchange failed", slog.String("error", err.Error()))
		WriteError(w, http.StatusUnauthorized, "oidc_token_exchange_failed", "Failed to exchange authorization code")
		return
	}
	if strings.TrimSpace(tokResp.IDToken) == "" {
		WriteError(w, http.StatusUnauthorized, "oidc_missing_id_token", "Identity provider did not return an ID token")
		return
	}

	claims, err := a.verifyIDToken(r.Context(), doc, tokResp.IDToken, tx.Nonce)
	if err != nil {
		a.logger.WarnContext(r.Context(), "oidc id_token verification failed", slog.String("error", err.Error()))
		WriteError(w, http.StatusUnauthorized, "oidc_invalid_token", "Failed to verify ID token")
		return
	}

	if !a.skipUserInfo && strings.TrimSpace(doc.UserInfoEndpoint) != "" && strings.TrimSpace(tokResp.AccessToken) != "" {
		uiClaims, uiErr := a.fetchUserInfo(r.Context(), doc.UserInfoEndpoint, tokResp.AccessToken)
		if uiErr != nil {
			a.logger.WarnContext(r.Context(), "oidc userinfo enrichment failed; continuing with id_token claims", slog.String("error", uiErr.Error()))
		} else {
			mergeMissingClaims(claims, uiClaims)
		}
	}

	id, err := a.identityFromClaims(claims)
	if err != nil {
		a.logger.WarnContext(r.Context(), "oidc claims missing required username", slog.String("error", err.Error()))
		WriteError(w, http.StatusUnauthorized, "oidc_missing_username", "Authenticated token did not contain a usable username claim")
		return
	}

	sess := oidcSession{
		Username:    id.Username,
		DisplayName: id.DisplayName,
		Email:       id.Email,
		AvatarURL:   id.AvatarURL,
		Groups:      id.Groups,
		ExpiresAt:   a.clock().Add(a.sessionTTL).Unix(),
	}
	sealedSess, err := a.sealJSON(sess)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "oidc_error", "Failed to create session cookie")
		return
	}

	a.setCookie(w, a.cookieName, sealedSess, int(a.sessionTTL.Seconds()), time.Time{})

	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, sanitizeReturnTo(tx.ReturnTo), http.StatusFound)
}

func (a *OIDCAuthenticator) handleLogout(w http.ResponseWriter, r *http.Request) {
	a.clearCookie(w, a.cookieName)
	a.clearCookie(w, a.txCookieName)

	target := "/"
	if a.postLogoutRedirectURL != "" {
		target = a.postLogoutRedirectURL
	}

	if doc, err := a.getDiscovery(r.Context()); err == nil && strings.TrimSpace(doc.EndSessionEndpoint) != "" {
		if endURL, parseErr := url.Parse(doc.EndSessionEndpoint); parseErr == nil {
			q := endURL.Query()
			q.Set("client_id", a.clientID)
			if a.postLogoutRedirectURL != "" {
				q.Set("post_logout_redirect_uri", a.postLogoutRedirectURL)
			}
			endURL.RawQuery = q.Encode()
			target = endURL.String()
		}
	}

	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusFound)
}

func (a *OIDCAuthenticator) setCookie(w http.ResponseWriter, name, value string, maxAge int, expires time.Time) {
	// #nosec G124 -- HttpOnly + SameSite=Lax always set; Secure defaults to true for HTTPS redirect URLs (auto) or explicit CLOCKTOWER_OIDC_COOKIE_SECURE
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Expires:  expires,
		HttpOnly: true,
		Secure:   a.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *OIDCAuthenticator) clearCookie(w http.ResponseWriter, name string) {
	a.setCookie(w, name, "", -1, time.Unix(0, 0))
}

func (a *OIDCAuthenticator) getDiscovery(ctx context.Context) (*oidcDiscoveryDocument, error) {
	a.mu.RLock()
	doc := a.discovery
	a.mu.RUnlock()
	if doc != nil {
		return doc, nil
	}

	endpoint := a.issuerURL + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build discovery request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req) // #nosec G704 -- URL is operator-configured CLOCKTOWER_OIDC_ISSUER_URL
	if err != nil {
		return nil, fmt.Errorf("fetch discovery document: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("discovery endpoint returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, oidcMaxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read discovery document: %w", err)
	}

	var parsed oidcDiscoveryDocument
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode discovery document: %w", err)
	}
	if parsed.Issuer == "" || parsed.AuthorizationEndpoint == "" || parsed.TokenEndpoint == "" || parsed.JWKSURI == "" {
		return nil, errors.New("discovery document missing required endpoints")
	}
	if strings.TrimRight(parsed.Issuer, "/") != a.issuerURL {
		return nil, fmt.Errorf("discovery issuer %q does not match configured issuer %q", parsed.Issuer, a.issuerURL)
	}

	a.mu.Lock()
	a.discovery = &parsed
	a.mu.Unlock()
	return &parsed, nil
}

func (a *OIDCAuthenticator) exchangeCode(ctx context.Context, tokenEndpoint, code, verifier string) (*oidcTokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", a.redirectURL)
	form.Set("client_id", a.clientID)
	form.Set("code_verifier", verifier)
	if a.clientSecret != "" {
		form.Set("client_secret", a.clientSecret)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req) // #nosec G704 -- URL from verified OIDC discovery document
	if err != nil {
		return nil, fmt.Errorf("request token endpoint: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("token endpoint returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, oidcMaxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read token response: %w", err)
	}

	var parsed oidcTokenResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode token response: %w", err)
	}
	return &parsed, nil
}

func (a *OIDCAuthenticator) fetchUserInfo(ctx context.Context, endpoint, accessToken string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build userinfo request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req) // #nosec G704 -- URL from verified OIDC discovery document
	if err != nil {
		return nil, fmt.Errorf("request userinfo endpoint: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("userinfo endpoint returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, oidcMaxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read userinfo response: %w", err)
	}

	var claims map[string]any
	if err := json.Unmarshal(body, &claims); err != nil {
		return nil, fmt.Errorf("decode userinfo response: %w", err)
	}
	return claims, nil
}

func (a *OIDCAuthenticator) verifyIDToken(ctx context.Context, doc *oidcDiscoveryDocument, rawJWT, expectedNonce string) (map[string]any, error) {
	parts := strings.Split(rawJWT, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed jwt")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("decode jwt header: %w", err)
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return nil, fmt.Errorf("parse jwt header: %w", err)
	}
	if !isAllowedAsymmetricAlg(hdr.Alg) {
		return nil, fmt.Errorf("unsupported or disallowed jwt alg %q", hdr.Alg)
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("decode jwt payload: %w", err)
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, fmt.Errorf("decode jwt signature: %w", err)
	}

	signingInput := []byte(parts[0] + "." + parts[1])
	if err := a.verifySignatureWithJWKS(ctx, doc.JWKSURI, hdr.Alg, hdr.Kid, signingInput, sigBytes); err != nil {
		return nil, err
	}

	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, fmt.Errorf("parse jwt claims: %w", err)
	}

	iss, _ := claims["iss"].(string)
	if strings.TrimRight(iss, "/") != strings.TrimRight(doc.Issuer, "/") {
		return nil, fmt.Errorf("jwt issuer mismatch: got %q", iss)
	}

	if err := validateAudience(claims, a.clientID); err != nil {
		return nil, err
	}

	now := a.clock()
	exp, ok := claimUnixTime(claims["exp"])
	if !ok {
		return nil, errors.New("jwt missing exp claim")
	}
	if now.After(exp.Add(oidcClockSkew)) {
		return nil, errors.New("jwt is expired")
	}
	if nbf, ok := claimUnixTime(claims["nbf"]); ok {
		if now.Add(oidcClockSkew).Before(nbf) {
			return nil, errors.New("jwt not yet valid")
		}
	}

	tokenNonce, _ := claims["nonce"].(string)
	if expectedNonce != "" && subtle.ConstantTimeCompare([]byte(tokenNonce), []byte(expectedNonce)) != 1 {
		return nil, errors.New("jwt nonce mismatch")
	}

	return claims, nil
}

func (a *OIDCAuthenticator) verifySignatureWithJWKS(ctx context.Context, jwksURI, alg, kid string, signingInput, sig []byte) error {
	keys, err := a.getJWKS(ctx, jwksURI, false)
	if err != nil {
		return err
	}
	if verifyAgainstKeys(keys, alg, kid, signingInput, sig) {
		return nil
	}

	// Retry once with a fresh JWKS fetch in case the IdP rotated signing keys.
	refreshed, refreshErr := a.getJWKS(ctx, jwksURI, true)
	if refreshErr != nil {
		return fmt.Errorf("jwt signature verification failed (jwks refresh error: %w)", refreshErr)
	}
	if verifyAgainstKeys(refreshed, alg, kid, signingInput, sig) {
		return nil
	}
	return errors.New("jwt signature verification failed")
}

func (a *OIDCAuthenticator) getJWKS(ctx context.Context, jwksURI string, forceRefresh bool) ([]jwkKey, error) {
	now := a.clock()

	a.mu.RLock()
	cached := a.jwks
	fetchedAt := a.jwksFetchedAt
	lastForce := a.jwksLastForceSync
	a.mu.RUnlock()

	if len(cached) > 0 {
		if !forceRefresh && now.Sub(fetchedAt) < oidcJWKSCacheTTL {
			return cached, nil
		}
		if forceRefresh && now.Sub(lastForce) < oidcJWKSMinRefresh {
			return cached, nil
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURI, nil)
	if err != nil {
		return nil, fmt.Errorf("build jwks request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req) // #nosec G704 -- URL from verified OIDC discovery document
	if err != nil {
		return nil, fmt.Errorf("fetch jwks: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("jwks endpoint returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, oidcMaxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read jwks: %w", err)
	}

	var doc jwksDocument
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("decode jwks: %w", err)
	}

	a.mu.Lock()
	a.jwks = doc.Keys
	a.jwksFetchedAt = now
	if forceRefresh {
		a.jwksLastForceSync = now
	}
	a.mu.Unlock()

	return doc.Keys, nil
}

func verifyAgainstKeys(keys []jwkKey, alg, kid string, signingInput, sig []byte) bool {
	for _, k := range keys {
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		if kid != "" && k.Kid != "" && k.Kid != kid {
			continue
		}
		if k.Alg != "" && k.Alg != alg {
			continue
		}
		if verifyJWKSignature(k, alg, signingInput, sig) {
			return true
		}
	}
	return false
}

func verifyJWKSignature(k jwkKey, alg string, signingInput, sig []byte) bool {
	switch alg {
	case "RS256", "RS384", "RS512":
		pub, err := parseRSAPublicKey(k)
		if err != nil {
			return false
		}
		h, digest := hashForAlg(alg, signingInput)
		return rsa.VerifyPKCS1v15(pub, h, digest, sig) == nil
	case "PS256", "PS384", "PS512":
		pub, err := parseRSAPublicKey(k)
		if err != nil {
			return false
		}
		h, digest := hashForAlg(alg, signingInput)
		return rsa.VerifyPSS(pub, h, digest, sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash}) == nil
	case "ES256", "ES384", "ES512":
		pub, keySize, err := parseECPublicKey(k, alg)
		if err != nil || len(sig) != 2*keySize {
			return false
		}
		_, digest := hashForAlg(alg, signingInput)
		rInt := new(big.Int).SetBytes(sig[:keySize])
		sInt := new(big.Int).SetBytes(sig[keySize:])
		return ecdsa.Verify(pub, digest, rInt, sInt)
	case "EdDSA":
		if k.Kty != "OKP" || k.Crv != "Ed25519" {
			return false
		}
		xBytes, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil || len(xBytes) != ed25519.PublicKeySize {
			return false
		}
		return ed25519.Verify(ed25519.PublicKey(xBytes), signingInput, sig)
	default:
		return false
	}
}

func isAllowedAsymmetricAlg(alg string) bool {
	switch alg {
	case "RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512", "EdDSA":
		return true
	default:
		return false
	}
}

func hashForAlg(alg string, data []byte) (crypto.Hash, []byte) {
	var h crypto.Hash
	var hasher hash.Hash
	switch alg {
	case "RS256", "PS256", "ES256":
		h = crypto.SHA256
		hasher = sha256.New()
	case "RS384", "PS384", "ES384":
		h = crypto.SHA384
		hasher = sha512.New384()
	case "RS512", "PS512", "ES512":
		h = crypto.SHA512
		hasher = sha512.New()
	}
	_, _ = hasher.Write(data)
	return h, hasher.Sum(nil)
}

func parseRSAPublicKey(k jwkKey) (*rsa.PublicKey, error) {
	if k.Kty != "RSA" || k.N == "" || k.E == "" {
		return nil, errors.New("not an rsa jwk")
	}
	nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return nil, err
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil {
		return nil, err
	}
	eInt := new(big.Int).SetBytes(eBytes)
	if !eInt.IsInt64() || eInt.Int64() <= 1 {
		return nil, errors.New("invalid rsa exponent")
	}
	return &rsa.PublicKey{
		N: new(big.Int).SetBytes(nBytes),
		E: int(eInt.Int64()),
	}, nil
}

func parseECPublicKey(k jwkKey, alg string) (*ecdsa.PublicKey, int, error) {
	if k.Kty != "EC" || k.X == "" || k.Y == "" {
		return nil, 0, errors.New("not an ec jwk")
	}
	var curve elliptic.Curve
	var keySize int
	switch alg {
	case "ES256":
		if k.Crv != "P-256" {
			return nil, 0, errors.New("curve mismatch")
		}
		curve = elliptic.P256()
		keySize = 32
	case "ES384":
		if k.Crv != "P-384" {
			return nil, 0, errors.New("curve mismatch")
		}
		curve = elliptic.P384()
		keySize = 48
	case "ES512":
		if k.Crv != "P-521" {
			return nil, 0, errors.New("curve mismatch")
		}
		curve = elliptic.P521()
		keySize = 66
	default:
		return nil, 0, errors.New("unsupported ec alg")
	}
	xBytes, err := base64.RawURLEncoding.DecodeString(k.X)
	if err != nil || len(xBytes) > keySize {
		return nil, 0, errors.New("invalid ec x coordinate")
	}
	yBytes, err := base64.RawURLEncoding.DecodeString(k.Y)
	if err != nil || len(yBytes) > keySize {
		return nil, 0, errors.New("invalid ec y coordinate")
	}
	uncompressed := make([]byte, 1+2*keySize)
	uncompressed[0] = 0x04
	copy(uncompressed[1+keySize-len(xBytes):1+keySize], xBytes)
	copy(uncompressed[1+2*keySize-len(yBytes):], yBytes)
	pub, err := ecdsa.ParseUncompressedPublicKey(curve, uncompressed)
	if err != nil {
		return nil, 0, fmt.Errorf("invalid ec public key: %w", err)
	}
	return pub, keySize, nil
}

func validateAudience(claims map[string]any, clientID string) error {
	rawAud, ok := claims["aud"]
	if !ok {
		return errors.New("jwt missing aud claim")
	}
	switch v := rawAud.(type) {
	case string:
		if v != clientID {
			return fmt.Errorf("jwt aud %q does not match client_id", v)
		}
		return nil
	case []any:
		matched := false
		for _, elem := range v {
			if s, ok := elem.(string); ok && s == clientID {
				matched = true
				break
			}
		}
		if !matched {
			return errors.New("jwt aud list does not contain client_id")
		}
		if len(v) > 1 {
			if azp, ok := claims["azp"].(string); ok && azp != "" && azp != clientID {
				return fmt.Errorf("jwt azp %q does not match client_id", azp)
			}
		}
		return nil
	default:
		return errors.New("jwt aud has invalid type")
	}
}

func claimUnixTime(val any) (time.Time, bool) {
	switch v := val.(type) {
	case float64:
		return time.Unix(int64(v), 0), true
	case int64:
		return time.Unix(v, 0), true
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			return time.Time{}, false
		}
		return time.Unix(n, 0), true
	default:
		return time.Time{}, false
	}
}

func (a *OIDCAuthenticator) identityFromClaims(claims map[string]any) (Identity, error) {
	username := claimString(claims, a.claimUser)
	if username == "" && a.claimUser != "email" {
		username = claimString(claims, "email")
	}
	if username == "" {
		username = claimString(claims, "sub")
	}
	if username == "" {
		return Identity{}, errors.New("no username claim found")
	}

	displayName := claimString(claims, a.claimName)
	if displayName == "" {
		displayName = username
	}
	email := claimString(claims, a.claimEmail)
	avatar := claimString(claims, a.claimAvatar)
	groups := claimGroups(claims, a.claimGroups, a.groupDelimiters)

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

func lookupClaimPath(claims map[string]any, path string) (any, bool) {
	if path == "" || claims == nil {
		return nil, false
	}
	// First try direct top-level key (handles claims whose names contain dots).
	if v, ok := claims[path]; ok {
		return v, true
	}
	segments := strings.Split(path, ".")
	var current any = claims
	for _, seg := range segments {
		m, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		next, exists := m[seg]
		if !exists {
			return nil, false
		}
		current = next
	}
	return current, true
}

func claimString(claims map[string]any, path string) string {
	val, ok := lookupClaimPath(claims, path)
	if !ok || val == nil {
		return ""
	}
	s, ok := val.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func claimGroups(claims map[string]any, path, delimiters string) []string {
	val, ok := lookupClaimPath(claims, path)
	if !ok || val == nil {
		return []string{}
	}
	switch v := val.(type) {
	case string:
		return splitDelimitedGroups([]string{v}, delimiters)
	case []any:
		out := make([]string, 0, len(v))
		seen := make(map[string]struct{}, len(v))
		for _, elem := range v {
			s, ok := elem.(string)
			if !ok {
				continue
			}
			trimmed := strings.TrimSpace(s)
			if trimmed == "" {
				continue
			}
			if _, dup := seen[trimmed]; dup {
				continue
			}
			seen[trimmed] = struct{}{}
			out = append(out, trimmed)
		}
		return out
	default:
		return []string{}
	}
}

func mergeMissingClaims(dst, src map[string]any) {
	for k, v := range src {
		if v == nil {
			continue
		}
		existing, exists := dst[k]
		if !exists || existing == nil {
			dst[k] = v
			continue
		}
		if s, ok := existing.(string); ok && strings.TrimSpace(s) == "" {
			dst[k] = v
		}
	}
}

func sanitizeReturnTo(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "/"
	}
	if !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") || strings.Contains(trimmed, "\\") {
		return "/"
	}
	if strings.ContainsAny(trimmed, "\r\n") {
		return "/"
	}
	return trimmed
}

func (a *OIDCAuthenticator) sealJSON(v any) (string, error) {
	plaintext, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, a.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ciphertext := a.aead.Seal(nonce, nonce, plaintext, nil)
	return base64.RawURLEncoding.EncodeToString(ciphertext), nil
}

func (a *OIDCAuthenticator) unsealJSON(token string, dst any) error {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return err
	}
	nonceSize := a.aead.NonceSize()
	if len(raw) <= nonceSize {
		return errors.New("ciphertext too short")
	}
	plaintext, err := a.aead.Open(nil, raw[:nonceSize], raw[nonceSize:], nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(plaintext, dst)
}

func randomURLToken(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
