package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

func TestTelemetryJSONFixtureCompatibility(t *testing.T) {
	fixturePath := filepath.Join("..", "..", "..", "fixtures", "telemetry", "host-metrics.json")
	fixedNow := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)

	p := NewTelemetryProvider(TelemetryOptions{
		TelemetryJSONPath: fixturePath,
		Now:               func() time.Time { return fixedNow },
	})

	resp := p.GetTelemetry(context.Background())
	if resp.SourceState != api.SourceStateOk {
		t.Fatalf("expected SourceStateOk, got %q (reasons=%v)", resp.SourceState, resp.DegradedReasons)
	}
	if len(resp.DegradedReasons) != 0 {
		t.Fatalf("expected empty DegradedReasons, got %v", resp.DegradedReasons)
	}
	if resp.CpuPercent == nil || *resp.CpuPercent != 18.4 {
		t.Fatalf("unexpected CpuPercent: %v", resp.CpuPercent)
	}
	if resp.CpuTempCelsius == nil || *resp.CpuTempCelsius != 47.5 {
		t.Fatalf("unexpected CpuTempCelsius: %v", resp.CpuTempCelsius)
	}
	if resp.CpuTempBand == nil || *resp.CpuTempBand != api.Cool {
		t.Fatalf("expected Cool CpuTempBand, got %v", resp.CpuTempBand)
	}
	if resp.RootDisk == nil {
		t.Fatal("expected RootDisk to be populated")
	}
	if resp.RootDisk.MountPath != "/" {
		t.Fatalf("expected RootDisk.MountPath '/', got %q", resp.RootDisk.MountPath)
	}
	wantRootFree := int64(512110190592 - 128849018880)
	if resp.RootDisk.FreeBytes != wantRootFree {
		t.Fatalf("expected RootDisk.FreeBytes %d, got %d", wantRootFree, resp.RootDisk.FreeBytes)
	}
	if resp.StorageDisk == nil {
		t.Fatal("expected StorageDisk to be populated")
	}
	if resp.StorageDisk.MountPath != "/mnt/storage" {
		t.Fatalf("expected StorageDisk.MountPath '/mnt/storage', got %q", resp.StorageDisk.MountPath)
	}
	wantStorageFree := int64(16000000000000 - 8796093022208)
	if resp.StorageDisk.FreeBytes != wantStorageFree {
		t.Fatalf("expected StorageDisk.FreeBytes %d, got %d", wantStorageFree, resp.StorageDisk.FreeBytes)
	}
	if _, err := json.Marshal(resp); err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
}

func TestTelemetryJSONEdgeCases(t *testing.T) {
	t.Run("missing file returns SourceStateMissing", func(t *testing.T) {
		p := NewTelemetryProvider(TelemetryOptions{
			TelemetryJSONPath: filepath.Join(t.TempDir(), "does-not-exist.json"),
		})
		resp := p.GetTelemetry(context.Background())
		if resp.SourceState != api.SourceStateMissing {
			t.Fatalf("expected SourceStateMissing, got %q", resp.SourceState)
		}
		if len(resp.DegradedReasons) == 0 {
			t.Fatal("expected degraded reason")
		}
	})

	t.Run("malformed json returns SourceStateError", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "bad.json")
		if err := os.WriteFile(path, []byte(`{"cpuPercent": `), 0o600); err != nil {
			t.Fatal(err)
		}
		p := NewTelemetryProvider(TelemetryOptions{
			TelemetryJSONPath: path,
		})
		resp := p.GetTelemetry(context.Background())
		if resp.SourceState != api.SourceStateError {
			t.Fatalf("expected SourceStateError, got %q", resp.SourceState)
		}
	})

	t.Run("directory path returns SourceStateError", func(t *testing.T) {
		p := NewTelemetryProvider(TelemetryOptions{
			TelemetryJSONPath: t.TempDir(),
		})
		resp := p.GetTelemetry(context.Background())
		if resp.SourceState != api.SourceStateError {
			t.Fatalf("expected SourceStateError, got %q", resp.SourceState)
		}
	})

	t.Run("mountPath and explicit freeBytes honored", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "custom.json")
		content := `{
			"cpuTempCelsius": 80.5,
			"rootDisk": {
				"mountPath": "/custom",
				"totalBytes": 1000,
				"usedBytes": 400,
				"freeBytes": 550
			}
		}`
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		p := NewTelemetryProvider(TelemetryOptions{
			TelemetryJSONPath: path,
		})
		resp := p.GetTelemetry(context.Background())
		if resp.SourceState != api.SourceStateOk {
			t.Fatalf("expected SourceStateOk, got %q", resp.SourceState)
		}
		if resp.CpuTempBand == nil || *resp.CpuTempBand != api.Hot {
			t.Fatalf("expected Hot band, got %v", resp.CpuTempBand)
		}
		if resp.RootDisk == nil || resp.RootDisk.MountPath != "/custom" || resp.RootDisk.FreeBytes != 550 {
			t.Fatalf("unexpected RootDisk: %+v", resp.RootDisk)
		}
		if math.Abs(resp.RootDisk.UsedPercent-40.0) > 0.01 {
			t.Fatalf("expected computed UsedPercent 40.0, got %v", resp.RootDisk.UsedPercent)
		}
	})
}

