package telemetry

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
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/clocktower/clocktower/internal/adapters"
	"github.com/clocktower/clocktower/internal/api"
)

const (
	defaultProcPath          = "/proc"
	defaultStorageProbePath  = "/mnt/storage"
	defaultThermalPath       = "/sys/class/thermal"
	defaultHwmonPath         = "/sys/class/hwmon"
	defaultNetStatsPath      = "/host/net-stats"
	defaultRootPath          = "/"
	defaultCPUSampleInterval = 100 * time.Millisecond
	maxTelemetryJSONBytes    = 1 << 20 // 1 MiB
	maxSysfsFileBytes        = 64 * 1024
)

// StatfsFunc abstracts syscall.Statfs for testing disk capacity edge cases.
type StatfsFunc func(path string, buf *syscall.Statfs_t) error

// TelemetryOptions configures HostTelemetryProvider.
type TelemetryOptions struct {
	ProcPath          string
	StorageProbePath  string
	ThermalPath       string
	HwmonPath         string
	NetStatsPath      string
	TelemetryJSONPath string
	RootPath          string
	// ExtraJSONPath is the optional :ro host-exported telemetry-extra.json
	// (smartDisks[] and gpu); ExtraStaleAfter defaults to 10m.
	ExtraJSONPath   string
	ExtraStaleAfter time.Duration
	// CPUSampleInterval controls the delta window on the first CPU sample when
	// no baseline exists. Zero uses the 100ms default; negative disables sleeping.
	CPUSampleInterval time.Duration
	Statfs            StatfsFunc
	Logger            *slog.Logger
	Now               func() time.Time
}

// HostTelemetryProvider implements adapters.TelemetryProvider using direct
// container-visible procfs/sysfs/statvfs reads or an optional JSON override.
type HostTelemetryProvider struct {
	procPath          string
	storageProbePath  string
	thermalPath       string
	hwmonPath         string
	netStatsPath      string
	telemetryJSONPath string
	rootPath          string
	extraJSONPath     string
	extraStaleAfter   time.Duration
	cpuSampleInterval time.Duration
	statfs            StatfsFunc
	logger            *slog.Logger
	now               func() time.Time

	mu         sync.Mutex
	hasPrevCPU bool
	prevCPU    cpuSample
	hasPrevNet bool
	prevNet    netSample
}

var _ adapters.TelemetryProvider = (*HostTelemetryProvider)(nil)

type cpuSample struct {
	total uint64
	idle  uint64
}

type netSample struct {
	rx uint64
	tx uint64
	at time.Time
}

// NewTelemetryProvider constructs a HostTelemetryProvider with safe defaults.
func NewTelemetryProvider(opts TelemetryOptions) *HostTelemetryProvider {
	procPath := strings.TrimSpace(opts.ProcPath)
	if procPath == "" {
		procPath = defaultProcPath
	}
	storagePath := strings.TrimSpace(opts.StorageProbePath)
	if storagePath == "" {
		storagePath = defaultStorageProbePath
	}
	thermalPath := strings.TrimSpace(opts.ThermalPath)
	if thermalPath == "" {
		thermalPath = defaultThermalPath
	}
	hwmonPath := strings.TrimSpace(opts.HwmonPath)
	if hwmonPath == "" {
		hwmonPath = defaultHwmonPath
	}
	netStatsPath := strings.TrimSpace(opts.NetStatsPath)
	if netStatsPath == "" {
		netStatsPath = defaultNetStatsPath
	}
	rootPath := strings.TrimSpace(opts.RootPath)
	if rootPath == "" {
		rootPath = defaultRootPath
	}

	cpuInterval := opts.CPUSampleInterval
	if cpuInterval == 0 {
		cpuInterval = defaultCPUSampleInterval
	} else if cpuInterval < 0 {
		cpuInterval = 0
	}

	statfsFn := opts.Statfs
	if statfsFn == nil {
		statfsFn = syscall.Statfs
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}

	return &HostTelemetryProvider{
		procPath:          procPath,
		storageProbePath:  storagePath,
		thermalPath:       thermalPath,
		hwmonPath:         hwmonPath,
		netStatsPath:      netStatsPath,
		telemetryJSONPath: strings.TrimSpace(opts.TelemetryJSONPath),
		rootPath:          rootPath,
		extraJSONPath:     strings.TrimSpace(opts.ExtraJSONPath),
		extraStaleAfter:   opts.ExtraStaleAfter,
		cpuSampleInterval: cpuInterval,
		statfs:            statfsFn,
		logger:            logger,
		now:               nowFn,
	}
}

