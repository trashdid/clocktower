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

const defaultSecurityStaleAfter = 2 * time.Hour

// SecurityOptions configures SecurityAdapter.
type SecurityOptions struct {
	Path       string
	StaleAfter time.Duration
	Decoder    SecurityDecoder
	Logger     *slog.Logger
	Now        func() time.Time
}

// SecurityAdapter reads host-exported Security & IPS status JSON files using a
// pluggable TBD decoder.
type SecurityAdapter struct {
	path       string
	staleAfter time.Duration
	decoder    SecurityDecoder
	logger     *slog.Logger
	now        func() time.Time
}

var _ adapters.SecurityAdapter = (*SecurityAdapter)(nil)

// NewSecurityAdapter creates a SecurityAdapter with safe defaults.
func NewSecurityAdapter(opts SecurityOptions) *SecurityAdapter {
	staleAfter := opts.StaleAfter
	if staleAfter <= 0 {
		staleAfter = defaultSecurityStaleAfter
	}
	decoder := opts.Decoder
	if decoder == nil {
		decoder = ProvisionalSecurityDecoder{}
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = defaultNow
	}
	return &SecurityAdapter{
		path:       strings.TrimSpace(opts.Path),
		staleAfter: staleAfter,
		decoder:    decoder,
		logger:     logger,
		now:        nowFn,
	}
}

// GetStatus reads and normalizes the host-exported Security & IPS status file.
func (a *SecurityAdapter) GetStatus(ctx context.Context) api.SecurityStatusResponse {
	if ctx != nil && ctx.Err() != nil {
		return securityFallback(api.SourceStateError, "security status request cancelled")
	}

	if a.path == "" {
		return securityFallback(api.SourceStateMissing, "security status path is not configured")
	}

	raw, err := readCappedRegularFile(a.path, maxStatusFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return securityFallback(api.SourceStateMissing, "security status file not found")
		}
		a.logger.Warn("failed to read security status file", slog.String("error", err.Error()))
		return securityFallback(api.SourceStateError, "security status file is unavailable")
	}

	data, err := a.decoder.Decode(raw)
	if err != nil {
		a.logger.Warn("failed to decode security status file", slog.String("error", err.Error()))
		return securityFallback(api.SourceStateError, "security status data could not be parsed")
	}

	if data.LastUpdated == nil {
		return securityFallback(api.SourceStateError, "status payload missing required timestamp")
	}

	jails := data.Jails
	if jails == nil {
		jails = []api.SecurityJail{}
	}
	events := data.RecentEvents
	if events == nil {
		events = []api.SecurityEvent{}
	}

	threatLevel := data.ThreatLevel
	if threatLevel == "" || !threatLevel.Valid() {
		threatLevel = computeThreatLevel(data.Status, data.ActiveBans, data.FlaggedProbes24h, data.CrowdsecDecisions)
	}

	sourceState := api.SourceStateOk
	var degradedReason *string
	now := a.now().UTC()
	if data.LastUpdated != nil && now.Sub(*data.LastUpdated) > a.staleAfter {
		sourceState = api.SourceStateStale
		degradedReason = strPtr("security status data is stale")
	}

	var allowedCountries *[]string
	if len(data.GeoIPAllowedCountries) > 0 {
		copied := make([]string, len(data.GeoIPAllowedCountries))
		copy(copied, data.GeoIPAllowedCountries)
		allowedCountries = &copied
	}

	var droppedCountries *[]api.GeoIpCountryDrop
	if len(data.GeoIPDroppedCountries) > 0 {
		copied := make([]api.GeoIpCountryDrop, len(data.GeoIPDroppedCountries))
		copy(copied, data.GeoIPDroppedCountries)
		droppedCountries = &copied
	}

	return api.SecurityStatusResponse{
		SourceState:            sourceState,
		LastUpdated:            data.LastUpdated,
		ThreatLevel:            threatLevel,
		ActiveBans:             data.ActiveBans,
		TotalBans24h:           data.TotalBans24h,
		FlaggedProbes24h:       data.FlaggedProbes24h,
		GeoIpDrops24h:          data.GeoIPDrops24h,
		GeoIpAllowedCountries:  allowedCountries,
		GeoIpAllowLan:          data.GeoIPAllowLan,
		GeoIpDroppedCountries:  droppedCountries,
		Jails:                  jails,
		RecentEvents:           events,
		CrowdsecStatus:         nonEmptyPtr(data.CrowdsecStatus),
		CrowdsecDecisions:      data.CrowdsecDecisions,
		CrowdsecBlocklistCount: data.CrowdsecBlocklistCount,
		CrowdsecEdgeDrops:      data.CrowdsecEdgeDrops,
		DegradedReason:         degradedReason,
	}
}

