package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	defaultAddr         = ":18080"
	defaultClientID     = "clocktower-oidc"
	authCodeTTL         = 5 * time.Minute
	tokenTTL            = 1 * time.Hour
	shutdownTimeout     = 10 * time.Second
	maxFormBodyBytes    = 1 << 20 // 1 MiB
	maxJSONFileBytes    = 4 << 20 // 4 MiB
	oidcRSAKeyBits      = 2048
	maxAuthEntriesCount = 4096
)

// Options configures the local mock server for OIDC, Docker socket proxy, and OpenMeteo.
type Options struct {
	Addr                 string
	IssuerURL            string
	AuthDir              string
	DockerContainersFile string
	WeatherFile          string
	ClientID             string
	RedirectURI          string
	WidgetToken          string
	Logger               *slog.Logger
	Now                  func() time.Time
}

type authCodeEntry struct {
	Username      string
	ClientID      string
	RedirectURI   string
	Nonce         string
	CodeChallenge string
	ExpiresAt     time.Time
}

type accessTokenEntry struct {
	Username  string
	ExpiresAt time.Time
}

type mockServer struct {
	opts       Options
	logger     *slog.Logger
	now        func() time.Time
	privKey    *rsa.PrivateKey
	kid        string
	nB64       string
	eB64       string
	mu         sync.Mutex
	authCodes  map[string]authCodeEntry
	tokens     map[string]accessTokenEntry
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr))
}

func run(
	parentCtx context.Context,
	args []string,
	lookup func(string) (string, bool),
	stdout, stderr io.Writer,
) int {
	opts := loadOptionsFromEnv(lookup)

	fs := flag.NewFlagSet("mockserver", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.Addr, "addr", opts.Addr, "HTTP listen address (env: MOCK_ADDR)")
	fs.StringVar(&opts.IssuerURL, "issuer-url", opts.IssuerURL, "Base OIDC issuer URL (env: MOCK_ISSUER_URL)")
	fs.StringVar(&opts.AuthDir, "auth-dir", opts.AuthDir, "Directory containing userinfo-<user>.json files (env: MOCK_AUTH_DIR)")
	fs.StringVar(&opts.DockerContainersFile, "docker-containers", opts.DockerContainersFile, "Path to Docker containers JSON file (env: MOCK_DOCKER_CONTAINERS)")
	fs.StringVar(&opts.WeatherFile, "weather-file", opts.WeatherFile, "Path to OpenMeteo weather JSON file (env: MOCK_WEATHER_FILE)")
	fs.StringVar(&opts.ClientID, "client-id", opts.ClientID, "Allowed OIDC client_id (env: MOCK_OIDC_CLIENT_ID)")
	fs.StringVar(&opts.RedirectURI, "redirect-uri", opts.RedirectURI, "Optional allowed OIDC redirect_uri (env: MOCK_OIDC_REDIRECT_URI)")
	fs.StringVar(&opts.WidgetToken, "widget-token", opts.WidgetToken, "Optional token required for /mock/widgets/paperless-inbox.json (env: MOCK_WIDGET_TOKEN)")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	logger := slog.New(slog.NewJSONHandler(stdout, nil))
	opts.Logger = logger

	handler, err := NewHandler(opts)
	if err != nil {
		logger.Error("failed to initialize mockserver", slog.String("error", err.Error()))
		return 1
	}

	srv := &http.Server{
		Addr:              opts.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	sigCtx, stop := signal.NotifyContext(parentCtx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	return serveWithGracefulShutdown(sigCtx, srv, logger, shutdownTimeout)
}

func loadOptionsFromEnv(lookup func(string) (string, bool)) Options {
	get := func(key, fallback string) string {
		if lookup == nil {
			return fallback
		}
		if val, ok := lookup(key); ok && strings.TrimSpace(val) != "" {
			return strings.TrimSpace(val)
		}
		return fallback
	}

	return Options{
		Addr:                 get("MOCK_ADDR", defaultAddr),
		IssuerURL:            get("MOCK_ISSUER_URL", ""),
		AuthDir:              get("MOCK_AUTH_DIR", ""),
		DockerContainersFile: get("MOCK_DOCKER_CONTAINERS", ""),
		WeatherFile:          get("MOCK_WEATHER_FILE", ""),
		ClientID:             get("MOCK_OIDC_CLIENT_ID", defaultClientID),
		RedirectURI:          get("MOCK_OIDC_REDIRECT_URI", ""),
		WidgetToken:          get("MOCK_WIDGET_TOKEN", ""),
	}
}

func serveWithGracefulShutdown(ctx context.Context, srv *http.Server, logger *slog.Logger, timeout time.Duration) int {
	errCh := make(chan error, 1)
	go func() {
		logger.Info("mockserver starting", slog.String("addr", srv.Addr))
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("mockserver error", slog.String("error", err.Error()))
			return 1
		}
		return 0
	case <-ctx.Done():
		logger.Info("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("mockserver graceful shutdown failed", slog.String("error", err.Error()))
			return 1
		}
		if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("mockserver stopped with error", slog.String("error", err.Error()))
			return 1
		}
		logger.Info("mockserver stopped cleanly")
		return 0
	}
}

