package statusfiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/clocktower/clocktower/internal/adapters"
	"github.com/clocktower/clocktower/internal/api"
)

const (
	defaultMediaStaleAfter = 24 * time.Hour
	maxUsernameLen         = 240
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

// MediaHighlightsOptions configures MediaHighlightsAdapter.
type MediaHighlightsOptions struct {
	Dir        string
	StaleAfter time.Duration
	StatsURL   string
	WrappedURL string
	Decoder    MediaHighlightsDecoder
	Logger     *slog.Logger
	Now        func() time.Time
}

// MediaHighlightsAdapter reads per-user media playback highlights from mounted
// JSON files using a pluggable TBD decoder and strict path containment.
type MediaHighlightsAdapter struct {
	dir        string
	staleAfter time.Duration
	statsURL   string
	wrappedURL string
	decoder    MediaHighlightsDecoder
	logger     *slog.Logger
	now        func() time.Time
}

var _ adapters.MediaHighlightsAdapter = (*MediaHighlightsAdapter)(nil)

// NewMediaHighlightsAdapter creates a MediaHighlightsAdapter with safe defaults.
func NewMediaHighlightsAdapter(opts MediaHighlightsOptions) *MediaHighlightsAdapter {
	staleAfter := opts.StaleAfter
	if staleAfter <= 0 {
		staleAfter = defaultMediaStaleAfter
	}
	decoder := opts.Decoder
	if decoder == nil {
		decoder = ProvisionalMediaHighlightsDecoder{}
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = defaultNow
	}
	return &MediaHighlightsAdapter{
		dir:        strings.TrimSpace(opts.Dir),
		staleAfter: staleAfter,
		statsURL:   strings.TrimSpace(opts.StatsURL),
		wrappedURL: strings.TrimSpace(opts.WrappedURL),
		decoder:    decoder,
		logger:     logger,
		now:        nowFn,
	}
}

// GetForUser loads and normalizes media highlights strictly for username.
func (a *MediaHighlightsAdapter) GetForUser(ctx context.Context, username string) api.MediaHighlightsResponse {
	if ctx != nil && ctx.Err() != nil {
		return a.errorResponse(username, "media highlights request cancelled")
	}

	if !isSafeUsername(username) {
		a.logger.Warn("rejected unsafe username for media highlights", slog.String("username", sanitizeForLog(username)))
		return a.errorResponse(username, "invalid username for media highlights lookup")
	}

	if a.dir == "" {
		return a.missingResponse(username, "media highlights directory is not configured")
	}

	baseDir, err := filepath.EvalSymlinks(filepath.Clean(a.dir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return a.missingResponse(username, "media highlights directory not found")
		}
		a.logger.Warn("failed to resolve media highlights directory", slog.String("error", err.Error()))
		return a.errorResponse(username, "media highlights directory is unavailable")
	}

	baseInfo, err := os.Stat(baseDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return a.missingResponse(username, "media highlights directory not found")
		}
		a.logger.Warn("failed to stat media highlights directory", slog.String("error", err.Error()))
		return a.errorResponse(username, "media highlights directory is unavailable")
	}
	if !baseInfo.IsDir() {
		a.logger.Warn("media highlights path is not a directory")
		return a.errorResponse(username, "media highlights path is not a directory")
	}

	filename := username + ".json"
	candidate := filepath.Join(baseDir, filename)
	if _, err := os.Lstat(candidate); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return a.missingResponse(username, "no media highlights available for user")
		}
		a.logger.Warn("failed to lstat media highlights file", slog.String("username", username), slog.String("error", err.Error()))
		return a.errorResponse(username, "media highlights file is unavailable")
	}

	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		a.logger.Warn("failed to resolve media highlights file symlink", slog.String("username", username), slog.String("error", err.Error()))
		return a.errorResponse(username, "media highlights file is unavailable")
	}

	rel, err := filepath.Rel(baseDir, resolved)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		a.logger.Warn("rejected media highlights symlink escape attempt", slog.String("username", username))
		return a.errorResponse(username, "media highlights file rejected by path containment")
	}

	info, err := os.Stat(resolved)
	if err != nil {
		a.logger.Warn("failed to stat resolved media highlights file", slog.String("username", username), slog.String("error", err.Error()))
		return a.errorResponse(username, "media highlights file is unavailable")
	}
	if !info.Mode().IsRegular() {
		a.logger.Warn("rejected non-regular media highlights file", slog.String("username", username))
		return a.errorResponse(username, "media highlights entry is not a regular file")
	}
	if info.Size() > maxStatusFileBytes {
		a.logger.Warn("media highlights file exceeds size limit", slog.String("username", username), slog.Int64("size", info.Size()))
		return a.errorResponse(username, "media highlights file exceeds maximum size")
	}

	f, err := os.OpenInRoot(baseDir, rel)
	if err != nil {
		a.logger.Warn("failed to open media highlights file in root", slog.String("username", username), slog.String("error", err.Error()))
		return a.errorResponse(username, "failed to open media highlights file")
	}
	defer func() {
		_ = f.Close()
	}()

	raw, err := io.ReadAll(io.LimitReader(f, maxStatusFileBytes+1))
	if err != nil {
		a.logger.Warn("failed to read media highlights file", slog.String("username", username), slog.String("error", err.Error()))
		return a.errorResponse(username, "failed to read media highlights file")
	}
	if int64(len(raw)) > maxStatusFileBytes {
		a.logger.Warn("media highlights file exceeded size limit while reading", slog.String("username", username))
		return a.errorResponse(username, "media highlights file exceeds maximum size")
	}

	data, err := a.decoder.Decode(raw, username)
	if err != nil {
		a.logger.Warn("failed to decode media highlights file", slog.String("username", username), slog.String("error", err.Error()))
		return a.errorResponse(username, "media highlights data could not be parsed")
	}

	if data.Username != "" && data.Username != username {
		a.logger.Warn("rejected mismatched username in media highlights payload",
			slog.String("expected", username),
			slog.String("actual", sanitizeForLog(data.Username)),
		)
		return a.errorResponse(username, "media highlights username mismatch")
	}

	if data.LastUpdated == nil {
		return a.errorResponse(username, "status payload missing required timestamp")
	}

	statsURL := nonEmptyPtr(data.StatsURL)
	if a.statsURL != "" {
		statsURL = strPtr(a.statsURL)
	}
	wrappedURL := nonEmptyPtr(data.WrappedURL)
	if a.wrappedURL != "" {
		wrappedURL = strPtr(a.wrappedURL)
	}

	sourceState := api.SourceStateOk
	var degradedReason *string
	now := a.now().UTC()
	if data.LastUpdated != nil && now.Sub(*data.LastUpdated) > a.staleAfter {
		sourceState = api.SourceStateStale
		degradedReason = strPtr("media highlights data is stale")
	}

	return api.MediaHighlightsResponse{
		SourceState:       sourceState,
		Username:          username,
		LastUpdated:       data.LastUpdated,
		HoursWatched:      data.HoursWatched,
		TotalPlays:        data.TotalPlays,
		MoviesCompleted:   data.MoviesCompleted,
		EpisodesCompleted: data.EpisodesCompleted,
		TopTitle:          nonEmptyPtr(data.TopTitle),
		LastWatchedTitle:  nonEmptyPtr(data.LastWatchedTitle),
		StatsUrl:          statsURL,
		WrappedUrl:        wrappedURL,
		DegradedReason:    degradedReason,
	}
}

