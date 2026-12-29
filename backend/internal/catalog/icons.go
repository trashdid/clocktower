package catalog

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/clocktower/clocktower/internal/api"
)

const maxIconFilenameLen = 128

var iconFilenamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

var allowedIconMIMETypes = map[string]string{
	".svg":  "image/svg+xml",
	".png":  "image/png",
	".webp": "image/webp",
}

// ValidateIconFilename validates that name is a safe single-segment icon filename
// with an allowed extension (.svg, .png, .webp) and returns its MIME type.
func ValidateIconFilename(name string) (string, bool) {
	if len(name) < 1 || len(name) > maxIconFilenameLen {
		return "", false
	}
	if name == "." || strings.Contains(name, "..") {
		return "", false
	}
	if !iconFilenamePattern.MatchString(name) {
		return "", false
	}
	ext := strings.ToLower(filepath.Ext(name))
	mimeType, ok := allowedIconMIMETypes[ext]
	if !ok {
		return "", false
	}
	return mimeType, true
}

// IconHandler serves runtime-mounted icon assets from a read-only icons directory.
type IconHandler struct {
	iconsDir string
	logger   *slog.Logger
}

// NewIconHandler creates an IconHandler backed by iconsDir.
func NewIconHandler(iconsDir string, logger *slog.Logger) *IconHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &IconHandler{
		iconsDir: strings.TrimSpace(iconsDir),
		logger:   logger,
	}
}

// ServeIcon handles GET /icons/{filename} with strict filename validation and
// symlink containment checks.
func (h *IconHandler) ServeIcon(w http.ResponseWriter, r *http.Request, filename string) {
	mimeType, ok := ValidateIconFilename(filename)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "invalid_icon_filename", "Invalid icon filename")
		return
	}

	if h.iconsDir == "" {
		writeJSONError(w, http.StatusNotFound, "icon_not_found", "Icon not found")
		return
	}

	baseDir, err := filepath.EvalSymlinks(filepath.Clean(h.iconsDir))
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "icon_not_found", "Icon not found")
		return
	}
	baseInfo, err := os.Stat(baseDir)
	if err != nil || !baseInfo.IsDir() {
		writeJSONError(w, http.StatusNotFound, "icon_not_found", "Icon not found")
		return
	}

	candidate := filepath.Join(baseDir, filename)
	if _, err := os.Lstat(candidate); err != nil {
		writeJSONError(w, http.StatusNotFound, "icon_not_found", "Icon not found")
		return
	}

	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "icon_not_found", "Icon not found")
		return
	}

	rel, err := filepath.Rel(baseDir, resolved)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		h.logger.Warn("rejected icon symlink escape attempt", "filename", filename)
		writeJSONError(w, http.StatusNotFound, "icon_not_found", "Icon not found")
		return
	}

	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		writeJSONError(w, http.StatusNotFound, "icon_not_found", "Icon not found")
		return
	}

	f, err := os.OpenInRoot(baseDir, rel)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "icon_not_found", "Icon not found")
		return
	}
	defer func() {
		_ = f.Close()
	}()

	data, err := io.ReadAll(f)
	if err != nil {
		h.logger.Warn("failed to read icon file", "filename", filename, "error", err)
		writeJSONError(w, http.StatusNotFound, "icon_not_found", "Icon not found")
		return
	}

	etag := formatSHA256ETag(data)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", etag)

	if r != nil && ifNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", mimeType)
	w.WriteHeader(http.StatusOK)
	if r != nil && r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(api.ErrorResponse{
		Code:    code,
		Message: message,
	})
}
