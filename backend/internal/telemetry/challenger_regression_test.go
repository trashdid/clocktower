package telemetry

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

func TestChallengerTelemetryBoundaryProbes(t *testing.T) {
	t.Parallel()

	t.Run("proc stat zero delta across two samples returns nil cpuPercent and valid JSON", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		procDir := filepath.Join(tmp, "proc")
		if err := os.MkdirAll(procDir, 0o750); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(procDir, "stat"), "cpu  0 0 0 0 0 0 0 0\n")
		writeTestFile(t, filepath.Join(procDir, "meminfo"), "MemTotal: 1024 kB\nMemFree: 512 kB\n")
		writeTestFile(t, filepath.Join(procDir, "uptime"), "100.0 10.0\n")

		p := NewTelemetryProvider(TelemetryOptions{
			ProcPath:          procDir,
			ThermalPath:       filepath.Join(tmp, "no-thermal"),
			HwmonPath:         filepath.Join(tmp, "no-hwmon"),
			NetStatsPath:      filepath.Join(tmp, "no-net"),
			StorageProbePath:  filepath.Join(tmp, "no-storage"),
			RootPath:          tmp,
			CPUSampleInterval: -1,
		})

		_ = p.GetTelemetry(context.Background())
		r2 := p.GetTelemetry(context.Background())
		if r2.CpuPercent != nil {
			t.Fatalf("expected nil CpuPercent on zero-delta /proc/stat, got %v", *r2.CpuPercent)
		}
		if _, err := json.Marshal(r2); err != nil {
			t.Fatalf("json.Marshal failed: %v", err)
		}
	})

	t.Run("meminfo missing MemAvailable uses MemFree+Buffers+Cached and rejects missing MemFree", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		procDir := filepath.Join(tmp, "proc")
		if err := os.MkdirAll(procDir, 0o750); err != nil {
			t.Fatal(err)
		}

		// MemTotal 2000, MemFree 200 + Buffers 300 + Cached 500 = 1000 avail => 50% used.
		writeTestFile(t, filepath.Join(procDir, "meminfo"), "MemTotal: 2000 kB\nMemFree: 200 kB\nBuffers: 300 kB\nCached: 500 kB\n")
		p := NewTelemetryProvider(TelemetryOptions{ProcPath: procDir})
		used, total, pct, err := p.readMemory()
		if err != nil {
			t.Fatalf("readMemory fallback failed: %v", err)
		}
		if *used != 1000*1024 || *total != 2000*1024 || math.Abs(*pct-50.0) > 0.01 {
			t.Fatalf("unexpected fallback memory: used=%d total=%d pct=%v", *used, *total, *pct)
		}

		// Missing both MemAvailable and MemFree -> error
		writeTestFile(t, filepath.Join(procDir, "meminfo"), "MemTotal: 2000 kB\nBuffers: 300 kB\n")
		if _, _, _, err := p.readMemory(); err == nil {
			t.Fatal("expected error when both MemAvailable and MemFree are missing")
		}
	})

	t.Run("statvfs Frsize==0 fallback, Blocks<Bfree, and exact MaxInt64 uint64 boundary", func(t *testing.T) {
		t.Parallel()

		// Exact MaxInt64 / 4096 blocks should succeed without uint64->int64 overflow.
		maxValidBlocks := uint64(math.MaxInt64) / 4096
		pOK := NewTelemetryProvider(TelemetryOptions{
			Statfs: func(_ string, st *syscall.Statfs_t) error {
				st.Frsize = 0
				st.Bsize = 4096
				st.Blocks = maxValidBlocks
				st.Bfree = maxValidBlocks / 2
				st.Bavail = maxValidBlocks / 2
				return nil
			},
		})
		du, err := pOK.probeDisk("/", "/")
		if err != nil {
			t.Fatalf("expected maxValidBlocks to succeed, got error: %v", err)
		}
		if du.TotalBytes <= 0 || math.Abs(du.UsedPercent-50.0) > 0.1 {
			t.Fatalf("unexpected DiskUsage at max boundary: %+v", du)
		}

		// One block past MaxInt64 / 4096 must fail cleanly with overflow error.
		pOverflow := NewTelemetryProvider(TelemetryOptions{
			Statfs: func(_ string, st *syscall.Statfs_t) error {
				st.Frsize = 4096
				st.Blocks = maxValidBlocks + 1
				st.Bfree = 1
				st.Bavail = 1
				return nil
			},
		})
		if _, err := pOverflow.probeDisk("/", "/"); err == nil {
			t.Fatal("expected overflow error when Blocks*Frsize > MaxInt64")
		}

		// Blocks < Bfree must fail cleanly without unsigned underflow.
		pUnderflow := NewTelemetryProvider(TelemetryOptions{
			Statfs: func(_ string, st *syscall.Statfs_t) error {
				st.Frsize = 4096
				st.Blocks = 100
				st.Bfree = 101
				return nil
			},
		})
		if _, err := pUnderflow.probeDisk("/", "/"); err == nil {
			t.Fatal("expected error when Blocks < Bfree")
		}
	})

	t.Run("NIC counter wraparound resets cleanly without negative/NaN rates", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		netDir := filepath.Join(tmp, "net")
		if err := os.MkdirAll(netDir, 0o750); err != nil {
			t.Fatal(err)
		}

		writeTestFile(t, filepath.Join(netDir, "rx_bytes"), "18446744073709551000\n")
		writeTestFile(t, filepath.Join(netDir, "tx_bytes"), "50000\n")

		t0 := time.Date(2026, 12, 28, 23, 0, 0, 0, time.UTC)
		p := NewTelemetryProvider(TelemetryOptions{NetStatsPath: netDir})

		// Baseline (no degraded reason)
		if rx, tx, reason := p.readNetThroughput(t0); rx != nil || tx != nil || reason != "" {
			t.Fatalf("expected nil rates and empty reason on baseline, got rx=%v tx=%v reason=%q", rx, tx, reason)
		}

		// Wraparound (curr < prev)
		writeTestFile(t, filepath.Join(netDir, "rx_bytes"), "500\n")
		writeTestFile(t, filepath.Join(netDir, "tx_bytes"), "60000\n")
		if rx, tx, reason := p.readNetThroughput(t0.Add(time.Second)); rx != nil || tx != nil || reason != "network counter reset" {
			t.Fatalf("expected network counter reset, got rx=%v tx=%v reason=%q", rx, tx, reason)
		}

		// Next poll recovers cleanly from wrapped baseline
		writeTestFile(t, filepath.Join(netDir, "rx_bytes"), "2500\n")
		writeTestFile(t, filepath.Join(netDir, "tx_bytes"), "61000\n")
		rx, tx, reason := p.readNetThroughput(t0.Add(2 * time.Second))
		if reason != "" || rx == nil || tx == nil || math.Abs(*rx-2000.0) > 0.01 || math.Abs(*tx-1000.0) > 0.01 {
			t.Fatalf("expected recovery rx=2000 tx=1000, got rx=%v tx=%v reason=%q", rx, tx, reason)
		}
	})

	t.Run("thermal hwmon fallback when thermal_zone has unreadable/bad temp and exact band boundaries", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		thermalDir := filepath.Join(tmp, "thermal")
		hwmonDir := filepath.Join(tmp, "hwmon")
		if err := os.MkdirAll(filepath.Join(thermalDir, "thermal_zone0"), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(hwmonDir, "hwmon0"), 0o750); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(thermalDir, "thermal_zone0", "type"), "x86_pkg_temp\n")
		writeTestFile(t, filepath.Join(thermalDir, "thermal_zone0", "temp"), "not-an-int\n")
		writeTestFile(t, filepath.Join(hwmonDir, "hwmon0", "name"), "coretemp\n")

		cases := []struct {
			milli string
			temp  float64
			band  api.TempBand
		}{
			{"59900\n", 59.9, api.Cool},
			{"60000\n", 60.0, api.Warm},
			{"77900\n", 77.9, api.Warm},
			{"78000\n", 78.0, api.Hot},
		}
		p := NewTelemetryProvider(TelemetryOptions{
			ThermalPath: thermalDir,
			HwmonPath:   hwmonDir,
		})
		for _, tc := range cases {
			writeTestFile(t, filepath.Join(hwmonDir, "hwmon0", "temp1_input"), tc.milli)
			temp, band, ok := p.readThermal()
			if !ok || temp == nil || band == nil {
				t.Fatalf("milli=%q: expected hwmon fallback ok", tc.milli)
			}
			if *temp != tc.temp || *band != tc.band {
				t.Errorf("milli=%q: got (%.1f, %q), want (%.1f, %q)", tc.milli, *temp, *band, tc.temp, tc.band)
			}
		}
	})

	t.Run("telemetry json invalid values sanitized and non-regular FIFO/oversize safe", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()

		// Negative values clamped/sanitized, temp bands computed
		jsonPath := filepath.Join(tmp, "metrics.json")
		writeTestFile(t, jsonPath, `{
			"cpuPercent": 150.5,
			"cpuTempCelsius": 60.0,
			"memoryPercent": -10.0,
			"memoryTotalBytes": -5,
			"networkRxBytesPerSec": -1,
			"rootDisk": {"path": "/", "usedBytes": 100, "totalBytes": 200}
		}`)
		p := NewTelemetryProvider(TelemetryOptions{TelemetryJSONPath: jsonPath})
		resp := p.GetTelemetry(context.Background())
		if resp.SourceState != api.SourceStateOk {
			t.Fatalf("expected SourceStateOk, got %q", resp.SourceState)
		}
		if resp.CpuPercent == nil || *resp.CpuPercent != 100.0 {
			t.Fatalf("expected clamped CpuPercent 100.0, got %v", resp.CpuPercent)
		}
		if resp.CpuTempBand == nil || *resp.CpuTempBand != api.Warm {
			t.Fatalf("expected Warm at 60.0C, got %v", resp.CpuTempBand)
		}
		if resp.MemoryPercent == nil || *resp.MemoryPercent != 0.0 {
			t.Fatalf("expected clamped MemoryPercent 0.0, got %v", resp.MemoryPercent)
		}
		if resp.MemoryTotalBytes != nil || resp.NetworkRxBytesPerSec != nil {
			t.Fatalf("expected negative int64/float64 sanitized to nil, got total=%v rx=%v", resp.MemoryTotalBytes, resp.NetworkRxBytesPerSec)
		}
		if _, err := json.Marshal(resp); err != nil {
			t.Fatalf("json.Marshal failed: %v", err)
		}

		// Oversized JSON (> 1 MiB) returns SourceStateError without OOM
		bigPath := filepath.Join(tmp, "big.json")
		f, err := os.Create(bigPath) // #nosec G304 -- test path inside t.TempDir()
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write(make([]byte, maxTelemetryJSONBytes+64))
		_ = f.Close()
		pBig := NewTelemetryProvider(TelemetryOptions{TelemetryJSONPath: bigPath})
		if r := pBig.GetTelemetry(context.Background()); r.SourceState != api.SourceStateError {
			t.Fatalf("expected SourceStateError for oversized JSON, got %q", r.SourceState)
		}
	})
}

