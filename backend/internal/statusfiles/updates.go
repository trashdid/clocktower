package statusfiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/clocktower/clocktower/internal/adapters"
	"github.com/clocktower/clocktower/internal/api"
)

const (
	defaultUpdatesStaleAfter = 24 * time.Hour
	defaultUpdatesCooldown   = 60 * time.Second
)

// UpdatesOptions configures UpdatesAdapter.
type UpdatesOptions struct {
	StatusPath      string
	StaleAfter      time.Duration
	TriggerPath     string
	TriggerCooldown time.Duration
	Decoder         UpdatesDecoder
	Logger          *slog.Logger
	Now             func() time.Time
}

// UpdatesAdapter reads host-exported service update reports using a pluggable
// TBD decoder and writes atomic update refresh trigger files with cooldown debounce.
type UpdatesAdapter struct {
	statusPath  string
	staleAfter  time.Duration
	triggerPath string
	cooldown    time.Duration
	decoder     UpdatesDecoder
	logger      *slog.Logger
	now         func() time.Time

	mu            sync.Mutex
	hasTriggered  bool
	lastTriggerAt time.Time
}

var _ adapters.UpdatesAdapter = (*UpdatesAdapter)(nil)

// NewUpdatesAdapter creates an UpdatesAdapter with safe defaults.
func NewUpdatesAdapter(opts UpdatesOptions) *UpdatesAdapter {
	staleAfter := opts.StaleAfter
	if staleAfter <= 0 {
		staleAfter = defaultUpdatesStaleAfter
	}
	cooldown := opts.TriggerCooldown
	if cooldown <= 0 {
		cooldown = defaultUpdatesCooldown
	}
	decoder := opts.Decoder
	if decoder == nil {
		decoder = ProvisionalUpdatesDecoder{}
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = defaultNow
	}
	return &UpdatesAdapter{
		statusPath:  strings.TrimSpace(opts.StatusPath),
		staleAfter:  staleAfter,
		triggerPath: strings.TrimSpace(opts.TriggerPath),
		cooldown:    cooldown,
		decoder:     decoder,
		logger:      logger,
		now:         nowFn,
	}
}

// GetStatus reads and normalizes the host-exported service updates report.
func (a *UpdatesAdapter) GetStatus(ctx context.Context) api.UpdatesStatusResponse {
	if ctx != nil && ctx.Err() != nil {
		return updatesFallback(api.SourceStateError, "updates status request cancelled")
	}

	if a.statusPath == "" {
		return updatesFallback(api.SourceStateMissing, "updates status path is not configured")
	}

	raw, err := readCappedRegularFile(a.statusPath, maxStatusFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return updatesFallback(api.SourceStateMissing, "updates status file not found")
		}
		a.logger.Warn("failed to read updates status file", slog.String("error", err.Error()))
		return updatesFallback(api.SourceStateError, "updates status file is unavailable")
	}

	data, err := a.decoder.Decode(raw)
	if err != nil {
		a.logger.Warn("failed to decode updates status file", slog.String("error", err.Error()))
		return updatesFallback(api.SourceStateError, "updates status data could not be parsed")
	}

	if data.LastUpdated == nil {
		return updatesFallback(api.SourceStateError, "status payload missing required timestamp")
	}

	items := data.Items
	if items == nil {
		items = []api.UpdateItem{}
	}

	sourceState := api.SourceStateOk
	var degradedReason *string
	now := a.now().UTC()
	if data.LastUpdated != nil && now.Sub(*data.LastUpdated) > a.staleAfter {
		sourceState = api.SourceStateStale
		degradedReason = strPtr("updates status data is stale")
	}

	return api.UpdatesStatusResponse{
		SourceState:    sourceState,
		LastUpdated:    data.LastUpdated,
		PendingCount:   data.PendingCount,
		TotalChecked:   data.TotalChecked,
		UpToDateCount:  data.UpToDateCount,
		Items:          items,
		DegradedReason: degradedReason,
	}
}