func TestDirectTelemetryFullLifecycle(t *testing.T) {
	tmp := t.TempDir()
	procDir := filepath.Join(tmp, "proc")
	thermalDir := filepath.Join(tmp, "thermal")
	hwmonDir := filepath.Join(tmp, "hwmon")
	netDir := filepath.Join(tmp, "net")
	rootDir := filepath.Join(tmp, "root")
	storageDir := filepath.Join(tmp, "storage")

	for _, d := range []string{
		procDir,
		filepath.Join(thermalDir, "thermal_zone0"),
		filepath.Join(thermalDir, "thermal_zone1"),
		netDir,
		rootDir,
		storageDir,
	} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	writeTestFile(t, filepath.Join(procDir, "stat"), "cpu  100 0 100 800 0 0 0 0 0 0\ncpu0 50 0 50 400 0 0 0 0\n")
	writeTestFile(t, filepath.Join(procDir, "meminfo"), "MemTotal:       1000 kB\nMemFree:         200 kB\nMemAvailable:    400 kB\n")
	writeTestFile(t, filepath.Join(procDir, "uptime"), "12345.67 8910.11\n")
	writeTestFile(t, filepath.Join(thermalDir, "thermal_zone0", "type"), "acpitz\n")
	writeTestFile(t, filepath.Join(thermalDir, "thermal_zone0", "temp"), "30000\n")
	writeTestFile(t, filepath.Join(thermalDir, "thermal_zone1", "type"), "x86_pkg_temp\n")
	writeTestFile(t, filepath.Join(thermalDir, "thermal_zone1", "temp"), "62500\n")
	writeTestFile(t, filepath.Join(netDir, "rx_bytes"), "10000\n")
	writeTestFile(t, filepath.Join(netDir, "tx_bytes"), "5000\n")

	now := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := now

	p := NewTelemetryProvider(TelemetryOptions{
		ProcPath:          procDir,
		ThermalPath:       thermalDir,
		HwmonPath:         hwmonDir,
		NetStatsPath:      netDir,
		RootPath:          rootDir,
		StorageProbePath:  storageDir,
		CPUSampleInterval: -1, // skip sleep on first sample
		Now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return curNow
		},
		Statfs: func(path string, st *syscall.Statfs_t) error {
			switch path {
			case rootDir:
				st.Frsize = 4096
				st.Blocks = 1000
				st.Bfree = 750
				st.Bavail = 750
				return nil
			case storageDir:
				st.Frsize = 4096
				st.Blocks = 2000
				st.Bfree = 1000
				st.Bavail = 1000
				return nil
			default:
				return os.ErrNotExist
			}
		},
	})

	// First sample initializes CPU & NIC baselines (NIC returns nil without degrading sourceState).
	r1 := p.GetTelemetry(context.Background())
	if r1.SourceState != api.SourceStateOk {
		t.Fatalf("expected SourceStateOk on initial NIC baseline, got %q (reasons=%v)", r1.SourceState, r1.DegradedReasons)
	}
	if len(r1.DegradedReasons) != 0 {
		t.Fatalf("expected zero degraded reasons on initial NIC baseline, got %v", r1.DegradedReasons)
	}
	if r1.CpuPercent != nil {
		t.Fatalf("expected nil CpuPercent on single sample without sleep, got %v", *r1.CpuPercent)
	}
	if r1.MemoryTotalBytes == nil || *r1.MemoryTotalBytes != 1000*1024 {
		t.Fatalf("unexpected MemoryTotalBytes: %v", r1.MemoryTotalBytes)
	}
	if r1.MemoryUsedBytes == nil || *r1.MemoryUsedBytes != 600*1024 {
		t.Fatalf("unexpected MemoryUsedBytes: %v", r1.MemoryUsedBytes)
	}
	if r1.MemoryPercent == nil || math.Abs(*r1.MemoryPercent-60.0) > 0.01 {
		t.Fatalf("unexpected MemoryPercent: %v", r1.MemoryPercent)
	}
	if r1.UptimeSeconds == nil || *r1.UptimeSeconds != 12345 {
		t.Fatalf("unexpected UptimeSeconds: %v", r1.UptimeSeconds)
	}
	if r1.CpuTempCelsius == nil || *r1.CpuTempCelsius != 62.5 {
		t.Fatalf("expected x86_pkg_temp 62.5, got %v", r1.CpuTempCelsius)
	}
	if r1.CpuTempBand == nil || *r1.CpuTempBand != api.Warm {
		t.Fatalf("expected Warm temp band, got %v", r1.CpuTempBand)
	}
	if r1.RootDisk == nil || math.Abs(r1.RootDisk.UsedPercent-25.0) > 0.01 {
		t.Fatalf("unexpected RootDisk: %+v", r1.RootDisk)
	}
	if r1.StorageDisk == nil || math.Abs(r1.StorageDisk.UsedPercent-50.0) > 0.01 {
		t.Fatalf("unexpected StorageDisk: %+v", r1.StorageDisk)
	}
	if r1.NetworkRxBytesPerSec != nil || r1.NetworkTxBytesPerSec != nil {
		t.Fatal("expected nil network rates on initial baseline sample")
	}

	// Advance counters & time by 2s for second sample.
	writeTestFile(t, filepath.Join(procDir, "stat"), "cpu  150 0 150 900 0 0 0 0 0 0\n")
	writeTestFile(t, filepath.Join(netDir, "rx_bytes"), "14000\n")
	writeTestFile(t, filepath.Join(netDir, "tx_bytes"), "7000\n")
	mu.Lock()
	curNow = curNow.Add(2 * time.Second)
	mu.Unlock()

	r2 := p.GetTelemetry(context.Background())
	if r2.SourceState != api.SourceStateOk {
		t.Fatalf("expected SourceStateOk on second sample, got %q (reasons=%v)", r2.SourceState, r2.DegradedReasons)
	}
	if len(r2.DegradedReasons) != 0 {
		t.Fatalf("expected zero degraded reasons, got %v", r2.DegradedReasons)
	}
	if r2.CpuPercent == nil || math.Abs(*r2.CpuPercent-50.0) > 0.01 {
		t.Fatalf("expected 50.0%% CPU, got %v", r2.CpuPercent)
	}
	if r2.NetworkRxBytesPerSec == nil || math.Abs(*r2.NetworkRxBytesPerSec-2000.0) > 0.01 {
		t.Fatalf("expected 2000 B/s RX, got %v", r2.NetworkRxBytesPerSec)
	}
	if r2.NetworkTxBytesPerSec == nil || math.Abs(*r2.NetworkTxBytesPerSec-1000.0) > 0.01 {
		t.Fatalf("expected 1000 B/s TX, got %v", r2.NetworkTxBytesPerSec)
	}
	if _, err := json.Marshal(r2); err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
}

