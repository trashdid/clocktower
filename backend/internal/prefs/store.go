package prefs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

const (
	MaxFavorites        = 8
	MaxBodyBytes        = 16 * 1024
	maxStoredFileBytes  = 64 * 1024
	MaxCollapsedEntries = 256
	MaxWidgetEntries    = 128
	MaxIDLen            = 128
	MaxUsernameLen      = 240
)

var (
	usernamePattern       = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	ErrInvalidUsername    = errors.New("invalid username for preferences")
	ErrValidation         = errors.New("invalid preferences payload")
	ErrStorageUnavailable = errors.New("preferences storage unavailable")
)

// Options configures a per-user preferences Store.
type Options struct {
	// Dir is the writable directory where <username>.json files are stored atomically.
	// When empty, Store falls back to an in-memory per-user map so read_only: true
	// deployments without a /data mount continue syncing across tabs/sessions cleanly.
	Dir    string
	Logger *slog.Logger
	Now    func() time.Time
}

// Store persists per-user Clocktower preferences keyed strictly by authenticated username.
type Store struct {
	dir    string
	logger *slog.Logger
	now    func() time.Time

	mu     sync.Mutex
	memory map[string]api.UserPreferencesResponse
}

// NewStore constructs a preferences Store backed by Dir (when non-empty) or memory.
func NewStore(opts Options) *Store {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		logger.Info("CLOCKTOWER_PREFS_DIR is unset; user preferences will be stored in memory only (mount /data:rw and set CLOCKTOWER_PREFS_DIR=/data/prefs for persistence across restarts)")
	}
	return &Store{
		dir:    dir,
		logger: logger,
		now:    nowFn,
		memory: make(map[string]api.UserPreferencesResponse),
	}
}

// DefaultPreferences returns a fresh default UserPreferencesResponse with UpdatedAt=nil.
func DefaultPreferences() api.UserPreferencesResponse {
	return api.UserPreferencesResponse{
		Favorites:         []string{},
		CollapsedGroups:   map[string]bool{},
		PrivacyMode:       false,
		LandingPreference: api.Auto,
		UpdatedAt:         nil,
	}
}