func (a *MediaHighlightsAdapter) missingResponse(username, reason string) api.MediaHighlightsResponse {
	return api.MediaHighlightsResponse{
		SourceState:    api.SourceStateMissing,
		Username:       username,
		StatsUrl:       a.configuredStatsURL(),
		WrappedUrl:     a.configuredWrappedURL(),
		DegradedReason: strPtr(reason),
	}
}

func (a *MediaHighlightsAdapter) errorResponse(username, reason string) api.MediaHighlightsResponse {
	return api.MediaHighlightsResponse{
		SourceState:    api.SourceStateError,
		Username:       username,
		StatsUrl:       a.configuredStatsURL(),
		WrappedUrl:     a.configuredWrappedURL(),
		DegradedReason: strPtr(reason),
	}
}

func (a *MediaHighlightsAdapter) configuredStatsURL() *string {
	if a.statsURL == "" {
		return nil
	}
	return strPtr(a.statsURL)
}

func (a *MediaHighlightsAdapter) configuredWrappedURL() *string {
	if a.wrappedURL == "" {
		return nil
	}
	return strPtr(a.wrappedURL)
}

func isSafeUsername(username string) bool {
	if len(username) < 1 || len(username) > maxUsernameLen {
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

func sanitizeForLog(s string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '?'
		}
		return r
	}, s)
	if len(cleaned) > 64 {
		return cleaned[:64] + "..."
	}
	return cleaned
}

// ProvisionalMediaHighlightsDecoder is the provisional decoder matching the
// offsite fixture shape until the host Streamystats/Jellyfin export schema is confirmed.
type ProvisionalMediaHighlightsDecoder struct{}

type provisionalMediaPayload struct {
	Username          string   `json:"username"`
	LastUpdated       string   `json:"lastUpdated"`
	HoursWatched      *float64 `json:"hoursWatched"`
	TotalPlays        *int     `json:"totalPlays"`
	MoviesCompleted   *int     `json:"moviesCompleted"`
	EpisodesCompleted *int     `json:"episodesCompleted"`
	TopTitle          *string  `json:"topTitle"`
	LastWatchedTitle  *string  `json:"lastWatchedTitle"`
	StatsURL          *string  `json:"statsUrl"`
	WrappedURL        *string  `json:"wrappedUrl"`
}

// Decode parses the provisional media highlights JSON payload and enforces
// username matching when a non-empty username field is present.
func (ProvisionalMediaHighlightsDecoder) Decode(raw []byte, expectedUsername string) (MediaHighlightsData, error) {
	var p provisionalMediaPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return MediaHighlightsData{}, fmt.Errorf("unmarshal media highlights: %w", err)
	}
	if p.Username != "" && p.Username != expectedUsername {
		return MediaHighlightsData{}, errors.New("payload username does not match authenticated user")
	}

	if strings.TrimSpace(p.LastUpdated) == "" {
		return MediaHighlightsData{}, errors.New("media highlights missing required lastUpdated timestamp")
	}
	lastUpdated, err := parseRequiredTime(p.LastUpdated)
	if err != nil {
		return MediaHighlightsData{}, err
	}

	var hoursWatched *float64
	if p.HoursWatched != nil && !math.IsNaN(*p.HoursWatched) && !math.IsInf(*p.HoursWatched, 0) {
		v := *p.HoursWatched
		hoursWatched = &v
	}

	return MediaHighlightsData{
		Username:          p.Username,
		LastUpdated:       &lastUpdated,
		HoursWatched:      hoursWatched,
		TotalPlays:        p.TotalPlays,
		MoviesCompleted:   p.MoviesCompleted,
		EpisodesCompleted: p.EpisodesCompleted,
		TopTitle:          p.TopTitle,
		LastWatchedTitle:  p.LastWatchedTitle,
		StatsURL:          p.StatsURL,
		WrappedURL:        p.WrappedURL,
	}, nil
}