// GetTelemetry collects live host telemetry or reads the configured JSON fallback.
func (p *HostTelemetryProvider) GetTelemetry(ctx context.Context) api.TelemetryResponse {
	now := p.now().UTC()
	if ctx != nil && ctx.Err() != nil {
		return api.TelemetryResponse{
			SourceState:     api.SourceStateError,
			CollectedAt:     now,
			DegradedReasons: []string{"telemetry collection cancelled"},
		}
	}

	if p.telemetryJSONPath != "" {
		return p.mergeExtra(p.readTelemetryJSON(now), now)
	}

	return p.mergeExtra(p.collectDirect(ctx, now), now)
}

type telemetryJSONDisk struct {
	Path        string   `json:"path"`
	MountPath   string   `json:"mountPath"`
	FreeBytes   *int64   `json:"freeBytes"`
	UsedBytes   *int64   `json:"usedBytes"`
	TotalBytes  *int64   `json:"totalBytes"`
	UsedPercent *float64 `json:"usedPercent"`
}

type telemetryJSONPayload struct {
	CollectedAt          *time.Time           `json:"collectedAt"`
	CpuPercent           *float64             `json:"cpuPercent"`
	CpuTempBand          *api.TempBand        `json:"cpuTempBand"`
	CpuTempCelsius       *float64             `json:"cpuTempCelsius"`
	MemoryPercent        *float64             `json:"memoryPercent"`
	MemoryTotalBytes     *int64               `json:"memoryTotalBytes"`
	MemoryUsedBytes      *int64               `json:"memoryUsedBytes"`
	NetworkRxBytesPerSec *float64             `json:"networkRxBytesPerSec"`
	NetworkTxBytesPerSec *float64             `json:"networkTxBytesPerSec"`
	RootDisk             *telemetryJSONDisk   `json:"rootDisk"`
	StorageDisk          *telemetryJSONDisk   `json:"storageDisk"`
	UptimeSeconds        *int64               `json:"uptimeSeconds"`
	SmartDisks           []extraJSONSmartDisk `json:"smartDisks"`
	Gpu                  *extraJSONGPU        `json:"gpu"`
}

func (p *HostTelemetryProvider) readTelemetryJSON(now time.Time) api.TelemetryResponse {
	raw, err := readFileLimited(p.telemetryJSONPath, maxTelemetryJSONBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return api.TelemetryResponse{
				SourceState:     api.SourceStateMissing,
				CollectedAt:     now,
				DegradedReasons: []string{"telemetry json file missing"},
			}
		}
		p.logger.Warn("failed to read telemetry json", slog.String("error", err.Error()))
		return api.TelemetryResponse{
			SourceState:     api.SourceStateError,
			CollectedAt:     now,
			DegradedReasons: []string{"telemetry json file unreadable"},
		}
	}

	var payload telemetryJSONPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		p.logger.Warn("failed to decode telemetry json", slog.String("error", err.Error()))
		return api.TelemetryResponse{
			SourceState:     api.SourceStateError,
			CollectedAt:     now,
			DegradedReasons: []string{"telemetry json file malformed"},
		}
	}

	collectedAt := now
	if payload.CollectedAt != nil && !payload.CollectedAt.IsZero() {
		collectedAt = payload.CollectedAt.UTC()
	}

	cpuTemp := sanitizeFinitePtr(payload.CpuTempCelsius)
	var tempBand *api.TempBand
	if cpuTemp != nil {
		b := classifyTempBand(*cpuTemp)
		tempBand = &b
	}
	inlineDisks, inlineGPU := normalizeExtra(payload.SmartDisks, payload.Gpu)

	return api.TelemetryResponse{
		SmartDisks:           inlineDisks,
		Gpu:                  inlineGPU,
		SourceState:          api.SourceStateOk,
		CollectedAt:          collectedAt,
		CpuPercent:           clampFinitePtr(payload.CpuPercent, 0, 100),
		CpuTempCelsius:       cpuTemp,
		CpuTempBand:          tempBand,
		MemoryPercent:        clampFinitePtr(payload.MemoryPercent, 0, 100),
		MemoryTotalBytes:     nonNegativeInt64Ptr(payload.MemoryTotalBytes),
		MemoryUsedBytes:      nonNegativeInt64Ptr(payload.MemoryUsedBytes),
		UptimeSeconds:        nonNegativeInt64Ptr(payload.UptimeSeconds),
		RootDisk:             convertJSONDisk(payload.RootDisk, p.rootPath),
		StorageDisk:          convertJSONDisk(payload.StorageDisk, p.storageProbePath),
		NetworkRxBytesPerSec: nonNegativeFinitePtr(payload.NetworkRxBytesPerSec),
		NetworkTxBytesPerSec: nonNegativeFinitePtr(payload.NetworkTxBytesPerSec),
		DegradedReasons:      []string{},
	}
}

