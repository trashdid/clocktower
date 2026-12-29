package statusfiles

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

const (
	// maxStatusFileBytes caps host-exported status JSON reads at 4 MiB.
	maxStatusFileBytes int64 = 4 << 20
)

var (
	errNotRegularFile = errors.New("status path is not a regular file")
	errFileTooLarge   = errors.New("status file exceeds maximum allowed size")
)

// MediaHighlightsData is the normalized intermediate representation produced by
// a pluggable MediaHighlightsDecoder before staleness evaluation.
type MediaHighlightsData struct {
	Username          string
	LastUpdated       *time.Time
	HoursWatched      *float64
	TotalPlays        *int
	MoviesCompleted   *int
	EpisodesCompleted *int
	TopTitle          *string
	LastWatchedTitle  *string
	StatsURL          *string
	WrappedURL        *string
}

// MediaHighlightsDecoder parses raw host-exported media highlights JSON.
// Raw host schemas remain explicitly TBD behind this interface per Invariant #12.
type MediaHighlightsDecoder interface {
	Decode(raw []byte, expectedUsername string) (MediaHighlightsData, error)
}

// MediaHighlightsDecoderFunc adapts a function to MediaHighlightsDecoder.
type MediaHighlightsDecoderFunc func(raw []byte, expectedUsername string) (MediaHighlightsData, error)

// Decode calls fn(raw, expectedUsername).
func (fn MediaHighlightsDecoderFunc) Decode(raw []byte, expectedUsername string) (MediaHighlightsData, error) {
	return fn(raw, expectedUsername)
}

// SecurityData is the normalized intermediate representation produced by a
// pluggable SecurityDecoder before staleness evaluation.
type SecurityData struct {
	LastUpdated            *time.Time
	Status                 string
	ActiveBans             int
	TotalBans24h           int
	FlaggedProbes24h       int
	GeoIPDrops24h          int
	GeoIPAllowedCountries  []string
	GeoIPAllowLan          *bool
	GeoIPDroppedCountries  []api.GeoIpCountryDrop
	CrowdsecDecisions      int
	CrowdsecBlocklistCount *int
	CrowdsecEdgeDrops      *int
	CrowdsecStatus         *string
	Jails                  []api.SecurityJail
	RecentEvents           []api.SecurityEvent
	ThreatLevel            api.SecurityStatusResponseThreatLevel
}

// SecurityDecoder parses raw host-exported security/IPS JSON.
// Raw host schemas remain explicitly TBD behind this interface per Invariant #12.
type SecurityDecoder interface {
	Decode(raw []byte) (SecurityData, error)
}

// SecurityDecoderFunc adapts a function to SecurityDecoder.
type SecurityDecoderFunc func(raw []byte) (SecurityData, error)

// Decode calls fn(raw).
func (fn SecurityDecoderFunc) Decode(raw []byte) (SecurityData, error) {
	return fn(raw)
}

// BackupData is the normalized intermediate representation produced by a
// pluggable BackupDecoder before staleness and error evaluation.
type BackupData struct {
	LastUpdated       *time.Time
	Status            string
	LastNightlyResult string
	LastRunAt         *time.Time
	LastVerifyAt      *time.Time
	DurationSeconds   *int
	VerifyStatus      api.BackupStatusResponseVerifyStatus
	Repositories      []api.BackupRepository
	Errors            []string
}

// BackupDecoder parses raw host-exported backup/DR JSON.
// Raw host schemas remain explicitly TBD behind this interface per Invariant #12.
type BackupDecoder interface {
	Decode(raw []byte) (BackupData, error)
}

// BackupDecoderFunc adapts a function to BackupDecoder.
type BackupDecoderFunc func(raw []byte) (BackupData, error)

// Decode calls fn(raw).
func (fn BackupDecoderFunc) Decode(raw []byte) (BackupData, error) {
	return fn(raw)
}

// UpdatesData is the normalized intermediate representation produced by a
// pluggable UpdatesDecoder before staleness evaluation.
type UpdatesData struct {
	LastUpdated   *time.Time
	Status        string
	PendingCount  int
	TotalChecked  *int
	UpToDateCount *int
	Items         []api.UpdateItem
}

// UpdatesDecoder parses raw host-exported service updates JSON.
// Raw host schemas remain explicitly TBD behind this interface per Invariant #12.
type UpdatesDecoder interface {
	Decode(raw []byte) (UpdatesData, error)
}

// UpdatesDecoderFunc adapts a function to UpdatesDecoder.
type UpdatesDecoderFunc func(raw []byte) (UpdatesData, error)

// Decode calls fn(raw).
func (fn UpdatesDecoderFunc) Decode(raw []byte) (UpdatesData, error) {
	return fn(raw)
}

func readCappedRegularFile(path string, maxBytes int64) ([]byte, error) {
	cleanPath := filepath.Clean(path)
	info, err := os.Stat(cleanPath)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errNotRegularFile
	}
	if info.Size() > maxBytes {
		return nil, errFileTooLarge
	}

	// #nosec G304 -- cleanPath comes from operator-configured status file path.
	f, err := os.Open(cleanPath)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = f.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, errFileTooLarge
	}
	return data, nil
}

func parseOptionalTime(raw string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid RFC3339 timestamp: %w", err)
	}
	utc := t.UTC()
	return &utc, nil
}

func parseRequiredTime(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, errors.New("missing timestamp")
	}
	t, err := time.Parse(time.RFC3339Nano, trimmed)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid RFC3339 timestamp: %w", err)
	}
	return t.UTC(), nil
}

func nonEmptyPtr(p *string) *string {
	if p == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*p)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func strPtr(s string) *string {
	return &s
}

func defaultNow() time.Time {
	return time.Now().UTC()
}