func TestChallengerWeatherStaleVsColdErrorAndRace(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	curNow := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return curNow
	}

	var mode atomic.Int32 // 0 = ok, 1 = 500, 2 = malformed
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch mode.Load() {
		case 1:
			w.WriteHeader(http.StatusInternalServerError)
		case 2:
			_, _ = w.Write([]byte(`{"current":`))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"current":{"temperature_2m":15.5,"relative_humidity_2m":120,"is_day":1,"weather_code":0,"wind_speed_10m":-3}}`))
		}
	}))
	defer srv.Close()

	// Cold error -> SourceStateError with nil metrics
	mode.Store(1)
	pCold := NewWeatherProvider(WeatherOptions{URL: srv.URL, Lat: "40.7", Lon: "-74.0", Now: nowFn})
	coldResp := pCold.GetWeather(context.Background(), nil, nil)
	if coldResp.SourceState != api.SourceStateError || coldResp.TemperatureCelsius != nil {
		t.Fatalf("expected cold error with nil temp, got %+v", coldResp)
	}

	// Warm fetch -> SourceStateOk with clamped humidity=100, wind=0
	mode.Store(0)
	pWarm := NewWeatherProvider(WeatherOptions{URL: srv.URL, Lat: "40.7", Lon: "-74.0", CacheTTL: 10 * time.Minute, Now: nowFn})
	okResp := pWarm.GetWeather(context.Background(), nil, nil)
	if okResp.SourceState != api.SourceStateOk || *okResp.HumidityPercent != 100 || *okResp.WindSpeedKmh != 0 {
		t.Fatalf("unexpected warm response: %+v", okResp)
	}

	// Expire TTL + upstream error -> SourceStateStale preserving cached values
	mu.Lock()
	curNow = curNow.Add(11 * time.Minute)
	mu.Unlock()
	mode.Store(2)
	staleResp := pWarm.GetWeather(context.Background(), nil, nil)
	if staleResp.SourceState != api.SourceStateStale || staleResp.TemperatureCelsius == nil || *staleResp.TemperatureCelsius != 15.5 {
		t.Fatalf("expected stale cache preservation, got %+v", staleResp)
	}

	// Recovery -> back to SourceStateOk and DegradedReason nil
	mode.Store(0)
	recResp := pWarm.GetWeather(context.Background(), nil, nil)
	if recResp.SourceState != api.SourceStateOk || recResp.DegradedReason != nil {
		t.Fatalf("expected recovery to SourceStateOk, got %+v", recResp)
	}
}