func convertJSONDisk(d *telemetryJSONDisk, fallbackMount string) *api.DiskUsage {
	if d == nil {
		return nil
	}
	mount := strings.TrimSpace(d.MountPath)
	if mount == "" {
		mount = strings.TrimSpace(d.Path)
	}
	if mount == "" {
		mount = fallbackMount
	}

	var total, used, free int64
	if d.TotalBytes != nil && *d.TotalBytes > 0 {
		total = *d.TotalBytes
	}
	if d.UsedBytes != nil && *d.UsedBytes > 0 {
		used = *d.UsedBytes
	}
	if d.FreeBytes != nil {
		if *d.FreeBytes > 0 {
			free = *d.FreeBytes
		}
	} else if total > used {
		free = total - used
	}

	var usedPct float64
	if pct := clampFinitePtr(d.UsedPercent, 0, 100); pct != nil {
		usedPct = *pct
	} else if total > 0 {
		pctVal := (float64(used) / float64(total)) * 100.0
		if isFinite(pctVal) {
			usedPct = clampFloat(pctVal, 0, 100)
		}
	}

	return &api.DiskUsage{
		MountPath:   mount,
		TotalBytes:  total,
		UsedBytes:   used,
		FreeBytes:   free,
		UsedPercent: usedPct,
	}
}

func (p *HostTelemetryProvider) collectDirect(ctx context.Context, now time.Time) api.TelemetryResponse {
	reasons := make([]string, 0, 6)

	cpuPct, cpuErr := p.readCPU(ctx)
	if cpuErr != nil {
		p.logger.Warn("cpu telemetry read failed", slog.String("error", cpuErr.Error()))
		reasons = append(reasons, "cpu telemetry unavailable")
	}

	memUsed, memTotal, memPct, memErr := p.readMemory()
	if memErr != nil {
		p.logger.Warn("memory telemetry read failed", slog.String("error", memErr.Error()))
		reasons = append(reasons, "memory telemetry unavailable")
	}

	uptimeSec, uptimeErr := p.readUptime()
	if uptimeErr != nil {
		p.logger.Warn("uptime telemetry read failed", slog.String("error", uptimeErr.Error()))
		reasons = append(reasons, "uptime telemetry unavailable")
	}

	rootDisk, rootErr := p.probeDisk(p.rootPath, p.rootPath)
	if rootErr != nil {
		p.logger.Warn("root disk telemetry failed", slog.String("error", rootErr.Error()))
		reasons = append(reasons, "root disk unavailable")
	}

	storageDisk, storageErr := p.probeDisk(p.storageProbePath, p.storageProbePath)
	if storageErr != nil {
		p.logger.Warn("storage probe telemetry failed", slog.String("error", storageErr.Error()))
		reasons = append(reasons, "storage probe unavailable")
	}

	cpuTemp, tempBand, thermalOK := p.readThermal()
	if !thermalOK {
		reasons = append(reasons, "cpu thermal sensor unavailable")
	}

	rxRate, txRate, netReason := p.readNetThroughput(now)
	if netReason != "" {
		reasons = append(reasons, netReason)
	}

	state := api.SourceStateOk
	if cpuErr != nil && memErr != nil && uptimeErr != nil {
		state = api.SourceStateError
	} else if len(reasons) > 0 {
		state = api.SourceStateMissing
	}

	return api.TelemetryResponse{
		SourceState:          state,
		CollectedAt:          now,
		CpuPercent:           cpuPct,
		CpuTempCelsius:       cpuTemp,
		CpuTempBand:          tempBand,
		MemoryUsedBytes:      memUsed,
		MemoryTotalBytes:     memTotal,
		MemoryPercent:        memPct,
		UptimeSeconds:        uptimeSec,
		RootDisk:             rootDisk,
		StorageDisk:          storageDisk,
		NetworkRxBytesPerSec: rxRate,
		NetworkTxBytesPerSec: txRate,
		DegradedReasons:      reasons,
	}
}