// TriggerRefresh atomically writes the scoped host update refresh trigger file,
// enforcing an in-memory cooldown between successful writes.
func (a *UpdatesAdapter) TriggerRefresh(ctx context.Context, requestedBy string) (*api.UpdateRefreshResponse, int, *api.ErrorResponse) {
	if ctx != nil && ctx.Err() != nil {
		return nil, http.StatusInternalServerError, &api.ErrorResponse{
			Code:    "request_cancelled",
			Message: "Update refresh request cancelled",
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	now := a.now().UTC()
	if a.hasTriggered && now.Sub(a.lastTriggerAt) < a.cooldown {
		return nil, http.StatusTooManyRequests, &api.ErrorResponse{
			Code:    "cooldown_active",
			Message: "Update check refresh cooldown is active; please wait before retrying",
		}
	}

	if a.triggerPath == "" {
		return nil, http.StatusInternalServerError, &api.ErrorResponse{
			Code:    "trigger_write_failed",
			Message: "Updates trigger path is not configured",
		}
	}

	cleanTarget := filepath.Clean(a.triggerPath)
	dir := filepath.Dir(cleanTarget)

	if info, lerr := os.Lstat(cleanTarget); lerr == nil && (info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular()) {
		a.logger.Warn("refusing to replace non-regular or symlink update trigger target")
		return nil, http.StatusInternalServerError, &api.ErrorResponse{
			Code:    "trigger_write_failed",
			Message: "Failed to write update refresh trigger",
		}
	}
	safeRequester := sanitizeRequester(requestedBy)
	payload, err := json.Marshal(struct {
		RequestedAt string `json:"requestedAt"`
		RequestedBy string `json:"requestedBy"`
	}{
		RequestedAt: now.Format(time.RFC3339Nano),
		RequestedBy: safeRequester,
	})
	if err != nil {
		a.logger.Warn("failed to encode update refresh trigger payload", slog.String("error", err.Error()))
		return nil, http.StatusInternalServerError, &api.ErrorResponse{
			Code:    "trigger_write_failed",
			Message: "Failed to prepare update refresh trigger",
		}
	}
	payload = append(payload, '\n')

	f, err := os.CreateTemp(dir, ".updates-refresh-*.tmp")
	if err != nil {
		a.logger.Warn("failed to create temporary update trigger file", slog.String("error", err.Error()))
		return nil, http.StatusInternalServerError, &api.ErrorResponse{
			Code:    "trigger_write_failed",
			Message: "Failed to write update refresh trigger",
		}
	}
	tmpPath := f.Name()

	if _, err := f.Write(payload); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		a.logger.Warn("failed to write temporary update trigger file", slog.String("error", err.Error()))
		return nil, http.StatusInternalServerError, &api.ErrorResponse{
			Code:    "trigger_write_failed",
			Message: "Failed to write update refresh trigger",
		}
	}

	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		a.logger.Warn("failed to chmod temporary update trigger file", slog.String("error", err.Error()))
		return nil, http.StatusInternalServerError, &api.ErrorResponse{
			Code:    "trigger_write_failed",
			Message: "Failed to write update refresh trigger",
		}
	}

	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		a.logger.Warn("failed to sync temporary update trigger file", slog.String("error", err.Error()))
		return nil, http.StatusInternalServerError, &api.ErrorResponse{
			Code:    "trigger_write_failed",
			Message: "Failed to sync update refresh trigger",
		}
	}

	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		a.logger.Warn("failed to close temporary update trigger file", slog.String("error", err.Error()))
		return nil, http.StatusInternalServerError, &api.ErrorResponse{
			Code:    "trigger_write_failed",
			Message: "Failed to finalize update refresh trigger",
		}
	}

	if err := os.Rename(tmpPath, cleanTarget); err != nil {
		_ = os.Remove(tmpPath)
		a.logger.Warn("failed to rename update trigger file into target path", slog.String("error", err.Error()))
		return nil, http.StatusInternalServerError, &api.ErrorResponse{
			Code:    "trigger_write_failed",
			Message: "Failed to commit update refresh trigger",
		}
	}

	a.hasTriggered = true
	a.lastTriggerAt = now

	return &api.UpdateRefreshResponse{
		Status:      api.UpdateRefreshResponseStatusAccepted,
		RequestedAt: now,
		Message:     "Update check trigger written",
	}, http.StatusAccepted, nil
}

func updatesFallback(state api.SourceState, reason string) api.UpdatesStatusResponse {
	return api.UpdatesStatusResponse{
		SourceState:    state,
		PendingCount:   0,
		Items:          []api.UpdateItem{},
		DegradedReason: strPtr(reason),
	}
}

