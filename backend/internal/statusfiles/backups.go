package statusfiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/clocktower/clocktower/internal/adapters"
	"github.com/clocktower/clocktower/internal/api"
)

const defaultBackupStaleAfter = 26 * time.Hour

// BackupOptions configures BackupAdapter.
type BackupOptions struct {
	Path       string
	StaleAfter time.Duration
	Decoder    BackupDecoder
	Logger     *slog.Logger
	Now        func() time.Time
}

// BackupAdapter reads host-exported Backup & DR status JSON files using a
// pluggable TBD decoder.
type BackupAdapter struct {
	path       string
	staleAfter time.Duration
	decoder    BackupDecoder
	logger     *slog.Logger
	now        func() time.Time
}

var _ adapters.BackupAdapter = (*BackupAdapter)(nil)

// NewBackupAdapter creates a BackupAdapter with safe defaults.
func NewBackupAdapter(opts BackupOptions) *BackupAdapter {
	staleAfter := opts.StaleAfter
	if staleAfter <= 0 {
		staleAfter = defaultBackupStaleAfter
	}
	decoder := opts.Decoder
	if decoder == nil {
		decoder = ProvisionalBackupDecoder{}
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = defaultNow
	}
	return &BackupAdapter{
		path:       strings.TrimSpace(opts.Path),
		staleAfter: staleAfter,
		decoder:    decoder,
		logger:     logger,
		now:        nowFn,
	}
}

// GetStatus reads and normalizes the host-exported Backup & DR status file.
func (a *BackupAdapter) GetStatus(ctx context.Context) api.BackupStatusResponse {
	if ctx != nil && ctx.Err() != nil {
		return backupFallback(api.SourceStateError, api.BackupStatusResponseOverallStatusError, "backup status request cancelled")
	}

	if a.path == "" {
		return backupFallback(api.SourceStateMissing, api.BackupStatusResponseOverallStatusMissing, "backup status path is not configured")
	}

	raw, err := readCappedRegularFile(a.path, maxStatusFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return backupFallback(api.SourceStateMissing, api.BackupStatusResponseOverallStatusMissing, "backup status file not found")
		}
		a.logger.Warn("failed to read backup status file", slog.String("error", err.Error()))
		return backupFallback(api.SourceStateError, api.BackupStatusResponseOverallStatusError, "backup status file is unavailable")
	}

	data, err := a.decoder.Decode(raw)
	if err != nil {
		a.logger.Warn("failed to decode backup status file", slog.String("error", err.Error()))
		return backupFallback(api.SourceStateError, api.BackupStatusResponseOverallStatusError, "backup status data could not be parsed")
	}

	if data.LastUpdated == nil {
		return backupFallback(api.SourceStateError, api.BackupStatusResponseOverallStatusError, "status payload missing required timestamp")
	}

	repos := data.Repositories
	if repos == nil {
		repos = []api.BackupRepository{}
	}
	errsList := data.Errors
	if errsList == nil {
		errsList = []string{}
	}

	verifyStatus := data.VerifyStatus
	if verifyStatus == "" || !verifyStatus.Valid() {
		verifyStatus = api.BackupStatusResponseVerifyStatusUnknown
	}

	var sourceState api.SourceState
	var overallStatus api.BackupStatusResponseOverallStatus
	var degradedReason *string

	now := a.now().UTC()
	hasError := strings.EqualFold(strings.TrimSpace(data.Status), "error") ||
		strings.EqualFold(strings.TrimSpace(data.LastNightlyResult), "error") ||
		len(errsList) > 0 ||
		verifyStatus == api.BackupStatusResponseVerifyStatusFailed

	switch {
	case hasError:
		sourceState = api.SourceStateError
		overallStatus = api.BackupStatusResponseOverallStatusError
		degradedReason = strPtr("backup or verification error reported")
	case data.LastUpdated != nil && now.Sub(*data.LastUpdated) > a.staleAfter:
		sourceState = api.SourceStateStale
		overallStatus = api.BackupStatusResponseOverallStatusStale
		degradedReason = strPtr("backup status data is stale")
	default:
		sourceState = api.SourceStateOk
		overallStatus = api.BackupStatusResponseOverallStatusOk
	}

	return api.BackupStatusResponse{
		SourceState:     sourceState,
		OverallStatus:   overallStatus,
		LastUpdated:     data.LastUpdated,
		LastRunAt:       data.LastRunAt,
		LastVerifyAt:    data.LastVerifyAt,
		DurationSeconds: data.DurationSeconds,
		VerifyStatus:    verifyStatus,
		Repositories:    repos,
		Errors:          errsList,
		DegradedReason:  degradedReason,
	}
}

func backupFallback(
	sourceState api.SourceState,
	overallStatus api.BackupStatusResponseOverallStatus,
	reason string,
) api.BackupStatusResponse {
	return api.BackupStatusResponse{
		SourceState:    sourceState,
		OverallStatus:  overallStatus,
		VerifyStatus:   api.BackupStatusResponseVerifyStatusUnknown,
		Repositories:   []api.BackupRepository{},
		Errors:         []string{},
		DegradedReason: strPtr(reason),
	}
}