func TestCPUInitialSampleIntervalAndGuards(t *testing.T) {
	tmp := t.TempDir()
	procDir := filepath.Join(tmp, "proc")
	if err := os.MkdirAll(procDir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(procDir, "stat"), "cpu  100 0 100 800 0 0 0 0\n")
	writeTestFile(t, filepath.Join(procDir, "meminfo"), "MemTotal: 1000 kB\nMemFree: 500 kB\nBuffers: 100 kB\nCached: 100 kB\n")
	writeTestFile(t, filepath.Join(procDir, "uptime"), "42.9 10.0\n")

	p := NewTelemetryProvider(TelemetryOptions{
		ProcPath:          procDir,
		ThermalPath:       filepath.Join(tmp, "missing-thermal"),
		HwmonPath:         filepath.Join(tmp, "missing-hwmon"),
		NetStatsPath:      filepath.Join(tmp, "missing-net"),
		StorageProbePath:  filepath.Join(tmp, "missing-storage"),
		RootPath:          tmp,
		CPUSampleInterval: 5 * time.Millisecond,
	})

	resp := p.GetTelemetry(context.Background())
	// Static /proc/stat -> totalDelta == 0 -> CpuPercent nil (not NaN).
	if resp.CpuPercent != nil {
		t.Fatalf("expected nil CpuPercent when totalDelta == 0, got %v", *resp.CpuPercent)
	}
	// Fallback MemAvailable = MemFree + Buffers + Cached = 700 kB => used = 300 kB => 30%.
	if resp.MemoryPercent == nil || math.Abs(*resp.MemoryPercent-30.0) > 0.01 {
		t.Fatalf("expected 30%% MemoryPercent from fallback, got %v", resp.MemoryPercent)
	}
	if resp.SourceState != api.SourceStateMissing {
		t.Fatalf("expected SourceStateMissing when optional mounts missing, got %q", resp.SourceState)
	}

	// Test computeCPUPercent underflow / reset guards directly.
	if got := computeCPUPercent(cpuSample{total: 100, idle: 50}, cpuSample{total: 100, idle: 50}); got != nil {
		t.Fatalf("expected nil for zero delta, got %v", *got)
	}
	if got := computeCPUPercent(cpuSample{total: 200, idle: 50}, cpuSample{total: 100, idle: 50}); got != nil {
		t.Fatalf("expected nil for counter wrap/reset, got %v", *got)
	}
	if got := computeCPUPercent(cpuSample{total: 100, idle: 80}, cpuSample{total: 200, idle: 70}); got != nil {
		t.Fatalf("expected nil when idle decreases, got %v", *got)
	}
	if got := computeCPUPercent(cpuSample{total: 100, idle: 50}, cpuSample{total: 110, idle: 70}); got == nil || *got != 0.0 {
		t.Fatalf("expected clamped 0%% when idleDelta > totalDelta, got %v", got)
	}
}