// NewHandler creates the HTTP handler for the mock server, generating an ephemeral RSA-2048 signing key in memory.
func NewHandler(opts Options) (http.Handler, error) {
	if strings.TrimSpace(opts.Addr) == "" {
		opts.Addr = defaultAddr
	}
	if strings.TrimSpace(opts.ClientID) == "" {
		opts.ClientID = defaultClientID
	}
	opts.IssuerURL = strings.TrimRight(strings.TrimSpace(opts.IssuerURL), "/")
	opts.AuthDir = strings.TrimSpace(opts.AuthDir)
	opts.DockerContainersFile = strings.TrimSpace(opts.DockerContainersFile)
	opts.WeatherFile = strings.TrimSpace(opts.WeatherFile)
	opts.RedirectURI = strings.TrimSpace(opts.RedirectURI)

	if opts.RedirectURI != "" {
		if _, err := validateAbsoluteHTTPURL(opts.RedirectURI); err != nil {
			return nil, fmt.Errorf("invalid configured redirect_uri: %w", err)
		}
	}

	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}

	privKey, err := rsa.GenerateKey(rand.Reader, oidcRSAKeyBits)
	if err != nil {
		return nil, fmt.Errorf("generate ephemeral rsa key: %w", err)
	}

	nBytes := privKey.N.Bytes()
	eBytes := big.NewInt(int64(privKey.E)).Bytes()
	kidSum := sha256.Sum256(nBytes)

	s := &mockServer{
		opts:      opts,
		logger:    logger,
		now:       now,
		privKey:   privKey,
		kid:       base64.RawURLEncoding.EncodeToString(kidSum[:8]),
		nB64:      base64.RawURLEncoding.EncodeToString(nBytes),
		eB64:      base64.RawURLEncoding.EncodeToString(eBytes),
		authCodes: make(map[string]authCodeEntry),
		tokens:    make(map[string]accessTokenEntry),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /.well-known/openid-configuration", s.handleDiscovery)
	mux.HandleFunc("GET /jwks", s.handleJWKS)
	mux.HandleFunc("GET /authorize", s.handleAuthorize)
	mux.HandleFunc("POST /token", s.handleToken)
	mux.HandleFunc("GET /userinfo", s.handleUserInfo)
	mux.HandleFunc("GET /end-session", s.handleEndSession)
	mux.HandleFunc("GET /containers/json", s.handleDockerContainers)
	mux.HandleFunc("GET /v1/forecast", s.handleWeatherForecast)
	mux.HandleFunc("GET /mock/widgets/paperless-inbox.json", s.handleMockPaperlessInbox)
	mux.HandleFunc("GET /mock/widgets/{name}", s.handleMockWidgetAsset)
	return mux, nil
}

func (s *mockServer) resolveIssuer(r *http.Request) string {
	if s.opts.IssuerURL != "" {
		return s.opts.IssuerURL
	}
	if r != nil && strings.TrimSpace(r.Host) != "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		return scheme + "://" + strings.TrimSpace(r.Host)
	}
	return "http://" + normalizeListenHostPort(s.opts.Addr)
}

func normalizeListenHostPort(addr string) string {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		trimmed = defaultAddr
	}
	host, port, err := net.SplitHostPort(trimmed)
	if err == nil && port != "" {
		if host == "" || host == "0.0.0.0" || host == "::" {
			host = "127.0.0.1"
		}
		return net.JoinHostPort(host, port)
	}
	return trimmed
}

func (s *mockServer) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *mockServer) handleDiscovery(w http.ResponseWriter, r *http.Request) {
	issuer := s.resolveIssuer(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                issuer,
		"authorization_endpoint":                issuer + "/authorize",
		"token_endpoint":                        issuer + "/token",
		"userinfo_endpoint":                     issuer + "/userinfo",
		"jwks_uri":                              issuer + "/jwks",
		"end_session_endpoint":                  issuer + "/end-session",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
	})
}