func (p *HostTelemetryProvider) readCPU(ctx context.Context) (*float64, error) {
	statPath := filepath.Join(p.procPath, "stat")

	p.mu.Lock()
	hasPrev := p.hasPrevCPU
	p.mu.Unlock()

	s1, err := parseProcStat(statPath)
	if err != nil {
		return nil, err
	}

	var prev cpuSample
	if !hasPrev {
		p.mu.Lock()
		if !p.hasPrevCPU {
			p.prevCPU = s1
			p.hasPrevCPU = true
			p.mu.Unlock()

			if p.cpuSampleInterval <= 0 {
				return nil, nil
			}
			if !sleepWithContext(ctx, p.cpuSampleInterval) {
				return nil, ctx.Err()
			}
			s2, err := parseProcStat(statPath)
			if err != nil {
				return nil, err
			}
			p.mu.Lock()
			prev = p.prevCPU
			p.prevCPU = s2
			p.mu.Unlock()
			return computeCPUPercent(prev, s2), nil
		}
		prev = p.prevCPU
		p.prevCPU = s1
		p.mu.Unlock()
		return computeCPUPercent(prev, s1), nil
	}

	p.mu.Lock()
	prev = p.prevCPU
	p.prevCPU = s1
	p.mu.Unlock()

	return computeCPUPercent(prev, s1), nil
}

func parseProcStat(path string) (cpuSample, error) {
	raw, err := readFileLimited(path, maxSysfsFileBytes)
	if err != nil {
		return cpuSample{}, err
	}

	for line := range strings.SplitSeq(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "cpu" {
			continue
		}
		limit := min(len(fields), 9) // user nice system idle iowait irq softirq steal
		var total uint64
		var idle uint64
		for i := 1; i < limit; i++ {
			v, err := strconv.ParseUint(fields[i], 10, 64)
			if err != nil {
				return cpuSample{}, fmt.Errorf("parse cpu field %d: %w", i, err)
			}
			if v > math.MaxUint64-total {
				return cpuSample{}, errors.New("cpu tick counter overflow")
			}
			total += v
			if i == 4 || i == 5 { // idle or iowait
				if v > math.MaxUint64-idle {
					return cpuSample{}, errors.New("cpu idle tick overflow")
				}
				idle += v
			}
		}
		return cpuSample{total: total, idle: idle}, nil
	}

	return cpuSample{}, errors.New("aggregate cpu line not found in proc stat")
}

func computeCPUPercent(prev, curr cpuSample) *float64 {
	if curr.total <= prev.total || curr.idle < prev.idle {
		return nil
	}
	totalDelta := curr.total - prev.total
	idleDelta := curr.idle - prev.idle
	if totalDelta == 0 {
		return nil
	}
	if idleDelta > totalDelta {
		idleDelta = totalDelta
	}
	busy := totalDelta - idleDelta
	pct := (float64(busy) / float64(totalDelta)) * 100.0
	if !isFinite(pct) {
		return nil
	}
	pct = clampFloat(pct, 0, 100)
	return &pct
}