func TestThermalHwmonFallbackAndBandBoundaries(t *testing.T) {
	cases := []struct {
		celsius float64
		want    api.TempBand
	}{
		{59.9, api.Cool},
		{60.0, api.Warm},
		{77.9, api.Warm},
		{78.0, api.Hot},
	}
	for _, tc := range cases {
		if got := classifyTempBand(tc.celsius); got != tc.want {
			t.Errorf("classifyTempBand(%.1f) = %q, want %q", tc.celsius, got, tc.want)
		}
	}

	tmp := t.TempDir()
	hwmonDir := filepath.Join(tmp, "hwmon")
	dev0 := filepath.Join(hwmonDir, "hwmon0")
	dev1 := filepath.Join(hwmonDir, "hwmon1")
	if err := os.MkdirAll(dev0, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dev1, 0o750); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dev0, "name"), "nvme\n")
	writeTestFile(t, filepath.Join(dev0, "temp1_input"), "35000\n")
	writeTestFile(t, filepath.Join(dev1, "name"), "k10temp\n")
	writeTestFile(t, filepath.Join(dev1, "temp1_label"), "Tctl\n")
	writeTestFile(t, filepath.Join(dev1, "temp1_input"), "78000\n")

	p := NewTelemetryProvider(TelemetryOptions{
		ThermalPath: filepath.Join(tmp, "no-thermal"),
		HwmonPath:   hwmonDir,
	})
	temp, band, ok := p.readThermal()
	if !ok || temp == nil || band == nil {
		t.Fatal("expected hwmon thermal fallback to succeed")
	}
	if *temp != 78.0 || *band != api.Hot {
		t.Fatalf("expected 78.0 Hot from k10temp, got %.1f %q", *temp, *band)
	}
}