// ProvisionalBackupDecoder is the provisional decoder matching the offsite
// backup fixture shape until the host Restic backup/DR schema is confirmed.
type ProvisionalBackupDecoder struct{}

type provisionalBackupPayload struct {
	GeneratedAt    string `json:"generatedAt"`
	Status         string `json:"status"`
	LastNightlyRun struct {
		FinishedAt      string   `json:"finishedAt"`
		Result          string   `json:"result"`
		DurationSeconds *int     `json:"durationSeconds"`
		Errors          []string `json:"errors"`
	} `json:"lastNightlyRun"`
	Repositories []struct {
		Name           string `json:"name"`
		Tier           string `json:"tier"`
		TotalSizeBytes int64  `json:"totalSizeBytes"`
		SnapshotCount  *int   `json:"snapshotCount"`
		LastSnapshotAt string `json:"lastSnapshotAt"`
		LastVerifyAt   string `json:"lastVerifyAt"`
		VerifyStatus   string `json:"verifyStatus"`
	} `json:"repositories"`
	WeeklyVerifyDrill struct {
		LastRunAt string `json:"lastRunAt"`
		Result    string `json:"result"`
	} `json:"weeklyVerifyDrill"`
}

// Decode parses the provisional backup status JSON payload.
func (ProvisionalBackupDecoder) Decode(raw []byte) (BackupData, error) {
	var p provisionalBackupPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return BackupData{}, fmt.Errorf("unmarshal backup status: %w", err)
	}

	if strings.TrimSpace(p.GeneratedAt) == "" {
		return BackupData{}, errors.New("backup status missing required generatedAt timestamp")
	}
	lastUpdated, err := parseRequiredTime(p.GeneratedAt)
	if err != nil {
		return BackupData{}, err
	}
	lastRunAt, err := parseOptionalTime(p.LastNightlyRun.FinishedAt)
	if err != nil {
		return BackupData{}, fmt.Errorf("lastNightlyRun.finishedAt: %w", err)
	}
	lastVerifyAt, err := parseOptionalTime(p.WeeklyVerifyDrill.LastRunAt)
	if err != nil {
		return BackupData{}, fmt.Errorf("weeklyVerifyDrill.lastRunAt: %w", err)
	}

	repos := make([]api.BackupRepository, 0, len(p.Repositories))
	for _, r := range p.Repositories {
		repoSnapshotAt, err := parseOptionalTime(r.LastSnapshotAt)
		if err != nil {
			return BackupData{}, fmt.Errorf("repository %q lastSnapshotAt: %w", r.Name, err)
		}
		repoVerifyAt, err := parseOptionalTime(r.LastVerifyAt)
		if err != nil {
			return BackupData{}, fmt.Errorf("repository %q lastVerifyAt: %w", r.Name, err)
		}
		repos = append(repos, api.BackupRepository{
			Name:           r.Name,
			Tier:           r.Tier,
			SizeBytes:      r.TotalSizeBytes,
			SnapshotCount:  r.SnapshotCount,
			LastSnapshotAt: repoSnapshotAt,
			LastVerifyAt:   repoVerifyAt,
			Status:         mapRepoStatus(r.VerifyStatus),
		})
	}

	errsList := make([]string, 0, len(p.LastNightlyRun.Errors))
	for _, e := range p.LastNightlyRun.Errors {
		if trimmed := strings.TrimSpace(e); trimmed != "" {
			errsList = append(errsList, trimmed)
		}
	}

	return BackupData{
		LastUpdated:       &lastUpdated,
		Status:            p.Status,
		LastNightlyResult: p.LastNightlyRun.Result,
		LastRunAt:         lastRunAt,
		LastVerifyAt:      lastVerifyAt,
		DurationSeconds:   p.LastNightlyRun.DurationSeconds,
		VerifyStatus:      mapVerifyStatus(p.WeeklyVerifyDrill.Result),
		Repositories:      repos,
		Errors:            errsList,
	}, nil
}

func mapVerifyStatus(raw string) api.BackupStatusResponseVerifyStatus {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "ok":
		return api.BackupStatusResponseVerifyStatusOk
	case "stale":
		return api.BackupStatusResponseVerifyStatusStale
	case "failed", "error":
		return api.BackupStatusResponseVerifyStatusFailed
	default:
		return api.BackupStatusResponseVerifyStatusUnknown
	}
}

func mapRepoStatus(raw string) api.BackupRepositoryStatus {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "ok":
		return api.BackupRepositoryStatusOk
	case "stale":
		return api.BackupRepositoryStatusStale
	case "error", "failed":
		return api.BackupRepositoryStatusError
	default:
		return api.BackupRepositoryStatusUnknown
	}
}