func sanitizeRequester(requestedBy string) string {
	trimmed := strings.TrimSpace(requestedBy)
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, trimmed)
	if cleaned == "" {
		return "admin"
	}
	if len(cleaned) > 128 {
		return cleaned[:128]
	}
	return cleaned
}

// ProvisionalUpdatesDecoder is the provisional decoder matching the offsite
// updates fixture shape until the host update report schema is confirmed.
type ProvisionalUpdatesDecoder struct{}

type provisionalUpdatesPayload struct {
	GeneratedAt      string `json:"generatedAt"`
	Status           string `json:"status"`
	PendingCount     int    `json:"pendingCount"`
	TotalChecked     *int   `json:"totalChecked"`
	UpToDateCount    *int   `json:"upToDateCount"`
	OutdatedServices []struct {
		Service        string  `json:"service"`
		CurrentVersion string  `json:"currentVersion"`
		LatestVersion  string  `json:"latestVersion"`
		Pinned         *bool   `json:"pinned"`
		ReleaseURL     *string `json:"releaseUrl"`
		Notes          *string `json:"notes"`
		Severity       *string `json:"severity"`
	} `json:"outdatedServices"`
}

// Decode parses the provisional updates status JSON payload.
func (ProvisionalUpdatesDecoder) Decode(raw []byte) (UpdatesData, error) {
	var p provisionalUpdatesPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return UpdatesData{}, fmt.Errorf("unmarshal updates status: %w", err)
	}

	if strings.TrimSpace(p.GeneratedAt) == "" {
		return UpdatesData{}, errors.New("updates status missing required generatedAt timestamp")
	}
	lastUpdated, err := parseRequiredTime(p.GeneratedAt)
	if err != nil {
		return UpdatesData{}, err
	}

	items := make([]api.UpdateItem, 0, len(p.OutdatedServices))
	for _, item := range p.OutdatedServices {
		severity := mapUpdateSeverity(item.Severity)
		pinned := inferPinnedStatus(item.CurrentVersion, item.LatestVersion, severity)
		if item.Pinned != nil {
			pinned = *item.Pinned
		}
		items = append(items, api.UpdateItem{
			Name:           item.Service,
			CurrentVersion: item.CurrentVersion,
			LatestVersion:  item.LatestVersion,
			Pinned:         pinned,
			ReleaseUrl:     nonEmptyPtr(item.ReleaseURL),
			Notes:          nonEmptyPtr(item.Notes),
			Severity:       severity,
		})
	}

	return UpdatesData{
		LastUpdated:   &lastUpdated,
		Status:        p.Status,
		PendingCount:  p.PendingCount,
		TotalChecked:  p.TotalChecked,
		UpToDateCount: p.UpToDateCount,
		Items:         items,
	}, nil
}

func mapUpdateSeverity(raw *string) *api.UpdateItemSeverity {
	if raw == nil {
		return nil
	}
	trimmed := strings.ToLower(strings.TrimSpace(*raw))
	if trimmed == "" {
		return nil
	}
	var sev api.UpdateItemSeverity
	switch trimmed {
	case "patch":
		sev = api.UpdateItemSeverityPatch
	case "minor":
		sev = api.UpdateItemSeverityMinor
	case "major":
		sev = api.UpdateItemSeverityMajor
	case "unpinned", "unpinned_latest", "unpinned-latest", "floating":
		sev = api.UpdateItemSeverityUnpinned
	default:
		sev = api.UpdateItemSeverityUnknown
	}
	return &sev
}

var floatingTagTokens = map[string]struct{}{
	"latest":   {},
	"unpinned": {},
	"edge":     {},
	"nightly":  {},
	"main":     {},
	"master":   {},
	"dev":      {},
	"canary":   {},
	"rolling":  {},
	"unstable": {},
}

func isFloatingTag(raw string) bool {
	trimmed := strings.TrimPrefix(strings.TrimSpace(raw), ":")
	if trimmed == "" {
		return false
	}
	token := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '('
	})
	if len(token) == 0 {
		return false
	}
	_, ok := floatingTagTokens[strings.ToLower(token[0])]
	return ok
}

func inferPinnedStatus(currentVersion, latestVersion string, severity *api.UpdateItemSeverity) bool {
	if severity != nil && *severity == api.UpdateItemSeverityUnpinned {
		return false
	}
	if isFloatingTag(currentVersion) || isFloatingTag(latestVersion) {
		return false
	}
	return true
}
