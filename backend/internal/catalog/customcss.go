package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// MaxCustomCSSBytes caps custom.css at 512 KiB (524,288 bytes).
	MaxCustomCSSBytes = 524288
	// CustomCSSFallback is served with 200 OK when no valid custom.css is mounted.
	CustomCSSFallback = "/* clocktower: no custom.css mounted */\n"
)

// CustomCSSHandler serves an optional single runtime custom.css override with live
// mtime/size reload, SHA-256 ETag support, and a 512 KiB safety cap.
type CustomCSSHandler struct {
	path         string
	logger       *slog.Logger
	fallbackData []byte
	fallbackETag string

	mu         sync.RWMutex
	hasCached  bool
	cachedMod  time.Time
	cachedSize int64
	cachedInfo os.FileInfo
	cachedData []byte
	cachedETag string
}

// NewCustomCSSHandler creates a CustomCSSHandler for the configured custom.css path.
func NewCustomCSSHandler(path string, logger *slog.Logger) *CustomCSSHandler {
	if logger == nil {
		logger = slog.Default()
	}
	fallback := []byte(CustomCSSFallback)
	return &CustomCSSHandler{
		path:         strings.TrimSpace(path),
		logger:       logger,
		fallbackData: fallback,
		fallbackETag: formatSHA256ETag(fallback),
	}
}

// ServeHTTP serves GET /custom.css (and HEAD /custom.css) with caching headers and
// If-None-Match 304 support.
func (h *CustomCSSHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, etag := h.resolve()

	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", etag)

	if r != nil && ifNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r != nil && r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

func (h *CustomCSSHandler) resolve() ([]byte, string) {
	if h.path == "" {
		return h.fallbackData, h.fallbackETag
	}

	info, err := os.Stat(h.path)
	if err != nil {
		h.logger.Warn("custom.css unavailable; serving fallback", "path", h.path, "error", err)
		h.invalidateCache()
		return h.fallbackData, h.fallbackETag
	}
	if !info.Mode().IsRegular() {
		h.logger.Warn("custom.css is not a regular file; serving fallback", "path", h.path)
		h.invalidateCache()
		return h.fallbackData, h.fallbackETag
	}
	if info.Size() > MaxCustomCSSBytes {
		h.logger.Warn("custom.css exceeds maximum size; serving fallback",
			"path", h.path,
			"size", info.Size(),
			"maxBytes", MaxCustomCSSBytes,
		)
		h.invalidateCache()
		return h.fallbackData, h.fallbackETag
	}

	h.mu.RLock()
	if h.hasCached && os.SameFile(info, h.cachedInfo) && info.ModTime().Equal(h.cachedMod) && info.Size() == h.cachedSize {
		data := h.cachedData
		etag := h.cachedETag
		h.mu.RUnlock()
		return data, etag
	}
	h.mu.RUnlock()

	h.mu.Lock()
	defer h.mu.Unlock()

	info, err = os.Stat(h.path)
	if err != nil {
		h.logger.Warn("custom.css unavailable; serving fallback", "path", h.path, "error", err)
		h.hasCached = false
		return h.fallbackData, h.fallbackETag
	}
	if !info.Mode().IsRegular() || info.Size() > MaxCustomCSSBytes {
		h.logger.Warn("custom.css invalid or exceeds maximum size; serving fallback",
			"path", h.path,
			"size", info.Size(),
			"maxBytes", MaxCustomCSSBytes,
		)
		h.hasCached = false
		return h.fallbackData, h.fallbackETag
	}

	if h.hasCached && os.SameFile(info, h.cachedInfo) && info.ModTime().Equal(h.cachedMod) && info.Size() == h.cachedSize {
		return h.cachedData, h.cachedETag
	}

	cleanPath := filepath.Clean(h.path)
	// #nosec G304 -- cleanPath comes from operator-configured CLOCKTOWER_CUSTOM_CSS_PATH.
	f, err := os.Open(cleanPath)
	if err != nil {
		h.logger.Warn("failed to open custom.css; serving fallback", "path", h.path, "error", err)
		h.hasCached = false
		return h.fallbackData, h.fallbackETag
	}
	defer func() {
		_ = f.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(f, MaxCustomCSSBytes+1))
	if err != nil {
		h.logger.Warn("failed to read custom.css; serving fallback", "path", h.path, "error", err)
		h.hasCached = false
		return h.fallbackData, h.fallbackETag
	}
	if len(data) > MaxCustomCSSBytes {
		h.logger.Warn("custom.css exceeds maximum size during read; serving fallback",
			"path", h.path,
			"maxBytes", MaxCustomCSSBytes,
		)
		h.hasCached = false
		return h.fallbackData, h.fallbackETag
	}

	etag := formatSHA256ETag(data)
	h.hasCached = true
	h.cachedMod = info.ModTime()
	h.cachedSize = info.Size()
	h.cachedInfo = info
	h.cachedData = data
	h.cachedETag = etag
	return data, etag
}

func (h *CustomCSSHandler) invalidateCache() {
	h.mu.Lock()
	h.hasCached = false
	h.cachedInfo = nil
	h.cachedData = nil
	h.cachedETag = ""
	h.mu.Unlock()
}

func formatSHA256ETag(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

func ifNoneMatchMatches(headerVal, etag string) bool {
	if strings.TrimSpace(headerVal) == "" {
		return false
	}
	for part := range strings.SplitSeq(headerVal, ",") {
		cand := strings.TrimSpace(part)
		if cand == "*" || cand == etag || strings.TrimPrefix(cand, "W/") == etag {
			return true
		}
	}
	return false
}