// Get loads persisted preferences for username, returning defaults when none exist yet.
func (s *Store) Get(ctx context.Context, username string) (api.UserPreferencesResponse, error) {
	if ctx != nil && ctx.Err() != nil {
		return DefaultPreferences(), fmt.Errorf("%w: request cancelled", ErrStorageUnavailable)
	}
	if !isSafeUsername(username) {
		return DefaultPreferences(), ErrInvalidUsername
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.dir == "" {
		stored, ok := s.memory[username]
		if !ok {
			return DefaultPreferences(), nil
		}
		return cloneResponse(stored), nil
	}

	return s.readFromDiskLocked(username)
}

// Patch validates and merges non-nil fields in req into username's preferences,
// persisting atomically to disk when Dir is configured.
func (s *Store) Patch(ctx context.Context, username string, req api.UserPreferencesUpdateRequest) (api.UserPreferencesResponse, error) {
	if ctx != nil && ctx.Err() != nil {
		return DefaultPreferences(), fmt.Errorf("%w: request cancelled", ErrStorageUnavailable)
	}
	if !isSafeUsername(username) {
		return DefaultPreferences(), ErrInvalidUsername
	}

	// Validate incoming payload before locking or reading storage.
	validatedFavorites, hasFavorites, err := validateIDList(req.Favorites, MaxFavorites, "favorites")
	if err != nil {
		return DefaultPreferences(), err
	}
	validatedCollapsed, hasCollapsed, err := validateBoolMap(req.CollapsedGroups, MaxCollapsedEntries, "collapsedGroups")
	if err != nil {
		return DefaultPreferences(), err
	}
	validatedWidgetOrder, hasWidgetOrder, err := validateIDList(req.WidgetOrder, MaxWidgetEntries, "widgetOrder")
	if err != nil {
		return DefaultPreferences(), err
	}
	validatedEnabledWidgets, hasEnabledWidgets, err := validateBoolMap(req.EnabledWidgets, MaxWidgetEntries, "enabledWidgets")
	if err != nil {
		return DefaultPreferences(), err
	}
	var landing api.LandingPreference
	hasLanding := req.LandingPreference != nil
	if hasLanding {
		if !req.LandingPreference.Valid() {
			return DefaultPreferences(), fmt.Errorf("%w: invalid landingPreference %q", ErrValidation, *req.LandingPreference)
		}
		landing = *req.LandingPreference
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var current api.UserPreferencesResponse
	if s.dir == "" {
		if stored, ok := s.memory[username]; ok {
			current = cloneResponse(stored)
		} else {
			current = DefaultPreferences()
		}
	} else {
		loaded, loadErr := s.readFromDiskLocked(username)
		if loadErr != nil {
			if errors.Is(loadErr, ErrInvalidUsername) {
				return DefaultPreferences(), loadErr
			}
			// If reading an existing file fails with I/O error, refuse to overwrite blind.
			return DefaultPreferences(), loadErr
		}
		current = loaded
	}

	if hasFavorites {
		current.Favorites = validatedFavorites
	}
	if hasCollapsed {
		current.CollapsedGroups = validatedCollapsed
	}
	if req.PrivacyMode != nil {
		current.PrivacyMode = *req.PrivacyMode
	}
	if hasLanding {
		current.LandingPreference = landing
	}
	if hasWidgetOrder {
		cp := make([]string, len(validatedWidgetOrder))
		copy(cp, validatedWidgetOrder)
		current.WidgetOrder = &cp
	}
	if hasEnabledWidgets {
		cp := cloneBoolMap(validatedEnabledWidgets)
		current.EnabledWidgets = &cp
	}

	now := s.now().UTC()
	current.UpdatedAt = &now
	current = cloneResponse(current)

	if s.dir == "" {
		s.memory[username] = cloneResponse(current)
		return current, nil
	}

	if err := s.writeToDiskLocked(username, current); err != nil {
		return DefaultPreferences(), err
	}
	return current, nil
}

func (s *Store) readFromDiskLocked(username string) (api.UserPreferencesResponse, error) {
	cleanDir := filepath.Clean(s.dir)
	dirInfo, err := os.Stat(cleanDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return DefaultPreferences(), nil
		}
		s.logger.Warn("failed to stat preferences directory", slog.String("error", err.Error()))
		return DefaultPreferences(), fmt.Errorf("%w: stat preferences dir", ErrStorageUnavailable)
	}
	if !dirInfo.IsDir() {
		s.logger.Warn("preferences path is not a directory")
		return DefaultPreferences(), fmt.Errorf("%w: preferences path is not a directory", ErrStorageUnavailable)
	}

	baseDir, err := filepath.EvalSymlinks(cleanDir)
	if err != nil {
		s.logger.Warn("failed to resolve preferences directory", slog.String("error", err.Error()))
		return DefaultPreferences(), fmt.Errorf("%w: resolve preferences dir", ErrStorageUnavailable)
	}

	filename := username + ".json"
	candidate := filepath.Join(baseDir, filename)
	if _, err := os.Lstat(candidate); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return DefaultPreferences(), nil
		}
		s.logger.Warn("failed to lstat user preferences file", slog.String("error", err.Error()))
		return DefaultPreferences(), fmt.Errorf("%w: stat user preferences", ErrStorageUnavailable)
	}

	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		s.logger.Warn("failed to resolve user preferences symlink", slog.String("error", err.Error()))
		return DefaultPreferences(), fmt.Errorf("%w: resolve user preferences", ErrStorageUnavailable)
	}
	rel, err := filepath.Rel(baseDir, resolved)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		s.logger.Warn("rejected user preferences symlink escape attempt")
		return DefaultPreferences(), fmt.Errorf("%w: path containment violation", ErrStorageUnavailable)
	}

	info, err := os.Stat(resolved)
	if err != nil {
		s.logger.Warn("failed to stat resolved preferences file", slog.String("error", err.Error()))
		return DefaultPreferences(), fmt.Errorf("%w: stat user preferences", ErrStorageUnavailable)
	}
	if !info.Mode().IsRegular() {
		s.logger.Warn("rejected non-regular preferences file")
		return DefaultPreferences(), fmt.Errorf("%w: preferences entry is not a regular file", ErrStorageUnavailable)
	}
	if info.Size() > maxStoredFileBytes {
		s.logger.Warn("user preferences file exceeds size limit; returning defaults", slog.Int64("size", info.Size()))
		return DefaultPreferences(), nil
	}

	f, err := os.OpenInRoot(baseDir, rel)
	if err != nil {
		s.logger.Warn("failed to open user preferences file", slog.String("error", err.Error()))
		return DefaultPreferences(), fmt.Errorf("%w: open user preferences", ErrStorageUnavailable)
	}
	defer func() {
		_ = f.Close()
	}()

	raw, err := io.ReadAll(io.LimitReader(f, maxStoredFileBytes+1))
	if err != nil {
		s.logger.Warn("failed to read user preferences file", slog.String("error", err.Error()))
		return DefaultPreferences(), fmt.Errorf("%w: read user preferences", ErrStorageUnavailable)
	}
	if int64(len(raw)) > maxStoredFileBytes {
		s.logger.Warn("user preferences file exceeded size limit while reading; returning defaults")
		return DefaultPreferences(), nil
	}

	var stored api.UserPreferencesResponse
	if err := json.Unmarshal(raw, &stored); err != nil {
		s.logger.Warn("corrupt user preferences JSON; returning defaults", slog.String("error", err.Error()))
		return DefaultPreferences(), nil
	}

	return normalizeStored(stored), nil
}