func TestDiskStatfsAndMemoryEdgeGuards(t *testing.T) {
	tmp := t.TempDir()
	procDir := filepath.Join(tmp, "proc")
	if err := os.MkdirAll(procDir, 0o750); err != nil {
		t.Fatal(err)
	}

	// MemTotal = 0 -> error
	writeTestFile(t, filepath.Join(procDir, "meminfo"), "MemTotal: 0 kB\nMemAvailable: 0 kB\n")
	p := NewTelemetryProvider(TelemetryOptions{ProcPath: procDir})
	if _, _, _, err := p.readMemory(); err == nil {
		t.Fatal("expected error for MemTotal == 0")
	}

	// MemAvailable > MemTotal -> clamped to 0 used
	writeTestFile(t, filepath.Join(procDir, "meminfo"), "MemTotal: 1000 kB\nMemAvailable: 2000 kB\n")
	used, total, pct, err := p.readMemory()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *used != 0 || *total != 1000*1024 || *pct != 0 {
		t.Fatalf("expected clamped 0 used, got used=%d total=%d pct=%.2f", *used, *total, *pct)
	}

	// Disk guards: Frsize fallback to Bsize, zero blocks, underflow Blocks < Bfree, overflow
	badCases := []struct {
		name string
		st   syscall.Statfs_t
	}{
		{name: "zero block size", st: syscall.Statfs_t{Frsize: 0, Bsize: 0, Blocks: 100}},
		{name: "zero blocks", st: syscall.Statfs_t{Frsize: 4096, Blocks: 0}},
		{name: "blocks < bfree underflow", st: syscall.Statfs_t{Frsize: 4096, Blocks: 10, Bfree: 20}},
		{name: "byte overflow", st: syscall.Statfs_t{Frsize: 4096, Blocks: math.MaxUint64 / 2}},
	}
	for _, bc := range badCases {
		t.Run(bc.name, func(t *testing.T) {
			dp := NewTelemetryProvider(TelemetryOptions{
				Statfs: func(_ string, st *syscall.Statfs_t) error {
					*st = bc.st
					return nil
				},
			})
			if _, err := dp.probeDisk("/", "/"); err == nil {
				t.Fatalf("expected error for %s", bc.name)
			}
		})
	}

	// Bsize fallback when Frsize == 0
	dp := NewTelemetryProvider(TelemetryOptions{
		Statfs: func(_ string, st *syscall.Statfs_t) error {
			st.Frsize = 0
			st.Bsize = 1024
			st.Blocks = 100
			st.Bfree = 25
			st.Bavail = 25
			return nil
		},
	})
	du, err := dp.probeDisk("/", "/")
	if err != nil {
		t.Fatalf("unexpected error on Bsize fallback: %v", err)
	}
	if du.TotalBytes != 102400 || du.UsedBytes != 76800 || du.FreeBytes != 25600 || math.Abs(du.UsedPercent-75.0) > 0.01 {
		t.Fatalf("unexpected DiskUsage: %+v", du)
	}
}