func (s *mockServer) handleJWKS(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"keys": []map[string]string{
			{
				"kty": "RSA",
				"use": "sig",
				"kid": s.kid,
				"alg": "RS256",
				"n":   s.nB64,
				"e":   s.eB64,
			},
		},
	})
}

func (s *mockServer) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	responseType := strings.TrimSpace(q.Get("response_type"))
	if responseType != "code" {
		writeOAuthError(w, http.StatusBadRequest, "unsupported_response_type", "response_type must be code")
		return
	}

	clientID := strings.TrimSpace(q.Get("client_id"))
	if clientID == "" || clientID != s.opts.ClientID {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client", "invalid or unknown client_id")
		return
	}

	redirectRaw := q.Get("redirect_uri")
	redirectURL, err := validateAbsoluteHTTPURL(redirectRaw)
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "redirect_uri must be a valid http or https URL")
		return
	}
	if s.opts.RedirectURI != "" && redirectRaw != s.opts.RedirectURI {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "redirect_uri does not match configured redirect_uri")
		return
	}

	codeChallenge := strings.TrimSpace(q.Get("code_challenge"))
	challengeMethod := strings.TrimSpace(q.Get("code_challenge_method"))
	if codeChallenge == "" || challengeMethod != "S256" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "PKCE S256 code_challenge is required")
		return
	}

	prompt := strings.TrimSpace(q.Get("prompt"))
	user := strings.TrimSpace(q.Get("user"))
	if prompt == "select" && user == "" {
		s.renderUserSelector(w, q)
		return
	}
	if user == "" {
		user = "alice"
	}
	if !isSupportedMockUser(user) {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "unsupported user parameter")
		return
	}

	code, err := randomURLToken(32)
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "failed to generate authorization code")
		return
	}

	now := s.now()
	s.mu.Lock()
	s.pruneExpiredLocked(now)
	s.authCodes[code] = authCodeEntry{
		Username:      user,
		ClientID:      clientID,
		RedirectURI:   redirectRaw,
		Nonce:         strings.TrimSpace(q.Get("nonce")),
		CodeChallenge: codeChallenge,
		ExpiresAt:     now.Add(authCodeTTL),
	}
	s.mu.Unlock()

	targetParams := redirectURL.Query()
	targetParams.Set("code", code)
	if state := strings.TrimSpace(q.Get("state")); state != "" {
		targetParams.Set("state", state)
	}
	redirectURL.RawQuery = targetParams.Encode()

	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, redirectURL.String(), http.StatusFound) // #nosec G710 -- redirect_uri validated as http/https URL with host and optional allowlist match
}

func (s *mockServer) renderUserSelector(w http.ResponseWriter, q url.Values) {
	buildLink := func(username string) string {
		params := make(url.Values, len(q))
		for k, v := range q {
			params[k] = append([]string(nil), v...)
		}
		params.Del("prompt")
		params.Set("user", username)
		return "/authorize?" + params.Encode()
	}

	aliceHref := html.EscapeString(buildLink("alice"))
	bobHref := html.EscapeString(buildLink("bob"))

	body := fmt.Sprintf(`<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>Clocktower Mock OIDC</title></head>
<body>
  <h1>Select Mock User</h1>
  <ul>
    <li><a href="%s">Sign in as alice (Admin)</a></li>
    <li><a href="%s">Sign in as bob (Member)</a></li>
  </ul>
</body>
</html>`, aliceHref, bobHref)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, body)
}