func computeThreatLevel(status string, activeBans, flaggedProbes, crowdsecDecisions int) api.SecurityStatusResponseThreatLevel {
	normalizedStatus := strings.ToLower(strings.TrimSpace(status))
	if activeBans >= 5 || normalizedStatus == "error" {
		return api.SecurityStatusResponseThreatLevelHigh
	}
	if activeBans > 0 || flaggedProbes > 0 || crowdsecDecisions > 0 || normalizedStatus == "warn" {
		return api.SecurityStatusResponseThreatLevelElevated
	}
	return api.SecurityStatusResponseThreatLevelLow
}

func securityFallback(state api.SourceState, reason string) api.SecurityStatusResponse {
	return api.SecurityStatusResponse{
		SourceState:    state,
		ThreatLevel:    api.SecurityStatusResponseThreatLevelUnknown,
		Jails:          []api.SecurityJail{},
		RecentEvents:   []api.SecurityEvent{},
		DegradedReason: strPtr(reason),
	}
}

// ProvisionalSecurityDecoder is the provisional decoder matching the offsite
// security fixture shape until the host Fail2Ban/CrowdSec/GeoIP2 schema is confirmed.
type ProvisionalSecurityDecoder struct{}

type provisionalSecurityPayload struct {
	GeneratedAt string `json:"generatedAt"`
	Status      string `json:"status"`
	Fail2Ban    struct {
		Enabled bool `json:"enabled"`
		Jails   []struct {
			Name            string `json:"name"`
			CurrentlyBanned int    `json:"currentlyBanned"`
			TotalBanned     int    `json:"totalBanned"`
			CurrentlyFailed *int   `json:"currentlyFailed"`
		} `json:"jails"`
		ActiveBans    []json.RawMessage `json:"activeBans"`
		RecentHistory []struct {
			Jail      string `json:"jail"`
			IP        string `json:"ip"`
			Action    string `json:"action"`
			Timestamp string `json:"timestamp"`
		} `json:"recentHistory"`
	} `json:"fail2ban"`
	CrowdSec struct {
		Enabled          bool `json:"enabled"`
		BouncerConnected bool `json:"bouncerConnected"`
		ActiveDecisions  int  `json:"activeDecisions"`
		BlocklistCount   *int `json:"blocklistCount"`
		EdgeDrops        *int `json:"edgeDrops"`
	} `json:"crowdsec"`
	GeoIP2 struct {
		Enabled            bool              `json:"enabled"`
		BlockedRequests24h int               `json:"blockedRequests24h"`
		FlaggedProbes      int               `json:"flaggedProbes"`
		AllowedCountries   []string          `json:"allowedCountries"`
		AllowLan           *bool             `json:"allowLan"`
		DroppedCountries   []json.RawMessage `json:"droppedCountries"`
	} `json:"geoip2"`
}

