package widgets

import (
	"bytes"
	"container/list"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/catalog"
)

const (
	defaultMediaRefTTL      = 1 * time.Hour
	defaultMediaCacheTTL    = 5 * time.Minute
	mediaCacheControlHeader = "private, max-age=300"
	mediaCSPHeader          = "default-src 'none'; sandbox"
)

var allowedRasterMIMEs = map[string]struct{}{
	"image/png":  {},
	"image/jpeg": {},
	"image/webp": {},
	"image/gif":  {},
	"image/avif": {},
}

type mediaRefPayload struct {
	URL string `json:"u"`
	Exp int64  `json:"e"`
}

type cachedMedia struct {
	body        []byte
	contentType string
	expiresAt   time.Time
}

type lruEntry struct {
	key  string
	item cachedMedia
	size int64
}

type mediaLRUCache struct {
	mu           sync.Mutex
	maxBytes     int64
	currentBytes int64
	order        *list.List // front = most recently used
	items        map[string]*list.Element
}

func newMediaLRUCache(maxBytes int64) *mediaLRUCache {
	if maxBytes <= 0 {
		maxBytes = 16 * 1024 * 1024
	}
	return &mediaLRUCache{
		maxBytes: maxBytes,
		order:    list.New(),
		items:    make(map[string]*list.Element),
	}
}

func (c *mediaLRUCache) Get(key string, now time.Time) (cachedMedia, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, ok := c.items[key]
	if !ok {
		return cachedMedia{}, false
	}
	ent := elem.Value.(*lruEntry)
	if !now.Before(ent.item.expiresAt) {
		c.removeElementLocked(elem)
		return cachedMedia{}, false
	}
	c.order.MoveToFront(elem)
	return ent.item, true
}

func (c *mediaLRUCache) Put(key string, item cachedMedia) {
	size := int64(len(item.body))
	if size > c.maxBytes {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if existing, ok := c.items[key]; ok {
		c.removeElementLocked(existing)
	}
	for c.currentBytes+size > c.maxBytes && c.order.Len() > 0 {
		c.removeElementLocked(c.order.Back())
	}
	ent := &lruEntry{key: key, item: item, size: size}
	elem := c.order.PushFront(ent)
	c.items[key] = elem
	c.currentBytes += size
}

func (c *mediaLRUCache) removeElementLocked(elem *list.Element) {
	if elem == nil {
		return
	}
	c.order.Remove(elem)
	ent := elem.Value.(*lruEntry)
	delete(c.items, ent.key)
	c.currentBytes -= ent.size
	if c.currentBytes < 0 {
		c.currentBytes = 0
	}
}

func (c *mediaLRUCache) BytesUsed() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.currentBytes
}

type mediaFlight struct {
	done      chan struct{}
	item      cachedMedia
	status    int
	errResp   *api.ErrorResponse
	cancelled bool
}

// MediaProxy mints opaque AEAD-bound item references and proxies allowlisted
// raster images with SVG blocking, nosniff headers, per-image caps, and a
// byte-bounded LRU cache.
type MediaProxy struct {
	aead          cipher.AEAD
	refTTL        time.Duration
	cacheTTL      time.Duration
	timeout       time.Duration
	maxImageBytes int64
	baseClient    *http.Client
	cache         *mediaLRUCache
	logger        *slog.Logger
	now           func() time.Time

	flightMu sync.Mutex
	inFlight map[string]*mediaFlight
}

// NewMediaProxy initializes a hardened MediaProxy. If secret is empty, an
// ephemeral random 32-byte key is generated in memory.
func NewMediaProxy(
	secret string,
	timeout time.Duration,
	maxImageBytes int64,
	cacheMaxBytes int64,
	baseClient *http.Client,
	logger *slog.Logger,
	now func() time.Time,
) (*MediaProxy, error) {
	var key [32]byte
	if strings.TrimSpace(secret) != "" {
		key = sha256.Sum256([]byte("clocktower-widget-media-ref-v1\x00" + secret))
	} else {
		if _, err := rand.Read(key[:]); err != nil {
			return nil, fmt.Errorf("generate ephemeral media ref key: %w", err)
		}
	}

	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("init media ref cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init media ref gcm: %w", err)
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	if maxImageBytes <= 0 {
		maxImageBytes = 2 * 1024 * 1024
	}
	if logger == nil {
		logger = slog.Default()
	}
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &MediaProxy{
		aead:          aead,
		refTTL:        defaultMediaRefTTL,
		cacheTTL:      defaultMediaCacheTTL,
		timeout:       timeout,
		maxImageBytes: maxImageBytes,
		baseClient:    baseClient,
		cache:         newMediaLRUCache(cacheMaxBytes),
		logger:        logger,
		now:           now,
		inFlight:      make(map[string]*mediaFlight),
	}, nil
}