func (s *Store) writeToDiskLocked(username string, data api.UserPreferencesResponse) error {
	cleanDir := filepath.Clean(s.dir)
	if err := os.MkdirAll(cleanDir, 0o700); err != nil {
		s.logger.Warn("failed to create preferences directory", slog.String("error", err.Error()))
		return fmt.Errorf("%w: create preferences dir", ErrStorageUnavailable)
	}

	baseDir, err := filepath.EvalSymlinks(cleanDir)
	if err != nil {
		s.logger.Warn("failed to resolve preferences directory for write", slog.String("error", err.Error()))
		return fmt.Errorf("%w: resolve preferences dir", ErrStorageUnavailable)
	}

	target := filepath.Join(baseDir, username+".json")
	rel, err := filepath.Rel(baseDir, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("%w: target path escape", ErrStorageUnavailable)
	}

	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("%w: marshal preferences", ErrStorageUnavailable)
	}
	payload = append(payload, '\n')

	f, err := os.CreateTemp(baseDir, ".prefs-*.tmp")
	if err != nil {
		s.logger.Warn("failed to create temporary preferences file", slog.String("error", err.Error()))
		return fmt.Errorf("%w: create temp preferences file", ErrStorageUnavailable)
	}
	tmpPath := f.Name()
	cleanup := func() {
		_ = os.Remove(tmpPath)
	}

	if _, err := f.Write(payload); err != nil {
		_ = f.Close()
		cleanup()
		s.logger.Warn("failed to write temporary preferences file", slog.String("error", err.Error()))
		return fmt.Errorf("%w: write temp preferences file", ErrStorageUnavailable)
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		cleanup()
		s.logger.Warn("failed to chmod temporary preferences file", slog.String("error", err.Error()))
		return fmt.Errorf("%w: chmod temp preferences file", ErrStorageUnavailable)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		s.logger.Warn("failed to sync temporary preferences file", slog.String("error", err.Error()))
		return fmt.Errorf("%w: sync temp preferences file", ErrStorageUnavailable)
	}
	if err := f.Close(); err != nil {
		cleanup()
		s.logger.Warn("failed to close temporary preferences file", slog.String("error", err.Error()))
		return fmt.Errorf("%w: close temp preferences file", ErrStorageUnavailable)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		cleanup()
		s.logger.Warn("failed to rename temporary preferences file", slog.String("error", err.Error()))
		return fmt.Errorf("%w: commit preferences file", ErrStorageUnavailable)
	}

	return nil
}

func validateIDList(in *[]string, maxItems int, field string) ([]string, bool, error) {
	if in == nil {
		return nil, false, nil
	}
	if len(*in) > maxItems {
		return nil, false, fmt.Errorf("%w: %s exceeds maximum length of %d", ErrValidation, field, maxItems)
	}
	seen := make(map[string]struct{}, len(*in))
	out := make([]string, 0, len(*in))
	for _, raw := range *in {
		id := strings.TrimSpace(raw)
		if id == "" || len(id) > MaxIDLen || hasControlChar(id) {
			return nil, false, fmt.Errorf("%w: invalid identifier in %s", ErrValidation, field)
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, true, nil
}

func validateBoolMap(in *map[string]bool, maxEntries int, field string) (map[string]bool, bool, error) {
	if in == nil {
		return nil, false, nil
	}
	if len(*in) > maxEntries {
		return nil, false, fmt.Errorf("%w: %s exceeds maximum entries of %d", ErrValidation, field, maxEntries)
	}
	out := make(map[string]bool, len(*in))
	for rawKey, val := range *in {
		key := strings.TrimSpace(rawKey)
		if key == "" || len(key) > MaxIDLen || hasControlChar(key) {
			return nil, false, fmt.Errorf("%w: invalid key in %s", ErrValidation, field)
		}
		out[key] = val
	}
	return out, true, nil
}

func normalizeStored(stored api.UserPreferencesResponse) api.UserPreferencesResponse {
	if stored.Favorites == nil {
		stored.Favorites = []string{}
	}
	if len(stored.Favorites) > MaxFavorites {
		stored.Favorites = stored.Favorites[:MaxFavorites]
	}
	if stored.CollapsedGroups == nil {
		stored.CollapsedGroups = map[string]bool{}
	}
	if !stored.LandingPreference.Valid() {
		stored.LandingPreference = api.Auto
	}
	return cloneResponse(stored)
}

func cloneResponse(in api.UserPreferencesResponse) api.UserPreferencesResponse {
	out := api.UserPreferencesResponse{
		Favorites:         make([]string, len(in.Favorites)),
		CollapsedGroups:   cloneBoolMap(in.CollapsedGroups),
		PrivacyMode:       in.PrivacyMode,
		LandingPreference: in.LandingPreference,
	}
	copy(out.Favorites, in.Favorites)
	if in.WidgetOrder != nil {
		wo := make([]string, len(*in.WidgetOrder))
		copy(wo, *in.WidgetOrder)
		out.WidgetOrder = &wo
	}
	if in.EnabledWidgets != nil {
		ew := cloneBoolMap(*in.EnabledWidgets)
		out.EnabledWidgets = &ew
	}
	if in.UpdatedAt != nil {
		ts := in.UpdatedAt.UTC()
		out.UpdatedAt = &ts
	}
	return out
}

func cloneBoolMap(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func isSafeUsername(username string) bool {
	if len(username) < 1 || len(username) > MaxUsernameLen {
		return false
	}
	if username == "." || username == ".." {
		return false
	}
	if strings.Contains(username, "..") || strings.ContainsAny(username, "/\\\x00") {
		return false
	}
	return usernamePattern.MatchString(username)
}

func hasControlChar(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}