// Decode parses the provisional security status JSON payload.
func (ProvisionalSecurityDecoder) Decode(raw []byte) (SecurityData, error) {
	var p provisionalSecurityPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return SecurityData{}, fmt.Errorf("unmarshal security status: %w", err)
	}

	if strings.TrimSpace(p.GeneratedAt) == "" {
		return SecurityData{}, errors.New("security status missing required generatedAt timestamp")
	}
	lastUpdated, err := parseRequiredTime(p.GeneratedAt)
	if err != nil {
		return SecurityData{}, err
	}

	jails := make([]api.SecurityJail, 0, len(p.Fail2Ban.Jails))
	activeBans := 0
	totalBans := 0
	for _, j := range p.Fail2Ban.Jails {
		jailStatus := "ok"
		if j.CurrentlyBanned > 0 {
			jailStatus = "alert"
		}
		jails = append(jails, api.SecurityJail{
			Name:            j.Name,
			ActiveBans:      j.CurrentlyBanned,
			TotalBans:       j.TotalBanned,
			CurrentlyFailed: j.CurrentlyFailed,
			Status:          jailStatus,
		})
		activeBans += j.CurrentlyBanned
		totalBans += j.TotalBanned
	}
	if activeBans == 0 && len(p.Fail2Ban.ActiveBans) > 0 {
		activeBans = len(p.Fail2Ban.ActiveBans)
	}

	events := make([]api.SecurityEvent, 0, len(p.Fail2Ban.RecentHistory))
	for _, h := range p.Fail2Ban.RecentHistory {
		ts, err := parseRequiredTime(h.Timestamp)
		if err != nil {
			return SecurityData{}, fmt.Errorf("recentHistory entry: %w", err)
		}
		events = append(events, api.SecurityEvent{
			Timestamp: ts,
			Source:    "fail2ban",
			Action:    h.Action,
			Summary:   fmt.Sprintf("%s %s %s", h.Jail, h.Action, h.IP),
		})
	}

	crowdsecStatus := "disabled"
	if p.CrowdSec.Enabled {
		if p.CrowdSec.BouncerConnected {
			crowdsecStatus = "connected"
		} else {
			crowdsecStatus = "disconnected"
		}
	}

	var allowedCountries []string
	for _, c := range p.GeoIP2.AllowedCountries {
		if trimmed := strings.TrimSpace(c); trimmed != "" {
			allowedCountries = append(allowedCountries, trimmed)
		}
	}

	var droppedCountries []api.GeoIpCountryDrop
	for _, rawEntry := range p.GeoIP2.DroppedCountries {
		if entry, ok := parseDroppedCountryEntry(rawEntry); ok {
			droppedCountries = append(droppedCountries, entry)
		}
	}

	return SecurityData{
		LastUpdated:            &lastUpdated,
		Status:                 p.Status,
		ActiveBans:             activeBans,
		TotalBans24h:           totalBans,
		FlaggedProbes24h:       p.GeoIP2.FlaggedProbes,
		GeoIPDrops24h:          p.GeoIP2.BlockedRequests24h,
		GeoIPAllowedCountries:  allowedCountries,
		GeoIPAllowLan:          p.GeoIP2.AllowLan,
		GeoIPDroppedCountries:  droppedCountries,
		CrowdsecDecisions:      p.CrowdSec.ActiveDecisions,
		CrowdsecBlocklistCount: p.CrowdSec.BlocklistCount,
		CrowdsecEdgeDrops:      p.CrowdSec.EdgeDrops,
		CrowdsecStatus:         strPtr(crowdsecStatus),
		Jails:                  jails,
		RecentEvents:           events,
	}, nil
}

func parseDroppedCountryEntry(raw json.RawMessage) (api.GeoIpCountryDrop, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return api.GeoIpCountryDrop{}, false
	}

	var code string
	if err := json.Unmarshal(raw, &code); err == nil {
		code = strings.TrimSpace(code)
		if code == "" {
			return api.GeoIpCountryDrop{}, false
		}
		return api.GeoIpCountryDrop{Country: code}, true
	}

	var obj struct {
		Country string `json:"country"`
		Count   *int   `json:"count"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		country := strings.TrimSpace(obj.Country)
		if country == "" {
			return api.GeoIpCountryDrop{}, false
		}
		return api.GeoIpCountryDrop{
			Country: country,
			Count:   obj.Count,
		}, true
	}

	return api.GeoIpCountryDrop{}, false
}