// MintRefURL encrypts rawURL into an opaque AEAD-bound media proxy URL if
// rawURL's origin is allowlisted on w.MediaProxy.
func (mp *MediaProxy) MintRefURL(w catalog.Widget, username, rawURL string) (string, bool) {
	if !w.AllowsMediaOrigin(rawURL) {
		return "", false
	}
	sanitized := sanitizeHTTPURL(rawURL)
	if sanitized == nil {
		return "", false
	}
	token, err := mp.encodeRef(w, username, *sanitized)
	if err != nil {
		return "", false
	}
	return "/api/v1/widgets/" + url.PathEscape(w.ID) + "/media?ref=" + url.QueryEscape(token), true
}

func (mp *MediaProxy) encodeRef(w catalog.Widget, username, rawURL string) (string, error) {
	payload, err := json.Marshal(mediaRefPayload{
		URL: rawURL,
		Exp: mp.now().UTC().Add(mp.refTTL).Unix(),
	})
	if err != nil {
		return "", err
	}
	nonce := make([]byte, mp.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	aad := refAAD(w, username)
	sealed := mp.aead.Seal(nonce, nonce, payload, aad)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

func (mp *MediaProxy) decodeRef(w catalog.Widget, username, token string) (string, int, *api.ErrorResponse) {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" || len(trimmed) > 2048 {
		return "", http.StatusBadRequest, &api.ErrorResponse{
			Code:    "invalid_media_ref",
			Message: "Invalid media reference",
		}
	}
	raw, err := base64.RawURLEncoding.DecodeString(trimmed)
	if err != nil || len(raw) < mp.aead.NonceSize()+mp.aead.Overhead() {
		return "", http.StatusBadRequest, &api.ErrorResponse{
			Code:    "invalid_media_ref",
			Message: "Invalid media reference",
		}
	}
	nonceSize := mp.aead.NonceSize()
	nonce := raw[:nonceSize]
	ciphertext := raw[nonceSize:]

	plain, err := mp.aead.Open(nil, nonce, ciphertext, refAAD(w, username))
	if err != nil {
		return "", http.StatusForbidden, &api.ErrorResponse{
			Code:    "forbidden_media_ref",
			Message: "Media reference is invalid for this widget or user",
		}
	}

	var p mediaRefPayload
	if err := json.Unmarshal(plain, &p); err != nil || p.URL == "" {
		return "", http.StatusBadRequest, &api.ErrorResponse{
			Code:    "invalid_media_ref",
			Message: "Invalid media reference payload",
		}
	}
	if mp.now().UTC().Unix() > p.Exp {
		return "", http.StatusBadRequest, &api.ErrorResponse{
			Code:    "expired_media_ref",
			Message: "Media reference has expired",
		}
	}
	if !w.AllowsMediaOrigin(p.URL) {
		return "", http.StatusForbidden, &api.ErrorResponse{
			Code:    "disallowed_media_origin",
			Message: "Media origin is not allowlisted for this widget",
		}
	}
	return p.URL, 0, nil
}

func refAAD(w catalog.Widget, username string) []byte {
	boundUser := "*"
	if w.PerUser {
		boundUser = username
	}
	return []byte(w.ID + "\x00" + boundUser)
}

// Fetch resolves ref, checks the byte-bounded LRU cache, coalesces concurrent
// fetches, blocks SVG/non-raster responses, and enforces the per-image cap.
func (mp *MediaProxy) Fetch(ctx context.Context, w catalog.Widget, username, ref string) ([]byte, string, int, *api.ErrorResponse) {
	if ctx == nil {
		ctx = context.Background()
	}
	upstreamURL, errStatus, errResp := mp.decodeRef(w, username, ref)
	if errResp != nil {
		return nil, "", errStatus, errResp
	}

	cacheKey := mediaCacheKey(w, upstreamURL)
	if item, ok := mp.cache.Get(cacheKey, mp.now().UTC()); ok {
		return item.body, item.contentType, http.StatusOK, nil
	}

	for {
		if ctx.Err() != nil {
			return nil, "", http.StatusBadGateway, &api.ErrorResponse{
				Code:    "media_fetch_cancelled",
				Message: "Media request cancelled",
			}
		}

		mp.flightMu.Lock()
		if item, ok := mp.cache.Get(cacheKey, mp.now().UTC()); ok {
			mp.flightMu.Unlock()
			return item.body, item.contentType, http.StatusOK, nil
		}
		if flight, ok := mp.inFlight[cacheKey]; ok {
			mp.flightMu.Unlock()
			select {
			case <-flight.done:
				if flight.cancelled {
					continue
				}
				return flight.item.body, flight.item.contentType, flight.status, flight.errResp
			case <-ctx.Done():
				return nil, "", http.StatusBadGateway, &api.ErrorResponse{
					Code:    "media_fetch_cancelled",
					Message: "Media request cancelled",
				}
			}
		}

		flight := &mediaFlight{done: make(chan struct{})}
		mp.inFlight[cacheKey] = flight
		mp.flightMu.Unlock()

		item, status, fErr, cancelled := mp.runFetch(ctx, cacheKey, w, upstreamURL, flight)
		if cancelled {
			return nil, "", http.StatusBadGateway, &api.ErrorResponse{
				Code:    "media_fetch_cancelled",
				Message: "Media request cancelled",
			}
		}
		return item.body, item.contentType, status, fErr
	}
}

func (mp *MediaProxy) runFetch(
	ctx context.Context,
	cacheKey string,
	w catalog.Widget,
	upstreamURL string,
	flight *mediaFlight,
) (cachedMedia, int, *api.ErrorResponse, bool) {
	completed := false
	defer func() {
		if !completed {
			mp.flightMu.Lock()
			if cur, ok := mp.inFlight[cacheKey]; ok && cur == flight {
				delete(mp.inFlight, cacheKey)
			}
			flight.cancelled = true
			close(flight.done)
			mp.flightMu.Unlock()
		}
	}()

	item, status, errResp := mp.fetchUpstream(ctx, w, upstreamURL)
	if ctx.Err() != nil && errResp != nil {
		return cachedMedia{}, status, errResp, true
	}
	if errResp == nil {
		mp.cache.Put(cacheKey, item)
	}

	mp.flightMu.Lock()
	flight.item = item
	flight.status = status
	flight.errResp = errResp
	if cur, ok := mp.inFlight[cacheKey]; ok && cur == flight {
		delete(mp.inFlight, cacheKey)
	}
	close(flight.done)
	completed = true
	mp.flightMu.Unlock()

	return item, status, errResp, false
}

func (mp *MediaProxy) fetchUpstream(ctx context.Context, w catalog.Widget, upstreamURL string) (cachedMedia, int, *api.ErrorResponse) {
	reqCtx, cancel := context.WithTimeout(ctx, mp.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, upstreamURL, nil)
	if err != nil {
		return cachedMedia{}, http.StatusBadGateway, &api.ErrorResponse{
			Code:    "media_upstream_error",
			Message: "Failed to construct media request",
		}
	}
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/jpeg,image/gif")

	headers := resolveMediaHeaders(w, upstreamURL)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	client := cloneClientWithSafeRedirect(mp.baseClient, mp.timeout, headers)
	resp, err := client.Do(req) // #nosec G704 -- upstreamURL comes from AEAD-verified server-issued ref and allowlisted origin
	if err != nil {
		reason := classifyUpstreamError(err)
		mp.logger.Warn("widget media upstream fetch failed", slog.String("widget_id", w.ID), slog.String("reason", reason))
		return cachedMedia{}, http.StatusBadGateway, &api.ErrorResponse{
			Code:    "media_upstream_error",
			Message: reason,
		}
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode == http.StatusNotFound {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return cachedMedia{}, http.StatusNotFound, &api.ErrorResponse{
			Code:    "media_not_found",
			Message: "Media asset not found",
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		mp.logger.Warn("widget media upstream non-2xx", slog.String("widget_id", w.ID), slog.Int("status", resp.StatusCode))
		return cachedMedia{}, http.StatusBadGateway, &api.ErrorResponse{
			Code:    "media_upstream_error",
			Message: "Upstream media request failed",
		}
	}

	if ct := strings.TrimSpace(resp.Header.Get("Content-Type")); ct != "" {
		mediaType, _, parseErr := mime.ParseMediaType(ct)
		if parseErr == nil {
			mediaType = strings.ToLower(mediaType)
			if mediaType == "image/svg+xml" {
				return cachedMedia{}, http.StatusUnsupportedMediaType, &api.ErrorResponse{
					Code:    "unsupported_media_type",
					Message: "SVG images are not permitted through the media proxy",
				}
			}
			if _, ok := allowedRasterMIMEs[mediaType]; !ok && mediaType != "application/octet-stream" {
				return cachedMedia{}, http.StatusUnsupportedMediaType, &api.ErrorResponse{
					Code:    "unsupported_media_type",
					Message: "Only raster image MIME types are permitted",
				}
			}
		}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, mp.maxImageBytes+1))
	if err != nil {
		mp.logger.Warn("widget media read failed", slog.String("widget_id", w.ID))
		return cachedMedia{}, http.StatusBadGateway, &api.ErrorResponse{
			Code:    "media_upstream_error",
			Message: "Failed to read upstream media",
		}
	}
	if int64(len(body)) > mp.maxImageBytes {
		return cachedMedia{}, http.StatusBadGateway, &api.ErrorResponse{
			Code:    "media_too_large",
			Message: "Upstream image exceeded maximum allowed size",
		}
	}

	validatedMIME, ok := sniffAllowedRasterMIME(body, resp.Header.Get("Content-Type"))
	if !ok {
		return cachedMedia{}, http.StatusUnsupportedMediaType, &api.ErrorResponse{
			Code:    "unsupported_media_type",
			Message: "Only safe raster images are permitted through the media proxy",
		}
	}

	return cachedMedia{
		body:        body,
		contentType: validatedMIME,
		expiresAt:   mp.now().UTC().Add(mp.cacheTTL),
	}, http.StatusOK, nil
}

func resolveMediaHeaders(w catalog.Widget, upstreamURL string) map[string]string {
	if w.MediaProxy != nil && len(w.MediaProxy.Headers) > 0 {
		return w.MediaProxy.Headers
	}
	if w.HTTP != nil && len(w.HTTP.Headers) > 0 {
		httpOrigin, ok1 := catalog.NormalizeOrigin(w.HTTP.URL)
		imgOrigin, ok2 := catalog.NormalizeOrigin(upstreamURL)
		if ok1 && ok2 && httpOrigin == imgOrigin {
			return w.HTTP.Headers
		}
	}
	return nil
}

func mediaCacheKey(w catalog.Widget, upstreamURL string) string {
	sum := sha256.Sum256([]byte(w.ID + "\x00" + w.ConfigFingerprint + "\x00" + upstreamURL))
	return hex.EncodeToString(sum[:])
}

func sniffAllowedRasterMIME(body []byte, headerCT string) (string, bool) {
	if len(body) == 0 {
		return "", false
	}
	// Explicitly block SVG/XML/HTML signatures even if Content-Type claims image/png.
	prefix := bytes.TrimSpace(body)
	if len(prefix) > 256 {
		prefix = prefix[:256]
	}
	lower := strings.ToLower(string(prefix))
	if strings.HasPrefix(lower, "<svg") ||
		strings.HasPrefix(lower, "<?xml") ||
		strings.HasPrefix(lower, "<!doctype") ||
		strings.HasPrefix(lower, "<html") ||
		strings.HasPrefix(lower, "<script") {
		return "", false
	}

	// Check AVIF ISO BMFF magic bytes ("ftypavif" / "ftypavis" at offset 4).
	if len(body) >= 12 && string(body[4:8]) == "ftyp" {
		brand := string(body[8:12])
		if brand == "avif" || brand == "avis" {
			return "image/avif", true
		}
	}

	detected := strings.ToLower(http.DetectContentType(body))
	if _, ok := allowedRasterMIMEs[detected]; ok {
		return detected, true
	}

	if headerCT != "" {
		if mediaType, _, err := mime.ParseMediaType(headerCT); err == nil {
			mediaType = strings.ToLower(mediaType)
			if mediaType == "image/avif" {
				// Reject AVIF header if bytes do not match ISO BMFF ftyp box above.
				return "", false
			}
		}
	}

	return "", false
}