func TestNetThroughputMultiIfaceAndResets(t *testing.T) {
	tmp := t.TempDir()
	netDir := filepath.Join(tmp, "net")
	if err := os.MkdirAll(filepath.Join(netDir, "lo", "statistics"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(netDir, "eth0", "statistics"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(netDir, "eth1", "statistics"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(netDir, "lo", "statistics", "rx_bytes"), "999999\n")
	writeTestFile(t, filepath.Join(netDir, "lo", "statistics", "tx_bytes"), "999999\n")
	writeTestFile(t, filepath.Join(netDir, "eth0", "statistics", "rx_bytes"), "1000\n")
	writeTestFile(t, filepath.Join(netDir, "eth0", "statistics", "tx_bytes"), "500\n")
	writeTestFile(t, filepath.Join(netDir, "eth1", "statistics", "rx_bytes"), "2000\n")
	writeTestFile(t, filepath.Join(netDir, "eth1", "statistics", "tx_bytes"), "1500\n")

	t0 := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)
	p := NewTelemetryProvider(TelemetryOptions{NetStatsPath: netDir})

	// 1st sample: baseline (excludes lo -> 3000/2000; no degraded reason)
	rx, tx, reason := p.readNetThroughput(t0)
	if rx != nil || tx != nil || reason != "" {
		t.Fatalf("expected nil rates and empty reason on baseline, got rx=%v tx=%v reason=%q", rx, tx, reason)
	}

	// dt <= 0 guard
	rx, tx, reason = p.readNetThroughput(t0)
	if rx != nil || tx != nil || reason == "" {
		t.Fatalf("expected invalid interval reason for dt==0, got rx=%v tx=%v reason=%q", rx, tx, reason)
	}

	// Counter reset guard
	writeTestFile(t, filepath.Join(netDir, "eth0", "statistics", "rx_bytes"), "100\n")
	rx, tx, reason = p.readNetThroughput(t0.Add(time.Second))
	if rx != nil || tx != nil || reason != "network counter reset" {
		t.Fatalf("expected counter reset reason, got rx=%v tx=%v reason=%q", rx, tx, reason)
	}

	// Valid delta after reset baseline
	writeTestFile(t, filepath.Join(netDir, "eth0", "statistics", "rx_bytes"), "1100\n")
	rx, tx, reason = p.readNetThroughput(t0.Add(2 * time.Second))
	if reason != "" || rx == nil || tx == nil || math.Abs(*rx-1000.0) > 0.01 || math.Abs(*tx-0.0) > 0.01 {
		t.Fatalf("expected rx=1000 tx=0, got rx=%v tx=%v reason=%q", rx, tx, reason)
	}
}

func TestSourceStatePriorityAndCancellation(t *testing.T) {
	tmp := t.TempDir()
	// All /proc files missing -> SourceStateError even if RootPath statfs succeeds.
	p := NewTelemetryProvider(TelemetryOptions{
		ProcPath:          filepath.Join(tmp, "missing-proc"),
		ThermalPath:       filepath.Join(tmp, "missing-thermal"),
		HwmonPath:         filepath.Join(tmp, "missing-hwmon"),
		NetStatsPath:      filepath.Join(tmp, "missing-net"),
		StorageProbePath:  filepath.Join(tmp, "missing-storage"),
		RootPath:          tmp,
		CPUSampleInterval: -1,
	})
	resp := p.GetTelemetry(context.Background())
	if resp.SourceState != api.SourceStateError {
		t.Fatalf("expected SourceStateError when all core /proc metrics fail, got %q", resp.SourceState)
	}

	// Cancelled context returns SourceStateError immediately.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	respCancelled := p.GetTelemetry(ctx)
	if respCancelled.SourceState != api.SourceStateError {
		t.Fatalf("expected SourceStateError on cancelled context, got %q", respCancelled.SourceState)
	}
}

func TestTelemetryConcurrencyRace(t *testing.T) {
	tmp := t.TempDir()
	procDir := filepath.Join(tmp, "proc")
	netDir := filepath.Join(tmp, "net")
	if err := os.MkdirAll(procDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(netDir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(procDir, "stat"), "cpu  100 0 100 800 0 0 0 0\n")
	writeTestFile(t, filepath.Join(procDir, "meminfo"), "MemTotal: 1000 kB\nMemAvailable: 500 kB\n")
	writeTestFile(t, filepath.Join(procDir, "uptime"), "100.0 50.0\n")
	writeTestFile(t, filepath.Join(netDir, "rx_bytes"), "100\n")
	writeTestFile(t, filepath.Join(netDir, "tx_bytes"), "50\n")

	var tick atomic.Int64
	p := NewTelemetryProvider(TelemetryOptions{
		ProcPath:          procDir,
		NetStatsPath:      netDir,
		ThermalPath:       filepath.Join(tmp, "no-thermal"),
		HwmonPath:         filepath.Join(tmp, "no-hwmon"),
		StorageProbePath:  filepath.Join(tmp, "no-storage"),
		RootPath:          tmp,
		CPUSampleInterval: 1 * time.Millisecond,
		Now: func() time.Time {
			return time.Unix(1700000000+tick.Add(1), 0).UTC()
		},
		Statfs: func(_ string, st *syscall.Statfs_t) error {
			return errors.New("not mounted")
		},
	})

	var wg sync.WaitGroup
	for i := range 10 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r := p.GetTelemetry(context.Background())
			if r.DegradedReasons == nil {
				t.Errorf("goroutine %d: nil DegradedReasons", idx)
			}
			if _, err := json.Marshal(r); err != nil {
				t.Errorf("goroutine %d: json.Marshal error: %v", idx, err)
			}
		}(i)
	}
	wg.Wait()
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