func (p *HostTelemetryProvider) readMemory() (*int64, *int64, *float64, error) {
	raw, err := readFileLimited(filepath.Join(p.procPath, "meminfo"), maxSysfsFileBytes)
	if err != nil {
		return nil, nil, nil, err
	}

	var totalKB, availKB, freeKB, buffersKB, cachedKB uint64
	var hasTotal, hasAvail, hasFree bool

	for line := range strings.SplitSeq(string(raw), "\n") {
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:colon])
		fields := strings.Fields(line[colon+1:])
		if len(fields) == 0 {
			continue
		}
		val, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			continue
		}
		switch key {
		case "MemTotal":
			totalKB = val
			hasTotal = true
		case "MemAvailable":
			availKB = val
			hasAvail = true
		case "MemFree":
			freeKB = val
			hasFree = true
		case "Buffers":
			buffersKB = val
		case "Cached":
			cachedKB = val
		}
	}

	if !hasTotal || totalKB == 0 {
		return nil, nil, nil, errors.New("MemTotal missing or zero")
	}
	if !hasAvail {
		if !hasFree {
			return nil, nil, nil, errors.New("MemAvailable and MemFree missing")
		}
		availKB = saturatingAdd3(freeKB, buffersKB, cachedKB)
	}
	if availKB > totalKB {
		availKB = totalKB
	}

	usedKB := totalKB - availKB
	const maxKB = uint64(math.MaxInt64) / 1024
	if totalKB > maxKB {
		return nil, nil, nil, errors.New("memory size overflow")
	}

	totalBytes, ok := uint64ToInt64(totalKB * 1024)
	if !ok {
		return nil, nil, nil, errors.New("memory total bytes overflow")
	}
	usedBytes, ok := uint64ToInt64(usedKB * 1024)
	if !ok {
		return nil, nil, nil, errors.New("memory used bytes overflow")
	}

	pct := (float64(usedBytes) / float64(totalBytes)) * 100.0
	if !isFinite(pct) {
		return &usedBytes, &totalBytes, nil, nil
	}
	pct = clampFloat(pct, 0, 100)
	return &usedBytes, &totalBytes, &pct, nil
}

func (p *HostTelemetryProvider) readUptime() (*int64, error) {
	raw, err := readFileLimited(filepath.Join(p.procPath, "uptime"), maxSysfsFileBytes)
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return nil, errors.New("empty proc uptime")
	}
	secs, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || !isFinite(secs) || secs < 0 || secs > float64(math.MaxInt64) {
		return nil, errors.New("invalid proc uptime value")
	}
	val := int64(secs)
	return &val, nil
}

func (p *HostTelemetryProvider) probeDisk(fsPath, mountLabel string) (*api.DiskUsage, error) {
	var st syscall.Statfs_t
	if err := p.statfs(fsPath, &st); err != nil {
		return nil, err
	}

	bsize := st.Frsize
	if bsize <= 0 {
		bsize = st.Bsize
	}
	if bsize <= 0 {
		return nil, errors.New("invalid filesystem block size")
	}
	if st.Blocks == 0 || st.Blocks < st.Bfree {
		return nil, errors.New("invalid filesystem block counts")
	}

	ubsize := uint64(bsize)
	maxBlocks := uint64(math.MaxInt64) / ubsize
	if st.Blocks > maxBlocks || st.Bavail > maxBlocks {
		return nil, errors.New("filesystem byte size overflow")
	}

	usedBlocks := st.Blocks - st.Bfree
	totalBytes, ok := uint64ToInt64(st.Blocks * ubsize)
	if !ok || totalBytes <= 0 {
		return nil, errors.New("filesystem total bytes overflow")
	}
	usedBytes, ok := uint64ToInt64(usedBlocks * ubsize)
	if !ok {
		return nil, errors.New("filesystem used bytes overflow")
	}
	freeBytes, ok := uint64ToInt64(st.Bavail * ubsize)
	if !ok {
		return nil, errors.New("filesystem free bytes overflow")
	}

	denom := float64(usedBytes) + float64(freeBytes)
	var usedPct float64
	if denom > 0 {
		usedPct = (float64(usedBytes) / denom) * 100.0
	} else {
		usedPct = (float64(usedBytes) / float64(totalBytes)) * 100.0
	}
	if !isFinite(usedPct) {
		return nil, errors.New("filesystem percentage is non-finite")
	}
	usedPct = clampFloat(usedPct, 0, 100)

	return &api.DiskUsage{
		MountPath:   mountLabel,
		TotalBytes:  totalBytes,
		UsedBytes:   usedBytes,
		FreeBytes:   freeBytes,
		UsedPercent: usedPct,
	}, nil
}

func (p *HostTelemetryProvider) readThermal() (*float64, *api.TempBand, bool) {
	if temp, ok := readThermalZones(p.thermalPath); ok {
		band := classifyTempBand(temp)
		return &temp, &band, true
	}
	if temp, ok := readHwmonTemps(p.hwmonPath); ok {
		band := classifyTempBand(temp)
		return &temp, &band, true
	}
	return nil, nil, false
}