func (s *mockServer) handleToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "malformed token request body")
		return
	}

	if strings.TrimSpace(r.PostForm.Get("grant_type")) != "authorization_code" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "grant_type must be authorization_code")
		return
	}

	code := strings.TrimSpace(r.PostForm.Get("code"))
	redirectURI := strings.TrimSpace(r.PostForm.Get("redirect_uri"))
	verifier := strings.TrimSpace(r.PostForm.Get("code_verifier"))
	clientID := strings.TrimSpace(r.PostForm.Get("client_id"))
	if code == "" || redirectURI == "" || verifier == "" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "missing required token parameters")
		return
	}

	now := s.now()
	s.mu.Lock()
	entry, ok := s.authCodes[code]
	if ok {
		delete(s.authCodes, code) // single-use
	}
	s.pruneExpiredLocked(now)
	s.mu.Unlock()

	if !ok || !now.Before(entry.ExpiresAt) {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "invalid or expired authorization code")
		return
	}
	if clientID != "" && clientID != entry.ClientID {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "client_id mismatch")
		return
	}
	if redirectURI != entry.RedirectURI {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "redirect_uri mismatch")
		return
	}

	verifierHash := sha256.Sum256([]byte(verifier))
	computedChallenge := base64.RawURLEncoding.EncodeToString(verifierHash[:])
	if subtle.ConstantTimeCompare([]byte(computedChallenge), []byte(entry.CodeChallenge)) != 1 {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "PKCE code_verifier verification failed")
		return
	}

	claims, err := s.loadUserClaims(entry.Username)
	if err != nil {
		s.logger.WarnContext(r.Context(), "failed to load mock user claims", slog.String("user", entry.Username), slog.String("error", err.Error()))
		writeOAuthError(w, http.StatusServiceUnavailable, "temporarily_unavailable", "user claims unavailable")
		return
	}

	claims["iss"] = s.resolveIssuer(r)
	claims["aud"] = entry.ClientID
	claims["iat"] = now.Unix()
	claims["exp"] = now.Add(tokenTTL).Unix()
	if entry.Nonce != "" {
		claims["nonce"] = entry.Nonce
	}
	if _, hasSub := claims["sub"]; !hasSub {
		claims["sub"] = entry.Username
	}

	idToken, err := s.signJWT(claims)
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "failed to sign id_token")
		return
	}

	accessToken, err := randomURLToken(32)
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "failed to generate access_token")
		return
	}

	s.mu.Lock()
	s.tokens[accessToken] = accessTokenEntry{
		Username:  entry.Username,
		ExpiresAt: now.Add(tokenTTL),
	}
	s.mu.Unlock()

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": accessToken,
		"token_type":   "Bearer",
		"expires_in":   int64(tokenTTL.Seconds()),
		"id_token":     idToken,
	})
}

func (s *mockServer) handleUserInfo(w http.ResponseWriter, r *http.Request) {
	token, ok := bearerToken(r.Header.Get("Authorization"))
	if !ok {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_token", "missing bearer token")
		return
	}

	now := s.now()
	s.mu.Lock()
	entry, found := s.tokens[token]
	s.pruneExpiredLocked(now)
	s.mu.Unlock()

	if !found || !now.Before(entry.ExpiresAt) {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_token", "invalid or expired access token")
		return
	}

	claims, err := s.loadUserClaims(entry.Username)
	if err != nil {
		s.logger.WarnContext(r.Context(), "failed to load userinfo claims", slog.String("user", entry.Username), slog.String("error", err.Error()))
		writeOAuthError(w, http.StatusServiceUnavailable, "temporarily_unavailable", "userinfo unavailable")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, claims)
}

func (s *mockServer) handleEndSession(w http.ResponseWriter, r *http.Request) {
	postLogout := r.URL.Query().Get("post_logout_redirect_uri")
	if postLogout != "" {
		if !isValidPostLogoutRedirectURI(postLogout) {
			writeOAuthError(w, http.StatusBadRequest, "invalid_request", "invalid post_logout_redirect_uri")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, postLogout, http.StatusFound) // #nosec G710 -- post_logout_redirect_uri validated via isValidPostLogoutRedirectURI
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "<!doctype html><html lang=\"en\"><head><meta charset=\"utf-8\"><title>Signed Out</title></head><body><h1>Signed out</h1></body></html>")
}

func (s *mockServer) handleDockerContainers(w http.ResponseWriter, r *http.Request) {
	raw, err := readConfiguredJSONFile(s.opts.DockerContainersFile)
	if err != nil {
		s.logger.WarnContext(r.Context(), "docker containers file unavailable", slog.String("error", err.Error()))
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "docker containers unavailable"})
		return
	}
	writeRawJSON(w, http.StatusOK, raw)
}

func (s *mockServer) handleWeatherForecast(w http.ResponseWriter, r *http.Request) {
	raw, err := readConfiguredJSONFile(s.opts.WeatherFile)
	if err != nil {
		s.logger.WarnContext(r.Context(), "weather file unavailable", slog.String("error", err.Error()))
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "weather data unavailable"})
		return
	}
	writeRawJSON(w, http.StatusOK, raw)
}

func (s *mockServer) handleMockPaperlessInbox(w http.ResponseWriter, r *http.Request) {
	if expected := strings.TrimSpace(s.opts.WidgetToken); expected != "" {
		want := "Token " + expected
		got := strings.TrimSpace(r.Header.Get("Authorization"))
		if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":          4,
		"totalDocuments": 1248,
		"updatedAt":      s.now().UTC().Format(time.RFC3339),
	})
}

