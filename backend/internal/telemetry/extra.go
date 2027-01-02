package telemetry

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

const (
	maxExtraSmartDisks = 32
	maxExtraStringLen  = 128
	defaultExtraStale  = 10 * time.Minute
)

// extraJSONSmartDisk is the provisional (TBD, Invariant #12) host-exported S.M.A.R.T. entry.
type extraJSONSmartDisk struct {
	Device       string   `json:"device"`
	Label        *string  `json:"label"`
	Model        *string  `json:"model"`
	Health       string   `json:"health"`
	TempCelsius  *float64 `json:"tempCelsius"`
	PowerOnHours *int64   `json:"powerOnHours"`
	WearPercent  *float64 `json:"wearPercent"`
}

// extraJSONGPU is the provisional (TBD, Invariant #12) host-exported iGPU/QSV entry.
type extraJSONGPU struct {
	Label              *string  `json:"label"`
	UtilizationPercent *float64 `json:"utilizationPercent"`
	QsvPercent         *float64 `json:"qsvPercent"`
	TempCelsius        *float64 `json:"tempCelsius"`
	PowerWatts         *float64 `json:"powerWatts"`
}

type extraJSONPayload struct {
	CollectedAt *time.Time           `json:"collectedAt"`
	SmartDisks  []extraJSONSmartDisk `json:"smartDisks"`
	Gpu         *extraJSONGPU        `json:"gpu"`
}

// normalizeExtra converts provisional host-exported entries into API types,
// returning nil (never empty non-nil) when nothing usable remains.
func normalizeExtra(disks []extraJSONSmartDisk, gpu *extraJSONGPU) (*[]api.SmartDisk, *api.GpuTelemetry) {
	var outDisks *[]api.SmartDisk
	if len(disks) > 0 {
		list := make([]api.SmartDisk, 0, len(disks))
		for _, d := range disks {
			device := cleanExtraString(&d.Device)
			if device == nil {
				continue
			}
			if len(list) >= maxExtraSmartDisks {
				break
			}
			temp := sanitizeFinitePtr(d.TempCelsius)
			var band *api.TempBand
			if temp != nil {
				b := classifySmartBand(*temp)
				band = &b
			}
			list = append(list, api.SmartDisk{
				Device:       *device,
				Label:        cleanExtraString(d.Label),
				Model:        cleanExtraString(d.Model),
				Health:       normalizeSmartHealth(d.Health),
				TempCelsius:  temp,
				TempBand:     band,
				PowerOnHours: nonNegativeInt64Ptr(d.PowerOnHours),
				WearPercent:  clampFinitePtr(d.WearPercent, 0, 100),
			})
		}
		if len(list) > 0 {
			outDisks = &list
		}
	}

	var outGPU *api.GpuTelemetry
	if gpu != nil {
		temp := sanitizeFinitePtr(gpu.TempCelsius)
		var band *api.TempBand
		if temp != nil {
			b := classifyTempBand(*temp)
			band = &b
		}
		g := api.GpuTelemetry{
			Label:              cleanExtraString(gpu.Label),
			UtilizationPercent: clampFinitePtr(gpu.UtilizationPercent, 0, 100),
			QsvPercent:         clampFinitePtr(gpu.QsvPercent, 0, 100),
			TempCelsius:        temp,
			TempBand:           band,
			PowerWatts:         nonNegativeFinitePtr(gpu.PowerWatts),
		}
		if g.Label != nil || g.UtilizationPercent != nil || g.QsvPercent != nil || g.TempCelsius != nil || g.PowerWatts != nil {
			outGPU = &g
		}
	}
	return outDisks, outGPU
}

func cleanExtraString(s *string) *string {
	if s == nil {
		return nil
	}
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(*s))
	if cleaned == "" {
		return nil
	}
	if len(cleaned) > maxExtraStringLen {
		cleaned = cleaned[:maxExtraStringLen]
	}
	return &cleaned
}

func normalizeSmartHealth(raw string) api.SmartDiskHealth {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "passed":
		return api.SmartDiskHealthPassed
	case "warning":
		return api.SmartDiskHealthWarning
	case "failed":
		return api.SmartDiskHealthFailed
	default:
		return api.SmartDiskHealthUnknown
	}
}

// classifySmartBand maps drive temperature to cool (<45C), warm (<55C), or hot.
func classifySmartBand(celsius float64) api.TempBand {
	switch {
	case celsius < 45.0:
		return api.Cool
	case celsius < 55.0:
		return api.Warm
	default:
		return api.Hot
	}
}

// readExtra loads the optional extra telemetry JSON. It returns nil,nil when the
// file is absent, stale, oversized, or malformed, without affecting core vitals.
func (p *HostTelemetryProvider) readExtra(now time.Time) (*[]api.SmartDisk, *api.GpuTelemetry) {
	if p.extraJSONPath == "" {
		return nil, nil
	}
	raw, err := readFileLimited(p.extraJSONPath, maxTelemetryJSONBytes)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			p.logger.Warn("failed to read extra telemetry json", slog.String("error", err.Error()))
		}
		return nil, nil
	}
	var payload extraJSONPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		p.logger.Warn("failed to decode extra telemetry json", slog.String("error", err.Error()))
		return nil, nil
	}
	staleAfter := p.extraStaleAfter
	if staleAfter <= 0 {
		staleAfter = defaultExtraStale
	}
	if payload.CollectedAt == nil || payload.CollectedAt.IsZero() {
		p.logger.Warn("extra telemetry json missing collectedAt; ignoring")
		return nil, nil
	}
	if now.Sub(payload.CollectedAt.UTC()) > staleAfter {
		p.logger.Warn("extra telemetry json is stale; ignoring")
		return nil, nil
	}
	return normalizeExtra(payload.SmartDisks, payload.Gpu)
}

// mergeExtra fills SmartDisks/Gpu on resp from the extra file when not already set.
func (p *HostTelemetryProvider) mergeExtra(resp api.TelemetryResponse, now time.Time) api.TelemetryResponse {
	if resp.SmartDisks != nil && resp.Gpu != nil {
		return resp
	}
	disks, gpu := p.readExtra(now)
	if resp.SmartDisks == nil {
		resp.SmartDisks = disks
	}
	if resp.Gpu == nil {
		resp.Gpu = gpu
	}
	return resp
}