func readThermalZones(thermalPath string) (float64, bool) {
	zones, err := filepath.Glob(filepath.Join(thermalPath, "thermal_zone*"))
	if err != nil || len(zones) == 0 {
		return 0, false
	}
	sort.Strings(zones)

	bestPriority := 99
	var bestTemp float64
	found := false

	for _, zone := range zones {
		rawTemp, err := readFileLimited(filepath.Join(zone, "temp"), maxSysfsFileBytes)
		if err != nil {
			continue
		}
		milli, err := strconv.ParseInt(strings.TrimSpace(string(rawTemp)), 10, 64)
		if err != nil {
			continue
		}
		celsius := float64(milli) / 1000.0
		if !isFinite(celsius) || celsius < -273.15 {
			continue
		}

		prio := 2
		if rawType, err := readFileLimited(filepath.Join(zone, "type"), maxSysfsFileBytes); err == nil {
			zt := strings.ToLower(strings.TrimSpace(string(rawType)))
			switch {
			case strings.Contains(zt, "x86_pkg_temp") || strings.Contains(zt, "k10temp") || strings.Contains(zt, "coretemp"):
				prio = 0
			case strings.Contains(zt, "cpu") || strings.Contains(zt, "soc"):
				prio = 1
			}
		}

		if !found || prio < bestPriority {
			bestPriority = prio
			bestTemp = celsius
			found = true
			if prio == 0 {
				break
			}
		}
	}

	return bestTemp, found
}

func readHwmonTemps(hwmonPath string) (float64, bool) {
	dirs, err := filepath.Glob(filepath.Join(hwmonPath, "hwmon*"))
	if err != nil || len(dirs) == 0 {
		return 0, false
	}
	sort.Strings(dirs)

	bestPriority := 99
	var bestTemp float64
	found := false

	for _, dir := range dirs {
		inputs, err := filepath.Glob(filepath.Join(dir, "temp*_input"))
		if err != nil || len(inputs) == 0 {
			continue
		}
		sort.Strings(inputs)

		namePrio := 2
		if rawName, err := readFileLimited(filepath.Join(dir, "name"), maxSysfsFileBytes); err == nil {
			name := strings.ToLower(strings.TrimSpace(string(rawName)))
			switch {
			case strings.Contains(name, "coretemp") || strings.Contains(name, "k10temp") || strings.Contains(name, "zenpower"):
				namePrio = 0
			case strings.Contains(name, "cpu") || strings.Contains(name, "soc"):
				namePrio = 1
			}
		}

		for _, inputPath := range inputs {
			rawTemp, err := readFileLimited(inputPath, maxSysfsFileBytes)
			if err != nil {
				continue
			}
			milli, err := strconv.ParseInt(strings.TrimSpace(string(rawTemp)), 10, 64)
			if err != nil {
				continue
			}
			celsius := float64(milli) / 1000.0
			if !isFinite(celsius) || celsius < -273.15 {
				continue
			}

			prio := namePrio
			labelPath := strings.TrimSuffix(inputPath, "_input") + "_label"
			if rawLabel, err := readFileLimited(labelPath, maxSysfsFileBytes); err == nil {
				lbl := strings.ToLower(strings.TrimSpace(string(rawLabel)))
				if strings.Contains(lbl, "package") || strings.Contains(lbl, "tctl") || strings.Contains(lbl, "tdie") || strings.Contains(lbl, "cpu") {
					if prio > 0 {
						prio = 0
					}
				}
			}

			if !found || prio < bestPriority {
				bestPriority = prio
				bestTemp = celsius
				found = true
				if prio == 0 {
					return bestTemp, true
				}
			}
		}
	}

	return bestTemp, found
}

func classifyTempBand(celsius float64) api.TempBand {
	switch {
	case celsius < 60.0:
		return api.Cool
	case celsius < 78.0:
		return api.Warm
	default:
		return api.Hot
	}
}