func (s *mockServer) handleMockWidgetAsset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.PathValue("name"))
	switch name {
	case "poster-andor.png":
		writeSamplePNG(w, color.RGBA{R: 32, G: 78, B: 122, A: 255}, color.RGBA{R: 224, G: 159, B: 62, A: 255})
	case "poster-severance.png":
		writeSamplePNG(w, color.RGBA{R: 20, G: 68, B: 74, A: 255}, color.RGBA{R: 132, G: 210, B: 197, A: 255})
	case "unsafe.svg":
		w.Header().Set("Content-Type", "image/svg+xml")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16" fill="red"/></svg>`)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "mock widget asset not found"})
	}
}

func writeSamplePNG(w http.ResponseWriter, bg, accent color.RGBA) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 96))
	for y := 0; y < 96; y++ {
		for x := 0; x < 64; x++ {
			if y >= 72 && x >= 8 && x < 56 {
				img.SetRGBA(x, y, accent)
			} else {
				img.SetRGBA(x, y, bg)
			}
		}
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_ = png.Encode(w, img)
}

func (s *mockServer) loadUserClaims(username string) (map[string]any, error) {
	if !isSupportedMockUser(username) {
		return nil, errors.New("unsupported user")
	}
	if s.opts.AuthDir == "" {
		return nil, errors.New("auth dir is not configured")
	}
	filename := "userinfo-" + username + ".json"
	f, err := os.OpenInRoot(s.opts.AuthDir, filename)
	if err != nil {
		return nil, fmt.Errorf("open userinfo file: %w", err)
	}
	defer func() {
		_ = f.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(f, maxJSONFileBytes))
	if err != nil {
		return nil, fmt.Errorf("read userinfo file: %w", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(data, &claims); err != nil {
		return nil, fmt.Errorf("decode userinfo file: %w", err)
	}
	if claims == nil {
		return nil, errors.New("userinfo file decoded to null")
	}
	return claims, nil
}

func readConfiguredJSONFile(path string) ([]byte, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, errors.New("file path not configured")
	}
	clean := filepath.Clean(trimmed)
	dir := filepath.Dir(clean)
	base := filepath.Base(clean)
	f, err := os.OpenInRoot(dir, base)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	defer func() {
		_ = f.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(f, maxJSONFileBytes))
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	if !json.Valid(data) {
		return nil, errors.New("file does not contain valid JSON")
	}
	return data, nil
}

func (s *mockServer) signJWT(claims map[string]any) (string, error) {
	headerBytes, err := json.Marshal(map[string]string{
		"alg": "RS256",
		"typ": "JWT",
		"kid": s.kid,
	})
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerBytes) + "." + base64.RawURLEncoding.EncodeToString(payloadBytes)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.privKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func (s *mockServer) pruneExpiredLocked(now time.Time) {
	for k, v := range s.authCodes {
		if !now.Before(v.ExpiresAt) {
			delete(s.authCodes, k)
		}
	}
	for k, v := range s.tokens {
		if !now.Before(v.ExpiresAt) {
			delete(s.tokens, k)
		}
	}
	if len(s.authCodes) > maxAuthEntriesCount {
		clear(s.authCodes)
	}
	if len(s.tokens) > maxAuthEntriesCount {
		clear(s.tokens)
	}
}

func isSupportedMockUser(user string) bool {
	return user == "alice" || user == "bob"
}

func hasUnsafeRedirectChars(raw string) bool {
	for _, r := range raw {
		if r < 0x20 || r == 0x7f || r == '\\' {
			return true
		}
	}
	return false
}

func validateAbsoluteHTTPURL(raw string) (*url.URL, error) {
	if raw == "" || hasUnsafeRedirectChars(raw) {
		return nil, errors.New("invalid URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || strings.TrimSpace(u.Host) == "" {
		return nil, errors.New("URL must use http or https with a non-empty host")
	}
	return u, nil
}

func isValidPostLogoutRedirectURI(raw string) bool {
	if raw == "" || hasUnsafeRedirectChars(raw) {
		return false
	}
	if strings.HasPrefix(raw, "/") {
		return !strings.HasPrefix(raw, "//")
	}
	_, err := validateAbsoluteHTTPURL(raw)
	return err == nil
}

func bearerToken(header string) (string, bool) {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	tok := strings.TrimSpace(parts[1])
	if tok == "" {
		return "", false
	}
	return tok, true
}

func randomURLToken(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeRawJSON(w http.ResponseWriter, status int, raw []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func writeOAuthError(w http.ResponseWriter, status int, code, description string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, map[string]string{
		"error":             code,
		"error_description": description,
	})
}