func (p *HostTelemetryProvider) readNetThroughput(now time.Time) (*float64, *float64, string) {
	rx, tx, ok := readNetBytes(p.netStatsPath)
	if !ok {
		return nil, nil, "network stats unavailable"
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.hasPrevNet {
		p.prevNet = netSample{rx: rx, tx: tx, at: now}
		p.hasPrevNet = true
		return nil, nil, "network throughput awaiting baseline"
	}

	prev := p.prevNet
	p.prevNet = netSample{rx: rx, tx: tx, at: now}

	dt := now.Sub(prev.at).Seconds()
	if dt <= 0 || !isFinite(dt) {
		return nil, nil, "network throughput interval invalid"
	}
	if rx < prev.rx || tx < prev.tx {
		return nil, nil, "network counter reset"
	}

	rxRate := float64(rx-prev.rx) / dt
	txRate := float64(tx-prev.tx) / dt
	if !isFinite(rxRate) || !isFinite(txRate) || rxRate < 0 || txRate < 0 {
		return nil, nil, "network throughput invalid"
	}
	return &rxRate, &txRate, ""
}

func readNetBytes(netStatsPath string) (uint64, uint64, bool) {
	info, err := os.Stat(netStatsPath)
	if err != nil || !info.IsDir() {
		return 0, 0, false
	}

	if rx, tx, ok := readNetCounterPair(filepath.Join(netStatsPath, "rx_bytes"), filepath.Join(netStatsPath, "tx_bytes")); ok {
		return rx, tx, true
	}

	entries, err := os.ReadDir(netStatsPath)
	if err != nil {
		return 0, 0, false
	}

	var totalRx, totalTx uint64
	found := false
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "lo" {
			continue
		}
		ifaceDir := filepath.Join(netStatsPath, entry.Name())
		rx, tx, ok := readNetCounterPair(
			filepath.Join(ifaceDir, "statistics", "rx_bytes"),
			filepath.Join(ifaceDir, "statistics", "tx_bytes"),
		)
		if !ok {
			rx, tx, ok = readNetCounterPair(
				filepath.Join(ifaceDir, "rx_bytes"),
				filepath.Join(ifaceDir, "tx_bytes"),
			)
		}
		if !ok {
			continue
		}
		totalRx = saturatingAdd(totalRx, rx)
		totalTx = saturatingAdd(totalTx, tx)
		found = true
	}

	return totalRx, totalTx, found
}

func readNetCounterPair(rxPath, txPath string) (uint64, uint64, bool) {
	rxRaw, err := readFileLimited(rxPath, maxSysfsFileBytes)
	if err != nil {
		return 0, 0, false
	}
	txRaw, err := readFileLimited(txPath, maxSysfsFileBytes)
	if err != nil {
		return 0, 0, false
	}
	rx, err := strconv.ParseUint(strings.TrimSpace(string(rxRaw)), 10, 64)
	if err != nil {
		return 0, 0, false
	}
	tx, err := strconv.ParseUint(strings.TrimSpace(string(txRaw)), 10, 64)
	if err != nil {
		return 0, 0, false
	}
	return rx, tx, true
}

func readFileLimited(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path) // #nosec G304 -- reading configured host telemetry/procfs/sysfs file path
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
		return nil, fmt.Errorf("file exceeds %d byte limit", maxBytes)
	}
	return data, nil
}

func sleepWithContext(ctx context.Context, d time.Duration) bool {
	if ctx == nil {
		time.Sleep(d)
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func clampFloat(v, minVal, maxVal float64) float64 {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

func sanitizeFinitePtr(p *float64) *float64 {
	if p == nil || !isFinite(*p) {
		return nil
	}
	v := *p
	return &v
}

func nonNegativeFinitePtr(p *float64) *float64 {
	if p == nil || !isFinite(*p) || *p < 0 {
		return nil
	}
	v := *p
	return &v
}

func clampFinitePtr(p *float64, minVal, maxVal float64) *float64 {
	if p == nil || !isFinite(*p) {
		return nil
	}
	v := clampFloat(*p, minVal, maxVal)
	return &v
}

func nonNegativeInt64Ptr(p *int64) *int64 {
	if p == nil || *p < 0 {
		return nil
	}
	v := *p
	return &v
}

func uint64ToInt64(v uint64) (int64, bool) {
	if v > math.MaxInt64 {
		return 0, false
	}
	return int64(v), true
}

func saturatingAdd(a, b uint64) uint64 {
	if b > math.MaxUint64-a {
		return math.MaxUint64
	}
	return a + b
}

func saturatingAdd3(a, b, c uint64) uint64 {
	return saturatingAdd(saturatingAdd(a, b), c)
}
